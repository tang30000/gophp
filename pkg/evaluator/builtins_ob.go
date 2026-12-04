package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/utils"
	"strings"
)

// @PROTECTED: BINARY_SAFE_OB - All OB functions use RawBytes for binary safety.
// DO NOT replace RawBytes with string(content). Binary data (gzip, LZW) will be corrupted.
func registerOBBuiltins(builtins map[string]*object.Builtin) {
	builtins["ob_start"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			eval.obLevel++
			eval.obBuffers = append(eval.obBuffers, []byte{})

			var handler object.Object = object.NULL
			if len(params.Args) >= 1 {
				handler = params.Args[0]
			}
			eval.obHandlers = append(eval.obHandlers, handler)

			return object.TRUE
		},
	}

	builtins["ob_get_contents"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.obLevel <= 0 {
				return object.FALSE
			}
			return &object.String{Value: string(eval.obBuffers[len(eval.obBuffers)-1])}
		},
	}

	builtins["ob_get_clean"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.obLevel <= 0 {
				return object.FALSE
			}
			content := eval.obBuffers[len(eval.obBuffers)-1]
			eval.obBuffers = eval.obBuffers[:len(eval.obBuffers)-1]
			eval.obHandlers = eval.obHandlers[:len(eval.obHandlers)-1]
			eval.obLevel--
			return &object.String{Value: string(content)}
		},
	}

	builtins["ob_end_clean"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.obLevel <= 0 {
				return object.FALSE
			}
			eval.obBuffers = eval.obBuffers[:len(eval.obBuffers)-1]
			eval.obHandlers = eval.obHandlers[:len(eval.obHandlers)-1]
			eval.obLevel--
			return object.TRUE
		},
	}

	builtins["ob_end_flush"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.obLevel <= 0 {
				return object.FALSE
			}
			content := eval.obBuffers[len(eval.obBuffers)-1]
			handler := eval.obHandlers[len(eval.obHandlers)-1]

			eval.obBuffers = eval.obBuffers[:len(eval.obBuffers)-1]
			eval.obHandlers = eval.obHandlers[:len(eval.obHandlers)-1]
			eval.obLevel--

			output := content
			if handler != nil && handler != object.NULL {
				// Resolve string handler
				hFunc := handler
				if hStr, ok := handler.(*object.String); ok {
					if b, ok := builtins[hStr.Value]; ok {
						hFunc = b
					}
				}
				// Call handler
				res := eval.applyFunction(nil, hFunc, []object.Object{&object.String{RawBytes: content}}, params.Env, params.Writer)
				output = eval.objectToBytes(res, params.Env, params.Writer)
			}

			params.Writer.Write(output)
			return object.TRUE
		},
	}

	builtins["ob_flush"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.obLevel <= 0 {
				return object.FALSE
			}
			content := eval.obBuffers[len(eval.obBuffers)-1]
			handler := eval.obHandlers[len(eval.obHandlers)-1]

			eval.obBuffers[len(eval.obBuffers)-1] = []byte{}

			output := content
			if handler != nil && handler != object.NULL {
				// Resolve string handler
				hFunc := handler
				if hStr, ok := handler.(*object.String); ok {
					if b, ok := builtins[hStr.Value]; ok {
						hFunc = b
					}
				}
				// Call handler
				res := eval.applyFunction(nil, hFunc, []object.Object{&object.String{RawBytes: content}}, params.Env, params.Writer)
				output = eval.objectToBytes(res, params.Env, params.Writer)
			}

			params.Writer.Write(output)
			return object.TRUE
		},
	}

	builtins["ob_clean"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.obLevel <= 0 {
				return object.FALSE
			}
			eval.obBuffers[len(eval.obBuffers)-1] = []byte{}
			return object.TRUE
		},
	}

	builtins["ob_get_flush"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.obLevel <= 0 {
				return object.FALSE
			}
			content := eval.obBuffers[len(eval.obBuffers)-1]
			handler := eval.obHandlers[len(eval.obHandlers)-1]

			eval.obBuffers = eval.obBuffers[:len(eval.obBuffers)-1]
			eval.obHandlers = eval.obHandlers[:len(eval.obHandlers)-1]
			eval.obLevel--

			output := content
			if handler != nil && handler != object.NULL {
				// Resolve string handler
				hFunc := handler
				if hStr, ok := handler.(*object.String); ok {
					if b, ok := builtins[hStr.Value]; ok {
						hFunc = b
					}
				}
				// Call handler
				res := eval.applyFunction(nil, hFunc, []object.Object{&object.String{RawBytes: content}}, params.Env, params.Writer)
				output = eval.objectToBytes(res, params.Env, params.Writer)
			}

			params.Writer.Write(output)
			return &object.String{RawBytes: content}
		},
	}

	builtins["ob_get_length"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			if eval.obLevel <= 0 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(len(eval.obBuffers[len(eval.obBuffers)-1]))}
		},
	}

	builtins["ob_get_level"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			return &object.Integer{Value: int64(eval.obLevel)}
		},
	}

	builtins["ob_get_status"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray(nil)
		},
	}

	builtins["ob_implicit_flush"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NULL
		},
	}

	builtins["ob_list_handlers"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray(nil)
		},
	}

	builtins["ob_gzhandler"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			bufferObj, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}

			eval := params.Context.(*Evaluator)

			// Check if client supports gzip
			if eval.Request != nil {
				accept := eval.Request.Header.Get("Accept-Encoding")
				if !strings.Contains(strings.ToLower(accept), "gzip") {
					return bufferObj
				}
			}

			// Compress
			// Use RawBytes if available, otherwise fall back to Value
			var inputData []byte
			if bufferObj.RawBytes != nil {
				inputData = bufferObj.RawBytes
			} else {
				inputData = []byte(bufferObj.Value)
			}
			compressed, err := utils.Gzip(inputData)
			if err != nil {
				return bufferObj
			}

			// Set header
			if eval.ResponseHeaders == nil {
				eval.ResponseHeaders = make(map[string][]string)
			}
			eval.ResponseHeaders["Content-Encoding"] = []string{"gzip"}

			return &object.String{RawBytes: compressed}
		},
	}

	builtins["output_add_rewrite_var"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE
		},
	}

	builtins["output_reset_rewrite_vars"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE
		},
	}

	builtins["flush"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NULL
		},
	}
}
