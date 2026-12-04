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

func NewPDOStatementClass() *object.Class {
	c := &object.Class{
		Name:    "PDOStatement",
		Methods: make(map[string]*object.Function),
	}

	c.Methods["execute"] = object.NewBuiltinMethod(stmtExecute, nil)
	c.Methods["fetch"] = object.NewBuiltinMethod(stmtFetch, nil)
	c.Methods["fetchall"] = object.NewBuiltinMethod(stmtFetchAll, nil)
	c.Methods["bindparam"] = object.NewBuiltinMethod(stmtBindParam, []bool{false, true})
	c.Methods["bindvalue"] = object.NewBuiltinMethod(stmtBindValue, nil)
	c.Methods["fetchobject"] = object.NewBuiltinMethod(stmtFetchObject, nil)
	c.Methods["errorcode"] = object.NewBuiltinMethod(stmtErrorCode, nil)
	c.Methods["errorinfo"] = object.NewBuiltinMethod(stmtErrorInfo, nil)
	c.Methods["rowcount"] = object.NewBuiltinMethod(stmtRowCount, nil)
	c.Methods["columncount"] = object.NewBuiltinMethod(stmtColumnCount, nil)
	c.Methods["fetchcolumn"] = object.NewBuiltinMethod(stmtFetchColumn, nil)
	c.Methods["setfetchmode"] = object.NewBuiltinMethod(stmtSetFetchMode, nil)
	c.Methods["closecursor"] = object.NewBuiltinMethod(stmtCloseCursor, nil)

	return c
}

func stmtExecute(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)

	// Close previous rows if any
	if data.Rows != nil {
		data.Rows.Close()
		data.Rows = nil
	}
	// Clear cached data
	data.CachedRows = nil
	data.CachedCols = nil
	data.RowIndex = 0

	// Reset error state
	data.LastErrorSQLState = "00000"
	data.LastDriverError = 0
	data.LastDriverErrorMsg = ""
	data.PDO.LastErrorSQLState = "00000"
	data.PDO.LastDriverError = 0
	data.PDO.LastDriverErrorMsg = ""

	combinedArgs := make(map[string]object.Object)
	// 1. Start with bound params
	for k, v := range data.BoundParams {
		combinedArgs[k] = v
	}

	// 2. Add args from execute() call
	if len(params.Args) > 0 {
		if arr, ok := params.Args[0].(*object.Array); ok {
			for i, el := range arr.Data.Elements {
				combinedArgs[fmt.Sprintf("%d", i+1)] = el
			}
		} else if hash, ok := params.Args[0].(*object.Hash); ok {
			for _, pair := range hash.Data.Pairs {
				key := pair.Key.Inspect()
				combinedArgs[key] = pair.Value
			}
		}
	}

	// 3. Match arguments to placeholders
	finalArgs := []interface{}{}

	if len(data.PlaceholderNames) > 0 {
		for _, ph := range data.PlaceholderNames {
			val, ok := combinedArgs[ph]
			if !ok {
				val, ok = combinedArgs[ph[1:]] // try without :
			}

			if ok {
				// Dereference if it's a reference (bindParam)
				if ref, ok := val.(*object.Reference); ok {
					val = ref.Value.Value
				}
				finalArgs = append(finalArgs, objectToNativeWithEval(val, params))
			} else {
				finalArgs = append(finalArgs, nil)
			}
		}
	} else {
		// No named placeholders, use positional if provided in execute([])
		for i := 1; ; i++ {
			val, ok := combinedArgs[fmt.Sprintf("%d", i)]
			if ok {
				// Dereference if it's a reference (bindParam)
				if ref, ok := val.(*object.Reference); ok {
					val = ref.Value.Value
				}
				finalArgs = append(finalArgs, objectToNativeWithEval(val, params))
			} else {
				break
			}
		}
	}

	// PHP's PDO silently ignores extra arguments beyond the placeholder count.
	// Go's database/sql errors on mismatch. Count ? placeholders and truncate.
	placeholderCount := countPlaceholders(data.SQL)
	if placeholderCount >= 0 && len(finalArgs) > placeholderCount {
		finalArgs = finalArgs[:placeholderCount]
	}

	// 4. Execute.
	upperSQL := strings.ToUpper(strings.TrimSpace(data.SQL))
	isDML := strings.HasPrefix(upperSQL, "INSERT") || strings.HasPrefix(upperSQL, "UPDATE") ||
		strings.HasPrefix(upperSQL, "DELETE") || strings.HasPrefix(upperSQL, "REPLACE") ||
		strings.HasPrefix(upperSQL, "CREATE") || strings.HasPrefix(upperSQL, "DROP") ||
		strings.HasPrefix(upperSQL, "TRUNCATE")

	// Timeout context
	queryTimeout := config.Get().GetInt("pdo.query_timeout")
	if queryTimeout <= 0 {
		queryTimeout = 30
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(queryTimeout)*time.Second)
	defer cancel()

	if isDML {
		var err error
		var res sql.Result
		if data.PDO.InTran {
			if data.Stmt != nil {
				res, err = data.PDO.Tx.Stmt(data.Stmt).ExecContext(ctx, finalArgs...)
			} else {
				finalSQL, _ := ConvertNamedToPositional(data.SQL)
				res, err = data.PDO.Tx.ExecContext(ctx, finalSQL, finalArgs...)
			}
		} else {
			if data.Stmt != nil {
				res, err = data.Stmt.ExecContext(ctx, finalArgs...)
			} else {
				finalSQL, _ := ConvertNamedToPositional(data.SQL)
				res, err = data.PDO.DB.ExecContext(ctx, finalSQL, finalArgs...)
			}
		}

		if err != nil {
			return pdoHandleError(data.PDO, err, params)
		}

		if res != nil {
			lastId, _ := res.LastInsertId()
			data.PDO.LastInsertId = lastId
			affected, _ := res.RowsAffected()
			data.AffectedRows = affected
		}
	} else {
		var rows *sql.Rows
		var err error

		if data.PDO.InTran {
			if data.Stmt != nil {
				rows, err = data.PDO.Tx.Stmt(data.Stmt).QueryContext(ctx, finalArgs...)
			} else {
				finalSQL, _ := ConvertNamedToPositional(data.SQL)
				rows, err = data.PDO.Tx.QueryContext(ctx, finalSQL, finalArgs...)
			}
		} else {
			if data.Stmt != nil {
				rows, err = data.Stmt.QueryContext(ctx, finalArgs...)
			} else {
				finalSQL, _ := ConvertNamedToPositional(data.SQL)
				rows, err = data.PDO.DB.QueryContext(ctx, finalSQL, finalArgs...)
			}
		}

		if err != nil {
			return pdoHandleError(data.PDO, err, params)
		}

		// Pre-fetch all rows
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
				log.Printf("[pdo] WARNING: buffered query exceeded %d rows, truncated.", maxRows)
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

		data.CachedRows = cachedRows
		data.CachedCols = cols
		data.RowIndex = 0
	}

	return object.TRUE
}

