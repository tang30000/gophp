package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"strings"
)

// isPhpBuiltinType checks if a type name is a PHP builtin/primitive type.
// Returns true for types like int, string, float, bool, array, etc.
// Returns false for class/interface type hints.
func isPhpBuiltinType(typeName string) bool {
	switch strings.ToLower(typeName) {
	case "int", "integer", "float", "double", "string", "bool", "boolean",
		"array", "object", "callable", "iterable", "void", "null",
		"mixed", "never", "self", "parent", "static", "false", "true":
		return true
	default:
		return false
	}
}

// resolveTypeNameFQCN resolves a parameter type name to its fully-qualified
// class name using the function's definition-time namespace and use aliases.
// PHP's ReflectionNamedType::getName() always returns the FQCN.
func resolveTypeNameFQCN(typeName string, fn *object.Function) string {
	if typeName == "" || isPhpBuiltinType(typeName) {
		return typeName
	}
	// Already fully qualified
	if typeName[0] == '\\' {
		return strings.TrimLeft(typeName, "\\")
	}
	// Check use aliases
	if fn != nil && fn.Aliases != nil {
		parts := strings.Split(typeName, "\\")
		if alias, ok := fn.Aliases[parts[0]]; ok {
			alias = strings.TrimLeft(alias, "\\")
			if len(parts) > 1 {
				return alias + "\\" + strings.Join(parts[1:], "\\")
			}
			return alias
		}
		// Case-insensitive alias lookup
		lowerFirst := strings.ToLower(parts[0])
		for aliasKey, aliasVal := range fn.Aliases {
			if strings.ToLower(aliasKey) == lowerFirst {
				aliasVal = strings.TrimLeft(aliasVal, "\\")
				if len(parts) > 1 {
					return aliasVal + "\\" + strings.Join(parts[1:], "\\")
				}
				return aliasVal
			}
		}
	}
	// Prepend namespace for unqualified names
	if fn != nil && fn.Namespace != "" {
		return fn.Namespace + "\\" + typeName
	}
	return typeName
}

