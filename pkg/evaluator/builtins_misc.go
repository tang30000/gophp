package evaluator

import (
	"encoding/json"
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"math/rand"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func registerMiscBuiltins(builtins map[string]*object.Builtin) {
	builtins["json_encode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "json_encode() expects at least 1 parameter"}
			}
			raw := objectToRaw(params.Args[0])
			flags := int64(0)
			if len(params.Args) >= 2 {
				flags = toInt64(params.Args[1])
			}
			var b []byte
			var err error
			if flags&128 != 0 { // JSON_PRETTY_PRINT
				b, err = json.MarshalIndent(raw, "", "    ")
			} else {
				b, err = json.Marshal(raw)
			}
			if err != nil {
				return &object.Error{Message: fmt.Sprintf("json_encode error: %s", err.Error())}
			}
			result := string(b)
			if flags&64 != 0 { // JSON_UNESCAPED_SLASHES
				result = strings.ReplaceAll(result, "\\/", "/")
			}
			if flags&256 != 0 { // JSON_UNESCAPED_UNICODE
				// Go's json.Marshal already outputs UTF-8 unescaped for most chars,
				// but \uXXXX sequences may still exist for some chars.
				// This is generally sufficient for PHP compatibility.
			}
			return &object.String{Value: result}
		},
	}

	builtins["json_decode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "json_decode() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			jsonStr := eval.objectToString(params.Args[0], params.Env, params.Writer)

			associative := false
			if len(params.Args) >= 2 {
				associative = isTruthy(params.Args[1])
			}

			var val interface{}
			err := json.Unmarshal([]byte(jsonStr), &val)
			if err != nil {
				return object.NULL
			}

			if associative {
				return rawToObject(val)
			}
			return rawToInstanceRecursive(val)
		},
	}

	builtins["serialize"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "serialize() expects 1 parameter"}
			}
			return &object.String{Value: phpSerialize(params.Args[0])}
		},
	}

	builtins["unserialize"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "unserialize() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			dataStr := eval.objectToString(params.Args[0], params.Env, params.Writer)
			u := &phpUnserializer{data: dataStr}
			return u.unserialize(eval, params.Env)
		},
	}

	builtins["var_export"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "var_export() expects at least 1 parameter"}
			}
			val := params.Args[0]
			returnVal := false
			if len(params.Args) > 1 {
				returnVal = isTruthy(params.Args[1])
			}
			output := exportObject(val, "")
			if returnVal {
				return &object.String{Value: output}
			}
			fmt.Fprint(params.Writer, output)
			return object.NULL
		},
	}

	builtins["var_dump"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			for _, arg := range params.Args {
				dumpObject(params.Writer, arg, 0)
			}
			return object.NULL
		},
	}

	builtins["print_r"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "print_r() expects at least 1 parameter"}
			}
			val := params.Args[0]
			returnVal := false
			if len(params.Args) > 1 {
				returnVal = isTruthy(params.Args[1])
			}
			var sb strings.Builder
			err := formatObjectForPrintR(&sb, val, 0, 0)
			if err != nil {
				return &object.Error{Message: err.Error()}
			}
			output := sb.String()
			if returnVal {
				return &object.String{Value: output}
			}
			fmt.Fprint(params.Writer, output)
			return object.NULL
		},
	}

	builtins["gettype"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "gettype() expects 1 parameter"}
			}
			switch params.Args[0].Type() {
			case object.INTEGER_OBJ:
				return &object.String{Value: "integer"}
			case object.FLOAT_OBJ:
				return &object.String{Value: "double"}
			case object.STRING_OBJ:
				return &object.String{Value: "string"}
			case object.BOOLEAN_OBJ:
				return &object.String{Value: "boolean"}
			case object.ARRAY_OBJ, object.HASH_OBJ:
				return &object.String{Value: "array"}
			case object.NULL_OBJ:
				return &object.String{Value: "NULL"}
			case object.INSTANCE_OBJ, object.FUNCTION_OBJ, object.GENERATOR_OBJ:
				return &object.String{Value: "object"}
			case object.RESOURCE_OBJ:
				return &object.String{Value: "resource"}
			default:
				return &object.String{Value: "unknown type"}
			}
		},
	}

	builtins["ini_get"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "ini_get() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return &object.String{Value: eval.GetConfig(key)}
		},
	}

	builtins["ini_set"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "ini_set() expects 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			val := eval.objectToString(params.Args[1], params.Env, params.Writer)
			oldVal := eval.GetConfig(key)
			eval.ConfigOverrides[strings.ToLower(key)] = val
			return &object.String{Value: oldVal}
		},
	}

	builtins["ini_restore"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "ini_restore() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			delete(eval.ConfigOverrides, strings.ToLower(key))
			return object.NULL
		},
	}

	builtins["define"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "define() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			name := eval.objectToString(params.Args[0], params.Env, params.Writer)
			value := params.Args[1]
			if !params.Env.DefineConstant(name, value) {
				return object.FALSE
			}
			return object.TRUE
		},
	}

	builtins["defined"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "defined() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			name := eval.objectToString(params.Args[0], params.Env, params.Writer)

			// Support Class::CONST syntax
			if strings.Contains(name, "::") {
				parts := strings.SplitN(name, "::", 2)
				className := parts[0]
				constName := parts[1]
				cls := params.Env.GetClass(className)
				if cls != nil {
					if cls.Constants != nil {
						if _, exists := cls.Constants[constName]; exists {
							return object.TRUE
						}
					}
					// Walk parent classes
					parent := cls.Parent
					for parent != nil {
						if parent.Constants != nil {
							if _, exists := parent.Constants[constName]; exists {
								return object.TRUE
							}
						}
						parent = parent.Parent
					}
				}
				return object.FALSE
			}

			_, exists := params.Env.GetConstant(name)
			return nativeBoolToBooleanObject(exists)
		},
	}

	builtins["constant"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "constant() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			name := eval.objectToString(params.Args[0], params.Env, params.Writer)

			// Support Class::CONST syntax
			if strings.Contains(name, "::") {
				parts := strings.SplitN(name, "::", 2)
				className := parts[0]
				constName := parts[1]
				cls := params.Env.GetClass(className)
				if cls != nil {
					// Check class constants
					if cls.Constants != nil {
						if val, exists := cls.Constants[constName]; exists {
							// Check visibility
							if cls.ConstVisibility != nil {
								vis, hasVis := cls.ConstVisibility[constName]
								if hasVis && vis != object.VISIBILITY_PUBLIC {
									if errMsg := eval.checkConstantAccess(cls, constName, params.Env); errMsg != "" {
										return &object.Error{Message: errMsg}
									}
								}
							}
							return val
						}
					}
					// Check class properties (some constants stored as properties)
					if cls.Properties != nil {
						if val, exists := cls.Properties[constName]; exists {
							return val
						}
					}
				}
				warning(params.Writer, "constant(): Constant %s not defined", name)
				return object.NULL
			}

			val, ok := params.Env.GetConstant(name)
			if !ok {
				warning(params.Writer, "constant(): Constant %s not defined", name)
				return object.NULL
			}
			return val
		},
	}

	builtins["func_get_args"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if params.Env.ActiveArgs == nil {
				return object.FALSE
			}
			args := make([]object.Object, len(params.Env.ActiveArgs))
			copy(args, params.Env.ActiveArgs)
			return &object.Array{Data: &object.ArrayData{Elements: args, RefCount: 1}}
		},
	}

	builtins["func_num_args"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if params.Env.ActiveArgs == nil {
				return &object.Integer{Value: 0}
			}
			return &object.Integer{Value: int64(len(params.Env.ActiveArgs))}
		},
	}

	builtins["func_get_arg"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "func_get_arg() expects 1 parameter"}
			}
			idxObj, ok := params.Args[0].(*object.Integer)
			if !ok {
				return &object.Error{Message: "func_get_arg() expects integer parameter"}
			}
			idx := int(idxObj.Value)
			if params.Env.ActiveArgs == nil || idx < 0 || idx >= len(params.Env.ActiveArgs) {
				return object.FALSE
			}
			return params.Env.ActiveArgs[idx]
		},
	}

	builtins["register_shutdown_function"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "register_shutdown_function() expects at least 1 parameter"}
			}
			callback := params.Args[0]
			eval := params.Context.(*Evaluator)
			eval.shutdownFuncs = append(eval.shutdownFuncs, ShutdownFunction{
				Callback: callback,
				Args:     params.Args[1:],
			})
			return object.NULL
		},
	}

	builtins["call_user_func"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "call_user_func() expects at least 1 parameter"}
			}
			callback := params.Args[0]
			eval := params.Context.(*Evaluator)
			return eval.applyFunction(nil, callback, params.Args[1:], params.Env, params.Writer)
		},
	}

	builtins["call_user_func_array"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "call_user_func_array() expects 2 parameters"}
			}
			callback := params.Args[0]
			argsObj := params.Args[1]

			var args []object.Object
			switch a := argsObj.(type) {
			case *object.Array:
				args = a.Data.Elements
			case *object.Hash:
				args = make([]object.Object, 0, len(a.Data.Pairs))
				for _, k := range a.Data.Keys {
					args = append(args, a.Data.Pairs[k].Value)
				}
			case *object.Null:
				args = []object.Object{} // PHP treats NULL as empty array
			default:
				// PHP Warning: treat other types as single-element array
				args = []object.Object{argsObj}
			}

			eval := params.Context.(*Evaluator)
			return eval.applyFunction(nil, callback, args, params.Env, params.Writer)
		},
	}

	builtins["parse_str"] = &object.Builtin{
		ReferenceArgs: []bool{false, true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			query := eval.objectToString(params.Args[0], params.Env, params.Writer)

			result := eval.parsePHPQuery(query)

			if len(params.Args) >= 2 {
				if ref, ok := params.Args[1].(*object.Reference); ok {
					ref.Value.Value = result
				}
			} else {
				// Deprecated: populate current scope
				for _, k := range result.Data.Keys {
					pair := result.Data.Pairs[k]
					params.Env.Set(pair.Key.ToPHPString(), pair.Value)
				}
			}
			return object.NULL
		},
	}

	builtins["parse_url"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "parse_url() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			urlStr := eval.objectToString(params.Args[0], params.Env, params.Writer)

			u, err := url.Parse(urlStr)
			if err != nil {
				return object.FALSE
			}

			res := object.NewHash()
			if u.Scheme != "" {
				eval.setHashValue(res, "scheme", &object.String{Value: u.Scheme})
			}
			if u.Host != "" {
				host := u.Hostname()
				eval.setHashValue(res, "host", &object.String{Value: host})
				if portStr := u.Port(); portStr != "" {
					if port, err := strconv.Atoi(portStr); err == nil {
						eval.setHashValue(res, "port", &object.Integer{Value: int64(port)})
					}
				}
			}
			if u.User != nil {
				eval.setHashValue(res, "user", &object.String{Value: u.User.Username()})
				if p, ok := u.User.Password(); ok {
					eval.setHashValue(res, "pass", &object.String{Value: p})
				}
			}
			if u.Path != "" {
				eval.setHashValue(res, "path", &object.String{Value: u.Path})
			}
			if u.RawQuery != "" {
				eval.setHashValue(res, "query", &object.String{Value: u.RawQuery})
			}
			if u.Fragment != "" {
				eval.setHashValue(res, "fragment", &object.String{Value: u.Fragment})
			}

			if len(params.Args) >= 2 {
				// Return specific component
				compObj, ok := params.Args[1].(*object.Integer)
				if ok {
					// PHP constants for parse_url:
					// PHP_URL_SCHEME = 0, PHP_URL_HOST = 1, PHP_URL_PORT = 2, PHP_URL_USER = 3,
					// PHP_URL_PASS = 4, PHP_URL_PATH = 5, PHP_URL_QUERY = 6, PHP_URL_FRAGMENT = 7
					switch compObj.Value {
					case 0: // PHP_URL_SCHEME
						return &object.String{Value: u.Scheme}
					case 1: // PHP_URL_HOST
						return &object.String{Value: u.Hostname()}
					case 2: // PHP_URL_PORT
						if portStr := u.Port(); portStr != "" {
							if port, err := strconv.Atoi(portStr); err == nil {
								return &object.Integer{Value: int64(port)}
							}
						}
						return object.NULL
					case 3: // PHP_URL_USER
						if u.User != nil {
							return &object.String{Value: u.User.Username()}
						}
						return object.NULL
					case 4: // PHP_URL_PASS
						if u.User != nil {
							if p, ok := u.User.Password(); ok {
								return &object.String{Value: p}
							}
						}
						return object.NULL
					case 5: // PHP_URL_PATH
						return &object.String{Value: u.Path}
					case 6: // PHP_URL_QUERY
						return &object.String{Value: u.RawQuery}
					case 7: // PHP_URL_FRAGMENT
						return &object.String{Value: u.Fragment}
					}
				}
			}

			return res
		},
	}

	builtins["uniqid"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			prefix := ""
			if len(params.Args) >= 1 {
				eval := params.Context.(*Evaluator)
				prefix = eval.objectToString(params.Args[0], params.Env, params.Writer)
			}
			moreEntropy := false
			if len(params.Args) >= 2 {
				moreEntropy = isTruthy(params.Args[1])
			}

			now := time.Now().UnixNano() / 1000
			sec := now / 1000000
			usec := now % 1000000

			res := fmt.Sprintf("%s%08x%05x", prefix, sec, usec)
			if moreEntropy {
				res += fmt.Sprintf(".%08d", rand.Intn(100000000))
			}
			return &object.String{Value: res}
		},
	}

	builtins["json_last_error"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Stub: Always return 0 (JSON_ERROR_NONE)
			return &object.Integer{Value: 0}
		},
	}
	builtins["json_last_error_msg"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Stub: Always return "No error"
			return &object.String{Value: "No error"}
		},
	}
}
