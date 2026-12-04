package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/mysqli"
	"github.com/tang30000/gophp/pkg/object"
)

// getMySQLiInstance extracts the mysqli instance from an argument, handling references.
func getMySQLiInstance(arg object.Object) (*object.Instance, bool) {
	obj := arg
	if ref, ok := obj.(*object.Reference); ok {
		obj = ref.Value.Value
	}
	instance, ok := obj.(*object.Instance)
	if !ok || instance.Class.Name != "mysqli" {
		return nil, false
	}
	return instance, true
}

// getMySQLiResult extracts the mysqli_result instance from an argument, handling references.
func getMySQLiResult(arg object.Object) (*object.Instance, bool) {
	obj := arg
	if ref, ok := obj.(*object.Reference); ok {
		obj = ref.Value.Value
	}
	instance, ok := obj.(*object.Instance)
	if !ok || instance.Class.Name != "mysqli_result" {
		return nil, false
	}
	return instance, true
}

// getMySQLiStmt extracts the mysqli_stmt instance from an argument, handling references.
func getMySQLiStmt(arg object.Object) (*object.Instance, bool) {
	obj := arg
	if ref, ok := obj.(*object.Reference); ok {
		obj = ref.Value.Value
	}
	instance, ok := obj.(*object.Instance)
	if !ok || instance.Class.Name != "mysqli_stmt" {
		return nil, false
	}
	return instance, true
}

// callMethod is a helper to call an OOP method via procedural bridge
func callMethod(instance *object.Instance, method string, params object.BuiltinParams, args []object.Object) object.Object {
	m, ok := instance.Class.Methods[method]
	if !ok {
		return object.FALSE
	}
	innerParams := params
	innerParams.Instance = instance
	innerParams.Args = args
	return m.BuiltinFn(innerParams)
}

