package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"strings"
)

func registerReflectionBuiltins(builtins map[string]*object.Builtin) {
	builtins["is_a"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			className := eval.objectToString(params.Args[1], params.Env, params.Writer)

			// Check if first arg is an instance
			if instance, ok := params.Args[0].(*object.Instance); ok {
				return nativeBoolToBooleanObject(eval.isInstanceOf(instance, className))
			}

			// Check if allow_string mode (3rd arg = true)
			allowString := false
			if len(params.Args) >= 3 {
				allowString = isTruthy(params.Args[2])
			}
			if allowString {
				if str, ok := params.Args[0].(*object.String); ok {
					// Resolve the class from the string name
					// Use backslash prefix to prevent namespace resolution - is_a() treats
					// string args as literal class names, not relative to current namespace
					lookupName := str.Value
					if lookupName != "" && lookupName[0] != '\\' {
						lookupName = "\\" + lookupName
					}
					class, _ := eval.resolveClass(lookupName, params.Env, nil, params.Writer)
					if class == nil {
						return object.FALSE
					}
					// Check if class itself matches
					if strings.EqualFold(class.Name, className) {
						return object.TRUE
					}
					// Walk parent chain
					curr := class.Parent
					for curr != nil {
						if strings.EqualFold(curr.Name, className) {
							return object.TRUE
						}
						curr = curr.Parent
					}
					// Check interfaces at each level of the class hierarchy
					curr = class
					for curr != nil {
						for _, iface := range curr.Implements {
							if eval.interfaceNameMatchesFold(iface, className) {
								return object.TRUE
							}
						}
						curr = curr.Parent
					}
					return object.FALSE
				}
			}

			return object.FALSE
		},
	}

	builtins["is_subclass_of"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)

			// Resolve the class from the first argument (instance, string, or Class object)
			var class *object.Class
			switch obj := params.Args[0].(type) {
			case *object.Instance:
				class = obj.Class
			case *object.String:
				lookup := obj.Value
				if lookup != "" && lookup[0] != '\\' {
					lookup = "\\" + lookup
				}
				c, _ := eval.resolveClass(lookup, params.Env, nil, params.Writer)
				class = c
			case *object.Class:
				class = obj
			}

			if class == nil {
				return object.FALSE
			}

			className := eval.objectToString(params.Args[1], params.Env, params.Writer)

			// Walk parent chain (is_subclass_of does NOT match the class itself, only parents)
			curr := class.Parent
			for curr != nil {
				if strings.EqualFold(curr.Name, className) {
					return object.TRUE
				}
				curr = curr.Parent
			}

			// Also check implemented interfaces at each level of the hierarchy
			curr = class
			for curr != nil {
				for _, iface := range curr.Implements {
					if eval.interfaceNameMatchesFold(iface, className) {
						return object.TRUE
					}
				}
				curr = curr.Parent
			}

			return object.FALSE
		},
	}

	builtins["is_object"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			switch params.Args[0].(type) {
			case *object.Instance, *object.Function, *object.Generator:
				return object.TRUE
			default:
				return object.FALSE
			}
		},
	}

	builtins["is_callable"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			arg := params.Args[0]
			switch arg.(type) {
			case *object.Function, *object.Builtin, *object.BoundMethod, *object.BoundStaticMethod:
				return object.TRUE
			}
			eval := params.Context.(*Evaluator)
			if s, ok := arg.(*object.String); ok {
				if _, ok := builtins[s.Value]; ok {
					return object.TRUE
				}
				if obj, ok := params.Env.Get(s.Value); ok {
					if _, ok := obj.(*object.Function); ok {
						return object.TRUE
					}
				}
				// Check 'ClassName::method' format
				if parts := strings.SplitN(s.Value, "::", 2); len(parts) == 2 {
					className := parts[0]
					if className != "" && className[0] != '\\' {
						className = "\\" + className
					}
					methodName := parts[1]
					class, _ := eval.resolveClass(className, params.Env, nil, params.Writer)
					if class != nil {
						if eval.findStaticMethod(class, methodName) != nil || eval.findMethod(class, methodName) != nil {
							return object.TRUE
						}
					}
				}
			}
			// array($obj, 'method') or array('ClassName', 'method')
			if arr, ok := arg.(*object.Array); ok && len(arr.Data.Elements) == 2 {
				methodStr, methodOk := arr.Data.Elements[1].(*object.String)
				if methodOk {
					// [$instance, 'method']
					if inst, ok := arr.Data.Elements[0].(*object.Instance); ok {
						if eval.findMethod(inst.Class, methodStr.Value) != nil {
							return object.TRUE
						}
					}
					// ['ClassName', 'method']
					if classStr, ok := arr.Data.Elements[0].(*object.String); ok {
						clsLookup := classStr.Value
						if clsLookup != "" && clsLookup[0] != '\\' {
							clsLookup = "\\" + clsLookup
						}
						class, _ := eval.resolveClass(clsLookup, params.Env, nil, params.Writer)
						if class != nil {
							if eval.findStaticMethod(class, methodStr.Value) != nil || eval.findMethod(class, methodStr.Value) != nil {
								return object.TRUE
							}
						}
					}
				}
			}
			return object.FALSE
		},
	}

	builtins["class_exists"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			className := eval.objectToString(params.Args[0], params.Env, params.Writer)
			// Check class namespace first (case-insensitive)
			obj, ok := params.Env.GetClassOrInterface(className)
			if ok {
				if _, isClass := obj.(*object.Class); isClass {
					return object.TRUE
				}
			}
			// Also try lowercase
			obj, ok = params.Env.GetClassOrInterface(strings.ToLower(className))
			if ok {
				if _, isClass := obj.(*object.Class); isClass {
					return object.TRUE
				}
			}
			// Check if autoload should be triggered (default: true)
			autoload := true
			if len(params.Args) >= 2 {
				autoload = isTruthy(params.Args[1])
			}
			if !autoload {
				return object.FALSE
			}
			// Trigger autoload - prefix with \\ to prevent namespace resolution
			// PHP's class_exists() treats string args as literal class names
			lookupName := className
			if lookupName != "" && lookupName[0] != '\\' {
				lookupName = "\\" + lookupName
			}
			resolved, _ := eval.resolveClass(lookupName, params.Env, nil, params.Writer)
			return nativeBoolToBooleanObject(resolved != nil)
		},
	}

	builtins["interface_exists"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			name := eval.objectToString(params.Args[0], params.Env, params.Writer)

			// Check if autoload should be triggered (default: true)
			autoload := true
			if len(params.Args) >= 2 {
				autoload = isTruthy(params.Args[1])
			}

			// Check class/interface namespace first
			obj, ok := params.Env.GetClassOrInterface(name)
			if ok {
				_, isIface := obj.(*object.Interface)
				return nativeBoolToBooleanObject(isIface)
			}

			// Trigger autoload via resolveClass (handles all callback types)
			if autoload {
				ifLookup := name
				if ifLookup != "" && ifLookup[0] != '\\' {
					ifLookup = "\\" + ifLookup
				}
				eval.resolveClass(ifLookup, params.Env, nil, params.Writer)
				// Check again after autoload
				obj, ok := params.Env.GetClassOrInterface(name)

				if ok {
					_, isIface := obj.(*object.Interface)
					return nativeBoolToBooleanObject(isIface)
				}
			}

			return object.FALSE
		},
	}

	builtins["trait_exists"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			name := eval.objectToString(params.Args[0], params.Env, params.Writer)
			obj, ok := params.Env.Get(name)
			if ok {
				_, ok := obj.(*object.Trait)
				return nativeBoolToBooleanObject(ok)
			}
			return object.FALSE
		},
	}

	builtins["method_exists"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			var class *object.Class
			switch obj := params.Args[0].(type) {
			case *object.Instance:
				class = obj.Class
			case *object.String:
				meL := obj.Value
				if meL != "" && meL[0] != '\\' {
					meL = "\\" + meL
				}
				c, _ := eval.resolveClass(meL, params.Env, nil, params.Writer)
				if c != nil {
					class = c
				}
			case *object.Class:
				class = obj
			}

			if class == nil {
				return object.FALSE
			}

			methodName := eval.objectToString(params.Args[1], params.Env, params.Writer)
			return nativeBoolToBooleanObject(eval.findMethod(class, methodName) != nil || eval.findStaticMethod(class, methodName) != nil)
		},
	}

	builtins["property_exists"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			var class *object.Class
			switch obj := params.Args[0].(type) {
			case *object.Instance:
				class = obj.Class
			case *object.String:
				peL := obj.Value
				if peL != "" && peL[0] != '\\' {
					peL = "\\" + peL
				}
				c, _ := eval.resolveClass(peL, params.Env, nil, params.Writer)
				if c != nil {
					class = c
				}
			case *object.Class:
				class = obj
			}

			if class == nil {
				return object.FALSE
			}

			propName := eval.objectToString(params.Args[1], params.Env, params.Writer)
			_, ok := class.Properties[propName]
			if !ok {
				_, ok = class.StaticProperties[propName]
			}
			return nativeBoolToBooleanObject(ok)
		},
	}

	builtins["function_exists"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			name := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))

			obj, ok := params.Env.Get(name)
			if ok {
				if obj.Type() == object.FUNCTION_OBJ {
					return object.TRUE
				}
			}

			// (cleaned comment)
			if _, ok := builtins[name]; ok {
				return object.TRUE
			}

			return object.FALSE
		},
	}

	builtins["get_class"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) == 0 {
				if params.Instance != nil {
					return &object.String{Value: params.Instance.Class.Name}
				}
				return object.FALSE
			}
			if instance, ok := params.Args[0].(*object.Instance); ok {
				return &object.String{Value: instance.Class.Name}
			}
			return object.FALSE
		},
	}

	builtins["get_parent_class"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			var class *object.Class
			if len(params.Args) == 0 {
				if params.Instance != nil {
					class = params.Instance.Class
				}
			} else {
				switch obj := params.Args[0].(type) {
				case *object.Instance:
					class = obj.Class
				case *object.String:
					eval := params.Context.(*Evaluator)
					gpcL := obj.Value
					if gpcL != "" && gpcL[0] != '\\' {
						gpcL = "\\" + gpcL
					}
					c, _ := eval.resolveClass(gpcL, params.Env, nil, params.Writer)
					class = c
				}
			}

			if class != nil && class.Parent != nil {
				return &object.String{Value: class.Parent.Name}
			}
			return object.FALSE
		},
	}

	builtins["class_parents"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			var class *object.Class
			switch obj := params.Args[0].(type) {
			case *object.Instance:
				class = obj.Class
			case *object.String:
				cpL := obj.Value
				if cpL != "" && cpL[0] != '\\' {
					cpL = "\\" + cpL
				}
				c, _ := eval.resolveClass(cpL, params.Env, nil, params.Writer)
				class = c
			case *object.Class:
				class = obj
			}

			if class == nil {
				return object.FALSE
			}

			res := object.NewHash()
			curr := class.Parent
			for curr != nil {
				eval.setHashValue(res, curr.Name, &object.String{Value: curr.Name})
				curr = curr.Parent
			}
			return res
		},
	}

	builtins["class_implements"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			var class *object.Class
			switch obj := params.Args[0].(type) {
			case *object.Instance:
				class = obj.Class
			case *object.String:
				ciL := obj.Value
				if ciL != "" && ciL[0] != '\\' {
					ciL = "\\" + ciL
				}
				c, _ := eval.resolveClass(ciL, params.Env, nil, params.Writer)
				class = c
			case *object.Class:
				class = obj
			}

			if class == nil {
				return object.FALSE
			}

			res := object.NewHash()
			for _, i := range class.Implements {
				eval.setHashValue(res, i.Name, &object.String{Value: i.Name})
			}
			return res
		},
	}

	builtins["class_uses"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			var class *object.Class
			switch obj := params.Args[0].(type) {
			case *object.Instance:
				class = obj.Class
			case *object.String:
				cuL := obj.Value
				if cuL != "" && cuL[0] != '\\' {
					cuL = "\\" + cuL
				}
				c, _ := eval.resolveClass(cuL, params.Env, nil, params.Writer)
				class = c
			case *object.Class:
				class = obj
			}

			if class == nil {
				return object.FALSE
			}

			res := object.NewHash()
			for _, t := range class.Traits {
				eval.setHashValue(res, t.Name, &object.String{Value: t.Name})
			}
			return res
		},
	}
}
