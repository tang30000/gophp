package pdo

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/object"
	"log"
	"strings"
	"time"
)

// PDOData holds the internal state for a PDO instance
type PDOData struct {
	DB                 *sql.DB
	Tx                 *sql.Tx
	InTran             bool
	Attributes         map[int]object.Object
	LastInsertId       int64
	LastErrorSQLState  string
	LastDriverError    int
	LastDriverErrorMsg string
}

// PDOStatementData holds the internal state for a PDOStatement instance
type PDOStatementData struct {
	PDO                *PDOData
	Rows               *sql.Rows
	Stmt               *sql.Stmt
	SQL                string
	BoundParams        map[string]object.Object
	PlaceholderNames   []string
	LastErrorSQLState  string
	LastDriverError    int
	LastDriverErrorMsg string
	AffectedRows       int64
	FetchMode          int
	// Pre-fetched result set (same pattern as MySQLi)
	CachedRows [][]interface{}
	CachedCols []string
	RowIndex   int
}

var pdoStatementClass *object.Class

// SetPDOStatementClass sets the global PDOStatement class singleton
// This must be called during initialization before any PDO operations
func SetPDOStatementClass(class *object.Class) {
	pdoStatementClass = class
}

const (
	ATTR_ERRMODE            = 3
	ERRMODE_SILENT          = 0
	ERRMODE_WARNING         = 1
	ERRMODE_EXCEPTION       = 2
	ATTR_DEFAULT_FETCH_MODE = 19
	FETCH_ASSOC             = 2
	FETCH_NUM               = 3
	FETCH_OBJ               = 5
	FETCH_COLUMN            = 7
	FETCH_CLASS             = 8
	ATTR_PERSISTENT         = 12
	ATTR_DRIVER_NAME        = 16
	ATTR_SERVER_VERSION     = 4
	ATTR_CLIENT_VERSION     = 5
	ATTR_CONNECTION_STATUS  = 7
	ATTR_EMULATE_PREPARES   = 20
	ATTR_CASE               = 8
	ATTR_CURSOR             = 10
	ATTR_ORACLE_NULLS       = 11
	ATTR_TIMEOUT            = 13

	PARAM_NULL = 0
	PARAM_INT  = 1
	PARAM_STR  = 2
	PARAM_BOOL = 5

	CASE_NATURAL      = 0
	CASE_LOWER        = 2
	CASE_UPPER        = 1
	NULL_NATURAL      = 0
	NULL_EMPTY_STRING = 1
	NULL_TO_STRING    = 2

	ATTR_STRINGIFY_FETCHES        = 17
	MYSQL_ATTR_USE_BUFFERED_QUERY = 1000
	FETCH_BOTH                    = 4
)

