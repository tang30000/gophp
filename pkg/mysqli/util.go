package mysqli

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"time"
)

func nativeToValue(v interface{}) object.Object {
	if v == nil {
		return object.NULL
	}

	switch val := v.(type) {
	case int64:
		return &object.Integer{Value: val}
	case float64:
		return &object.Float{Value: val}
	case string:
		return &object.String{Value: val}
	case []byte:
		return &object.String{Value: string(val)}
	case bool:
		if val {
			return object.TRUE
		}
		return object.FALSE
	case time.Time:
		// Go's zero time (0001-01-01) corresponds to MySQL's zero date (0000-00-00).
		// WordPress checks for "0000-00-00 00:00:00" to detect unset dates (e.g., drafts).
		if val.IsZero() {
			return &object.String{Value: "0000-00-00 00:00:00"}
		}
		return &object.String{Value: val.Format("2006-01-02 15:04:05")}
	default:
		return &object.String{Value: fmt.Sprintf("%v", v)}
	}
}

func objectToNative(obj object.Object) interface{} {
	switch v := obj.(type) {
	case *object.Integer:
		return v.Value
	case *object.Float:
		return v.Value
	case *object.String:
		return v.Value
	case *object.Boolean:
		return v.Value
	case *object.Null:
		return nil
	default:
		return obj.Inspect()
	}
}