// nextPDOCachedRow returns the next row from CachedRows, or nil if exhausted.
// Also supports live sql.Rows for backward compat (shouldn't happen with new code).
func nextPDOCachedRow(data *PDOStatementData) ([]interface{}, []string) {
	// Unbuffered fallback
	if data.Rows != nil {
		if !data.Rows.Next() {
			data.Rows.Close()
			data.Rows = nil
			return nil, nil
		}
		cols, _ := data.Rows.Columns()
		values := make([]interface{}, len(cols))
		scans := make([]interface{}, len(cols))
		for i := range values {
			scans[i] = &values[i]
		}
		if err := data.Rows.Scan(scans...); err != nil {
			data.Rows.Close()
			data.Rows = nil
			return nil, nil
		}
		return values, cols
	}
	// Buffered
	if data.CachedRows == nil || data.RowIndex >= len(data.CachedRows) {
		return nil, nil
	}
	row := data.CachedRows[data.RowIndex]
	data.RowIndex++
	return row, data.CachedCols
}

func stmtBindParam(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)
	if len(params.Args) < 2 {
		return object.FALSE
	}

	paramName := params.Args[0].Inspect()
	data.BoundParams[paramName] = params.Args[1]
	return object.TRUE
}

// buildFetchRow creates a Hash with the proper keys based on the fetch mode.
// FETCH_ASSOC (2): string keys only (column names)
// FETCH_NUM (3): integer keys only (0, 1, 2, ...)
// FETCH_BOTH (4): both integer and string keys (default)
func buildFetchRow(row []interface{}, cols []string, fetchMode int) *object.Hash {
	result := object.NewHash()
	for i, col := range cols {
		val := nativeToPDOValue(row[i])

		if fetchMode == FETCH_NUM {
			// Integer keys only
			keyInt := &object.Integer{Value: int64(i)}
			hKey := keyInt.HashKey()
			result.Data.Pairs[hKey] = object.HashPair{Key: keyInt, Value: val}
			result.Data.Keys = append(result.Data.Keys, hKey)
		} else if fetchMode == FETCH_ASSOC {
			// String keys only
			keyStr := &object.String{Value: col}
			hKey := keyStr.HashKey()
			result.Data.Pairs[hKey] = object.HashPair{Key: keyStr, Value: val}
			result.Data.Keys = append(result.Data.Keys, hKey)
		} else {
			// FETCH_BOTH (default): both integer and string keys
			keyInt := &object.Integer{Value: int64(i)}
			hKeyInt := keyInt.HashKey()
			result.Data.Pairs[hKeyInt] = object.HashPair{Key: keyInt, Value: val}
			result.Data.Keys = append(result.Data.Keys, hKeyInt)

			keyStr := &object.String{Value: col}
			hKeyStr := keyStr.HashKey()
			result.Data.Pairs[hKeyStr] = object.HashPair{Key: keyStr, Value: val}
			result.Data.Keys = append(result.Data.Keys, hKeyStr)
		}
	}
	return result
}