func NewPDOClass() *object.Class {
	c := &object.Class{
		Name:    "PDO",
		Methods: make(map[string]*object.Function),
	}

	// Constants
	c.Constants = map[string]object.Object{
		"ATTR_ERRMODE":                  &object.Integer{Value: ATTR_ERRMODE},
		"ERRMODE_SILENT":                &object.Integer{Value: ERRMODE_SILENT},
		"ERRMODE_WARNING":               &object.Integer{Value: ERRMODE_WARNING},
		"ERRMODE_EXCEPTION":             &object.Integer{Value: ERRMODE_EXCEPTION},
		"ATTR_DEFAULT_FETCH_MODE":       &object.Integer{Value: ATTR_DEFAULT_FETCH_MODE},
		"FETCH_ASSOC":                   &object.Integer{Value: FETCH_ASSOC},
		"FETCH_NUM":                     &object.Integer{Value: FETCH_NUM},
		"FETCH_OBJ":                     &object.Integer{Value: FETCH_OBJ},
		"FETCH_COLUMN":                  &object.Integer{Value: FETCH_COLUMN},
		"FETCH_CLASS":                   &object.Integer{Value: FETCH_CLASS},
		"ATTR_PERSISTENT":               &object.Integer{Value: ATTR_PERSISTENT},
		"ATTR_DRIVER_NAME":              &object.Integer{Value: ATTR_DRIVER_NAME},
		"ATTR_SERVER_VERSION":           &object.Integer{Value: ATTR_SERVER_VERSION},
		"ATTR_CLIENT_VERSION":           &object.Integer{Value: ATTR_CLIENT_VERSION},
		"ATTR_CONNECTION_STATUS":        &object.Integer{Value: ATTR_CONNECTION_STATUS},
		"ATTR_EMULATE_PREPARES":         &object.Integer{Value: ATTR_EMULATE_PREPARES},
		"ATTR_CASE":                     &object.Integer{Value: ATTR_CASE},
		"ATTR_CURSOR":                   &object.Integer{Value: ATTR_CURSOR},
		"ATTR_ORACLE_NULLS":             &object.Integer{Value: ATTR_ORACLE_NULLS},
		"ATTR_TIMEOUT":                  &object.Integer{Value: ATTR_TIMEOUT},
		"PARAM_NULL":                    &object.Integer{Value: PARAM_NULL},
		"PARAM_INT":                     &object.Integer{Value: PARAM_INT},
		"PARAM_STR":                     &object.Integer{Value: PARAM_STR},
		"PARAM_BOOL":                    &object.Integer{Value: PARAM_BOOL},
		"CASE_NATURAL":                  &object.Integer{Value: CASE_NATURAL},
		"CASE_LOWER":                    &object.Integer{Value: CASE_LOWER},
		"CASE_UPPER":                    &object.Integer{Value: CASE_UPPER},
		"NULL_NATURAL":                  &object.Integer{Value: NULL_NATURAL},
		"NULL_EMPTY_STRING":             &object.Integer{Value: NULL_EMPTY_STRING},
		"NULL_TO_STRING":                &object.Integer{Value: NULL_TO_STRING},
		"ATTR_STRINGIFY_FETCHES":        &object.Integer{Value: ATTR_STRINGIFY_FETCHES},
		"MYSQL_ATTR_USE_BUFFERED_QUERY": &object.Integer{Value: MYSQL_ATTR_USE_BUFFERED_QUERY},
		"FETCH_BOTH":                    &object.Integer{Value: FETCH_BOTH},
	}

	// Methods
	c.Methods["__construct"] = object.NewBuiltinMethod(pdoConstruct, nil)
	c.Methods["query"] = object.NewBuiltinMethod(pdoQuery, nil)
	c.Methods["exec"] = object.NewBuiltinMethod(pdoExec, nil)
	c.Methods["prepare"] = object.NewBuiltinMethod(pdoPrepare, nil)
	c.Methods["begintransaction"] = object.NewBuiltinMethod(pdoBeginTransaction, nil)
	c.Methods["commit"] = object.NewBuiltinMethod(pdoCommit, nil)
	c.Methods["rollback"] = object.NewBuiltinMethod(pdoRollBack, nil)
	c.Methods["setattribute"] = object.NewBuiltinMethod(pdoSetAttribute, nil)
	c.Methods["getattribute"] = object.NewBuiltinMethod(pdoGetAttribute, nil)
	c.Methods["lastinsertid"] = object.NewBuiltinMethod(pdoLastInsertId, nil)
	c.Methods["quote"] = object.NewBuiltinMethod(pdoQuote, nil)
	c.Methods["errorcode"] = object.NewBuiltinMethod(pdoErrorCode, nil)
	c.Methods["errorinfo"] = object.NewBuiltinMethod(pdoErrorInfo, nil)

	return c
}

