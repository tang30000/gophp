package mysqli

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/object"
	pool "github.com/tang30000/gophp/pkg/pdo"
	"log"
	"strings"
	"time"

	mysqldrv "github.com/go-sql-driver/mysql"
)

// hardMaxBufferedRows is the absolute upper bound, cannot be exceeded even by config.
const hardMaxBufferedRows = 100000

// defaultMaxBufferedRows is used when no config is set.
const defaultMaxBufferedRows = 10000

// getMaxBufferedRows returns the configured limit from mysqli.max_buffered_rows,
// clamped to [1, hardMaxBufferedRows]. Defaults to defaultMaxBufferedRows.
func getMaxBufferedRows() int {
	n := config.Get().GetInt("mysqli.max_buffered_rows")
	if n <= 0 {
		return defaultMaxBufferedRows
	}
	if n > hardMaxBufferedRows {
		return hardMaxBufferedRows
	}
	return n
}

// MySQLiData holds the internal state for a mysqli instance
type MySQLiData struct {
	DB           *sql.DB
	Tx           *sql.Tx
	InTran       bool
	ConnectErrno int
	ConnectError string
	Errno        int
	Error        string
	InsertId     int64
	AffectedRows int64
	lastResult   object.Object // cached result from multi_query for store_result

	// DSN parts for select_db: we need to reconstruct the DSN with a new database name
	dsnUser    string
	dsnPass    string
	dsnHost    string
	dsnPort    string
	dsnMaxOpen int
	dsnMaxIdle int
	dsnMaxLife int
}

// setMySQLError extracts the real MySQL error code from the driver error
// and sets it on both the MySQLiData and the instance properties.
func setMySQLError(data *MySQLiData, instance *object.Instance, err error) {
	if mysqlErr, ok := err.(*mysqldrv.MySQLError); ok {
		data.Errno = int(mysqlErr.Number)
		data.Error = mysqlErr.Message
	} else {
		data.Errno = 2006 // CR_SERVER_GONE_ERROR as fallback
		data.Error = err.Error()
	}
	if instance != nil {
		instance.Properties["errno"] = &object.Integer{Value: int64(data.Errno)}
		instance.Properties["error"] = &object.String{Value: data.Error}
	}
}

// clearMySQLError clears the error state on both the data and instance.
func clearMySQLError(data *MySQLiData, instance *object.Instance) {
	data.Errno = 0
	data.Error = ""
	if instance != nil {
		instance.Properties["errno"] = &object.Integer{Value: 0}
		instance.Properties["error"] = &object.String{Value: ""}
	}
}

// MySQLiResultData holds the internal state for a mysqli_result instance
// All rows are pre-fetched into memory so sql.Rows is closed immediately,
// preventing connection pool exhaustion.
type MySQLiResultData struct {
	Rows    *sql.Rows // kept nil after pre-fetch
	Current *sql.Rows // unused, kept for compatibility
	Fields  []string
	// Pre-fetched data
	CachedRows [][]interface{} // all rows, each row is []interface{} of column values
	RowIndex   int             // current read position for fetch_*
	FieldIndex int             // current read position for fetch_field
}

// MySQLiStmtData holds the internal state for a mysqli_stmt instance
type MySQLiStmtData struct {
	MySQLi       *MySQLiData
	Stmt         *sql.Stmt
	Rows         *sql.Rows
	SQL          string
	BoundParams  map[int]object.Object
	BoundResults map[int]*object.Reference
}

var (
	mysqliResultClass *object.Class
	mysqliStmtClass   *object.Class
)

func SetResultClass(c *object.Class) { mysqliResultClass = c }
func SetStmtClass(c *object.Class)   { mysqliStmtClass = c }

