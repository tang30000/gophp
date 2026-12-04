package mysqli

import (
	"github.com/tang30000/gophp/pkg/object"
)

// MysqliConnect implements mysqli_connect
func MysqliConnect(params object.BuiltinParams) object.Object {
	// 1. Create mysqli instance
	mysqliClass := params.Env.GetClass("mysqli")
	if mysqliClass == nil {
		return object.NULL
	}

	instance := &object.Instance{
		Class:      mysqliClass,
		Properties: make(map[string]object.Object),
	}

	// 2. Call constructor
	params.Instance = instance
	mysqliConstruct(params)

	// 3. Return instance
	return instance
}

// MysqliQuery implements mysqli_query(mysqli $link, string $query, int $resultmode = MYSQLI_STORE_RESULT)
func MysqliQuery(params object.BuiltinParams) object.Object {
	if len(params.Args) < 2 {
		return object.FALSE
	}

	link, ok := params.Args[0].(*object.Instance)
	if !ok || link.Class.Name != "mysqli" {
		return object.FALSE
	}

	query := params.Args[1]

	// Delegate to mysqli::query
	newParams := params
	newParams.Instance = link
	newParams.Args = []object.Object{query}
	return mysqliQuery(newParams)
}

// MysqliFetchAssoc implements mysqli_fetch_assoc(mysqli_result $result)
func MysqliFetchAssoc(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return object.FALSE
	}

	result, ok := params.Args[0].(*object.Instance)
	if !ok || result.Class.Name != "mysqli_result" {
		return object.FALSE
	}

	// Delegate to mysqli_result::fetch_assoc
	newParams := params
	newParams.Instance = result
	newParams.Args = []object.Object{}
	return resultFetchAssoc(newParams)
}

// MysqliFetchArray implements mysqli_fetch_array(mysqli_result $result, int $mode = MYSQLI_BOTH)
func MysqliFetchArray(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return object.FALSE
	}

	result, ok := params.Args[0].(*object.Instance)
	if !ok || result.Class.Name != "mysqli_result" {
		return object.FALSE
	}

	newParams := params
	newParams.Instance = result
	newParams.Args = params.Args[1:]
	return resultFetchArray(newParams)
}

// MysqliNumRows implements mysqli_num_rows(mysqli_result $result)
func MysqliNumRows(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return &object.Integer{Value: 0}
	}

	result, ok := params.Args[0].(*object.Instance)
	if !ok || result.Class.Name != "mysqli_result" {
		return &object.Integer{Value: 0}
	}

	// We don't have a reliable num_rows without fetching all or using a driver feature.
	// For now, return 0 or implement counting if needed.
	return &object.Integer{Value: 0}
}

// MysqliInsertId implements mysqli_insert_id(mysqli $link)
func MysqliInsertId(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return &object.Integer{Value: 0}
	}

	link, ok := params.Args[0].(*object.Instance)
	if !ok || link.Class.Name != "mysqli" {
		return &object.Integer{Value: 0}
	}

	data := link.InternalData.(*MySQLiData)
	return &object.Integer{Value: data.InsertId}
}

// MysqliAffectedRows implements mysqli_affected_rows(mysqli $link)
func MysqliAffectedRows(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return &object.Integer{Value: 0}
	}

	link, ok := params.Args[0].(*object.Instance)
	if !ok || link.Class.Name != "mysqli" {
		return &object.Integer{Value: 0}
	}

	data := link.InternalData.(*MySQLiData)
	return &object.Integer{Value: data.AffectedRows}
}

// MysqliClose implements mysqli_close(mysqli $link)
func MysqliClose(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return object.FALSE
	}

	link, ok := params.Args[0].(*object.Instance)
	if !ok || link.Class.Name != "mysqli" {
		return object.FALSE
	}

	newParams := params
	newParams.Instance = link
	return mysqliClose(newParams)
}

// MysqliRealEscapeString implements mysqli_real_escape_string(mysqli $link, string $escapestring)
func MysqliRealEscapeString(params object.BuiltinParams) object.Object {
	if len(params.Args) < 2 {
		return object.FALSE
	}

	link, ok := params.Args[0].(*object.Instance)
	if !ok || link.Class.Name != "mysqli" {
		return object.FALSE
	}

	escapestring := params.Args[1]

	// Delegate to mysqli::real_escape_string
	newParams := params
	newParams.Instance = link
	newParams.Args = []object.Object{escapestring}
	return mysqliRealEscapeString(newParams)
}

// MysqliError implements mysqli_error(mysqli $link)
func MysqliError(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return &object.String{Value: ""}
	}

	link, ok := params.Args[0].(*object.Instance)
	if !ok || link.Class.Name != "mysqli" {
		return &object.String{Value: ""}
	}

	data := link.InternalData.(*MySQLiData)
	return &object.String{Value: data.Error}
}

// MysqliErrno implements mysqli_errno(mysqli $link)
func MysqliErrno(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return &object.Integer{Value: 0}
	}

	link, ok := params.Args[0].(*object.Instance)
	if !ok || link.Class.Name != "mysqli" {
		return &object.Integer{Value: 0}
	}

	data := link.InternalData.(*MySQLiData)
	return &object.Integer{Value: int64(data.Errno)}
}

// MysqliSetCharset implements mysqli_set_charset(mysqli $link, string $charset)
func MysqliSetCharset(params object.BuiltinParams) object.Object {
	if len(params.Args) < 2 {
		return object.FALSE
	}

	link, ok := params.Args[0].(*object.Instance)
	if !ok || link.Class.Name != "mysqli" {
		return object.FALSE
	}

	// For now, just return true
	return object.TRUE
}

// MysqliFreeResult implements mysqli_free_result(mysqli_result $result)
func MysqliFreeResult(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return object.NULL
	}

	result, ok := params.Args[0].(*object.Instance)
	if !ok || result.Class.Name != "mysqli_result" {
		return object.NULL
	}

	// Delegate to mysqli_result::free
	newParams := params
	newParams.Instance = result
	newParams.Args = []object.Object{}
	return resultFree(newParams)
}