// registerReflectionClasses registers minimal PHP Reflection API classes.
// Only the methods used by MediaWiki are implemented.
func RegisterReflectionClasses(eval *Evaluator, env *object.Environment) {
	// --- ReflectionClassConstant ---
	reflConstClass := &object.Class{
		Name:             "ReflectionClassConstant",
		Properties:       make(map[string]object.Object),
		Methods:          make(map[string]*object.Function),
		StaticProperties: make(map[string]object.Object),
		MethodVisibility: make(map[string]int),
		PropVisibility:   make(map[string]int),
	}

	reflConstClass.Methods["getvalue"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__value"]; ok {
			return v
		}
		return object.NULL
	}, nil)

	reflConstClass.Methods["getname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__name"]; ok {
			return v
		}
		return &object.String{Value: ""}
	}, nil)

	reflConstClass.Methods["ispublic"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		// All class constants are public in our model
		return object.TRUE
	}, nil)

	env.SetClass("ReflectionClassConstant", reflConstClass)
	env.SetClass("reflectionclassconstant", reflConstClass)

	// --- ReflectionProperty ---
	reflPropClass := &object.Class{
		Name:             "ReflectionProperty",
		Properties:       make(map[string]object.Object),
		Methods:          make(map[string]*object.Function),
		StaticProperties: make(map[string]object.Object),
		MethodVisibility: make(map[string]int),
		PropVisibility:   make(map[string]int),
	}

	// Constructor: new ReflectionProperty($classOrName, $propertyName)
	reflPropClass.Methods["__construct"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 2 {
			return object.NULL
		}

		var targetClass *object.Class
		switch arg := params.Args[0].(type) {
		case *object.String:
			lookupName := arg.Value
			if lookupName != "" && lookupName[0] != '\\' {
				lookupName = "\\" + lookupName
			}
			targetClass, _ = eval.resolveClass(lookupName, params.Env, nil, params.Writer)
		case *object.Instance:
			targetClass = arg.Class
		case *object.Class:
			targetClass = arg
		}

		propName := params.Args[1].ToPHPString()

		if targetClass != nil {
			params.Instance.Properties["__class"] = targetClass

			// Find the declaring class (the closest class in hierarchy that declares it)
			declaringClassName := targetClass.Name
			current := targetClass
			for current != nil {
				_, hasInProps := current.Properties[propName]
				_, hasInStatic := current.StaticProperties[propName]
				if hasInProps || hasInStatic {
					declaringClassName = current.Name
					break // Use the closest (most specific) class
				}
				current = current.Parent
			}
			// Set public 'class' property (PHP's ReflectionProperty::$class)
			params.Instance.Properties["class"] = &object.String{Value: declaringClassName}
		}
		params.Instance.Properties["__name"] = &object.String{Value: propName}
		params.Instance.Properties["name"] = &object.String{Value: propName}
		params.Instance.Properties["__accessible"] = object.FALSE
		return object.NULL
	}, nil)

	reflPropClass.Methods["getname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__name"]; ok {
			return v
		}
		return &object.String{Value: ""}
	}, nil)

	reflPropClass.Methods["isstatic"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__isStatic"]; ok {
			return v
		}
		return object.FALSE
	}, nil)

	// setAccessible($accessible) - in PHP 8.1+ this is a no-op, but we support it
	reflPropClass.Methods["setaccessible"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		params.Instance.Properties["__accessible"] = object.TRUE
		return object.NULL
	}, nil)

	// setValue($object, $value) - sets the property value on the given object
	reflPropClass.Methods["setvalue"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 2 {
			return object.NULL
		}
		inst, ok := params.Args[0].(*object.Instance)
		if !ok {
			return object.NULL
		}
		nameObj, ok := params.Instance.Properties["__name"]
		if !ok {
			return object.NULL
		}
		propName := nameObj.ToPHPString()
		inst.Properties[propName] = params.Args[1]
		return object.NULL
	}, nil)

	// getValue($object) - gets the property value from the given object
	reflPropClass.Methods["getvalue"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.NULL
		}
		inst, ok := params.Args[0].(*object.Instance)
		if !ok {
			return object.NULL
		}
		nameObj, ok := params.Instance.Properties["__name"]
		if !ok {
			return object.NULL
		}
		propName := nameObj.ToPHPString()
		if val, ok := inst.Properties[propName]; ok {
			return val
		}
		return object.NULL
	}, nil)

	env.SetClass("ReflectionProperty", reflPropClass)
	env.SetClass("reflectionproperty", reflPropClass)

	// --- ReflectionNamedType ---
	reflNamedTypeClass := &object.Class{
		Name:             "ReflectionNamedType",
		Properties:       make(map[string]object.Object),
		Methods:          make(map[string]*object.Function),
		StaticProperties: make(map[string]object.Object),
		MethodVisibility: make(map[string]int),
		PropVisibility:   make(map[string]int),
	}

	reflNamedTypeClass.Methods["getname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__name"]; ok {
			return v
		}
		return &object.String{Value: ""}
	}, nil)

	reflNamedTypeClass.Methods["__tostring"] = reflNamedTypeClass.Methods["getname"]

	reflNamedTypeClass.Methods["allowsnull"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__allowsNull"]; ok {
			return v
		}
		return object.TRUE
	}, nil)

	reflNamedTypeClass.Methods["isbuiltin"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__isBuiltin"]; ok {
			return v
		}
		return object.TRUE
	}, nil)

	env.SetClass("ReflectionNamedType", reflNamedTypeClass)
	env.SetClass("reflectionnamedtype", reflNamedTypeClass)

	// --- ReflectionParameter ---
	reflParamClass := &object.Class{
		Name:             "ReflectionParameter",
		Properties:       make(map[string]object.Object),
		Methods:          make(map[string]*object.Function),
		StaticProperties: make(map[string]object.Object),
		MethodVisibility: make(map[string]int),
		PropVisibility:   make(map[string]int),
	}

	reflParamClass.Methods["getname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__name"]; ok {
			// PHP's ReflectionParameter::getName() returns without '$' prefix
			name := v.ToPHPString()
			if len(name) > 0 && name[0] == '$' {
				name = name[1:]
			}
			return &object.String{Value: name}
		}
		return &object.String{Value: ""}
	}, nil)

	reflParamClass.Methods["gettype"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__type"]; ok {
			return v
		}
		return object.NULL
	}, nil)

	reflParamClass.Methods["hastype"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		_, ok := params.Instance.Properties["__type"]
		return nativeBoolToBooleanObject(ok)
	}, nil)

	reflParamClass.Methods["isdefaultvalueavailable"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__hasDefault"]; ok {
			return v
		}
		return object.FALSE
	}, nil)

	reflParamClass.Methods["getdefaultvalue"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__default"]; ok {
			return v
		}
		return object.NULL
	}, nil)

	reflParamClass.Methods["isoptional"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__hasDefault"]; ok {
			return v
		}
		return object.FALSE
	}, nil)

	// getClass() - returns null for untyped params, used by Laravel Container
	reflParamClass.Methods["getclass"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		// Only typed params referencing a class have a class
		// For simple params like $name, return null
		return object.NULL
	}, nil)

	// getDeclaringClass() - returns null for closures, ReflectionClass for methods
	reflParamClass.Methods["getdeclaringclass"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.NULL
	}, nil)

	// isVariadic() - returns false (variadic not tracked yet)
	reflParamClass.Methods["isvariadic"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.FALSE
	}, nil)

	env.SetClass("ReflectionParameter", reflParamClass)
	env.SetClass("reflectionparameter", reflParamClass)

	// --- ReflectionMethod ---
	reflMethodClass := &object.Class{
		Name:             "ReflectionMethod",
		Properties:       make(map[string]object.Object),
		Methods:          make(map[string]*object.Function),
		StaticProperties: make(map[string]object.Object),
		MethodVisibility: make(map[string]int),
		PropVisibility:   make(map[string]int),
	}

	// Constructor: new ReflectionMethod($objectOrClass, $methodName)
	reflMethodClass.Methods["__construct"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 2 {
			return object.NULL
		}

		var targetClass *object.Class
		var targetInterface *object.Interface
		switch arg := params.Args[0].(type) {
		case *object.String:
			lookupName := arg.Value
			if lookupName != "" && lookupName[0] != '\\' {
				lookupName = "\\" + lookupName
			}
			targetClass, _ = eval.resolveClass(lookupName, params.Env, nil, params.Writer)
			// If not found as a class, try as an interface
			if targetClass == nil {
				if obj, ok := params.Env.GetClassOrInterface(lookupName); ok {
					if iface, ok := obj.(*object.Interface); ok {
						targetInterface = iface
					}
				}
				// Also try without leading backslash
				if targetInterface == nil {
					stripped := strings.TrimLeft(lookupName, "\\")
					if obj, ok := params.Env.GetClassOrInterface(stripped); ok {
						if iface, ok := obj.(*object.Interface); ok {
							targetInterface = iface
						}
					}
				}
			}
		case *object.Instance:
			targetClass = arg.Class
		case *object.Class:
			targetClass = arg
		}

		methodName := params.Args[1].ToPHPString()
		methodNameLower := strings.ToLower(methodName)

		if targetClass != nil {
			params.Instance.Properties["__class"] = targetClass
			params.Instance.Properties["__methodName"] = &object.String{Value: methodName}

			// Look up the method and store its function object
			if fn, ok := targetClass.Methods[methodNameLower]; ok {
				params.Instance.Properties["__function"] = fn
			} else if fn, ok := targetClass.StaticMethods[methodNameLower]; ok {
				params.Instance.Properties["__function"] = fn
			}

			// Store visibility
			if vis, ok := targetClass.MethodVisibility[methodNameLower]; ok {
				params.Instance.Properties["__visibility"] = object.CachedInteger(int64(vis))
			} else {
				params.Instance.Properties["__visibility"] = object.CachedInteger(0) // public
			}
		} else if targetInterface != nil {
			// Interface methods: store interface info and create stub parameters
			params.Instance.Properties["__methodName"] = &object.String{Value: methodName}
			params.Instance.Properties["__visibility"] = object.CachedInteger(0) // all interface methods are public

			// Store a marker for getParameters to create stub params
			if sig, ok := targetInterface.Methods[methodNameLower]; ok {
				params.Instance.Properties["__interfaceParamCount"] = object.CachedInteger(int64(sig.ParamCount))
			}
		}
		return object.NULL
	}, nil)

	// isPublic()
	reflMethodClass.Methods["ispublic"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if vis, ok := params.Instance.Properties["__visibility"]; ok {
			if intVal, ok := vis.(*object.Integer); ok {
				return nativeBoolToBooleanObject(intVal.Value == int64(object.VISIBILITY_PUBLIC))
			}
		}
		return object.TRUE
	}, nil)

	// isProtected()
	reflMethodClass.Methods["isprotected"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if vis, ok := params.Instance.Properties["__visibility"]; ok {
			if intVal, ok := vis.(*object.Integer); ok {
				return nativeBoolToBooleanObject(intVal.Value == int64(object.VISIBILITY_PROTECTED))
			}
		}
		return object.FALSE
	}, nil)

	// isPrivate()
	reflMethodClass.Methods["isprivate"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if vis, ok := params.Instance.Properties["__visibility"]; ok {
			if intVal, ok := vis.(*object.Integer); ok {
				return nativeBoolToBooleanObject(intVal.Value == int64(object.VISIBILITY_PRIVATE))
			}
		}
		return object.FALSE
	}, nil)

	// isStatic()
	reflMethodClass.Methods["isstatic"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		nameObj, ok := params.Instance.Properties["__methodName"]
		if !ok {
			return object.FALSE
		}
		methodNameLower := strings.ToLower(nameObj.ToPHPString())
		if class.StaticMethods != nil {
			if _, ok := class.StaticMethods[methodNameLower]; ok {
				return object.TRUE
			}
		}
		return object.FALSE
	}, nil)

	// getName()
	reflMethodClass.Methods["getname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__methodName"]; ok {
			return v
		}
		return &object.String{Value: ""}
	}, nil)

	// getParameters() - returns array of ReflectionParameter objects
	reflMethodClass.Methods["getparameters"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		result := &object.Array{Data: &object.ArrayData{RefCount: 1}}

		fnObj, ok := params.Instance.Properties["__function"]
		if !ok {
			// Fallback for interface methods: create stub params based on param count
			if paramCountObj, found := params.Instance.Properties["__interfaceParamCount"]; found {
				if countInt, ok := paramCountObj.(*object.Integer); ok {
					for i := int64(0); i < countInt.Value; i++ {
						paramInst := &object.Instance{
							Class:      reflParamClass,
							Properties: make(map[string]object.Object),
							RefCount:   1,
						}
						paramInst.Properties["__name"] = &object.String{Value: fmt.Sprintf("param%d", i)}
						paramInst.Properties["name"] = &object.String{Value: fmt.Sprintf("param%d", i)}
						// Interface methods don't have type hint info in our FunctionSignature
						// hasType() will return false
						result.Data.Elements = append(result.Data.Elements, paramInst)
					}
				}
			}
			return result
		}
		fn, ok := fnObj.(*object.Function)
		if !ok {
			return result
		}

		if fn.Parameters == nil {
			return result
		}

		for _, p := range fn.Parameters {
			paramInst := &object.Instance{
				Class:      reflParamClass,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
			paramInst.Properties["__name"] = &object.String{Value: p.Name.Value}
			// Set public 'name' property (without $ prefix, matching PHP's ReflectionParameter::$name)
			paramName := p.Name.Value
			if len(paramName) > 0 && paramName[0] == '$' {
				paramName = paramName[1:]
			}
			paramInst.Properties["name"] = &object.String{Value: paramName}

			// Type hint
			if p.Type != nil {
				resolvedType := resolveTypeNameFQCN(p.Type.Value, fn)
				typeInst := &object.Instance{
					Class:      reflNamedTypeClass,
					Properties: make(map[string]object.Object),
					RefCount:   1,
				}
				typeInst.Properties["__name"] = &object.String{Value: resolvedType}
				typeInst.Properties["__isBuiltin"] = nativeBoolToBooleanObject(isPhpBuiltinType(p.Type.Value))
				paramInst.Properties["__type"] = typeInst
			}

			// Default value
			if p.Default != nil {
				paramInst.Properties["__hasDefault"] = object.TRUE
				defaultVal := eval.Eval(p.Default, params.Env, params.Writer)
				if defaultVal != nil {
					paramInst.Properties["__default"] = defaultVal
				} else {
					paramInst.Properties["__default"] = object.NULL
				}
			} else {
				paramInst.Properties["__hasDefault"] = object.FALSE
			}

			result.Data.Elements = append(result.Data.Elements, paramInst)
		}
		return result
	}, nil)

	// setAccessible($accessible) - no-op in GoPHP (we don't enforce visibility via Reflection)
	reflMethodClass.Methods["setaccessible"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.NULL
	}, nil)

	// invoke($object, ...$args) - call the reflected method on the given object
	reflMethodClass.Methods["invoke"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.NULL
		}
		classObj, _ := params.Instance.Properties["__class"]
		nameObj, nameOk := params.Instance.Properties["__methodName"]
		if !nameOk {
			return object.NULL
		}
		methodName := nameObj.ToPHPString()

		// First arg is the object to invoke on (null for static methods)
		obj := params.Args[0]
		var methodArgs []object.Object
		if len(params.Args) > 1 {
			methodArgs = params.Args[1:]
		}

		// Try to invoke as an instance method
		if inst, ok := obj.(*object.Instance); ok {
			if method := eval.findMethod(inst.Class, methodName); method != nil {
				bound := &object.BoundMethod{Instance: inst, Function: method}
				return eval.applyFunction(nil, bound, methodArgs, params.Env, params.Writer)
			}
		}
		// Try as static method call
		if classObj != nil {
			if class, ok := classObj.(*object.Class); ok {
				methodNameLower := strings.ToLower(methodName)
				if fn, ok := class.StaticMethods[methodNameLower]; ok {
					return eval.applyFunction(nil, fn, methodArgs, params.Env, params.Writer)
				}
				if fn, ok := class.Methods[methodNameLower]; ok {
					return eval.applyFunction(nil, fn, methodArgs, params.Env, params.Writer)
				}
			}
		}
		return object.NULL
	}, nil)

	// hasReturnType() - returns true if the method has a return type declaration
	reflMethodClass.Methods["hasreturntype"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		fnObj, ok := params.Instance.Properties["__function"]
		if !ok {
			return object.FALSE
		}
		fn, ok := fnObj.(*object.Function)
		if !ok {
			return object.FALSE
		}
		return nativeBoolToBooleanObject(fn.ReturnType != "")
	}, nil)

	// getReturnType() - returns a ReflectionNamedType instance or null
	reflMethodClass.Methods["getreturntype"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		fnObj, ok := params.Instance.Properties["__function"]
		if !ok {
			return object.NULL
		}
		fn, ok := fnObj.(*object.Function)
		if !ok || fn.ReturnType == "" {
			return object.NULL
		}
		typeInst := &object.Instance{
			Class:      reflNamedTypeClass,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		typeInst.Properties["__name"] = &object.String{Value: fn.ReturnType}
		typeInst.Properties["__isBuiltin"] = nativeBoolToBooleanObject(isPhpBuiltinType(fn.ReturnType))
		return typeInst
	}, nil)

	env.SetClass("ReflectionMethod", reflMethodClass)
	env.SetClass("reflectionmethod", reflMethodClass)

	// --- ReflectionClass ---
	reflClass := &object.Class{
		Name:             "ReflectionClass",
		Properties:       make(map[string]object.Object),
		Methods:          make(map[string]*object.Function),
		StaticProperties: make(map[string]object.Object),
		MethodVisibility: make(map[string]int),
		PropVisibility:   make(map[string]int),
	}

	// Constructor: new ReflectionClass('ClassName') or new ReflectionClass($object)
	reflClass.Methods["__construct"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.NULL
		}

		var targetClass *object.Class
		switch arg := params.Args[0].(type) {
		case *object.String:
			lookupName := arg.Value
			if lookupName != "" && lookupName[0] != '\\' {
				lookupName = "\\" + lookupName
			}
			targetClass, _ = eval.resolveClass(lookupName, params.Env, nil, params.Writer)
		case *object.Instance:
			targetClass = arg.Class
		case *object.Class:
			targetClass = arg
		}

		if targetClass != nil {
			params.Instance.Properties["__class"] = targetClass
		}
		return object.NULL
	}, nil)

	// hasConstant($name)
	reflClass.Methods["hasconstant"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		name := params.Args[0].ToPHPString()
		_, _, found := eval.findConstant(class, name)
		return nativeBoolToBooleanObject(found)
	}, nil)

	// getConstant($name)
	reflClass.Methods["getconstant"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		name := params.Args[0].ToPHPString()
		val, _, found := eval.findConstant(class, name)
		if !found {
			return object.FALSE
		}
		return val
	}, nil)

	// getReflectionConstants() - returns array of ReflectionClassConstant objects
	reflClass.Methods["getreflectionconstants"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return &object.Array{Data: &object.ArrayData{RefCount: 1}}
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return &object.Array{Data: &object.ArrayData{RefCount: 1}}
		}

		result := &object.Array{Data: &object.ArrayData{RefCount: 1}}
		if class.Constants != nil {
			for name, val := range class.Constants {
				constInst := &object.Instance{
					Class:      reflConstClass,
					Properties: make(map[string]object.Object),
					RefCount:   1,
				}
				constInst.Properties["__name"] = &object.String{Value: name}
				constInst.Properties["__value"] = val
				result.Data.Elements = append(result.Data.Elements, constInst)
			}
		}
		return result
	}, nil)

	// getProperties() - returns array of ReflectionProperty objects
	reflClass.Methods["getproperties"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return &object.Array{Data: &object.ArrayData{RefCount: 1}}
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return &object.Array{Data: &object.ArrayData{RefCount: 1}}
		}

		result := &object.Array{Data: &object.ArrayData{RefCount: 1}}
		// Regular properties
		if class.Properties != nil {
			for name := range class.Properties {
				propInst := &object.Instance{
					Class:      reflPropClass,
					Properties: make(map[string]object.Object),
					RefCount:   1,
				}
				propInst.Properties["__name"] = &object.String{Value: name}
				propInst.Properties["__isStatic"] = object.FALSE
				result.Data.Elements = append(result.Data.Elements, propInst)
			}
		}
		// Static properties
		if class.StaticProperties != nil {
			for name := range class.StaticProperties {
				propInst := &object.Instance{
					Class:      reflPropClass,
					Properties: make(map[string]object.Object),
					RefCount:   1,
				}
				propInst.Properties["__name"] = &object.String{Value: name}
				propInst.Properties["__isStatic"] = object.TRUE
				result.Data.Elements = append(result.Data.Elements, propInst)
			}
		}
		return result
	}, nil)

	// implementsInterface($interfaceName) - checks if class implements the given interface
	reflClass.Methods["implementsinterface"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		ifaceName := params.Args[0].ToPHPString()
		ifaceNameLower := strings.ToLower(ifaceName)
		// Strip leading backslash for comparison
		if len(ifaceNameLower) > 0 && ifaceNameLower[0] == '\\' {
			ifaceNameLower = ifaceNameLower[1:]
		}

		// Check all implemented interfaces (walk up class hierarchy)
		current := class
		for current != nil {
			for _, iface := range current.Implements {
				checkName := strings.ToLower(iface.Name)
				if len(checkName) > 0 && checkName[0] == '\\' {
					checkName = checkName[1:]
				}
				if checkName == ifaceNameLower {
					return object.TRUE
				}
				// Also check just the short name (last segment after \)
				parts := strings.Split(checkName, "\\")
				if parts[len(parts)-1] == ifaceNameLower || parts[len(parts)-1] == strings.ToLower(ifaceName) {
					return object.TRUE
				}
			}
			current = current.Parent
		}
		return object.FALSE
	}, nil)

	// getName() - returns class name
	reflClass.Methods["getname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return &object.String{Value: ""}
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return &object.String{Value: ""}
		}
		return &object.String{Value: class.Name}
	}, nil)

	// getMethod($name) - returns a ReflectionMethod for the named method
	reflClass.Methods["getmethod"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.NULL
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.NULL
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.NULL
		}
		methodName := params.Args[0].ToPHPString()
		methodNameLower := strings.ToLower(methodName)

		methInst := &object.Instance{
			Class:      reflMethodClass,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		methInst.Properties["__class"] = class
		methInst.Properties["__methodName"] = &object.String{Value: methodName}

		// Look up method (check instance methods, static methods, and parent classes)
		if fn := eval.findMethod(class, methodName); fn != nil {
			methInst.Properties["__function"] = fn
		} else if fn, ok2 := class.StaticMethods[methodNameLower]; ok2 {
			methInst.Properties["__function"] = fn
		}

		// Store visibility
		if vis, ok2 := class.MethodVisibility[methodNameLower]; ok2 {
			methInst.Properties["__visibility"] = object.CachedInteger(int64(vis))
		} else {
			methInst.Properties["__visibility"] = object.CachedInteger(0) // public
		}
		return methInst
	}, nil)

	// getMethods(?$filter) - returns array of ReflectionMethod objects for all methods
	reflClass.Methods["getmethods"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.NewArray(nil)
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.NewArray(nil)
		}
		result := object.NewArray(nil)
		addMethod := func(name string, fn *object.Function, isStatic bool) {
			methInst := &object.Instance{
				Class:      reflMethodClass,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
			methInst.Properties["__class"] = class
			methInst.Properties["__methodName"] = &object.String{Value: name}
			methInst.Properties["__function"] = fn
			if vis, ok2 := class.MethodVisibility[strings.ToLower(name)]; ok2 {
				methInst.Properties["__visibility"] = object.CachedInteger(int64(vis))
			} else {
				methInst.Properties["__visibility"] = object.CachedInteger(0)
			}
			result.Data.Elements = append(result.Data.Elements, methInst)
		}
		for name, fn := range class.Methods {
			addMethod(name, fn, false)
		}
		for name, fn := range class.StaticMethods {
			addMethod(name, fn, true)
		}
		return result
	}, nil)

	// hasMethod($name) - checks if class has a method
	reflClass.Methods["hasmethod"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		methodName := params.Args[0].ToPHPString()
		if eval.findMethod(class, methodName) != nil {
			return object.TRUE
		}
		if _, ok2 := class.StaticMethods[strings.ToLower(methodName)]; ok2 {
			return object.TRUE
		}
		return object.FALSE
	}, nil)

	// newInstanceArgs($args) - create new instance with args array
	reflClass.Methods["newinstanceargs"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.NULL
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.NULL
		}
		var args []object.Object
		if len(params.Args) > 0 {
			switch a := params.Args[0].(type) {
			case *object.Array:
				args = a.Data.Elements
			case *object.Hash:
				for _, k := range a.Data.Keys {
					args = append(args, a.Data.Pairs[k].Value)
				}
			}
		}
		inst := &object.Instance{
			Class:      class,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		// Copy class default properties (walk parent chain)
		// Must deep-copy arrays/hashes so each instance gets its own
		// independent copy (prevents shared mutation across instances).
		var copyProps func(c *object.Class)
		copyProps = func(c *object.Class) {
			if c == nil {
				return
			}
			copyProps(c.Parent)
			for k, v := range c.Properties {
				inst.Properties[k] = cloneArrayValue(v)
			}
		}
		copyProps(class)
		if ctor := eval.findMethod(class, "__construct"); ctor != nil {
			bound := &object.BoundMethod{Instance: inst, Function: ctor}
			eval.applyFunction(nil, bound, args, params.Env, params.Writer)
		}
		return inst
	}, nil)

	// isInstantiable() - returns true if the class can be instantiated
	reflClass.Methods["isinstantiable"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		// Interfaces are not instantiable
		if _, isIface := params.Instance.Properties["__interface"]; isIface {
			return object.FALSE
		}
		// Abstract classes are not instantiable
		if class.IsAbstract {
			return object.FALSE
		}
		// Closure and Generator cannot be directly instantiated in PHP
		switch strings.ToLower(class.Name) {
		case "closure", "generator":
			return object.FALSE
		}
		return object.TRUE
	}, nil)

	// isAbstract() - returns true if the class is abstract
	reflClass.Methods["isabstract"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		return nativeBoolToBooleanObject(class.IsAbstract)
	}, nil)

	// isInterface() - returns true if this is an interface (always false for object.Class)
	reflClass.Methods["isinterface"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		// object.Class represents user-defined classes; interfaces are object.Interface.
		// Check if the ReflectionClass wraps an interface (stored in __interface)
		if _, ok := params.Instance.Properties["__interface"]; ok {
			return object.TRUE
		}
		return object.FALSE
	}, nil)

	// isFinal() - returns true if the class is final
	reflClass.Methods["isfinal"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		return nativeBoolToBooleanObject(class.IsFinal)
	}, nil)

	// isEnum() - returns false (GoPHP doesn't support PHP 8.1 enums)
	reflClass.Methods["isenum"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.FALSE
	}, nil)

	// isTrait() - returns false (GoPHP doesn't support traits natively)
	reflClass.Methods["istrait"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.FALSE
	}, nil)

	// isAnonymous() - returns false (anonymous classes not fully supported)
	reflClass.Methods["isanonymous"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.FALSE
	}, nil)

	// isInternal() - returns false (all GoPHP user-space classes are user-defined)
	reflClass.Methods["isinternal"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.FALSE
	}, nil)

	// isUserDefined() - returns true
	reflClass.Methods["isuserdefined"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.TRUE
	}, nil)

	// isCloneable() - returns true if the class can be cloned (no __clone restrictions)
	reflClass.Methods["iscloneable"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		if class.IsAbstract {
			return object.FALSE
		}
		return object.TRUE
	}, nil)

	// getConstructor() - returns a ReflectionMethod for the constructor, or null if there's none
	reflClass.Methods["getconstructor"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.NULL
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.NULL
		}
		ctor := eval.findMethod(class, "__construct")
		if ctor == nil {
			return object.NULL
		}
		methInst := &object.Instance{
			Class:      reflMethodClass,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		methInst.Properties["__class"] = class
		methInst.Properties["__methodName"] = &object.String{Value: "__construct"}
		methInst.Properties["__function"] = ctor
		return methInst
	}, nil)

	// getParentClass() - returns a ReflectionClass for the parent, or false if none
	reflClass.Methods["getparentclass"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		if class.Parent == nil {
			return object.FALSE
		}
		parentInst := &object.Instance{
			Class:      reflClass,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		parentInst.Properties["__class"] = class.Parent
		return parentInst
	}, nil)

	// getInterfaces() - returns associative array of interface name => ReflectionClass
	reflClass.Methods["getinterfaces"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		result := object.NewHash()
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return result
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return result
		}
		for _, iface := range class.Implements {
			ifaceInst := &object.Instance{
				Class:      reflClass,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
			ifaceInst.Properties["__interface"] = iface
			k := &object.String{Value: iface.Name}
			hKey := k.HashKey()
			result.Data.Keys = append(result.Data.Keys, hKey)
			result.Data.Pairs[hKey] = object.HashPair{Key: k, Value: ifaceInst}
		}
		return result
	}, nil)

	// getInterfaceNames() - returns array of interface names
	reflClass.Methods["getinterfacenames"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		result := object.NewArray(nil)
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return result
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return result
		}
		for _, iface := range class.Implements {
			result.Data.Elements = append(result.Data.Elements, &object.String{Value: iface.Name})
		}
		return result
	}, nil)

	// getShortName() - returns the class name without namespace
	reflClass.Methods["getshortname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return &object.String{Value: ""}
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return &object.String{Value: ""}
		}
		name := class.Name
		if idx := strings.LastIndex(name, "\\"); idx >= 0 {
			name = name[idx+1:]
		}
		return &object.String{Value: name}
	}, nil)

	// getNamespaceName() - returns the namespace of the class
	reflClass.Methods["getnamespacename"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return &object.String{Value: ""}
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return &object.String{Value: ""}
		}
		name := class.Name
		if idx := strings.LastIndex(name, "\\"); idx >= 0 {
			return &object.String{Value: name[:idx]}
		}
		return &object.String{Value: ""}
	}, nil)

	// inNamespace() - returns true if the class is in a namespace
	reflClass.Methods["innamespace"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		return nativeBoolToBooleanObject(strings.Contains(class.Name, "\\"))
	}, nil)

	// newInstance(...$args) - create a new instance
	reflClass.Methods["newinstance"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.NULL
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.NULL
		}
		inst := &object.Instance{
			Class:      class,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		// Copy class default properties (walk parent chain)
		var copyProps func(c *object.Class)
		copyProps = func(c *object.Class) {
			if c == nil {
				return
			}
			copyProps(c.Parent)
			for k, v := range c.Properties {
				inst.Properties[k] = v
			}
		}
		copyProps(class)
		if ctor := eval.findMethod(class, "__construct"); ctor != nil {
			bound := &object.BoundMethod{Instance: inst, Function: ctor}
			eval.applyFunction(nil, bound, params.Args, params.Env, params.Writer)
		}
		return inst
	}, nil)

	// newInstanceWithoutConstructor() - create a new instance without calling constructor
	reflClass.Methods["newinstancewithoutconstructor"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.NULL
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.NULL
		}
		inst := &object.Instance{
			Class:      class,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		// Copy class default properties (walk parent chain)
		var copyProps func(c *object.Class)
		copyProps = func(c *object.Class) {
			if c == nil {
				return
			}
			copyProps(c.Parent)
			for k, v := range c.Properties {
				inst.Properties[k] = v
			}
		}
		copyProps(class)
		return inst
	}, nil)

	// getProperty($name) - returns a ReflectionProperty
	reflClass.Methods["getproperty"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.NULL
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.NULL
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.NULL
		}
		propName := params.Args[0].ToPHPString()

		// Build a ReflectionProperty instance
		rpClass := &object.Class{
			Name:             "ReflectionProperty",
			Methods:          make(map[string]*object.Function),
			MethodVisibility: make(map[string]int),
			Properties:       make(map[string]object.Object),
			PropVisibility:   make(map[string]int),
			Constants:        make(map[string]object.Object),
			StaticProperties: make(map[string]object.Object),
			StaticMethods:    make(map[string]*object.Function),
			MethodOrigNames:  make(map[string]string),
		}
		rpInst := &object.Instance{
			Class:      rpClass,
			Properties: make(map[string]object.Object),
			RefCount:   1,
		}
		rpInst.Properties["__propName"] = &object.String{Value: propName}
		rpInst.Properties["__class"] = class
		rpInst.Properties["name"] = &object.String{Value: propName}
		rpInst.Properties["class"] = &object.String{Value: class.Name}

		// setAccessible($flag) - no-op in our implementation (always accessible)
		rpClass.Methods["setaccessible"] = object.NewBuiltinMethod(func(p object.BuiltinParams) object.Object {
			return object.NULL
		}, nil)

		// isInitialized($instance) - checks if the property exists on the instance
		rpClass.Methods["isinitialized"] = object.NewBuiltinMethod(func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 1 {
				return object.FALSE
			}
			inst, ok := p.Args[0].(*object.Instance)
			if !ok {
				return object.FALSE
			}
			pn := p.Instance.Properties["__propName"].ToPHPString()
			_, exists := inst.Properties[pn]
			return nativeBoolToBooleanObject(exists)
		}, nil)

		// getValue($instance) - gets the property value from the instance
		rpClass.Methods["getvalue"] = object.NewBuiltinMethod(func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 1 {
				return object.NULL
			}
			inst, ok := p.Args[0].(*object.Instance)
			if !ok {
				return object.NULL
			}
			pn := p.Instance.Properties["__propName"].ToPHPString()
			if val, exists := inst.Properties[pn]; exists {
				return object.Decell(val)
			}
			return object.NULL
		}, nil)

		// setValue($instance, $value) - sets the property value on the instance
		rpClass.Methods["setvalue"] = object.NewBuiltinMethod(func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 2 {
				return object.NULL
			}
			inst, ok := p.Args[0].(*object.Instance)
			if !ok {
				return object.NULL
			}
			pn := p.Instance.Properties["__propName"].ToPHPString()
			inst.Properties[pn] = p.Args[1]
			return object.NULL
		}, nil)

		// getName() - returns the property name
		rpClass.Methods["getname"] = object.NewBuiltinMethod(func(p object.BuiltinParams) object.Object {
			pn := p.Instance.Properties["__propName"].ToPHPString()
			return &object.String{Value: pn}
		}, nil)

		return rpInst
	}, nil)

	// hasProperty($name) - checks if the class has a property
	reflClass.Methods["hasproperty"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		propName := params.Args[0].ToPHPString()
		_, hasProp := class.Properties[propName]
		_, hasStatic := class.StaticProperties[propName]
		return nativeBoolToBooleanObject(hasProp || hasStatic)
	}, nil)

	// getProperties() - returns array of ReflectionProperty objects (stub)
	reflClass.Methods["getproperties"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.NewArray(nil)
	}, nil)

	// getConstants() - returns associative array of constants
	reflClass.Methods["getconstants"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		result := object.NewHash()
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return result
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return result
		}
		for name, val := range class.Constants {
			k := &object.String{Value: name}
			hKey := k.HashKey()
			result.Data.Keys = append(result.Data.Keys, hKey)
			result.Data.Pairs[hKey] = object.HashPair{Key: k, Value: val}
		}
		return result
	}, nil)

	// getConstant($name) - returns the value of a constant
	reflClass.Methods["getconstant"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		name := params.Args[0].ToPHPString()
		if val, ok2 := class.Constants[name]; ok2 {
			return val
		}
		return object.FALSE
	}, nil)

	// hasConstant($name) - checks if a constant exists
	reflClass.Methods["hasconstant"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		name := params.Args[0].ToPHPString()
		_, ok2 := class.Constants[name]
		return nativeBoolToBooleanObject(ok2)
	}, nil)

	// getAttributes() - returns empty array (PHP 8.0 attributes not supported)
	reflClass.Methods["getattributes"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		return object.NewArray(nil)
	}, nil)

	// implementsInterface($interfaceName) - checks if class implements an interface
	reflClass.Methods["implementsinterface"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		var ifaceName string
		switch arg := params.Args[0].(type) {
		case *object.String:
			ifaceName = arg.Value
		case *object.Instance:
			if nameObj, ok2 := arg.Properties["__class"]; ok2 {
				if cls, ok3 := nameObj.(*object.Class); ok3 {
					ifaceName = cls.Name
				}
			}
		default:
			return object.FALSE
		}
		ifaceNameLower := strings.ToLower(ifaceName)
		curr := class
		for curr != nil {
			for _, iface := range curr.Implements {
				if strings.ToLower(iface.Name) == ifaceNameLower {
					return object.TRUE
				}
			}
			curr = curr.Parent
		}
		return object.FALSE
	}, nil)

	// isSubclassOf($className) - checks if class is subclass of given class
	reflClass.Methods["issubclassof"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.FALSE
		}
		classObj, ok := params.Instance.Properties["__class"]
		if !ok {
			return object.FALSE
		}
		class, ok := classObj.(*object.Class)
		if !ok {
			return object.FALSE
		}
		var targetName string
		switch arg := params.Args[0].(type) {
		case *object.String:
			targetName = arg.Value
		case *object.Instance:
			if nameObj, ok2 := arg.Properties["__class"]; ok2 {
				if cls, ok3 := nameObj.(*object.Class); ok3 {
					targetName = cls.Name
				}
			}
		default:
			return object.FALSE
		}
		targetNameLower := strings.ToLower(targetName)
		curr := class.Parent
		for curr != nil {
			if strings.ToLower(curr.Name) == targetNameLower {
				return object.TRUE
			}
			curr = curr.Parent
		}
		return object.FALSE
	}, nil)

	env.SetClass("ReflectionClass", reflClass)

	env.SetClass("reflectionclass", reflClass)

	// --- ReflectionFunction ---
	reflFuncClass := &object.Class{
		Name:             "ReflectionFunction",
		Properties:       make(map[string]object.Object),
		Methods:          make(map[string]*object.Function),
		StaticProperties: make(map[string]object.Object),
		MethodVisibility: make(map[string]int),
		PropVisibility:   make(map[string]int),
	}

	// Constructor: new ReflectionFunction($closure) or new ReflectionFunction('funcName')
	reflFuncClass.Methods["__construct"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if len(params.Args) < 1 {
			return object.NULL
		}
		switch arg := params.Args[0].(type) {
		case *object.Function:
			params.Instance.Properties["__function"] = arg
		case *object.String:
			// Built-in function name: try to look up
			fnName := arg.Value
			params.Instance.Properties["__name"] = arg
			_ = fnName // We don't need to resolve built-ins for parameter inspection
		}
		return object.NULL
	}, nil)

	// getParameters() - returns array of ReflectionParameter objects
	reflFuncClass.Methods["getparameters"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		result := &object.Array{Data: &object.ArrayData{RefCount: 1}}
		fnObj, ok := params.Instance.Properties["__function"]
		if !ok {
			return result
		}
		fn, ok := fnObj.(*object.Function)
		if !ok || fn.Parameters == nil {
			return result
		}
		for _, p := range fn.Parameters {
			paramInst := &object.Instance{
				Class:      reflParamClass,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
			paramInst.Properties["__name"] = &object.String{Value: p.Name.Value}
			if p.Type != nil {
				resolvedType := resolveTypeNameFQCN(p.Type.Value, fn)
				typeInst := &object.Instance{
					Class:      reflNamedTypeClass,
					Properties: make(map[string]object.Object),
					RefCount:   1,
				}
				typeInst.Properties["__name"] = &object.String{Value: resolvedType}
				typeInst.Properties["__isBuiltin"] = nativeBoolToBooleanObject(isPhpBuiltinType(p.Type.Value))
				paramInst.Properties["__type"] = typeInst
			}
			if p.Default != nil {
				paramInst.Properties["__hasDefault"] = object.TRUE
				defaultVal := eval.Eval(p.Default, params.Env, params.Writer)
				if defaultVal != nil {
					paramInst.Properties["__default"] = defaultVal
				} else {
					paramInst.Properties["__default"] = object.NULL
				}
			} else {
				paramInst.Properties["__hasDefault"] = object.FALSE
			}
			result.Data.Elements = append(result.Data.Elements, paramInst)
		}
		return result
	}, nil)

	// getNumberOfParameters()
	reflFuncClass.Methods["getnumberofparameters"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		fnObj, ok := params.Instance.Properties["__function"]
		if !ok {
			return object.CachedInteger(0)
		}
		fn, ok := fnObj.(*object.Function)
		if !ok || fn.Parameters == nil {
			return object.CachedInteger(0)
		}
		return object.CachedInteger(int64(len(fn.Parameters)))
	}, nil)

	// getNumberOfRequiredParameters()
	reflFuncClass.Methods["getnumberofrequiredparameters"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		fnObj, ok := params.Instance.Properties["__function"]
		if !ok {
			return object.CachedInteger(0)
		}
		fn, ok := fnObj.(*object.Function)
		if !ok || fn.Parameters == nil {
			return object.CachedInteger(0)
		}
		count := 0
		for _, p := range fn.Parameters {
			if p.Default == nil && !p.IsVariadic {
				count++
			}
		}
		return object.CachedInteger(int64(count))
	}, nil)

	// getName()
	reflFuncClass.Methods["getname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		if v, ok := params.Instance.Properties["__name"]; ok {
			return v
		}
		return &object.String{Value: "{closure}"}
	}, nil)

	env.SetClass("ReflectionFunction", reflFuncClass)
	env.SetClass("reflectionfunction", reflFuncClass)

	// Also register ReflectionFunctionAbstract as alias (parent class of ReflectionFunction)
	env.SetClass("ReflectionFunctionAbstract", reflFuncClass)
	env.SetClass("reflectionfunctionabstract", reflFuncClass)

	_ = strings.ToLower // prevent unused import
}