func stmtFetch(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)

	row, cols := nextPDOCachedRow(data)
	if row == nil {
		return object.FALSE
	}

	fetchMode := data.FetchMode
	if len(params.Args) > 0 {
		if m, ok := params.Args[0].(*object.Integer); ok {
			fetchMode = int(m.Value)
		}
	}

	if fetchMode == FETCH_COLUMN {
		// FETCH_COLUMN: return first column value as scalar
		if len(row) == 0 {
			return object.FALSE
		}
		return nativeToPDOValue(row[0])
	}

	if fetchMode == FETCH_OBJ {
		stdClass := params.Env.GetRoot().GetClass("stdClass")
		if stdClass == nil {
			return &object.Error{Message: "stdClass not found"}
		}
		instance := &object.Instance{
			Class:      stdClass,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		for i, col := range cols {
			instance.Properties[col] = nativeToPDOValue(row[i])
		}
		return instance
	}

	return buildFetchRow(row, cols, fetchMode)
}

func stmtFetchObject(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)

	className := "stdClass"
	if len(params.Args) > 0 {
		if s, ok := params.Args[0].(*object.String); ok {
			className = s.Value
		} else {
			className = params.Args[0].Inspect()
		}
	}

	class := params.Env.GetRoot().GetClass(className)
	if class == nil {
		return &object.Error{Message: fmt.Sprintf("Class '%s' not found", className)}
	}

	row, cols := nextPDOCachedRow(data)
	if row == nil {
		return object.FALSE
	}

	instance := &object.Instance{
		Class:      class,
		Properties: make(map[string]object.Object),
		RefCount:   1,
	}
	for i, col := range cols {
		instance.Properties[col] = nativeToPDOValue(row[i])
	}

	if eval, ok := params.Context.(object.Evaluator); ok {
		ctorArgs := []object.Object{}
		if len(params.Args) > 1 {
			if arr, ok := params.Args[1].(*object.Array); ok {
				ctorArgs = arr.Data.Elements
			}
		}
		res := eval.CallConstructor(instance, ctorArgs, params.Env, params.Writer)
		if res != nil && (res.Type() == object.ERROR_OBJ || res.Type() == object.THROW_OBJ) {
			return res
		}
	}

	return instance
}

func stmtFetchAll(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)

	results := []object.Object{}

	fetchMode := data.FetchMode
	if len(params.Args) > 0 {
		if m, ok := params.Args[0].(*object.Integer); ok {
			fetchMode = int(m.Value)
		}
	}

	for {
		row, cols := nextPDOCachedRow(data)
		if row == nil {
			break
		}

		var rowObj object.Object
		if fetchMode == FETCH_COLUMN {
			if len(row) > 0 {
				rowObj = nativeToPDOValue(row[0])
			} else {
				rowObj = object.FALSE
			}
		} else if fetchMode == FETCH_OBJ {
			stdClass := params.Env.GetRoot().GetClass("stdClass")
			if stdClass == nil {
				continue
			}
			instance := &object.Instance{
				Class:      stdClass,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
			for i, col := range cols {
				instance.Properties[col] = nativeToPDOValue(row[i])
			}
			rowObj = instance
		} else {
			rowObj = buildFetchRow(row, cols, fetchMode)
		}
		results = append(results, rowObj)
	}

	return object.NewArray(results)
}

func stmtRowCount(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)
	return &object.Integer{Value: data.AffectedRows}
}

func stmtColumnCount(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)
	if data.CachedCols != nil {
		return &object.Integer{Value: int64(len(data.CachedCols))}
	}
	if data.Rows != nil {
		cols, _ := data.Rows.Columns()
		return &object.Integer{Value: int64(len(cols))}
	}
	return &object.Integer{Value: 0}
}