func pdoConstruct(params object.BuiltinParams) object.Object {
	instance := params.Instance

	if len(params.Args) < 1 {
		return &object.Error{Message: "PDO::__construct() expects at least 1 parameter"}
	}

	dsnPart, ok := params.Args[0].(*object.String)
	if !ok {
		return &object.Error{Message: "PDO::__construct(): DSN must be a string"}
	}

	dsn := dsnPart.Value
	username := ""
	password := ""

	if len(params.Args) >= 2 {
		if s, ok := params.Args[1].(*object.String); ok {
			username = s.Value
		}
	}
	if len(params.Args) >= 3 {
		if s, ok := params.Args[2].(*object.String); ok {
			password = s.Value
		}
	}

	finalDSN := ""
	if strings.HasPrefix(dsn, "mysql:") {
		finalDSN = parseMysqlDSN(dsn, username, password)
	} else {
		finalDSN = dsn
	}

	pool := GetPool()
	maxOpen := 100
	maxIdle := 10
	maxLife := 3600

	db, err := pool.GetConnection(finalDSN, maxOpen, maxIdle, maxLife)
	if err != nil {
		return &object.Error{Message: "PDO Connection failed: " + err.Error()}
	}

	instance.InternalData = &PDOData{
		DB:                db,
		InTran:            false,
		Attributes:        make(map[int]object.Object),
		LastErrorSQLState: "00000",
	}

	// Process options (4th argument) - applies attributes like ATTR_ERRMODE
	if len(params.Args) >= 4 {
		data := instance.InternalData.(*PDOData)
		switch opts := params.Args[3].(type) {
		case *object.Hash:
			for _, pair := range opts.Data.Pairs {
				if keyInt, ok := pair.Key.(*object.Integer); ok {
					data.Attributes[int(keyInt.Value)] = pair.Value
				}
			}
		case *object.Array:
			for i, elem := range opts.Data.Elements {
				data.Attributes[i] = elem
			}
		}
	}

	return object.NULL
}

func parseMysqlDSN(phpDSN, user, pass string) string {
	params := strings.TrimPrefix(phpDSN, "mysql:")
	parts := strings.Split(params, ";")

	host := "127.0.0.1"
	port := "3306"
	dbname := ""

	for _, part := range parts {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		val := strings.TrimSpace(kv[1])
		switch key {
		case "host":
			host = val
		case "port":
			port = val
		case "dbname":
			dbname = val
		}
	}

	connectTimeout := config.Get().GetInt("pdo.connect_timeout")
	if connectTimeout <= 0 {
		connectTimeout = 5
	}

	netAddr := fmt.Sprintf("tcp(%s:%s)", host, port)
	auth := user
	if pass != "" {
		auth += ":" + pass
	}

	return fmt.Sprintf("%s@%s/%s?timeout=%ds", auth, netAddr, dbname, connectTimeout)
}

func pdoQuery(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)

	if len(params.Args) < 1 {
		return object.NULL
	}

	sqlStr := params.Args[0].(*object.String).Value

	// Query with timeout
	queryTimeout := config.Get().GetInt("pdo.query_timeout")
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
		return pdoHandleError(data, err, params)
	}

	// Pre-fetch all rows into memory and close sql.Rows immediately
	cols, _ := rows.Columns()
	var cachedRows [][]interface{}
	maxRows := config.Get().GetInt("pdo.max_buffered_rows")
	if maxRows <= 0 {
		maxRows = 10000
	}
	if maxRows > 100000 {
		maxRows = 100000
	}
	for rows.Next() {
		if len(cachedRows) >= maxRows {
			log.Printf("[pdo] WARNING: buffered query exceeded %d rows (pdo.max_buffered_rows), truncated.", maxRows)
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
	rows.Close()

	stmtInst := &object.Instance{
		Class:      pdoStatementClass,
		Properties: make(map[string]object.Object),
		InternalData: &PDOStatementData{
			PDO:               data,
			SQL:               sqlStr,
			BoundParams:       make(map[string]object.Object),
			LastErrorSQLState: "00000",
			FetchMode:         FETCH_ASSOC,
			CachedRows:        cachedRows,
			CachedCols:        cols,
			RowIndex:          0,
		},
	}

	return stmtInst
}

func pdoExec(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)

	if len(params.Args) < 1 {
		return object.NULL
	}

	sqlStr := params.Args[0].(*object.String).Value

	var res sql.Result
	var err error
	if data.InTran {
		res, err = data.Tx.Exec(sqlStr)
	} else {
		res, err = data.DB.Exec(sqlStr)
	}

	if err != nil {
		return pdoHandleError(data, err, params)
	}

	affected, _ := res.RowsAffected()
	lastId, _ := res.LastInsertId()
	data.LastInsertId = lastId

	return &object.Integer{Value: affected}
}