func NewMySQLiClass() *object.Class {
	c := &object.Class{
		Name:    "mysqli",
		Methods: make(map[string]*object.Function),
	}

	// Methods
	c.Methods["__construct"] = object.NewBuiltinMethod(mysqliConstruct, nil)
	c.Methods["connect"] = object.NewBuiltinMethod(mysqliConstruct, nil)
	c.Methods["query"] = object.NewBuiltinMethod(mysqliQuery, nil)
	c.Methods["prepare"] = object.NewBuiltinMethod(mysqliPrepare, nil)
	c.Methods["close"] = object.NewBuiltinMethod(mysqliClose, nil)
	c.Methods["select_db"] = object.NewBuiltinMethod(mysqliSelectDb, nil)
	c.Methods["autocommit"] = object.NewBuiltinMethod(mysqliAutocommit, nil)
	c.Methods["commit"] = object.NewBuiltinMethod(mysqliCommit, nil)
	c.Methods["rollback"] = object.NewBuiltinMethod(mysqliRollback, nil)
	c.Methods["begin_transaction"] = object.NewBuiltinMethod(mysqliBeginTransaction, nil)
	c.Methods["real_escape_string"] = object.NewBuiltinMethod(mysqliRealEscapeString, nil)
	c.Methods["escape_string"] = object.NewBuiltinMethod(mysqliRealEscapeString, nil)
	c.Methods["set_charset"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.TRUE
	}, nil)
	c.Methods["real_connect"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		// real_connect returns true on success, false on failure (not NULL like __construct)
		mysqliConstruct(params)
		if errnoObj, ok := params.Instance.Properties["connect_errno"].(*object.Integer); ok && errnoObj.Value != 0 {
			return object.FALSE
		}
		return object.TRUE
	}, nil)
	c.Methods["init"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		// (cleaned comment)
		if params.Instance.InternalData == nil {
			params.Instance.InternalData = &MySQLiData{}
		}
		return object.NULL
	}, nil)
	c.Methods["options"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.TRUE // Stub: connection options not implemented
	}, nil)
	c.Methods["ssl_set"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.TRUE // Stub: SSL not implemented in GoPHP
	}, nil)
	c.Methods["ping"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		data, ok := params.Instance.InternalData.(*MySQLiData)
		if !ok || data.DB == nil {
			return object.FALSE
		}
		if err := data.DB.Ping(); err != nil {
			return object.FALSE
		}
		return object.TRUE
	}, nil)
	c.Methods["multi_query"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		// multi_query: execute query and cache result for store_result()
		data := params.Instance.InternalData.(*MySQLiData)
		// Clear previous errors
		data.Errno = 0
		data.Error = ""
		result := mysqliQuery(params)
		data.lastResult = result
		// Sync error properties to instance (Adminer reads $connection->error)
		params.Instance.Properties["errno"] = &object.Integer{Value: int64(data.Errno)}
		params.Instance.Properties["error"] = &object.String{Value: data.Error}
		// multi_query returns bool (success/failure)
		if result == object.FALSE {
			return object.FALSE
		}
		return object.TRUE
	}, nil)
	c.Methods["store_result"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		// store_result: return the cached result from multi_query
		// For SELECT: returns mysqli_result (object.Instance)
		// For non-SELECT (INSERT/UPDATE/DELETE): returns FALSE (no result set)
		data := params.Instance.InternalData.(*MySQLiData)
		if data.lastResult == nil {
			return object.FALSE
		}
		result := data.lastResult
		data.lastResult = nil // consume
		// Only return actual result objects; for non-SELECT, mysqliQuery returns TRUE
		if _, isInstance := result.(*object.Instance); isInstance {
			return result
		}
		return object.FALSE
	}, nil)
	c.Methods["next_result"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		// simplified: we don't support true multi-statement, always return false
		return object.FALSE
	}, nil)

	return c
}

