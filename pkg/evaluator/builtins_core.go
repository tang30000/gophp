package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/lexer"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/parser"
)

func registerCoreBuiltins(builtins map[string]*object.Builtin) {
	builtins["eval"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: fmt.Sprintf("eval() expects 1 parameter, %d given", len(params.Args))}
			}
			eval := params.Context.(*Evaluator)
			codeStr := eval.objectToString(params.Args[0], params.Env, params.Writer)

			l := lexer.New(codeStr)
			l.SetPHPMode(true)
			p := parser.New(l)
			p.SetFilename("eval()'d code")
			program := p.ParseProgram()

			if len(p.Errors()) > 0 {
				warning(params.Writer, "eval(): Parse error: %v", p.Errors())
				return object.FALSE
			}

			var result object.Object = object.NULL
			for _, statement := range program.Statements {
				result = eval.Eval(statement, params.Env, params.Writer)
				if returnValue, ok := result.(*object.ReturnValue); ok {
					return returnValue.Value
				}
				if _, ok := result.(*object.Exit); ok {
					return result
				}
				if isError(result) {
					return result
				}
			}
			return object.NULL
		},
	}

	builtins["echo"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			for _, arg := range params.Args {
				if arg == nil {
					continue
				}
				bytes := eval.objectToBytes(arg, params.Env, params.Writer)

				// Check if output buffering is active
				if eval.obLevel > 0 {
					// Write to output buffer
					eval.obBuffers[len(eval.obBuffers)-1] = append(eval.obBuffers[len(eval.obBuffers)-1], bytes...)
				} else {
					// Write directly to output
					params.Writer.Write(bytes)
				}
			}
			return object.NULL
		},
	}

	builtins["create_function"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// This is a stub for now
			return &object.String{Value: "lambda_1"}
		},
	}

	builtins["get_defined_vars"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			res := object.NewHash()
			vars := params.Env.AllVars()
			for name, val := range vars {
				if ref, ok := val.(*object.Reference); ok {
					val = ref.Value.Value
				}
				k := &object.String{Value: name}
				res.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: val}
				res.Data.Keys = append(res.Data.Keys, k.HashKey())
			}
			return res
		},
	}

	builtins["get_defined_constants"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			res := object.NewHash()
			constants := params.Env.GetRoot().AllConstants()
			for name, val := range constants {
				k := &object.String{Value: name}
				res.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: val}
				res.Data.Keys = append(res.Data.Keys, k.HashKey())
			}
			return res
		},
	}

	builtins["get_defined_functions"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			res := object.NewHash()
			// For now, return internal and user functions separately as arrays
			internal := []object.Object{}
			for name := range builtins {
				internal = append(internal, &object.String{Value: name})
			}
			user := []object.Object{}
			// User functions would be in GlobalEnv, but we'd need to filter them

			eval := params.Context.(*Evaluator)
			eval.setHashValue(res, "internal", object.NewArray(internal))
			eval.setHashValue(res, "user", object.NewArray(user))
			return res
		},
	}

	builtins["get_included_files"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			res := []object.Object{}
			for file := range eval.includedFiles {
				res = append(res, &object.String{Value: file})
			}
			return object.NewArray(res)
		},
	}
	builtins["get_required_files"] = builtins["get_included_files"]

	builtins["get_loaded_extensions"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			res := make([]object.Object, len(loadedExtensions))
			for i, ext := range loadedExtensions {
				res[i] = &object.String{Value: ext}
			}
			return object.NewArray(res)
		},
	}

	builtins["debug_backtrace"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)

			// Optional limit parameter
			limit := 0
			if len(params.Args) >= 2 {
				if l, ok := params.Args[1].(*object.Integer); ok {
					limit = int(l.Value)
				}
			}

			result := []object.Object{}
			stackLen := len(eval.callStack)
			for i := stackLen - 1; i >= 0; i-- {
				if limit > 0 && len(result) >= limit {
					break
				}
				frame := object.NewHash()
				eval.setHashValue(frame, "function", &object.String{Value: eval.callStack[i]})
				eval.setHashValue(frame, "line", &object.Integer{Value: 0})
				eval.setHashValue(frame, "file", &object.String{Value: ""})
				eval.setHashValue(frame, "args", object.NewArray(nil))
				result = append(result, frame)
			}
			return object.NewArray(result)
		},
	}

	builtins["debug_print_backtrace"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NULL
		},
	}

	builtins["class_alias"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			original := eval.objectToString(params.Args[0], params.Env, params.Writer)
			alias := eval.objectToString(params.Args[1], params.Env, params.Writer)

			// Use resolveClass which triggers autoloaders if the class
			// isn't loaded yet. PHP's class_alias() auto-loads the
			// original class before creating the alias.
			// Normalize: ensure leading backslash for FQCN resolution
			lookupName := original
			if lookupName != "" && lookupName[0] != '\\' {
				lookupName = "\\" + lookupName
			}

			// Try direct lookup first (fast path), then with autoload
			classOrIface, found := params.Env.GetClassOrInterface(lookupName)
			if !found {
				classOrIface, found = params.Env.GetClassOrInterface(original)
			}
			if !found {
				// Trigger autoloaders via resolveClass
				class, errObj := eval.resolveClass(lookupName, params.Env, nil, params.Writer)
				if errObj != nil || class == nil {
					// Also try without the prefix
					class, errObj = eval.resolveClass(original, params.Env, nil, params.Writer)
				}
				if class != nil {
					classOrIface = class
					found = true
				} else if errObj == nil {
					// resolveClass returned nil,nil which means interface was loaded
					classOrIface, found = params.Env.GetClassOrInterface(lookupName)
					if !found {
						classOrIface, found = params.Env.GetClassOrInterface(original)
					}
				}
			}

			if !found {
				return object.FALSE
			}

			// Register the alias in the classes namespace
			// Register both with and without backslash prefix for consistency
			switch obj := classOrIface.(type) {
			case *object.Class:
				params.Env.SetClass(alias, obj)
				if alias != "" && alias[0] != '\\' {
					params.Env.SetClass("\\"+alias, obj)
				}
			case *object.Interface:
				params.Env.SetInterface(alias, obj)
				if alias != "" && alias[0] != '\\' {
					params.Env.SetInterface("\\"+alias, obj)
				}
			default:
				return object.FALSE
			}
			return object.TRUE
		},
	}

	builtins["print"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 1}
			}
			eval := params.Context.(*Evaluator)
			eval.Echo(params.Writer, params.Env, params.Args[0])
			return &object.Integer{Value: 1}
		},
	}

	builtins["include"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return eval.evalInclude(path, params.Env, params.Writer, false, false)
		},
	}

	builtins["include_once"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return eval.evalInclude(path, params.Env, params.Writer, true, false)
		},
	}

	builtins["require"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return eval.evalInclude(path, params.Env, params.Writer, false, true)
		},
	}

	builtins["require_once"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return eval.evalInclude(path, params.Env, params.Writer, true, true)
		},
	}
}