func stmtFetchColumn(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)

	colIdx := 0
	if len(params.Args) > 0 {
		if idx, ok := params.Args[0].(*object.Integer); ok {
			colIdx = int(idx.Value)
		}
	}

	row, cols := nextPDOCachedRow(data)
	if row == nil {
		return object.FALSE
	}

	if colIdx < 0 || colIdx >= len(cols) {
		return object.FALSE
	}

	return nativeToPDOValue(row[colIdx])
}

func stmtSetFetchMode(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)
	if len(params.Args) < 1 {
		return object.FALSE
	}

	if mode, ok := params.Args[0].(*object.Integer); ok {
		data.FetchMode = int(mode.Value)
		return object.TRUE
	}

	return object.FALSE
}

func stmtCloseCursor(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)
	if data.Rows != nil {
		data.Rows.Close()
		data.Rows = nil
	}
	data.CachedRows = nil
	data.CachedCols = nil
	data.RowIndex = 0
	return object.TRUE
}

func stmtBindValue(params object.BuiltinParams) object.Object {

	data := params.Instance.InternalData.(*PDOStatementData)
	if len(params.Args) < 2 {
		return object.FALSE
	}

	paramName := params.Args[0].Inspect()
	// bindValue takes the current value
	val := params.Args[1]
	if ref, ok := val.(*object.Reference); ok {
		val = ref.Value.Value
	}

	data.BoundParams[paramName] = val
	return object.TRUE
}

func stmtErrorCode(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)
	return &object.String{Value: data.LastErrorSQLState}
}

func stmtErrorInfo(params object.BuiltinParams) object.Object {
	data := params.Instance.InternalData.(*PDOStatementData)
	res := &object.Array{Data: &object.ArrayData{Elements: []object.Object{
		&object.String{Value: data.LastErrorSQLState},
		&object.Integer{Value: int64(data.LastDriverError)},
		&object.String{Value: data.LastDriverErrorMsg},
	}}}
	return res
}

func nativeToPDOValue(v interface{}) object.Object {
	if v == nil {
		return object.NULL
	}
	switch t := v.(type) {
	case []byte:
		return &object.String{Value: string(t)}
	case int64:
		return &object.Integer{Value: t}
	case int32:
		return &object.Integer{Value: int64(t)}
	case int:
		return &object.Integer{Value: int64(t)}
	case float64:
		return &object.Float{Value: t}
	case float32:
		return &object.Float{Value: float64(t)}
	case bool:
		if t {
			return object.TRUE
		}
		return object.FALSE
	case string:
		return &object.String{Value: t}
	default:
		return &object.String{Value: fmt.Sprintf("%v", v)}
	}
}

func objectToNativeWithEval(o object.Object, params object.BuiltinParams) interface{} {
	if inst, ok := o.(*object.Instance); ok {
		if inst.Class.HasToString {
			if eval, ok := params.Context.(object.Evaluator); ok {
				result := eval.ObjectToString(inst, params.Env, params.Writer)
				return result
			}
		}
		// Fallback for instances without __toString
		return inst.Inspect()
	}
	return objectToNative(o)
}

func objectToNative(o object.Object) interface{} {
	switch obj := o.(type) {
	case *object.Integer:
		return obj.Value
	case *object.String:
		return obj.Value
	case *object.Float:
		return obj.Value
	case *object.Boolean:
		return obj.Value
	case *object.Null:
		return nil
	default:
		// For unknown types, convert to string
		val := obj.Inspect()
		// Try to detect if it's numeric
		if strings.Contains(val, ".") {
			if f, err := fmt.Sscanf(val, "%f", new(float64)); err == nil && f == 1 {
				var result float64
				fmt.Sscanf(val, "%f", &result)
				return result
			}
		} else {
			if i, err := fmt.Sscanf(val, "%d", new(int64)); err == nil && i == 1 {
				var result int64
				fmt.Sscanf(val, "%d", &result)
				return result
			}
		}
		return val
	}
}

// countPlaceholders counts the number of ? placeholders in a SQL string,
// skipping over string literals and backtick-quoted identifiers.
func countPlaceholders(sql string) int {
	count := 0
	inSingleQuote := false
	inDoubleQuote := false
	inBacktick := false

	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case inSingleQuote:
			if c == '\'' {
				if i+1 < len(sql) && sql[i+1] == '\'' {
					i++ // escaped quote
				} else {
					inSingleQuote = false
				}
			}
		case inDoubleQuote:
			if c == '"' {
				inDoubleQuote = false
			}
		case inBacktick:
			if c == '`' {
				inBacktick = false
			}
		default:
			switch c {
			case '\'':
				inSingleQuote = true
			case '"':
				inDoubleQuote = true
			case '`':
				inBacktick = true
			case '?':
				count++
			}
		}
	}
	return count
}