func mysqliConstruct(params object.BuiltinParams) object.Object {
	instance := params.Instance
	data := &MySQLiData{}
	instance.InternalData = data

	if len(params.Args) == 0 {
		return object.NULL
	}

	host := "127.0.0.1"
	user := "root"
	pass := ""
	dbname := ""
	port := "3306"

	if len(params.Args) > 0 {
		if s, ok := params.Args[0].(*object.String); ok {
			host = s.Value
		}
	}
	if len(params.Args) > 1 {
		if s, ok := params.Args[1].(*object.String); ok {
			user = s.Value
		}
	}
	if len(params.Args) > 2 {
		if s, ok := params.Args[2].(*object.String); ok {
			pass = s.Value
		}
	}
	if len(params.Args) > 3 {
		if s, ok := params.Args[3].(*object.String); ok {
			dbname = s.Value
		}
	}
	if len(params.Args) > 4 {
		if i, ok := params.Args[4].(*object.Integer); ok {
			port = fmt.Sprintf("%d", i.Value)
		}
	}

	connectTimeout := config.Get().GetInt("mysqli.connect_timeout")
	if connectTimeout <= 0 {
		connectTimeout = 5
	}
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&timeout=%ds", user, pass, host, port, dbname, connectTimeout)

	// Read connection pool params from config
	maxOpen := config.Get().GetInt("mysqli.max_open_conns")
	if maxOpen <= 0 {
		maxOpen = 100
	}
	maxIdle := config.Get().GetInt("mysqli.max_idle_conns")
	if maxIdle <= 0 {
		maxIdle = 10
	}
	maxLife := config.Get().GetInt("mysqli.max_lifetime")
	if maxLife <= 0 {
		maxLife = 3600
	}

	// Use the shared connection pool (same as PDO) for connection reuse
	db, err := pool.GetPool().GetConnection(dsn, maxOpen, maxIdle, maxLife)
	if err != nil {
		data.ConnectErrno = 2002
		data.ConnectError = err.Error()
		instance.Properties["connect_errno"] = &object.Integer{Value: int64(data.ConnectErrno)}
		instance.Properties["connect_error"] = &object.String{Value: data.ConnectError}
		return object.NULL
	}

	data.DB = db
	data.dsnUser = user
	data.dsnPass = pass
	data.dsnHost = host
	data.dsnPort = port
	data.dsnMaxOpen = maxOpen
	data.dsnMaxIdle = maxIdle
	data.dsnMaxLife = maxLife
	instance.Properties["connect_errno"] = &object.Integer{Value: 0}
	instance.Properties["connect_error"] = &object.String{Value: ""}
	instance.Properties["errno"] = &object.Integer{Value: 0}
	instance.Properties["error"] = &object.String{Value: ""}
	instance.Properties["insert_id"] = &object.Integer{Value: 0}
	instance.Properties["affected_rows"] = &object.Integer{Value: 0}

	return object.NULL
}

