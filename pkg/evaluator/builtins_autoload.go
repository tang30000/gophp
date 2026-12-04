package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"os"
	"strings"
)

func registerAutoloadBuiltins(builtins map[string]*object.Builtin) {
	builtins["spl_autoload_register"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			rootEnv := params.Env.GetRoot()
			var callback object.Object
			if len(params.Args) == 0 || params.Args[0].Type() == object.NULL_OBJ {
				if builtin, ok := builtins["spl_autoload"]; ok {
					callback = builtin
				} else {
					return object.FALSE
				}
			} else {
				callback = params.Args[0]
			}

			prepend := false
			if len(params.Args) >= 3 {
				prepend = isTruthy(params.Args[2])
			}

			for _, existing := range rootEnv.Autoloaders {
				if existing == callback {
					return object.TRUE
				}
			}

			if prepend {
				rootEnv.Autoloaders = append([]object.Object{callback}, rootEnv.Autoloaders...)
			} else {
				rootEnv.Autoloaders = append(rootEnv.Autoloaders, callback)
			}
			return object.TRUE
		},
	}

	builtins["spl_autoload_unregister"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) == 0 {
				return object.FALSE
			}
			callback := params.Args[0]
			rootEnv := params.Env.GetRoot()
			for i, existing := range rootEnv.Autoloaders {
				if existing == callback {
					rootEnv.Autoloaders = append(rootEnv.Autoloaders[:i], rootEnv.Autoloaders[i+1:]...)
					return object.TRUE
				}
			}
			return object.FALSE
		},
	}

	builtins["spl_autoload_functions"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			rootEnv := params.Env.GetRoot()
			elements := make([]object.Object, len(rootEnv.Autoloaders))
			copy(elements, rootEnv.Autoloaders)
			return object.NewArray(elements)
		},
	}

	builtins["spl_autoload_extensions"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			rootEnv := params.Env.GetRoot()
			if len(params.Args) > 0 {
				if extStr, ok := params.Args[0].(*object.String); ok {
					parts := strings.Split(extStr.Value, ",")
					for i, p := range parts {
						parts[i] = strings.TrimSpace(p)
					}
					rootEnv.AutoloadExtensions = parts
				}
			}
			return &object.String{Value: strings.Join(rootEnv.AutoloadExtensions, ",")}
		},
	}

	builtins["spl_autoload"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) == 0 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			className := eval.objectToString(params.Args[0], params.Env, params.Writer)
			rootEnv := params.Env.GetRoot()
			extensions := rootEnv.AutoloadExtensions
			if len(params.Args) >= 2 {
				if extStr, ok := params.Args[1].(*object.String); ok {
					extensions = strings.Split(extStr.Value, ",")
					for i, p := range extensions {
						extensions[i] = strings.TrimSpace(p)
					}
				}
			}

			for _, ext := range extensions {
				filename := className + ext
				if _, err := os.Stat(filename); err == nil {
					eval.ProcessExecution(filename, rootEnv, params.Writer)
					return object.NULL
				}
				filenameLower := strings.ToLower(className) + ext
				if filenameLower != filename {
					if _, err := os.Stat(filenameLower); err == nil {
						eval.ProcessExecution(filenameLower, rootEnv, params.Writer)
						return object.NULL
					}
				}
			}
			return object.NULL
		},
	}

	builtins["spl_autoload_call"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) == 0 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			className := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if className != "" && className[0] != '\\' {
				className = "\\" + className
			}
			eval.resolveClass(className, params.Env, nil, params.Writer)
			return object.NULL
		},
	}
}
