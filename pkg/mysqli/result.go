package mysqli

import (
	"github.com/tang30000/gophp/pkg/object"
)

func NewMySQLiResultClass() *object.Class {
	c := &object.Class{
		Name:    "mysqli_result",
		Methods: make(map[string]*object.Function),
	}

	c.Methods["fetch_assoc"] = object.NewBuiltinMethod(resultFetchAssoc, nil)
	c.Methods["fetch_row"] = object.NewBuiltinMethod(resultFetchRow, nil)
	c.Methods["fetch_array"] = object.NewBuiltinMethod(resultFetchArray, nil)
	c.Methods["fetch_all"] = object.NewBuiltinMethod(resultFetchAll, nil)
	c.Methods["fetch_object"] = object.NewBuiltinMethod(resultFetchObject, nil)
	c.Methods["free"] = object.NewBuiltinMethod(resultFree, nil)
	c.Methods["close"] = object.NewBuiltinMethod(resultFree, nil)
	c.Methods["free_result"] = object.NewBuiltinMethod(resultFree, nil)
	c.Methods["data_seek"] = object.NewBuiltinMethod(resultDataSeek, nil)
	c.Methods["fetch_field"] = object.NewBuiltinMethod(resultFetchField, nil)

	return c
}

// nextCachedRow returns the next row of column values, or nil if exhausted.
// Supports both buffered (CachedRows) and unbuffered (live sql.Rows) modes.
func nextCachedRow(data *MySQLiResultData) []interface{} {
	// Unbuffered mode: read from live sql.Rows
	if data.Rows != nil {
		if !data.Rows.Next() {
			data.Rows.Close()
			data.Rows = nil
			return nil
		}
		values := make([]interface{}, len(data.Fields))
		scans := make([]interface{}, len(data.Fields))
		for i := range values {
			scans[i] = &values[i]
		}
		if err := data.Rows.Scan(scans...); err != nil {
			data.Rows.Close()
			data.Rows = nil
			return nil
		}
		return values
	}
	// Buffered mode: read from CachedRows
	if data.CachedRows == nil || data.RowIndex >= len(data.CachedRows) {
		return nil
	}
	row := data.CachedRows[data.RowIndex]
	data.RowIndex++
	return row
}

func resultFetchAssoc(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiResultData)
	row := nextCachedRow(data)
	if row == nil {
		return object.NULL
	}

	result := object.NewHash()
	for i, col := range data.Fields {
		val := nativeToValue(row[i])
		keyStr := &object.String{Value: col}
		hKey := keyStr.HashKey()
		result.Data.Pairs[hKey] = object.HashPair{Key: keyStr, Value: val}
		result.Data.Keys = append(result.Data.Keys, hKey)
	}

	return result
}

func resultFetchRow(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiResultData)
	row := nextCachedRow(data)
	if row == nil {
		return object.NULL
	}

	result := make([]object.Object, len(data.Fields))
	for i := range data.Fields {
		result[i] = nativeToValue(row[i])
	}

	return object.NewArray(result)
}

func resultFetchArray(params object.BuiltinParams) object.Object {
	// MYSQLI_BOTH = 3, MYSQLI_ASSOC = 1, MYSQLI_NUM = 2
	mode := 3
	if len(params.Args) > 0 {
		if i, ok := params.Args[0].(*object.Integer); ok {
			mode = int(i.Value)
		}
	}

	data := params.Instance.InternalData.(*MySQLiResultData)
	row := nextCachedRow(data)
	if row == nil {
		return object.NULL
	}

	result := object.NewHash()
	for i, col := range data.Fields {
		val := nativeToValue(row[i])
		if mode&1 != 0 {
			keyStr := &object.String{Value: col}
			hKey := keyStr.HashKey()
			result.Data.Pairs[hKey] = object.HashPair{Key: keyStr, Value: val}
			result.Data.Keys = append(result.Data.Keys, hKey)
		}
		if mode&2 != 0 {
			keyIdx := &object.Integer{Value: int64(i)}
			hKey := keyIdx.HashKey()
			result.Data.Pairs[hKey] = object.HashPair{Key: keyIdx, Value: val}
			result.Data.Keys = append(result.Data.Keys, hKey)
		}
	}

	return result
}