func pdoPrepare(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)

	if len(params.Args) < 1 {
		return object.NULL
	}

	sqlStr := params.Args[0].(*object.String).Value

	// Convert named placeholders to positional for DB.Prepare
	finalSQL, placeholders := ConvertNamedToPositional(sqlStr)

	stmt, err := data.DB.Prepare(finalSQL)
	if err != nil {
		return pdoHandleError(data, err, params)
	}

	stmtInst := &object.Instance{
		Class:      pdoStatementClass,
		Properties: make(map[string]object.Object),
		InternalData: &PDOStatementData{
			PDO:               data,
			Stmt:              stmt,
			SQL:               sqlStr,
			BoundParams:       make(map[string]object.Object),
			PlaceholderNames:  placeholders,
			LastErrorSQLState: "00000",
			FetchMode:         FETCH_ASSOC,
		},
	}

	return stmtInst
}

func pdoBeginTransaction(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)
	if data.InTran {
		return object.FALSE
	}
	tx, err := data.DB.Begin()
	if err != nil {
		return object.FALSE
	}
	data.Tx = tx
	data.InTran = true
	return object.TRUE
}

func pdoCommit(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)
	if !data.InTran {
		return object.FALSE
	}
	err := data.Tx.Commit()
	data.InTran = false
	data.Tx = nil
	if err != nil {
		return object.FALSE
	}
	return object.TRUE
}

func pdoRollBack(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)
	if !data.InTran {
		return object.FALSE
	}
	err := data.Tx.Rollback()
	data.InTran = false
	data.Tx = nil
	if err != nil {
		return object.FALSE
	}
	return object.TRUE
}

func pdoSetAttribute(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)
	if len(params.Args) < 2 {
		return object.FALSE
	}

	attr, ok := params.Args[0].(*object.Integer)
	if !ok {
		return object.FALSE
	}

	data.Attributes[int(attr.Value)] = params.Args[1]
	return object.TRUE
}

func pdoGetAttribute(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)
	if len(params.Args) < 1 {
		return object.FALSE
	}

	attr, ok := params.Args[0].(*object.Integer)
	if !ok {
		return object.FALSE
	}

	switch int(attr.Value) {
	case ATTR_DRIVER_NAME:
		return &object.String{Value: "mysql"}
	case ATTR_SERVER_VERSION, ATTR_CLIENT_VERSION:
		return &object.String{Value: "5.7.0-GoPHP"}
	case ATTR_CONNECTION_STATUS:
		return &object.String{Value: "Localhost via UNIX socket"}
	case ATTR_ERRMODE:
		if v, ok := data.Attributes[ATTR_ERRMODE]; ok {
			return v
		}
		return &object.Integer{Value: int64(ERRMODE_SILENT)}
	default:
		if v, ok := data.Attributes[int(attr.Value)]; ok {
			return v
		}
		return object.NULL
	}
}

func pdoLastInsertId(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)
	return &object.String{Value: fmt.Sprintf("%d", data.LastInsertId)}
}

func pdoQuote(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return object.FALSE
	}
	s := params.Args[0].Inspect()
	// Basic escaping for MySQL
	escaped := strings.ReplaceAll(s, "'", "''")
	escaped = strings.ReplaceAll(escaped, "\\", "\\\\")
	return &object.String{Value: "'" + escaped + "'"}
}