func mysqliQuery(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiData)
	if data.DB == nil {
		return object.FALSE
	}

	if len(params.Args) < 1 {
		return object.FALSE
	}

	var sqlStr string
	if s, ok := params.Args[0].(*object.String); ok {
		sqlStr = s.Value
	} else {
		sqlStr = params.Args[0].Inspect()
	}

	// Determine if it's a SELECT query
	upperSQL := strings.ToUpper(strings.TrimSpace(sqlStr))
	isSelect := strings.HasPrefix(upperSQL, "SELECT") || strings.HasPrefix(upperSQL, "SHOW") ||
		strings.HasPrefix(upperSQL, "DESCRIBE") || strings.HasPrefix(upperSQL, "EXPLAIN")

	if isSelect {
		// Use a context with timeout so pool exhaustion returns an error
		// instead of blocking indefinitely
		queryTimeout := config.Get().GetInt("mysqli.query_timeout")
		if queryTimeout <= 0 {
			queryTimeout = 5
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(queryTimeout)*time.Second)
		defer cancel()

		var rows *sql.Rows
		var err error
		if data.InTran {
			rows, err = data.Tx.QueryContext(ctx, sqlStr)
		} else {
			rows, err = data.DB.QueryContext(ctx, sqlStr)
		}

		if err != nil {
			setMySQLError(data, params.Instance, err)
			return object.FALSE
		}
		clearMySQLError(data, params.Instance)

		// It's a SELECT, return mysqli_result
		if mysqliResultClass == nil {
			rows.Close()
			return object.FALSE
		}

		// Check 2nd argument for result mode:
		// MYSQLI_STORE_RESULT (0, default) = buffer all rows in memory
		// MYSQLI_USE_RESULT (1) = unbuffered, keep sql.Rows open
		useResult := false
		if len(params.Args) >= 2 {
			if mode, ok := params.Args[1].(*object.Integer); ok && mode.Value == 1 {
				useResult = true
			}
		}

		if useResult {
			// Unbuffered: keep sql.Rows open for streaming
			cols, _ := rows.Columns()
			resInst := &object.Instance{
				Class:      mysqliResultClass,
				Properties: make(map[string]object.Object),
				InternalData: &MySQLiResultData{
					Rows:   rows,
					Fields: cols,
				},
			}
			resInst.Properties["num_rows"] = &object.Integer{Value: 0}
			return resInst
		}

		// Buffered (default): pre-fetch all rows and close immediately
		cols, _ := rows.Columns()
		var cachedRows [][]interface{}
		maxRows := getMaxBufferedRows()
		for rows.Next() {
			if len(cachedRows) >= maxRows {
				warnMsg := fmt.Sprintf("[mysqli] WARNING: buffered query exceeded %d rows (mysqli.max_buffered_rows), truncated. Use MYSQLI_USE_RESULT for large result sets.", maxRows)
				log.Println(warnMsg)
				if params.Writer != nil {
					fmt.Fprintf(params.Writer, "<br /><b>Warning</b>: %s<br />\n", warnMsg)
				}
				break
			}
			values := make([]interface{}, len(cols))
			scans := make([]interface{}, len(cols))
			for i := range values {
				scans[i] = &values[i]
			}
			if err := rows.Scan(scans...); err != nil {
				break
			}
			cachedRows = append(cachedRows, values)
		}
		rows.Close() // Release connection immediately

		resInst := &object.Instance{
			Class:      mysqliResultClass,
			Properties: make(map[string]object.Object),
			InternalData: &MySQLiResultData{
				Fields:     cols,
				CachedRows: cachedRows,
				RowIndex:   0,
			},
		}
		resInst.Properties["num_rows"] = &object.Integer{Value: int64(len(cachedRows))}

		return resInst
	}

	// Non-SELECT, use Exec with timeout
	execTimeout := config.Get().GetInt("mysqli.query_timeout")
	if execTimeout <= 0 {
		execTimeout = 5
	}
	execCtx, execCancel := context.WithTimeout(context.Background(), time.Duration(execTimeout)*time.Second)
	defer execCancel()

	var res sql.Result
	var err error
	if data.InTran {
		res, err = data.Tx.ExecContext(execCtx, sqlStr)
	} else {
		res, err = data.DB.ExecContext(execCtx, sqlStr)
	}

	if err != nil {
		setMySQLError(data, params.Instance, err)
		return object.FALSE
	}
	clearMySQLError(data, params.Instance)

	affected, _ := res.RowsAffected()
	insertId, _ := res.LastInsertId()
	data.AffectedRows = affected
	data.InsertId = insertId
	params.Instance.Properties["affected_rows"] = &object.Integer{Value: affected}
	params.Instance.Properties["insert_id"] = &object.Integer{Value: insertId}
	return object.TRUE
}

func mysqliPrepare(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiData)
	if data.DB == nil {
		return object.FALSE
	}

	if len(params.Args) < 1 {
		return object.FALSE
	}

	var sqlStr string
	if s, ok := params.Args[0].(*object.String); ok {
		sqlStr = s.Value
	} else {
		sqlStr = params.Args[0].Inspect()
	}

	// Simple placeholder conversion if needed? (MySQLi uses ?)
	// Actually DB.Prepare uses positional anyway.

	stmt, err := data.DB.Prepare(sqlStr)
	if err != nil {
		setMySQLError(data, params.Instance, err)
		return object.FALSE
	}

	if mysqliStmtClass == nil {
		return object.FALSE
	}

	stmtInst := &object.Instance{
		Class:      mysqliStmtClass,
		Properties: make(map[string]object.Object),
		InternalData: &MySQLiStmtData{
			MySQLi:      data,
			Stmt:        stmt,
			SQL:         sqlStr,
			BoundParams: make(map[int]object.Object),
		},
	}

	return stmtInst
}

func mysqliClose(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiData)
	if data.DB != nil {
		// Don't actually close the connection - it's managed by the pool
		// Just nil out the reference so this instance can't use it anymore
		data.DB = nil
	}
	return object.TRUE
}