func resultFetchAll(params object.BuiltinParams) object.Object {
	mode := 2 // MYSQLI_NUM default for fetch_all
	if len(params.Args) > 0 {
		if i, ok := params.Args[0].(*object.Integer); ok {
			mode = int(i.Value)
		}
	}

	data := params.Instance.InternalData.(*MySQLiResultData)
	results := []object.Object{}

	for {
		row := nextCachedRow(data)
		if row == nil {
			break
		}

		rowHash := object.NewHash()
		for i, col := range data.Fields {
			val := nativeToValue(row[i])
			if mode == 1 || mode == 3 { // ASSOC or BOTH
				keyStr := &object.String{Value: col}
				hKey := keyStr.HashKey()
				rowHash.Data.Pairs[hKey] = object.HashPair{Key: keyStr, Value: val}
				rowHash.Data.Keys = append(rowHash.Data.Keys, hKey)
			}
			if mode == 2 || mode == 3 { // NUM or BOTH
				keyIdx := &object.Integer{Value: int64(i)}
				hKey := keyIdx.HashKey()
				rowHash.Data.Pairs[hKey] = object.HashPair{Key: keyIdx, Value: val}
				rowHash.Data.Keys = append(rowHash.Data.Keys, hKey)
			}
		}
		results = append(results, rowHash)
	}

	return object.NewArray(results)
}

func resultFetchObject(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiResultData)
	row := nextCachedRow(data)
	if row == nil {
		return object.NULL
	}

	stdClass := params.Env.GetClass("stdClass")
	if stdClass == nil {
		stdClass = &object.Class{Name: "stdClass", Properties: make(map[string]object.Object)}
	}
	instance := &object.Instance{
		Class:      stdClass,
		Properties: make(map[string]object.Object),
		RefCount:   1,
	}

	for i, col := range data.Fields {
		instance.Properties[col] = nativeToValue(row[i])
	}

	return instance
}

func resultFree(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiResultData)
	// Close any remaining sql.Rows (shouldn't happen with pre-fetch, but safety)
	if data.Rows != nil {
		data.Rows.Close()
		data.Rows = nil
	}
	data.CachedRows = nil
	data.RowIndex = 0
	return object.NULL
}

func resultDataSeek(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiResultData)
	if len(params.Args) < 1 {
		return object.FALSE
	}
	offset := 0
	if i, ok := params.Args[0].(*object.Integer); ok {
		offset = int(i.Value)
	}
	if data.CachedRows == nil || offset < 0 || offset >= len(data.CachedRows) {
		return object.FALSE
	}
	data.RowIndex = offset
	return object.TRUE
}

func resultFetchField(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*MySQLiResultData)
	if data.Fields == nil || data.FieldIndex >= len(data.Fields) {
		return object.FALSE
	}

	fieldName := data.Fields[data.FieldIndex]
	data.FieldIndex++

	return CreateFieldObject(params.Env, fieldName)
}

// CreateFieldObject creates a stdClass instance with standard MySQL field metadata.
// This is shared between OOP methods (result.go) and procedural functions (builtins_mysqli.go).
func CreateFieldObject(env *object.Environment, fieldName string) *object.Instance {
	stdClass := env.GetClass("stdClass")
	if stdClass == nil {
		stdClass = &object.Class{Name: "stdClass", Properties: make(map[string]object.Object)}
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
	inst.Properties["type"] = &object.Integer{Value: 253} // MYSQLI_TYPE_VAR_STRING
	inst.Properties["flags"] = &object.Integer{Value: 0}
	inst.Properties["decimals"] = &object.Integer{Value: 0}
	inst.Properties["charsetnr"] = &object.Integer{Value: 33} // utf8_general_ci
	return inst
}
