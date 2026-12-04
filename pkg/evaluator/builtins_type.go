package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"strconv"
	"strings"
)

func registerTypeBuiltins(builtins map[string]*object.Builtin) {
	builtins["is_null"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			_, ok := params.Args[0].(*object.Null)
			return nativeBoolToBooleanObject(ok)
		},
	}
	builtins["is_bool"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			_, ok := params.Args[0].(*object.Boolean)
			return nativeBoolToBooleanObject(ok)
		},
	}
	builtins["is_string"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			_, ok := params.Args[0].(*object.String)
			return nativeBoolToBooleanObject(ok)
		},
	}
	builtins["is_numeric"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			switch obj := params.Args[0].(type) {
			case *object.Integer, *object.Float:
				return object.TRUE
			case *object.String:
				_, err := strconv.ParseFloat(obj.Value, 64)
				return nativeBoolToBooleanObject(err == nil)
			default:
				return object.FALSE
			}
		},
	}
	builtins["is_integer"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			_, ok := params.Args[0].(*object.Integer)
			return nativeBoolToBooleanObject(ok)
		},
	}
	builtins["is_int"] = builtins["is_integer"]
	builtins["is_float"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			_, ok := params.Args[0].(*object.Float)
			return nativeBoolToBooleanObject(ok)
		},
	}

	builtins["is_resource"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch arg.(type) {
			case *object.Resource, *object.FileResource:
				return object.TRUE
			default:
				return object.FALSE
			}
		},
	}

	builtins["empty"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.TRUE
			}
			return nativeBoolToBooleanObject(!isTruthy(params.Args[0]))
		},
	}
	builtins["intval"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			// Support optional base parameter
			if len(params.Args) >= 2 {
				base := int(toInt64(params.Args[1]))
				if base >= 2 && base <= 36 {
					if s, ok := params.Args[0].(*object.String); ok {
						str := strings.TrimSpace(s.Value)
						// Strip "0x"/"0X" prefix for base 16
						if base == 16 && len(str) > 2 && (str[:2] == "0x" || str[:2] == "0X") {
							str = str[2:]
						}
						// Strip "0b"/"0B" prefix for base 2
						if base == 2 && len(str) > 2 && (str[:2] == "0b" || str[:2] == "0B") {
							str = str[2:]
						}
						val, err := strconv.ParseInt(str, base, 64)
						if err != nil {
							return &object.Integer{Value: 0}
						}
						return &object.Integer{Value: val}
					}
				}
			}
			return &object.Integer{Value: toInt64(params.Args[0])}
		},
	}
	builtins["floatval"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Float{Value: 0.0}
			}
			return &object.Float{Value: toFloat64(params.Args[0])}
		},
	}
	builtins["strval"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.objectToString(params.Args[0], params.Env, params.Writer)}
		},
	}
	builtins["doubleval"] = builtins["floatval"]
	builtins["boolval"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			return nativeBoolToBooleanObject(isTruthy(params.Args[0]))
		},
	}
	builtins["is_array"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			switch params.Args[0].(type) {
			case *object.Array, *object.Hash:
				return object.TRUE
			default:
				return object.FALSE
			}
		},
	}
	builtins["is_long"] = builtins["is_integer"]
	builtins["is_countable"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			switch params.Args[0].(type) {
			case *object.Array, *object.Hash:
				return object.TRUE
			case *object.Instance:
				// TODO: check if implements Countable interface
				return object.TRUE
			default:
				return object.FALSE
			}
		},
	}
	builtins["is_double"] = builtins["is_float"]
	builtins["is_real"] = builtins["is_float"]
	builtins["is_scalar"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			switch params.Args[0].(type) {
			case *object.Integer, *object.Float, *object.String, *object.Boolean:
				return object.TRUE
			default:
				return object.FALSE
			}
		},
	}

	builtins["get_resource_type"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}

			if res, ok := arg.(*object.Resource); ok {
				return &object.String{Value: res.TypeName}
			}
			if _, ok := arg.(*object.FileResource); ok {
				return &object.String{Value: "stream"}
			}
			return object.FALSE
		},
	}

	builtins["settype"] = &object.Builtin{
		ReferenceArgs: []bool{true, false},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			ref, ok := params.Args[0].(*object.Reference)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			typeName := strings.ToLower(eval.objectToString(params.Args[1], params.Env, params.Writer))

			val := ref.Value.Value
			switch typeName {
			case "integer", "int":
				ref.Value.Value = &object.Integer{Value: toInt64(val)}
			case "float", "double":
				ref.Value.Value = &object.Float{Value: toFloat64(val)}
			case "string":
				ref.Value.Value = &object.String{Value: eval.objectToString(val, params.Env, params.Writer)}
			case "boolean", "bool":
				ref.Value.Value = nativeBoolToBooleanObject(isTruthy(val))
			case "null":
				ref.Value.Value = object.NULL
			case "array":
				if _, ok := val.(*object.Array); !ok {
					if _, ok := val.(*object.Hash); !ok {
						ref.Value.Value = object.NewArray([]object.Object{val})
					}
				}
			default:
				return object.FALSE
			}
			return object.TRUE
		},
	}
}