func pdoErrorCode(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)
	return &object.String{Value: data.LastErrorSQLState}
}

func pdoErrorInfo(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOData)
	res := &object.Array{Data: &object.ArrayData{Elements: []object.Object{
		&object.String{Value: data.LastErrorSQLState},
		&object.Integer{Value: int64(data.LastDriverError)},
		&object.String{Value: data.LastDriverErrorMsg},
	}}}
	return res
}

func pdoHandleError(data *PDOData, err error, params object.BuiltinParams) object.Object {
	errMsg := err.Error()

	// Track error
	data.LastErrorSQLState = "HY000" // General error
	data.LastDriverError = 0
	data.LastDriverErrorMsg = errMsg

	// Basic SQLSTATE detection using common MySQL error codes
	if strings.Contains(errMsg, "1064") || strings.Contains(errMsg, "42000") {
		data.LastErrorSQLState = "42000" // Syntax error
	} else if strings.Contains(errMsg, "1146") || strings.Contains(errMsg, "42S02") {
		data.LastErrorSQLState = "42S02" // Table not found
	} else if strings.Contains(errMsg, "1045") || strings.Contains(errMsg, "28000") {
		data.LastErrorSQLState = "28000" // Access denied
	} else if strings.Contains(errMsg, "1049") || strings.Contains(errMsg, "42000") {
		data.LastErrorSQLState = "42000" // Unknown database
	}

	// Update statement data if available
	if params.Instance != nil && params.Instance.Class.Name == "PDOStatement" {
		if stmtData, ok := params.Instance.InternalData.(*PDOStatementData); ok {
			stmtData.LastErrorSQLState = data.LastErrorSQLState
			stmtData.LastDriverError = data.LastDriverError
			stmtData.LastDriverErrorMsg = data.LastDriverErrorMsg
		}
	}

	// Check error mode
	mode := ERRMODE_SILENT
	if attr, ok := data.Attributes[ATTR_ERRMODE]; ok {
		if i, ok := attr.(*object.Integer); ok {
			mode = int(i.Value)
		}
	}

	if mode == ERRMODE_EXCEPTION {
		// Throw PDOException
		pdoExcObj, ok := params.Env.GetRoot().GetClassOrInterface("pdoexception")
		if !ok {
			return &object.ThrownValue{Value: &object.Error{Message: "PDO Error: " + errMsg}}
		}

		pdoExcClass, ok := pdoExcObj.(*object.Class)
		if !ok {
			return &object.ThrownValue{Value: &object.Error{Message: "PDO Error: " + errMsg}}
		}
		excInst := &object.Instance{
			Class:      pdoExcClass,
			Properties: make(map[string]object.Object),
		}
		excInst.Properties["message"] = &object.String{Value: errMsg}
		excInst.Properties["code"] = &object.String{Value: data.LastErrorSQLState}

		return &object.ThrownValue{Value: excInst}
	}

	if mode == ERRMODE_WARNING {
		fmt.Fprintf(params.Writer, "PHP Warning: PDO Error: %s\n", errMsg)
	}

	return object.FALSE
}

func ConvertNamedToPositional(sql string) (string, []string) {
	var placeholders []string
	var result strings.Builder
	inName := false
	var currentName strings.Builder

	for i := 0; i < len(sql); i++ {
		c := sql[i]
		if inName {
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
				currentName.WriteByte(c)
			} else {
				placeholders = append(placeholders, ":"+currentName.String())
				result.WriteByte('?')
				result.WriteByte(c)
				inName = false
				currentName.Reset()
			}
		} else {
			if c == ':' {
				inName = true
			} else {
				result.WriteByte(c)
			}
		}
	}
	if inName {
		placeholders = append(placeholders, ":"+currentName.String())
		result.WriteByte('?')
	}
	return result.String(), placeholders
}