func mysqliSelectDb(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiData)
	if len(params.Args) < 1 {
		return object.FALSE
	}

	var dbname string
	switch arg := params.Args[0].(type) {
	case *object.String:
		dbname = arg.Value
	case *object.Null:
		dbname = ""
	default:
		dbname = arg.Inspect() // Fallback
	}

	// Build a new DSN with the database name included.
	// Go's sql.DB is a connection pool; the "USE dbname" statement only affects
	// a single pooled connection. By getting a pool keyed to the full DSN
	// (including the database name), every connection in the pool will have
	// the correct default database.
	connectTimeout := config.Get().GetInt("mysqli.connect_timeout")
	if connectTimeout <= 0 {
		connectTimeout = 5
	}
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&timeout=%ds",
		data.dsnUser, data.dsnPass, data.dsnHost, data.dsnPort, dbname, connectTimeout)

	db, err := pool.GetPool().GetConnection(dsn, data.dsnMaxOpen, data.dsnMaxIdle, data.dsnMaxLife)
	if err != nil {
		setMySQLError(data, params.Instance, err)
		return object.FALSE
	}

	data.DB = db
	clearMySQLError(data, params.Instance)
	return object.TRUE
}

func mysqliAutocommit(params object.BuiltinParams) object.Object {
	// Simple stub or actual implementation
	return object.TRUE
}

func mysqliCommit(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiData)
	if data.InTran {
		data.Tx.Commit()
		data.InTran = false
		data.Tx = nil
		return object.TRUE
	}
	return object.FALSE
}

func mysqliRollback(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiData)
	if data.InTran {
		data.Tx.Rollback()
		data.InTran = false
		data.Tx = nil
		return object.TRUE
	}
	return object.FALSE
}

func mysqliBeginTransaction(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiData)
	if data.InTran {
		return object.FALSE
	}
	tx, err := data.DB.Begin()
	if err != nil {
		setMySQLError(data, params.Instance, err)
		return object.FALSE
	}
	data.Tx = tx
	data.InTran = true
	return object.TRUE
}

func mysqliRealEscapeString(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return &object.String{Value: ""}
	}
	var s string
	switch v := params.Args[0].(type) {
	case *object.String:
		s = v.Value
	case *object.Integer:
		s = fmt.Sprintf("%d", v.Value)
	case *object.Float:
		s = fmt.Sprintf("%g", v.Value)
	case *object.Boolean:
		if v.Value {
			s = "1"
		} else {
			s = "0"
		}
	default:
		s = params.Args[0].Inspect()
	}
	return &object.String{Value: SimpleEscape(s)}
}

// InternalConnect bridges procedural mysqli_connect and mysqli_real_connect
func InternalConnect(params object.BuiltinParams) object.Object {
	return mysqliConstruct(params)
}

// InternalQuery bridges procedural mysqli_query
func InternalQuery(params object.BuiltinParams) object.Object {
	return mysqliQuery(params)
}

// SimpleEscape provides basic MySQL string escaping
func SimpleEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "'", "\\'")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\x1a", "\\Z")
	s = strings.ReplaceAll(s, "\x00", "\\0")
	return s
}

// InternalFetchAssoc implements mysqli_fetch_assoc (procedural version)
func InternalFetchAssoc(resultInst *object.Instance) object.Object {
	data := resultInst.InternalData.(*MySQLiResultData)
	row := nextCachedRow(data)
	if row == nil {
		return object.NULL
	}

	hash := object.NewHash()
	for i, colName := range data.Fields {
		obj := nativeToValue(row[i])
		sKey := &object.String{Value: colName}
		hKey := sKey.HashKey()
		hash.Data.Pairs[hKey] = object.HashPair{Key: sKey, Value: obj}
		hash.Data.Keys = append(hash.Data.Keys, hKey)
	}

	return hash
}

// InternalFetchRow implements mysqli_fetch_row (procedural version)
func InternalFetchRow(resultInst *object.Instance) object.Object {
	data := resultInst.InternalData.(*MySQLiResultData)
	row := nextCachedRow(data)
	if row == nil {
		return object.NULL
	}

	elements := make([]object.Object, len(data.Fields))
	for i := range data.Fields {
		elements[i] = nativeToValue(row[i])
	}

	return object.NewArray(elements)
}