func registerMySQLiBuiltins(builtins map[string]*object.Builtin) {

	// ===========================
	// Connection functions
	// ===========================

	builtins["mysqli_init"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			mysqliClass := params.Env.GetClass("mysqli")
			if mysqliClass == nil {
				mysqliClass = mysqli.NewMySQLiClass()
			}
			instance := &object.Instance{
				Class:      mysqliClass,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
			data := &mysqli.MySQLiData{}
			instance.InternalData = data
			return instance
		},
	}

	builtins["mysqli_real_connect"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			innerParams := params
			innerParams.Args = params.Args[1:]
			innerParams.Instance = instance
			mysqli.InternalConnect(innerParams)
			if errnoObj, ok := instance.Properties["connect_errno"].(*object.Integer); ok && errnoObj.Value != 0 {
				return object.FALSE
			}
			return object.TRUE
		},
	}

	builtins["mysqli_connect"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			mysqliClass := params.Env.GetClass("mysqli")
			if mysqliClass == nil {
				mysqliClass = mysqli.NewMySQLiClass()
			}
			instance := &object.Instance{
				Class:      mysqliClass,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
			data := &mysqli.MySQLiData{}
			instance.InternalData = data
			innerParams := params
			innerParams.Instance = instance
			mysqli.InternalConnect(innerParams)
			return instance
		},
	}

	builtins["mysqli_close"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "close", params, nil)
		},
	}

	builtins["mysqli_ping"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "ping", params, nil)
		},
	}

	builtins["mysqli_options"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE // stub
		},
	}
	builtins["mysqli_set_opt"] = builtins["mysqli_options"]

	builtins["mysqli_ssl_set"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE // stub
		},
	}

	// ===========================
	// Query functions
	// ===========================

	builtins["mysqli_query"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			innerParams := params
			innerParams.Args = params.Args[1:]
			innerParams.Instance = instance
			return mysqli.InternalQuery(innerParams)
		},
	}

	builtins["mysqli_real_query"] = builtins["mysqli_query"]

	builtins["mysqli_multi_query"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			innerParams := params
			innerParams.Args = params.Args[1:]
			innerParams.Instance = instance
			result := mysqli.InternalQuery(innerParams)
			if _, isErr := result.(*object.Boolean); isErr && result == object.FALSE {
				return object.FALSE
			}
			return object.TRUE
		},
	}

	builtins["mysqli_next_result"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.FALSE // simplified: single query only
		},
	}

	builtins["mysqli_more_results"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.FALSE // simplified: single query only
		},
	}

	builtins["mysqli_store_result"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "store_result", params, nil)
		},
	}

	builtins["mysqli_use_result"] = builtins["mysqli_store_result"]

	// ===========================
	// Prepared statements
	// ===========================

	builtins["mysqli_prepare"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "prepare", params, params.Args[1:])
		},
	}

	builtins["mysqli_stmt_init"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "init", params, nil)
		},
	}

	builtins["mysqli_stmt_prepare"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// (cleaned comment)
			if len(params.Args) < 2 {
				return object.FALSE
			}
			// For simplicity, return TRUE
			return object.TRUE
		},
	}

	builtins["mysqli_stmt_execute"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(stmtInst, "execute", params, nil)
		},
	}
	builtins["mysqli_execute"] = builtins["mysqli_stmt_execute"]

	builtins["mysqli_stmt_bind_param"] = &object.Builtin{
		ReferenceArgs: []bool{false, false, true, true, true, true, true, true, true, true, true, true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(stmtInst, "bind_param", params, params.Args[1:])
		},
	}

	builtins["mysqli_stmt_bind_result"] = &object.Builtin{
		ReferenceArgs: []bool{false, true, true, true, true, true, true, true, true, true, true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(stmtInst, "bind_result", params, params.Args[1:])
		},
	}

	builtins["mysqli_stmt_fetch"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(stmtInst, "fetch", params, nil)
		},
	}

	builtins["mysqli_stmt_close"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(stmtInst, "close", params, nil)
		},
	}

	builtins["mysqli_stmt_reset"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(stmtInst, "reset", params, nil)
		},
	}

	builtins["mysqli_stmt_get_result"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return object.FALSE
			}
			stmtData, ok := stmtInst.InternalData.(*mysqli.MySQLiStmtData)
			if !ok || stmtData.Rows == nil {
				return object.FALSE
			}
			// Wrap the rows in a result object
			resultClass := params.Env.GetClass("mysqli_result")
			if resultClass == nil {
				return object.FALSE
			}
			resInst := &object.Instance{
				Class:      resultClass,
				Properties: make(map[string]object.Object),
				InternalData: &mysqli.MySQLiResultData{
					Rows: stmtData.Rows,
				},
			}
			resInst.Properties["num_rows"] = &object.Integer{Value: 0}
			// Detach rows from stmt so they don't get double-closed
			stmtData.Rows = nil
			return resInst
		},
	}

	builtins["mysqli_stmt_affected_rows"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return &object.Integer{Value: 0}
			}
			stmtData, ok := stmtInst.InternalData.(*mysqli.MySQLiStmtData)
			if !ok {
				return &object.Integer{Value: 0}
			}
			return &object.Integer{Value: stmtData.MySQLi.AffectedRows}
		},
	}

	builtins["mysqli_stmt_errno"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return &object.Integer{Value: 0}
			}
			stmtData, ok := stmtInst.InternalData.(*mysqli.MySQLiStmtData)
			if !ok {
				return &object.Integer{Value: 0}
			}
			return &object.Integer{Value: int64(stmtData.MySQLi.Errno)}
		},
	}

	builtins["mysqli_stmt_error"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return &object.String{Value: ""}
			}
			stmtData, ok := stmtInst.InternalData.(*mysqli.MySQLiStmtData)
			if !ok {
				return &object.String{Value: ""}
			}
			return &object.String{Value: stmtData.MySQLi.Error}
		},
	}

	builtins["mysqli_stmt_insert_id"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return &object.Integer{Value: 0}
			}
			stmtData, ok := stmtInst.InternalData.(*mysqli.MySQLiStmtData)
			if !ok {
				return &object.Integer{Value: 0}
			}
			return &object.Integer{Value: stmtData.MySQLi.InsertId}
		},
	}

	builtins["mysqli_stmt_num_rows"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 0} // Can't determine without buffering
		},
	}

	builtins["mysqli_stmt_free_result"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			stmtInst, ok := getMySQLiStmt(params.Args[0])
			if !ok {
				return object.FALSE
			}
			stmtData, ok := stmtInst.InternalData.(*mysqli.MySQLiStmtData)
			if !ok {
				return object.FALSE
			}
			if stmtData.Rows != nil {
				stmtData.Rows.Close()
				stmtData.Rows = nil
			}
			return object.TRUE
		},
	}

	builtins["mysqli_stmt_store_result"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE // Our implementation always stores
		},
	}

	builtins["mysqli_stmt_param_count"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 0} // stub
		},
	}

	builtins["mysqli_stmt_field_count"] = builtins["mysqli_stmt_param_count"]
	builtins["mysqli_stmt_sqlstate"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: "00000"}
		},
	}

	// ===========================
	// Transaction functions
	// ===========================

	builtins["mysqli_autocommit"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "autocommit", params, params.Args[1:])
		},
	}

	builtins["mysqli_begin_transaction"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "begin_transaction", params, params.Args[1:])
		},
	}

	builtins["mysqli_commit"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "commit", params, nil)
		},
	}

	builtins["mysqli_rollback"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "rollback", params, nil)
		},
	}

	builtins["mysqli_savepoint"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE // stub
		},
	}
	builtins["mysqli_release_savepoint"] = builtins["mysqli_savepoint"]

	// ===========================
	// Database selection
	// ===========================

	builtins["mysqli_select_db"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(instance, "select_db", params, params.Args[1:])
		},
	}

	// ===========================
	// Escape / charset
	// ===========================

	builtins["mysqli_real_escape_string"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				if len(params.Args) == 1 {
					eval := params.Context.(*Evaluator)
					s := eval.objectToString(params.Args[0], params.Env, params.Writer)
					return &object.String{Value: mysqli.SimpleEscape(s)}
				}
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[1], params.Env, params.Writer)
			return &object.String{Value: mysqli.SimpleEscape(str)}
		},
	}
	builtins["mysqli_escape_string"] = builtins["mysqli_real_escape_string"]

	builtins["mysqli_set_charset"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE
		},
	}

	builtins["mysqli_character_set_name"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: "utf8mb4"}
		},
	}

	// ===========================
	// Error / info functions
	// ===========================

	builtins["mysqli_error"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return &object.String{Value: ""}
			}
			if data, ok := instance.InternalData.(*mysqli.MySQLiData); ok {
				return &object.String{Value: data.Error}
			}
			return &object.String{Value: ""}
		},
	}

	builtins["mysqli_errno"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return &object.Integer{Value: 0}
			}
			if data, ok := instance.InternalData.(*mysqli.MySQLiData); ok {
				return &object.Integer{Value: int64(data.Errno)}
			}
			return &object.Integer{Value: 0}
		},
	}

	builtins["mysqli_error_list"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray(nil)
		},
	}

	builtins["mysqli_sqlstate"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: "00000"}
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return &object.String{Value: "00000"}
			}
			if data, ok := instance.InternalData.(*mysqli.MySQLiData); ok && data.Errno != 0 {
				return &object.String{Value: "HY000"}
			}
			return &object.String{Value: "00000"}
		},
	}

	builtins["mysqli_connect_errno"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 0}
		},
	}

	builtins["mysqli_connect_error"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NULL
		},
	}

	builtins["mysqli_affected_rows"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return &object.Integer{Value: 0}
			}
			if data, ok := instance.InternalData.(*mysqli.MySQLiData); ok {
				return &object.Integer{Value: data.AffectedRows}
			}
			return &object.Integer{Value: 0}
		},
	}

	builtins["mysqli_insert_id"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return &object.Integer{Value: 0}
			}
			if data, ok := instance.InternalData.(*mysqli.MySQLiData); ok {
				return &object.Integer{Value: data.InsertId}
			}
			return &object.Integer{Value: 0}
		},
	}

	builtins["mysqli_warning_count"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 0}
		},
	}

	builtins["mysqli_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: ""}
		},
	}

	builtins["mysqli_report"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE
		},
	}

	builtins["mysqli_thread_safe"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE
		},
	}

	builtins["mysqli_thread_id"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 1}
		},
	}

	// ===========================
	// Server info functions
	// ===========================

	builtins["mysqli_get_server_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return &object.String{Value: ""}
			}
			data, ok := instance.InternalData.(*mysqli.MySQLiData)
			if !ok || data.DB == nil {
				return &object.String{Value: ""}
			}
			var version string
			row := data.DB.QueryRow("SELECT VERSION()")
			if err := row.Scan(&version); err != nil {
				return &object.String{Value: "5.7.0"}
			}
			return &object.String{Value: version}
		},
	}

	builtins["mysqli_get_server_version"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 50700}
			}
			instance, ok := getMySQLiInstance(params.Args[0])
			if !ok {
				return &object.Integer{Value: 50700}
			}
			data, ok := instance.InternalData.(*mysqli.MySQLiData)
			if !ok || data.DB == nil {
				return &object.Integer{Value: 50700}
			}
			var version string
			row := data.DB.QueryRow("SELECT VERSION()")
			if err := row.Scan(&version); err != nil {
				return &object.Integer{Value: 50700}
			}
			// Parse "8.0.32" -> 80032
			var major, minor, patch int
			fmt.Sscanf(version, "%d.%d.%d", &major, &minor, &patch)
			return &object.Integer{Value: int64(major*10000 + minor*100 + patch)}
		},
	}

	builtins["mysqli_get_host_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: "localhost via TCP/IP"}
		},
	}

	builtins["mysqli_get_proto_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 10}
		},
	}

	builtins["mysqli_get_client_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: "mysqlnd 8.1.0"}
		},
	}

	builtins["mysqli_get_client_version"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 80100}
		},
	}

	builtins["mysqli_get_charset"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Return a stdClass-like object with charset info
			return object.FALSE // stub
		},
	}

	builtins["mysqli_stat"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: "Uptime: 1  Threads: 1  Questions: 1  Slow queries: 0"}
		},
	}

	builtins["mysqli_get_connection_stats"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray(nil)
		},
	}

	builtins["mysqli_get_client_stats"] = builtins["mysqli_get_connection_stats"]
	builtins["mysqli_get_links_stats"] = builtins["mysqli_get_connection_stats"]
	builtins["mysqli_get_warnings"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.FALSE
		},
	}

	// ===========================
	// Result set functions
	// ===========================

	builtins["mysqli_fetch_assoc"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.NULL
			}
			return mysqli.InternalFetchAssoc(resultInst)
		},
	}

	builtins["mysqli_fetch_row"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.NULL
			}
			return mysqli.InternalFetchRow(resultInst)
		},
	}

	builtins["mysqli_fetch_array"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.NULL
			}
			return callMethod(resultInst, "fetch_array", params, params.Args[1:])
		},
	}

	builtins["mysqli_fetch_all"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NewArray(nil)
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.NewArray(nil)
			}
			return callMethod(resultInst, "fetch_all", params, params.Args[1:])
		},
	}

	builtins["mysqli_fetch_object"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.NULL
			}
			return callMethod(resultInst, "fetch_object", params, params.Args[1:])
		},
	}

	builtins["mysqli_num_rows"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return &object.Integer{Value: 0}
			}
			if val, ok := resultInst.Properties["num_rows"]; ok {
				return val
			}
			return &object.Integer{Value: 0}
		},
	}

	builtins["mysqli_free_result"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.NULL
			}
			return callMethod(resultInst, "free", params, nil)
		},
	}

	builtins["mysqli_data_seek"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(resultInst, "data_seek", params, params.Args[1:])
		},
	}

	builtins["mysqli_fetch_field"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.FALSE
			}
			return callMethod(resultInst, "fetch_field", params, nil)
		},
	}

	builtins["mysqli_fetch_field_direct"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.FALSE
			}
			data, ok := resultInst.InternalData.(*mysqli.MySQLiResultData)
			if !ok {
				return object.FALSE
			}
			// Support both buffered and unbuffered modes
			if data.Fields == nil {
				if data.Rows != nil {
					cols, err := data.Rows.Columns()
					if err != nil {
						return object.FALSE
					}
					data.Fields = cols
				} else {
					return object.FALSE
				}
			}
			idx := int(toInt64(params.Args[1]))
			if idx < 0 || idx >= len(data.Fields) {
				return object.FALSE
			}
			fieldName := data.Fields[idx]
			stdClass := params.Env.GetClass("stdClass")
			if stdClass == nil {
				return object.FALSE
			}
			inst := &object.Instance{
				Class:      stdClass,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
			inst.Properties["name"] = &object.String{Value: fieldName}
			inst.Properties["orgname"] = &object.String{Value: fieldName}
			inst.Properties["table"] = &object.String{Value: ""}
			inst.Properties["orgtable"] = &object.String{Value: ""}
			inst.Properties["db"] = &object.String{Value: ""}
			inst.Properties["max_length"] = &object.Integer{Value: 0}
			inst.Properties["length"] = &object.Integer{Value: 255}
			inst.Properties["type"] = &object.Integer{Value: 253}
			inst.Properties["flags"] = &object.Integer{Value: 0}
			inst.Properties["decimals"] = &object.Integer{Value: 0}
			inst.Properties["charsetnr"] = &object.Integer{Value: 33}
			return inst
		},
	}

	builtins["mysqli_fetch_fields"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NewArray(nil)
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return object.NewArray(nil)
			}
			data, ok := resultInst.InternalData.(*mysqli.MySQLiResultData)
			if !ok {
				return object.NewArray(nil)
			}
			// Support both buffered and unbuffered modes
			if data.Fields == nil {
				if data.Rows != nil {
					cols, err := data.Rows.Columns()
					if err != nil {
						return object.NewArray(nil)
					}
					data.Fields = cols
				} else {
					return object.NewArray(nil)
				}
			}
			fields := make([]object.Object, len(data.Fields))
			stdClass := params.Env.GetClass("stdClass")
			for i, fieldName := range data.Fields {
				if stdClass != nil {
					inst := &object.Instance{
						Class:      stdClass,
						Properties: make(map[string]object.Object),
						RefCount:   1,
					}
					inst.Properties["name"] = &object.String{Value: fieldName}
					inst.Properties["orgname"] = &object.String{Value: fieldName}
					inst.Properties["table"] = &object.String{Value: ""}
					inst.Properties["orgtable"] = &object.String{Value: ""}
					inst.Properties["db"] = &object.String{Value: ""}
					inst.Properties["max_length"] = &object.Integer{Value: 0}
					inst.Properties["length"] = &object.Integer{Value: 255}
					inst.Properties["type"] = &object.Integer{Value: 253}
					inst.Properties["flags"] = &object.Integer{Value: 0}
					inst.Properties["decimals"] = &object.Integer{Value: 0}
					inst.Properties["charsetnr"] = &object.Integer{Value: 33}
					fields[i] = inst
				} else {
					fields[i] = &object.String{Value: fieldName}
				}
			}
			return object.NewArray(fields)
		},
	}

	builtins["mysqli_fetch_lengths"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.FALSE // Would need to track last fetched row lengths
		},
	}

	builtins["mysqli_num_fields"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			resultInst, ok := getMySQLiResult(params.Args[0])
			if !ok {
				return &object.Integer{Value: 0}
			}
			data, ok := resultInst.InternalData.(*mysqli.MySQLiResultData)
			if !ok {
				return &object.Integer{Value: 0}
			}
			// Support both buffered and unbuffered modes
			if data.Fields == nil {
				if data.Rows != nil {
					cols, err := data.Rows.Columns()
					if err != nil {
						return &object.Integer{Value: 0}
					}
					data.Fields = cols
				} else {
					return &object.Integer{Value: 0}
				}
			}
			return &object.Integer{Value: int64(len(data.Fields))}
		},
	}

	builtins["mysqli_field_count"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 0} // Would need last query info
		},
	}

	builtins["mysqli_field_seek"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) >= 2 {
				resultInst, ok := getMySQLiResult(params.Args[0])
				if ok {
					resultInst.Properties["_field_idx"] = params.Args[1]
				}
			}
			return object.TRUE
		},
	}

	builtins["mysqli_field_tell"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) >= 1 {
				resultInst, ok := getMySQLiResult(params.Args[0])
				if ok {
					if idx, ok := resultInst.Properties["_field_idx"]; ok {
						return idx
					}
				}
			}
			return &object.Integer{Value: 0}
		},
	}

	// ===========================
	// Misc stubs
	// ===========================

	builtins["mysqli_debug"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["mysqli_dump_debug_info"] = builtins["mysqli_debug"]
	builtins["mysqli_change_user"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["mysqli_kill"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["mysqli_refresh"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["mysqli_poll"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.Integer{Value: 0} },
	}
	builtins["mysqli_reap_async_query"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["mysqli_stmt_attr_get"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.Integer{Value: 0} },
	}
	builtins["mysqli_stmt_attr_set"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["mysqli_stmt_data_seek"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["mysqli_stmt_error_list"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.NewArray(nil) },
	}
	builtins["mysqli_stmt_get_warnings"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["mysqli_stmt_more_results"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["mysqli_stmt_next_result"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["mysqli_stmt_send_long_data"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["mysqli_stmt_result_metadata"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
}
