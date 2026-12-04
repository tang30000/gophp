package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"strconv"
	"strings"
)

func registerFilterBuiltins(builtins map[string]*object.Builtin) {
	builtins["filter_var"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			val := params.Args[0]
			filter := int64(0)
			if len(params.Args) >= 2 {
				filter = toInt64(params.Args[1])
			}

			eval := params.Context.(*Evaluator)
			s := eval.objectToString(val, params.Env, params.Writer)

			switch filter {
			case 274: // FILTER_VALIDATE_EMAIL
				if strings.Contains(s, "@") && strings.Contains(s, ".") {
					return &object.String{Value: s}
				}
				return object.FALSE
			case 257: // FILTER_VALIDATE_INT
				_, err := strconv.ParseInt(s, 10, 64)
				if err != nil {
					return object.FALSE
				}
				return &object.String{Value: s}
			case 273: // FILTER_VALIDATE_URL
				if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
					return &object.String{Value: s}
				}
				return object.FALSE
			default:
				// Default to no filtering or basic string sanitization
				return &object.String{Value: s}
			}
		},
	}

	builtins["filter_input"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			inputType := toInt64(params.Args[0])
			varName := ""
			eval := params.Context.(*Evaluator)
			if len(params.Args) >= 2 {
				varName = eval.objectToString(params.Args[1], params.Env, params.Writer)
			}

			var source *object.Hash
			switch inputType {
			case 0: // INPUT_GET
				obj, ok := params.Env.Get("$_GET")
				if ok {
					source, _ = obj.(*object.Hash)
				}
			case 1: // INPUT_POST
				obj, ok := params.Env.Get("$_POST")
				if ok {
					source, _ = obj.(*object.Hash)
				}
			case 2: // INPUT_COOKIE
				obj, ok := params.Env.Get("$_COOKIE")
				if ok {
					source, _ = obj.(*object.Hash)
				}
			case 3: // INPUT_SERVER
				obj, ok := params.Env.Get("$_SERVER")
				if ok {
					source, _ = obj.(*object.Hash)
				}
			case 4: // INPUT_ENV
				obj, ok := params.Env.Get("$_ENV")
				if ok {
					source, _ = obj.(*object.Hash)
				}
			}

			if source == nil || varName == "" {
				return object.NULL
			}

			val, ok := eval.getHashValue(source, varName)
			if !ok {
				return object.NULL
			}

			// Apply filter if specified
			if len(params.Args) >= 3 {
				filterArgs := append([]object.Object{val}, params.Args[2:]...)
				return builtins["filter_var"].Fn(object.BuiltinParams{
					Args:    filterArgs,
					Env:     params.Env,
					Writer:  params.Writer,
					Context: params.Context,
				})
			}

			return val
		},
	}

	builtins["filter_id"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			name := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			switch name {
			case "int":
				return &object.Integer{Value: 257}
			case "boolean":
				return &object.Integer{Value: 258}
			case "float":
				return &object.Integer{Value: 259}
			case "validate_regexp":
				return &object.Integer{Value: 272}
			case "validate_url":
				return &object.Integer{Value: 273}
			case "validate_email":
				return &object.Integer{Value: 274}
			case "validate_ip":
				return &object.Integer{Value: 275}
			case "validate_mac":
				return &object.Integer{Value: 276}
			case "string":
				return &object.Integer{Value: 513}
			case "stripped":
				return &object.Integer{Value: 513}
			case "encoded":
				return &object.Integer{Value: 514}
			case "special_chars":
				return &object.Integer{Value: 515}
			case "full_special_chars":
				return &object.Integer{Value: 522}
			case "unsafe_raw":
				return &object.Integer{Value: 516}
			case "email":
				return &object.Integer{Value: 517}
			case "url":
				return &object.Integer{Value: 518}
			case "number_int":
				return &object.Integer{Value: 519}
			case "number_float":
				return &object.Integer{Value: 520}
			case "magic_quotes":
				return &object.Integer{Value: 521}
			case "callback":
				return &object.Integer{Value: 1024}
			}
			return object.FALSE
		},
	}
}
