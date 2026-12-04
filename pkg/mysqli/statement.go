package mysqli

import (
	"github.com/tang30000/gophp/pkg/object"
	"strings"
)

func NewMySQLiStmtClass() *object.Class {
	c := &object.Class{
		Name:    "mysqli_stmt",
		Methods: make(map[string]*object.Function),
	}

	c.Methods["execute"] = object.NewBuiltinMethod(stmtExecute, nil)
	c.Methods["bind_param"] = object.NewBuiltinMethod(stmtBindParam, []bool{false, true, true, true, true, true, true, true, true, true, true}) // Dynamic params
	c.Methods["bind_result"] = object.NewBuiltinMethod(stmtBindResult, []bool{true, true, true, true, true, true, true, true, true, true})
	c.Methods["fetch"] = object.NewBuiltinMethod(stmtFetch, nil)
	c.Methods["close"] = object.NewBuiltinMethod(stmtClose, nil)
	c.Methods["reset"] = object.NewBuiltinMethod(stmtReset, nil)

	return c
}

func stmtExecute(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiStmtData)
	if data.Stmt == nil {
		return object.FALSE
	}

	// Prepare arguments from BoundParams
	args := make([]interface{}, len(data.BoundParams))
	for i := 0; i < len(data.BoundParams); i++ {
		val := data.BoundParams[i]
		if ref, ok := val.(*object.Reference); ok {
			val = ref.Value.Value
		}
		args[i] = objectToNative(val)
	}

	// Reset rows if any
	if data.Rows != nil {
		data.Rows.Close()
		data.Rows = nil
	}

	// Check if SELECT
	upperSQL := strings.ToUpper(strings.TrimSpace(data.SQL))
	isSelect := strings.HasPrefix(upperSQL, "SELECT") || strings.HasPrefix(upperSQL, "SHOW") ||
		strings.HasPrefix(upperSQL, "DESCRIBE") || strings.HasPrefix(upperSQL, "EXPLAIN")

	if isSelect {
		rows, err := data.Stmt.Query(args...)
		if err != nil {
			setMySQLError(data.MySQLi, nil, err)
			return object.FALSE
		}
		data.Rows = rows
		return object.TRUE
	}

	res, err := data.Stmt.Exec(args...)
	if err != nil {
		setMySQLError(data.MySQLi, nil, err)
		return object.FALSE
	}

	affected, _ := res.RowsAffected()
	insertId, _ := res.LastInsertId()
	data.MySQLi.AffectedRows = affected
	data.MySQLi.InsertId = insertId

	return object.TRUE
}

func stmtFetch(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiStmtData)
	if data.Rows == nil {
		return object.FALSE
	}

	if !data.Rows.Next() {
		data.Rows.Close()
		data.Rows = nil
		return object.NULL
	}

	cols, _ := data.Rows.Columns()
	values := make([]interface{}, len(cols))
	scans := make([]interface{}, len(cols))
	for i := range values {
		scans[i] = &values[i]
	}

	if err := data.Rows.Scan(scans...); err != nil {
		setMySQLError(data.MySQLi, nil, err)
		return object.FALSE
	}

	// Assign to BoundResults
	for i, ref := range data.BoundResults {
		if i < len(values) {
			ref.Value.Value = nativeToValue(values[i])
		}
	}

	return object.TRUE
}

func stmtBindParam(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiStmtData)
	if len(params.Args) < 2 {
		return object.FALSE
	}

	// First arg is types (e.g. "ssi"), ignored for now as we are dynamic
	// Remaining args are references
	for i := 1; i < len(params.Args); i++ {
		data.BoundParams[i-1] = params.Args[i]
	}

	return object.TRUE
}

func stmtBindResult(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiStmtData)
	data.BoundResults = make(map[int]*object.Reference)
	for i := 0; i < len(params.Args); i++ {
		if ref, ok := params.Args[i].(*object.Reference); ok {
			data.BoundResults[i] = ref
		}
	}
	return object.TRUE
}

func stmtClose(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiStmtData)
	if data.Stmt != nil {
		data.Stmt.Close()
		data.Stmt = nil
	}
	return object.TRUE
}

func stmtReset(params object.BuiltinParams) object.Object {
	return object.TRUE
}
