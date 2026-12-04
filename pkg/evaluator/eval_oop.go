package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/token"
	"io"
	"os"
	"strings"
)

func (e *Evaluator) evalClassStatement(cs *ast.ClassStatement, env *object.Environment) object.Object {
	name := cs.Name.Value
	if env.Namespace != "" {
		name = env.Namespace + "\\" + name
	}

	class := &object.Class{
		Name:             name,
		Methods:          make(map[string]*object.Function),
		Properties:       make(map[string]object.Object),
		StaticProperties: make(map[string]object.Object),
		StaticMethods:    make(map[string]*object.Function),
		MethodOrigNames:  make(map[string]string),
	}

	if cs.Parent != nil {
		// Resolve parent name to FQCN (add namespace prefix if applicable)
		parentFQCN := e.resolveClassName(cs.Parent.Value, env)
		parentName := strings.ToLower(parentFQCN)
		parentObj, found := env.GetRoot().GetClassOrInterface(parentName)
		if !found || parentObj == object.NULL {
			// Try autoloading the parent class
			resolvedClass, _ := e.resolveClass(cs.Parent.Value, env, cs.Parent, io.Discard)
			if resolvedClass != nil {
				parentObj = resolvedClass
				found = true
			}
		}
		if !found || parentObj == object.NULL {
			return e.newError(cs.Parent, "Class '%s' not found in source", parentFQCN)
		}

		parent, ok := parentObj.(*object.Class)
		if !ok {
			return e.newError(cs.Parent, "Interface '%s' cannot be used as a parent class", cs.Parent.Value)
		}
		class.Parent = parent

		// NEW: Check if parent is final
		if parent.IsFinal {
			return e.newError(cs.Name, "Class %s may not inherit from final class %s", class.Name, parent.Name)
		}
	}

	// Resolve interfaces
	for _, ident := range cs.Implements {
		obj := e.evalIdentifier(ident, env)
		if isError(obj) {
			return obj
		}
		if obj == object.NULL {
			// Try autoloading the interface
			ifaceName := e.resolveClassName(ident.Value, env)
			ifaceNameLower := strings.ToLower(ifaceName)
			resolvedClass, _ := e.resolveClass(ident.Value, env, ident, io.Discard)
			if resolvedClass != nil {
				obj = resolvedClass
			} else {
				// resolveClass may have loaded an interface (returns nil,nil for interfaces)
				// Check the class/interface store directly
				if ifaceObj, found := env.GetRoot().GetClassOrInterface(ifaceNameLower); found {
					obj = ifaceObj
				}
			}
		}
		if obj == object.NULL {
			// (PHP would error, but for compatibility with WordPress we be lenient)
			continue
		}
		inter, ok := obj.(*object.Interface)
		if !ok {
			continue
		}
		class.Implements = append(class.Implements, inter)
	}

	// Initialize visibility maps
	class.MethodVisibility = make(map[string]int)
	class.PropVisibility = make(map[string]int)
	class.Constants = make(map[string]object.Object)
	class.IsAbstract = cs.IsAbstract
	class.IsFinal = cs.IsFinal

	// Apply Traits
	for _, traitIdent := range cs.Traits {
		obj := e.evalIdentifier(traitIdent, env)
		if isError(obj) {
			return obj
		}
		// If evalIdentifier returned a non-trait (e.g. a builtin function like date()),
		// ignore it and try autoloading the actual trait.
		if _, isTrait := obj.(*object.Trait); !isTrait {
			obj = object.NULL
		}
		if obj == object.NULL {
			// Try autoloading the trait using the fully-qualified name.
			// We must resolve the name HERE (while useAliases is still active),
			// because resolveClass clears useAliases before calling autoloaders.
			traitFQCN := e.resolveClassName(traitIdent.Value, env)
			traitNameLower := strings.ToLower(traitFQCN)
			// Prefix with \ so resolveClass (which re-calls resolveClassName)
			// treats it as an absolute name and doesn't double-namespace it.
			e.resolveClass("\\"+traitFQCN, env, traitIdent, io.Discard)
			// Check if it was loaded
			if loaded, found := env.GetRoot().Get(traitNameLower); found {
				obj = loaded
			} else if loaded, found := env.GetRoot().Get(traitFQCN); found {
				obj = loaded
			}
		}
		if obj == object.NULL {
			return e.newError(traitIdent, "Trait '%s' not found in source", traitIdent.Value)
		}
		trait, ok := obj.(*object.Trait)
		if !ok {
			return e.newError(traitIdent, "'%s' is not a trait", traitIdent.Value)
		}
		e.applyTraitToClass(class, trait)
	}

	// Set __CLASS__ before processing body so self:: works in property defaults and constants
	oldClass, hadClass := env.Get("__CLASS__")
	env.Set("__CLASS__", class)
	defer func() {
		if hadClass {
			env.Set("__CLASS__", oldClass)
		} else {
			env.Set("__CLASS__", object.NULL)
		}
	}()

	for _, stmt := range cs.Body.Statements {
		switch s := stmt.(type) {
		case *ast.FunctionStatement:
			fn := &object.Function{
				Parameters:       s.Parameters,
				Body:             s.Body,
				Env:              env,
				OwnerClass:       class,
				IsAbstract:       s.IsAbstract,
				IsFinal:          s.IsFinal,
				ReturnsReference: s.ReturnsReference,
				Namespace:        env.Namespace,
				Aliases:          make(map[string]string),
				Name:             s.Name.Value,
			}
			for k, v := range env.Aliases {
				fn.Aliases[k] = v
			}
			if s.IsAbstract && !class.IsAbstract {
				return e.newError(cs.Name, "Class %s contains abstract method %s and must therefore be declared abstract", class.Name, s.Name.Value)
			}
			methodNameLower := strings.ToLower(s.Name.Value)
			if s.IsStatic {
				class.StaticMethods[methodNameLower] = fn
			} else {
				class.Methods[methodNameLower] = fn
			}
			class.MethodOrigNames[methodNameLower] = s.Name.Value

			// Set visibility
			visibility := object.VISIBILITY_PUBLIC
			switch s.Modifier.Type {
			case token.T_PROTECTED:
				visibility = object.VISIBILITY_PROTECTED
			case token.T_PRIVATE:
				visibility = object.VISIBILITY_PRIVATE
			}
			class.MethodVisibility[methodNameLower] = visibility

			// Check for final method override
			if class.Parent != nil {
				curr := class.Parent
				for curr != nil {
					if parentMethod, found := curr.Methods[methodNameLower]; found {
						if parentMethod.IsFinal {
							return e.newError(s.Name, "Cannot override final method %s::%s()", curr.Name, s.Name.Value)
						}
						break
					}
					curr = curr.Parent
				}
			}

		case *ast.ClassConstantStatement:
			val := e.Eval(s.Value, env, nil)
			class.Constants[s.Name.Value] = val
			// Store visibility (default is public)
			constVis := object.VISIBILITY_PUBLIC
			switch s.Modifier.Type {
			case token.T_PROTECTED:
				constVis = object.VISIBILITY_PROTECTED
			case token.T_PRIVATE:
				constVis = object.VISIBILITY_PRIVATE
			}
			if class.ConstVisibility == nil {
				class.ConstVisibility = make(map[string]int)
			}
			class.ConstVisibility[s.Name.Value] = constVis

		case *ast.VariableStatement:
			val := e.Eval(s.Value, env, nil)
			propName := strings.TrimPrefix(s.Name.Value, "$")
			if s.IsStatic {
				class.StaticProperties[propName] = val
			} else {
				class.Properties[propName] = val
			}

			// Set visibility
			visibility := object.VISIBILITY_PUBLIC
			switch s.Modifier.Type {
			case token.T_PROTECTED:
				visibility = object.VISIBILITY_PROTECTED
			case token.T_PRIVATE:
				visibility = object.VISIBILITY_PRIVATE
			}
			class.PropVisibility[propName] = visibility
		}
	}

	// Update magic method flags
	if class.Parent != nil {
		class.HasGet = class.Parent.HasGet
		class.HasSet = class.Parent.HasSet
		class.HasCall = class.Parent.HasCall
		class.HasCallStatic = class.Parent.HasCallStatic
		class.HasToString = class.Parent.HasToString
	}
	if _, ok := class.Methods["__get"]; ok {
		class.HasGet = true
	}
	if _, ok := class.Methods["__set"]; ok {
		class.HasSet = true
	}
	if _, ok := class.Methods["__call"]; ok {
		class.HasCall = true
	}
	if _, ok := class.StaticMethods["__callstatic"]; ok {
		class.HasCallStatic = true
	}
	if _, ok := class.Methods["__tostring"]; ok {
		class.HasToString = true
	}

	// Validate interface methods (only for non-abstract classes)
	// Abstract classes can defer interface method implementation to subclasses.
	if !class.IsAbstract {
		for _, inter := range class.Implements {
			for methodName := range inter.Methods {
				_, ok := class.Methods[methodName]
				if !ok {
					_, ok = class.StaticMethods[methodName]
				}
				if !ok {
					curr := class.Parent
					for curr != nil {
						if _, found := curr.Methods[methodName]; found {
							ok = true
							break
						}
						if _, found := curr.StaticMethods[methodName]; found {
							ok = true
							break
						}
						curr = curr.Parent
					}
				}
				if !ok {
					return e.newError(cs.Name, "Class %s must implement method %s as required by interface %s", class.Name, methodName, inter.Name)
				}
			}
		}
	}

	if !class.IsAbstract {
		curr := class.Parent
		for curr != nil {
			for name, m := range curr.Methods {
				if m.IsAbstract {
					impl := e.findMethod(class, name)
					if impl == nil || impl.IsAbstract {
						return e.newError(cs.Name, "Class %s must implement abstract method %s::%s", class.Name, curr.Name, name)
					}
				}
			}
			curr = curr.Parent
		}
	}

	env.SetClass(name, class)
	return object.NULL
}

func (e *Evaluator) evalNewExpression(ne *ast.NewExpression, env *object.Environment, out io.Writer) object.Object {
	var class *object.Class

	// Anonymous class: ne.Class is a *ast.ClassStatement
	if classStmt, ok := ne.Class.(*ast.ClassStatement); ok {
		// Evaluate the class statement to register it
		result := e.evalClassStatement(classStmt, env)
		if isError(result) {
			return result
		}
		// Look up the newly registered class
		className := classStmt.Name.Value
		if env.Namespace != "" {
			className = env.Namespace + "\\" + className
		}
		classLookup := env.GetRoot().GetClass(strings.ToLower(className))
		if classLookup == nil {
			return e.newError(ne, "Failed to create anonymous class")
		}
		class = classLookup
	} else {
		classObj := e.Eval(ne.Class, env, out)
		if isError(classObj) {
			return classObj
		}

		var ok bool
		if class, ok = classObj.(*object.Class); !ok {
			// Try resolving by name if it's a string or if it was an identifier that evaluated to NULL
			var className string
			isRuntimeString := false
			if str, ok := classObj.(*object.String); ok {
				className = str.Value
				isRuntimeString = true
			} else if ident, isIdent := ne.Class.(*ast.Identifier); isIdent {
				className = ident.Value
			} else {
				return e.newError(ne, "Class not found: %s", classObj.Inspect())
			}

			// For runtime strings (e.g. new $class()), PHP does NOT apply namespace resolution.
			// Only bare identifiers in code (e.g. new Foo()) are namespace-resolved.
			if isRuntimeString && className != "" && className[0] != '\\' {
				className = "\\" + className
			}

			var errObj object.Object
			class, errObj = e.resolveClass(className, env, ne, out)
			if errObj != nil {
				return errObj
			}
			if class == nil {
				return e.newError(ne, "Class not found: %s", className)
			}
		}
	}

	if class.IsAbstract {
		return e.newError(ne, "Cannot instantiate abstract class %s", class.Name)
	}

	instance := &object.Instance{
		Class:      class,
		Properties: make(map[string]object.Object),
		RefCount:   1,
	}

	// Deep copy a property value so that each instance gets its own
	// independent copy. Without this, array/hash default values like
	// `public $callbacks = array()` would be shared across all instances.
	// This must be RECURSIVE to handle nested structures like
	// `public $bindings = ['where' => [], 'select' => []]`.
	var deepCopyPropValue func(v object.Object) object.Object
	deepCopyPropValue = func(v object.Object) object.Object {
		switch val := v.(type) {
		case *object.Array:
			if val.Data == nil {
				return &object.Array{Data: &object.ArrayData{RefCount: 1}}
			}
			newElements := make([]object.Object, len(val.Data.Elements))
			for i, elem := range val.Data.Elements {
				newElements[i] = deepCopyPropValue(elem)
			}
			newPairs := make(map[object.HashKey]object.HashPair)
			for k, p := range val.Data.Pairs {
				newPairs[k] = object.HashPair{Key: p.Key, Value: deepCopyPropValue(p.Value)}
			}
			newKeys := make([]object.HashKey, len(val.Data.Keys))
			copy(newKeys, val.Data.Keys)
			return &object.Array{
				Data: &object.ArrayData{
					Elements: newElements,
					Pairs:    newPairs,
					Keys:     newKeys,
					RefCount: 1,
				},
			}
		case *object.Hash:
			if val.Data == nil {
				return &object.Hash{Data: &object.HashData{RefCount: 1}}
			}
			newElements := make([]object.Object, len(val.Data.Elements))
			for i, elem := range val.Data.Elements {
				newElements[i] = deepCopyPropValue(elem)
			}
			newPairs := make(map[object.HashKey]object.HashPair)
			for k, p := range val.Data.Pairs {
				newPairs[k] = object.HashPair{Key: p.Key, Value: deepCopyPropValue(p.Value)}
			}
			newKeys := make([]object.HashKey, len(val.Data.Keys))
			copy(newKeys, val.Data.Keys)
			return &object.Hash{
				Data: &object.HashData{
					Elements: newElements,
					Pairs:    newPairs,
					Keys:     newKeys,
					RefCount: 1,
				},
			}
		default:
			return v
		}
	}

	// Collect all inherited properties (from parent to child override)
	var collectProperties func(c *object.Class)
	collectProperties = func(c *object.Class) {
		if c == nil {
			return
		}
		collectProperties(c.Parent)
		for k, v := range c.Properties {
			e.setProperty(instance, k, deepCopyPropValue(v), env, out)
		}
	}
	collectProperties(class)

	// Phase 2: Handle __construct
	if constructor := e.findMethod(class, "__construct"); constructor != nil {
		args := e.evalArguments(ne.Arguments, constructor.Parameters, env, out)
		if len(args) == 1 && isError(args[0]) {
			return args[0]
		}

		boundMethod := &object.BoundMethod{
			Instance: instance,
			Function: constructor,
		}
		res := e.applyFunction(ne, boundMethod, args, env, out)
		if isError(res) {
			return res
		}
	}

	return instance
}

func (e *Evaluator) incRef(obj object.Object) {
	if obj == nil {
		return
	}
	if instance, ok := obj.(*object.Instance); ok {
		instance.IncRef()
	}
}

func (e *Evaluator) decRef(obj object.Object, env *object.Environment, out io.Writer) {
	if obj == nil || obj == object.NULL {
		return
	}

	instance, ok := obj.(*object.Instance)
	if !ok {
		return
	}

	instance.RefCount--
	if instance.RefCount <= 0 && !instance.InDestruct {
		if method := e.findMethod(instance.Class, "__destruct"); method != nil {
			instance.InDestruct = true
			defer func() { instance.InDestruct = false }()

			bound := &object.BoundMethod{Instance: instance, Function: method}
			e.applyFunction(nil, bound, []object.Object{}, env, out)
		}
	}
}

// cleanupScope is called when a function scope exits. PHP destructors should
// only fire when an object's reference count reaches 0. Since our RefCount
// tracking is not precise enough (it doesn't account for return values,
// property references, etc.), we disable early destructor calls here.
// Objects with __destruct will have their destructors called at request
// end via the decRef mechanism when variables are explicitly unset.
func (e *Evaluator) cleanupScope(env *object.Environment, out io.Writer) {
	// Intentionally empty — see comment above.
	// Premature __destruct calls were causing objects returned from methods
	// to be destructed while still in use by the caller.
}

func (e *Evaluator) setVar(env *object.Environment, name string, val object.Object, out io.Writer) (int, object.Object) {
	e.incRef(val)
	idx, res, old := env.Set(name, val)
	e.decRef(old, env, out)
	return idx, res
}

func (e *Evaluator) setRawVar(env *object.Environment, name string, val object.Object, out io.Writer) {
	e.incRef(val)
	old := env.SetRaw(name, val)
	e.decRef(old, env, out)
}

func (e *Evaluator) setProperty(instance *object.Instance, name string, val object.Object, env *object.Environment, out io.Writer) {
	oldVal := instance.Properties[name]
	if current, ok := instance.Properties[name]; ok {
		if ref, ok := current.(*object.Reference); ok {
			// If val is itself a Reference (from =& assignment),
			// replace the property directly so both properties share
			// the same Cell. Don't nest Ref→Cell→Ref.
			if _, isRef := val.(*object.Reference); isRef {
				instance.Properties[name] = val
				e.decRef(oldVal, env, out)
				return
			}
			oldVal = ref.Value.Value
			ref.Value.Value = val
			e.decRef(oldVal, env, out)
			return
		}
	}
	instance.Properties[name] = val
	e.decRef(oldVal, env, out)
}

// cloneArrayValue creates a shallow clone of Array/Hash to implement PHP's CoW value semantics.
// Scalar and object types are not cloned (scalars are immutable, objects are reference types in PHP).
func cloneArrayValue(val object.Object) object.Object {
	switch v := val.(type) {
	case *object.Array:
		if v.Data == nil {
			return &object.Array{}
		}
		newData := &object.ArrayData{}
		// Copy Elements
		if v.Data.Elements != nil {
			newData.Elements = make([]object.Object, len(v.Data.Elements))
			copy(newData.Elements, v.Data.Elements)
		}
		// Copy Pairs (may exist if array has mixed keys)
		if v.Data.Pairs != nil {
			newData.Pairs = make(map[object.HashKey]object.HashPair, len(v.Data.Pairs))
			for k, p := range v.Data.Pairs {
				newData.Pairs[k] = p
			}
		}
		// Copy Keys
		if v.Data.Keys != nil {
			newData.Keys = make([]object.HashKey, len(v.Data.Keys))
			copy(newData.Keys, v.Data.Keys)
		}
		return &object.Array{Data: newData}
	case *object.Hash:
		if v.Data == nil {
			return &object.Hash{}
		}
		newData := &object.HashData{}
		// Copy Elements
		if v.Data.Elements != nil {
			newData.Elements = make([]object.Object, len(v.Data.Elements))
			copy(newData.Elements, v.Data.Elements)
		}
		// Copy Pairs
		if v.Data.Pairs != nil {
			newData.Pairs = make(map[object.HashKey]object.HashPair, len(v.Data.Pairs))
			for k, p := range v.Data.Pairs {
				newData.Pairs[k] = p
			}
		}
		// Copy Keys
		if v.Data.Keys != nil {
			newData.Keys = make([]object.HashKey, len(v.Data.Keys))
			copy(newData.Keys, v.Data.Keys)
		}
		return &object.Hash{Data: newData}
	}
	return val
}

func (e *Evaluator) unsetVar(env *object.Environment, name string, out io.Writer) {
	old := env.Unset(name)
	e.decRef(old, env, out)
}

func (e *Evaluator) evalMemberIndexExpression(mie *ast.MemberIndexExpression, env *object.Environment, out io.Writer, isMethodCall bool) object.Object {
	left := e.Eval(mie.Left, env, out)
	if isError(left) {
		return left
	}

	// Null-safe operator ?-> : if left is null, return null
	if mie.NullSafe {
		if left == object.NULL || left == nil {
			return object.NULL
		}
	}

	instance, ok := left.(*object.Instance)
	if !ok {
		// Handle method calls on closures ($closure->bindTo(), $closure->call(), etc.)
		if fn, isFn := left.(*object.Function); isFn && isMethodCall {
			var memberName string
			if ident, ok2 := mie.Member.(*ast.Identifier); ok2 {
				memberName = ident.Value
			}
			if memberName != "" && sharedClosureClass != nil {
				if method := e.findMethod(sharedClosureClass, memberName); method != nil {
					// For Closure instance methods like bindTo, the closure itself
					// needs to be accessible. We wrap the call so the closure is
					// passed as a special wrapper.
					wrapperFn := &object.Function{
						BuiltinFn: func(p object.BuiltinParams) object.Object {
							// Prepend the original closure as first arg to the Closure method
							args := append([]object.Object{fn}, p.Args...)
							return method.BuiltinFn(object.BuiltinParams{
								Writer:  p.Writer,
								Args:    args,
								Env:     p.Env,
								Context: p.Context,
							})
						},
					}
					return &object.BoundMethod{Function: wrapperFn}
				}
			}
		}
		// Handle method calls on Generator objects ($gen->current(), $gen->next(), etc.)
		if gen, isGen := left.(*object.Generator); isGen && isMethodCall {
			var memberName string
			if ident, ok2 := mie.Member.(*ast.Identifier); ok2 {
				memberName = ident.Value
			}
			switch strings.ToLower(memberName) {
			case "current":
				return &object.BoundMethod{Function: &object.Function{
					BuiltinFn: func(p object.BuiltinParams) object.Object {
						if !gen.Started {
							// PHP: calling current() on unstarted generator starts it
							gen.Next()
						}
						if gen.Current == nil {
							return object.NULL
						}
						return gen.Current
					},
				}}
			case "next":
				return &object.BoundMethod{Function: &object.Function{
					BuiltinFn: func(p object.BuiltinParams) object.Object {
						gen.Next()
						return object.NULL
					},
				}}
			case "valid":
				return &object.BoundMethod{Function: &object.Function{
					BuiltinFn: func(p object.BuiltinParams) object.Object {
						return nativeBoolToBooleanObject(gen.Valid())
					},
				}}
			case "key":
				return &object.BoundMethod{Function: &object.Function{
					BuiltinFn: func(p object.BuiltinParams) object.Object {
						if gen.CurrentKey == nil {
							return object.NULL
						}
						return gen.CurrentKey
					},
				}}
			case "send":
				return &object.BoundMethod{Function: &object.Function{
					BuiltinFn: func(p object.BuiltinParams) object.Object {
						val := object.Object(object.NULL)
						if len(p.Args) > 0 {
							val = p.Args[0]
						}
						gen.Send(val)
						if gen.Current == nil {
							return object.NULL
						}
						return gen.Current
					},
				}}
			case "rewind":
				return &object.BoundMethod{Function: &object.Function{
					BuiltinFn: func(p object.BuiltinParams) object.Object {
						return object.NULL
					},
				}}
			case "getreturn":
				return &object.BoundMethod{Function: &object.Function{
					BuiltinFn: func(p object.BuiltinParams) object.Object {
						if gen.ReturnVal != nil {
							return gen.ReturnVal
						}
						return object.NULL
					},
				}}
			default:
				return e.newError(mie, "Call to undefined method Generator::%s()", memberName)
			}
		}
		// PHP 7/8: accessing member on non-object is a warning, not fatal.
		// Return NULL to allow execution to proceed (like PHP does).
		return object.NULL
	}

	var memberName string
	if ident, ok := mie.Member.(*ast.Identifier); ok && ident.Token.Type != token.T_VARIABLE {
		// Use identifier value directly - handles reserved words (parent, self, list, class) as method/property names
		// But exclude T_VARIABLE ($method) which must be evaluated to get the dynamic name
		memberName = ident.Value
	} else {
		memberObj := e.Eval(mie.Member, env, out)
		if isError(memberObj) {
			return memberObj
		}
		// Coerce to string
		memberName = e.objectToString(memberObj, env, out)
	}

	if isMethodCall {
		// (cleaned comment)
		if method := e.findMethod(instance.Class, memberName); method != nil {
			if !e.checkMemberAccess(instance.Class, memberName, true, env) {
				return e.newError(mie, "Cannot access method %s::%s()", method.OwnerClass.Name, memberName)
			}
			return &object.BoundMethod{Instance: instance, Function: method}
		}
		// PHP: if a property is callable (e.g. a closure stored in a property),
		// calling $obj->propName() should invoke it.
		// But if the property has the same name as a method-like intent but is NOT
		// callable (e.g. Laravel's $visible = [], $hidden = []), we must NOT return
		// it as a callable. Instead, fall through to MissingMember so __call handles it.
		if val, ok := instance.Properties[memberName]; ok {
			if e.checkMemberAccess(instance.Class, memberName, false, env) {
				if ref, ok := val.(*object.Reference); ok {
					val = ref.Value.Value
				}
				// Only return as callable if the property value IS actually callable
				switch val.(type) {
				case *object.Function, *object.BoundMethod:
					return val
				case *object.Array:
					// A 2-element array [class, method] is a valid PHP callable
					if arr, ok := val.(*object.Array); ok && len(arr.Data.Elements) == 2 {
						return val
					}
					// Otherwise fall through to MissingMember → __call
				}
				// For non-callable property values (strings, ints, plain arrays, etc.),
				// do NOT return them as a callable — fall through to MissingMember
			}
		}
	} else {
		// (cleaned comment)
		// (cleaned comment)
		found := e.isPropertyDefined(instance.Class, memberName)
		_, existsInProps := instance.Properties[memberName]
		accessible := e.checkMemberAccess(instance.Class, memberName, false, env)

		if existsInProps && accessible {
			val := instance.Properties[memberName]
			if ref, ok := val.(*object.Reference); ok {
				return ref.Value.Value
			}
			return val
		}

		// PHP: __get() is run when reading data from inaccessible or non-existing properties
		if (!existsInProps || !accessible) && instance.Class.HasGet && !instance.InGet {
			if method := e.findMethod(instance.Class, "__get"); method != nil {
				instance.InGet = true
				defer func() { instance.InGet = false }()

				bound := &object.BoundMethod{Instance: instance, Function: method}
				return e.applyFunction(mie, bound, []object.Object{&object.String{Value: memberName}}, env, out)
			}
		}

		// (cleaned comment)
		if (existsInProps || found) && !accessible {
			return e.newError(mie, "Cannot access property %s::$%s", instance.Class.Name, memberName)
		}

		// (cleaned comment)
		if method := e.findMethod(instance.Class, memberName); method != nil {
			if !e.checkMemberAccess(instance.Class, memberName, true, env) {
				return e.newError(mie, "Cannot access method %s::%s()", method.OwnerClass.Name, memberName)
			}
			return &object.BoundMethod{Instance: instance, Function: method}
		}
	}

	// (cleaned comment)
	return &object.MissingMember{Instance: instance, Name: memberName}
}

func (e *Evaluator) evalBraceExpression(be *ast.BraceExpression, env *object.Environment, out io.Writer) object.Object {
	return e.Eval(be.Braced, env, out)
}

func (e *Evaluator) findMethod(class *object.Class, name string) *object.Function {
	name = strings.ToLower(name)
	if method, ok := class.Methods[name]; ok {
		return method
	}
	// PHP allows calling static methods via $this->method()
	if method, ok := class.StaticMethods[name]; ok {
		return method
	}
	if class.Parent != nil {
		return e.findMethod(class.Parent, name)
	}
	return nil
}

func (e *Evaluator) findStaticMethod(class *object.Class, name string) *object.Function {
	name = strings.ToLower(name)
	if method, ok := class.StaticMethods[name]; ok {
		return method
	}
	if method, ok := class.Methods[name]; ok {
		return method
	}
	if class.Parent != nil {
		return e.findStaticMethod(class.Parent, name)
	}
	return nil
}

func (e *Evaluator) findStaticProperty(class *object.Class, name string) (object.Object, *object.Class) {
	if val, ok := class.StaticProperties[name]; ok {
		return val, class
	}
	if class.Parent != nil {
		return e.findStaticProperty(class.Parent, name)
	}
	return nil, nil
}

func (e *Evaluator) checkMemberAccess(class *object.Class, member string, isMethod bool, env *object.Environment) bool {
	context := env.GetCurrentContextClass()
	var visibility int
	var definingClass *object.Class
	found := false

	current := class
	for current != nil {
		if isMethod {
			if v, ok := current.MethodVisibility[strings.ToLower(member)]; ok {
				visibility = v
				definingClass = current
				found = true
				break
			}
		} else {
			if v, ok := current.PropVisibility[member]; ok {
				visibility = v
				definingClass = current
				found = true
				break
			}
		}
		current = current.Parent
	}

	if !found {
		return true // Not defined in class map, assume public/dynamic
	}

	if visibility == object.VISIBILITY_PUBLIC {
		return true
	}

	if context == nil {
		return false
	}

	if visibility == object.VISIBILITY_PRIVATE {
		if context == definingClass {
			return true
		}
		// PHP scoping: when a parent and child both declare `private $prop`,
		// each class accesses its own version. If the calling context defines
		// its own private property with the same name, allow the access.
		if !isMethod {
			if v, ok := context.PropVisibility[member]; ok && v == object.VISIBILITY_PRIVATE {
				return true
			}
		}
		return false
	}

	if visibility == object.VISIBILITY_PROTECTED {
		return isSubclassOf(context, definingClass) || isSubclassOf(definingClass, context)
	}

	return false
}

func isSubclassOf(child, parent *object.Class) bool {
	curr := child
	for curr != nil {
		if curr == parent {
			return true
		}
		curr = curr.Parent
	}
	return false
}

func (e *Evaluator) evalMemberAssignmentStatement(mas *ast.MemberAssignmentStatement, env *object.Environment, out io.Writer) object.Object {
	left := e.Eval(mas.Left.Left, env, out)
	if isError(left) {
		return left
	}

	instance, ok := left.(*object.Instance)
	if !ok {
		memberName := "?"
		if ident, ok2 := mas.Left.Member.(*ast.Identifier); ok2 {
			memberName = ident.Value
		}
		// DEBUG: write to file for diagnosis
		if f, err := os.OpenFile("d:/prg/web/gophpv1/www/debug_member.txt", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
			leftIdent := "?"
			if li, ok3 := mas.Left.Left.(*ast.Identifier); ok3 {
				leftIdent = li.Value
			}
			fmt.Fprintf(f, "MEMBER ERROR: left=%s leftType=%s member=%s file=%s line=%d\n", leftIdent, left.Type(), memberName, mas.Left.Token.Filename, mas.Left.Token.Line)
			f.Close()
		}
		return e.newError(mas, "Attempt to assign member '%s' on non-object: %s (line %d)", memberName, left.Type(), mas.Left.Token.Line)
	}

	val := e.Eval(mas.Value, env, out)
	if isError(val) {
		return val
	}

	// (cleaned comment)
	if strings.HasSuffix(mas.Token.Literal, "=") && mas.Token.Literal != "=" {
		// 1. Get current value
		currentVal := e.evalMemberIndexExpression(mas.Left, env, out, false)
		if isError(currentVal) {
			return currentVal
		}

		// Handle MissingMember (try __get, DOM properties, or default to NULL)
		if mm, ok := currentVal.(*object.MissingMember); ok {
			// Try __get
			if mm.Instance.Class.HasGet && !mm.Instance.InGet {
				if method := e.findMethod(mm.Instance.Class, "__get"); method != nil {
					mm.Instance.InGet = true
					defer func() { mm.Instance.InGet = false }()
					bound := &object.BoundMethod{Instance: mm.Instance, Function: method}
					got := e.applyFunction(mas, bound, []object.Object{&object.String{Value: mm.Name}}, env, out)
					if !isError(got) {
						currentVal = got
					} else {
						currentVal = object.NULL // Error in __get?
					}
				} else {
					currentVal = object.NULL
				}
			} else if domVal, handled := e.getDOMProperty(mm.Instance, mm.Name); handled {
				// Try DOM property access for DOM-like instances
				currentVal = domVal
			} else {
				currentVal = object.NULL // Warning: Undefined property
			}
		}

		newVal := e.applyAssignmentOp(mas, currentVal, val, mas.Token.Literal, env, out)
		if isError(newVal) {
			return newVal
		}
		val = newVal
	}

	var memberName string
	if ident, ok := mas.Left.Member.(*ast.Identifier); ok && ident.Token.Type != token.T_VARIABLE {
		memberName = ident.Value
	} else {
		memberObj := e.Eval(mas.Left.Member, env, out)
		if isError(memberObj) {
			return memberObj
		}
		memberName = e.objectToString(memberObj, env, out)
	}

	// PHP: __set() is run when writing data to inaccessible or non-existing properties.
	found := e.isPropertyDefined(instance.Class, memberName)
	accessible := e.checkMemberAccess(instance.Class, memberName, false, env)

	if (!found || !accessible) && instance.Class.HasSet && !instance.InSet {
		if method := e.findMethod(instance.Class, "__set"); method != nil {
			instance.InSet = true
			defer func() { instance.InSet = false }()

			bound := &object.BoundMethod{Instance: instance, Function: method}
			res := e.applyFunction(mas, bound, []object.Object{&object.String{Value: memberName}, val}, env, out)
			if isError(res) {
				return res
			}
			return val
		}
	}

	// Check visibility before assignment
	if !accessible {
		return e.newError(mas, "Cannot access property %s::$%s", instance.Class.Name, memberName)
	}

	e.setProperty(instance, memberName, val, env, out)
	return val
}

func (e *Evaluator) isPropertyDefined(class *object.Class, name string) bool {
	current := class
	for current != nil {
		if _, ok := current.PropVisibility[name]; ok {
			return true
		}
		current = current.Parent
	}
	return false
}

func (e *Evaluator) applyAssignmentOp(node ast.Node, leftVal, rightVal object.Object, op string, env *object.Environment, out io.Writer) object.Object {
	if op == "??=" {
		// Null coalescing assignment: if left is null, assign right; otherwise keep left
		if leftVal == nil || leftVal == object.NULL {
			return rightVal
		}
		return leftVal
	}
	if strings.HasSuffix(op, "=") && len(op) > 1 {
		infixOp := op[:len(op)-1]
		return e.evalInfixExpression(node, infixOp, leftVal, rightVal, env, out)
	}
	return rightVal
}

func (e *Evaluator) evalSelfExpression(node *ast.SelfExpression, env *object.Environment) object.Object {
	_ = node
	// 1. Try static context (__CLASS__ is set when calling any class method)
	// This MUST come first for self:: resolution in PHP.
	if classObj, ok := env.Get("__CLASS__"); ok && classObj.Type() == object.CLASS_OBJ {
		return classObj
	}

	// 2. Fallback to $this context (e.g. if __CLASS__ is missing for some reason)
	if thisObj, ok := env.Get("$this"); ok && thisObj.Type() == object.INSTANCE_OBJ {
		instance := thisObj.(*object.Instance)
		return instance.Class
	}

	// 3. Check CurrentContextClass (set by Closure::bind scope)
	if ctx := env.GetCurrentContextClass(); ctx != nil {
		return ctx
	}

	return &object.Error{Message: "self can only be used inside a class method"}
}

func (e *Evaluator) evalStaticExpression(node *ast.StaticExpression, env *object.Environment) object.Object {
	// Late Static Binding: static refers to the class that was first engaged at runtime
	if classObj, ok := env.Get("__STATIC_CLASS__"); ok && classObj.Type() == object.CLASS_OBJ {
		return classObj
	}

	// Fallback to __CLASS__ if __STATIC_CLASS__ is not set
	if classObj, ok := env.Get("__CLASS__"); ok && classObj.Type() == object.CLASS_OBJ {
		return classObj
	}

	// Check CurrentContextClass (set by Closure::bind scope)
	if ctx := env.GetCurrentContextClass(); ctx != nil {
		return ctx
	}

	// Fallback to self behavior if possible
	return e.evalSelfExpression(&ast.SelfExpression{Token: node.Token}, env)
}

func (e *Evaluator) evalParentExpression(node *ast.ParentExpression, env *object.Environment) object.Object {
	_ = node
	var class *object.Class

	// 1. Try static context (__CLASS__)
	// parent:: always refers to the parent of the class where the method is DEFINED.
	if classObj, ok := env.Get("__CLASS__"); ok && classObj.Type() == object.CLASS_OBJ {
		class = classObj.(*object.Class)
	} else if thisObj, ok := env.Get("$this"); ok && thisObj.Type() == object.INSTANCE_OBJ {
		// 2. Fallback to $this context
		instance := thisObj.(*object.Instance)
		class = instance.Class
	} else if ctx := env.GetCurrentContextClass(); ctx != nil {
		// 3. Check CurrentContextClass (set by Closure::bind scope)
		class = ctx
	}

	if class == nil {
		return &object.Error{Message: "parent can only be used inside a class method"}
	}

	if class.Parent == nil {
		return &object.Error{Message: fmt.Sprintf("Class %s has no parent class", class.Name)}
	}

	return class.Parent
}

func (e *Evaluator) evalStaticMemberExpression(node *ast.StaticMemberExpression, env *object.Environment, writer io.Writer, valToSet object.Object) object.Object {
	// Get member name early for ::class check
	if node.Member == nil {
		return &object.Error{Message: "Static member expression has nil member"}
	}

	var memberName string
	switch m := node.Member.(type) {
	case *ast.Identifier:
		memberName = m.Value
	case *ast.VariableVariable:
		// Dynamic static property: Class::${$var}
		// Evaluate the variable-variable to get the property name
		nameObj := e.Eval(m.Name, env, writer)
		if isError(nameObj) {
			return nameObj
		}
		memberName = e.objectToString(nameObj, env, writer)
	default:
		// Dynamic member: evaluate the expression and use the result as the member name
		memberObj := e.Eval(node.Member, env, writer)
		if isError(memberObj) {
			return memberObj
		}
		memberName = e.objectToString(memberObj, env, writer)
	}

	// SPECIAL CASE: ClassName::class 閳?PHP treats this as a compile-time constant
	// that returns the FQCN string WITHOUT triggering autoloading.
	if strings.ToLower(memberName) == "class" {
		// For self/static/parent, we need to resolve the class context
		switch cls := node.Class.(type) {
		case *ast.SelfExpression, *ast.StaticExpression:
			classObj := e.Eval(node.Class, env, writer)
			if c, ok := classObj.(*object.Class); ok {
				return &object.String{Value: c.Name}
			}
			return &object.String{Value: ""}
		case *ast.ParentExpression:
			classObj := e.Eval(cls, env, writer)
			if c, ok := classObj.(*object.Class); ok {
				return &object.String{Value: c.Name}
			}
			return &object.String{Value: ""}
		case *ast.Identifier:
			// Just return the fully qualified class name string
			className := cls.Value
			// Apply namespace resolution and use aliases
			className = e.resolveClassName(className, env)
			return &object.String{Value: className}
		default:
			classObj := e.Eval(node.Class, env, writer)
			if c, ok := classObj.(*object.Class); ok {
				return &object.String{Value: c.Name}
			}
			if inst, ok := classObj.(*object.Instance); ok {
				return &object.String{Value: inst.Class.Name}
			}
			return &object.String{Value: classObj.ToPHPString()}
		}
	}

	// Evaluate the class part (ClassName, self, or parent)
	classObj := e.Eval(node.Class, env, writer)
	if isError(classObj) {
		return classObj
	}

	// Resolve to actual Class object
	var class *object.Class
	switch co := classObj.(type) {
	case *object.Class:
		// self or parent or static returned a class directly
		class = co
	case *object.Instance:
		// $obj::member
		class = co.Class
	default:
		// Try resolving by name if it's a string or if it was an identifier that evaluated to NULL
		var className string
		if str, ok := classObj.(*object.String); ok {
			className = str.Value
			// Runtime string class names are already FQCNs, prefix with \\ to bypass namespace resolution
			if className != "" && className[0] != '\\' {
				className = "\\" + className
			}
		} else if ident, isIdent := node.Class.(*ast.Identifier); isIdent {
			className = ident.Value
		} else {
			return &object.Error{Message: fmt.Sprintf("Cannot use :: on type %s", classObj.Type())}
		}

		var errObj object.Object
		class, errObj = e.resolveClass(className, env, node, writer)
		if errObj != nil || class == nil {
			// resolveClass failed or returned an interface 閳?check if it's an interface (for constant access)
			resolvedName := e.resolveClassName(className, env)
			ifaceObj, found := env.GetClassOrInterface(resolvedName)
			if found {
				if iface, ok := ifaceObj.(*object.Interface); ok {
					// Interface constant lookup (with lazy parent resolution)
					if val, ok := e.findInterfaceConstant(iface, memberName, env, node, writer); ok {
						return val
					}
					return &object.Error{Message: fmt.Sprintf("Undefined class constant %s::%s", iface.Name, memberName)}
				}
			}
			if errObj != nil {
				return errObj
			}
			return &object.Error{Message: fmt.Sprintf("Class not found: %s", className)}
		}
	}

	if node.IsProperty {
		// Static property access: ClassName::$prop
		// Check visibility first
		if !e.checkMemberAccess(class, memberName, false, env) {
			return e.newError(node, "Cannot access property %s::$%s", class.Name, memberName)
		}

		val, _ := e.findStaticProperty(class, memberName)
		if valToSet != nil {
			// Write access
			_, definingClass := e.findStaticProperty(class, memberName)
			if definingClass != nil {
				// If value is stored as a reference, update the cell
				if existing, ok := definingClass.StaticProperties[memberName].(*object.Reference); ok {
					// Don't nest Ref→Cell→Ref
					if _, isRef := valToSet.(*object.Reference); isRef {
						definingClass.StaticProperties[memberName] = valToSet
					} else {
						existing.Value.Value = valToSet
					}
				} else {
					definingClass.StaticProperties[memberName] = valToSet
				}
			} else {
				if class.StaticProperties == nil {
					class.StaticProperties = make(map[string]object.Object)
				}
				class.StaticProperties[memberName] = valToSet
			}
			return valToSet
		}

		// Read access - unwrap reference if needed
		if val != nil {
			return unwrapReference(val)
		}

		// PHP throws an error for undeclared static properties
		return &object.Error{Message: fmt.Sprintf("Access to undeclared static property %s::$%s", class.Name, memberName)}

	} else {
		// Static method or constant: ClassName::member()
		if valToSet != nil {
			return &object.Error{Message: "Cannot assign to a static method call"}
		}

		// PHP resolves class constants BEFORE methods with :: operator.
		// e.g., Logger::DEBUG should return the constant 100, not the debug() method.
		if constVal, defClass, found := e.findConstant(class, memberName); found {
			if defClass != nil {
				if errMsg := e.checkConstantAccess(defClass, memberName, env); errMsg != "" {
					return e.newError(node, "%s", errMsg)
				}
			}
			return constVal
		}

		// Look up method in inheritance chain (fallback after constants)
		fn := e.findStaticMethod(class, memberName)
		if fn != nil {
			// If we are calling self:: or parent:: or static:: inside an instance method,
			// we should preserve the $this context if the method is NOT static.
			// (PHP allows calling static methods via self:: too, but for non-static ones we need $this)
			// Only do this for self/static/parent calls, NOT for explicit class names (Base::method())
			// because explicit class names should use BoundStaticMethod with the named class for LSB.
			// Additionally, verify that $this belongs to the class hierarchy of the called class,
			// to prevent $this leaking from autoloader or unrelated contexts.
			switch node.Class.(type) {
			case *ast.SelfExpression, *ast.StaticExpression, *ast.ParentExpression:
				if thisObj, ok := env.Get("$this"); ok && thisObj.Type() == object.INSTANCE_OBJ {
					inst := thisObj.(*object.Instance)
					// Check that $this's class is in the same hierarchy as the resolved class
					if e.isInstanceOfClass(inst, class) {
						return &object.BoundMethod{Instance: inst, Function: fn}
					}
				}
			}

			// Return a BoundStaticMethod to preserve the 'class' it was called on for LSB
			// For self:: and parent:: calls, we must preserve the existing LSB context
			// (i.e., the __STATIC_CLASS__ that was set when the original static call was made).
			// Otherwise, self::method() inside a parent's static method would reset LSB to the parent class.
			calledClass := class
			switch node.Class.(type) {
			case *ast.SelfExpression, *ast.ParentExpression:
				// Preserve the existing LSB context if available
				if staticClassObj, ok := env.Get("__STATIC_CLASS__"); ok {
					if sc, ok := staticClassObj.(*object.Class); ok {
						calledClass = sc
					}
				}
			}
			return &object.BoundStaticMethod{CalledClass: calledClass, Function: fn}
		}

		return &object.MissingStaticMember{Class: class, Name: memberName}
	}
}

// isInstanceOfClass checks if an instance's class is the same as, a subclass of,
// or a parent class of the given class. This is used to determine if $this is
// relevant when processing self::/static::/parent:: calls.
func (e *Evaluator) isInstanceOfClass(inst *object.Instance, class *object.Class) bool {
	// Check if instance's class matches or is a subclass of the target class
	curr := inst.Class
	for curr != nil {
		if curr == class {
			return true
		}
		curr = curr.Parent
	}
	// Check if target class is a subclass of instance's class
	curr = class
	for curr != nil {
		if curr == inst.Class {
			return true
		}
		curr = curr.Parent
	}
	return false
}

// NEW: Helper to find constant in class, parents, or implemented interfaces
// Returns: (value, definingClass, found)
func (e *Evaluator) findConstant(class *object.Class, name string) (object.Object, *object.Class, bool) {
	// Check current class
	if val, ok := class.Constants[name]; ok {
		return val, class, true
	}
	// Check implemented interfaces (PHP: classes inherit interface constants)
	for _, iface := range class.Implements {
		if val, ok := iface.Constants[name]; ok {
			return val, class, true
		}
	}
	// Check parent classes
	if class.Parent != nil {
		return e.findConstant(class.Parent, name)
	}
	return nil, nil, false
}

// checkConstantAccess checks if a constant on definingClass is accessible from the current env.
// Returns an error message if access is denied, or "" if OK.
func (e *Evaluator) checkConstantAccess(definingClass *object.Class, constName string, env *object.Environment) string {
	if definingClass.ConstVisibility == nil {
		return "" // no visibility info = public
	}
	vis, exists := definingClass.ConstVisibility[constName]
	if !exists || vis == object.VISIBILITY_PUBLIC {
		return ""
	}
	// Determine caller's class context
	// __CLASS__ can be stored as *object.Class or *object.String
	var callerCls *object.Class
	if classVal, ok := env.Get("__CLASS__"); ok {
		switch cv := classVal.(type) {
		case *object.Class:
			callerCls = cv
		case *object.String:
			callerCls = env.GetClass(cv.Value)
		}
	}
	if vis == object.VISIBILITY_PRIVATE {
		if callerCls == nil || callerCls.Name != definingClass.Name {
			return fmt.Sprintf("Cannot access private constant %s::%s", definingClass.Name, constName)
		}
	} else if vis == object.VISIBILITY_PROTECTED {
		if callerCls == nil {
			return fmt.Sprintf("Cannot access protected constant %s::%s", definingClass.Name, constName)
		}
		if !e.classInHierarchy(callerCls, definingClass) {
			return fmt.Sprintf("Cannot access protected constant %s::%s", definingClass.Name, constName)
		}
	}
	return ""
}

// classInHierarchy checks if class a is the same as, or inherits from, class b (or vice versa)
func (e *Evaluator) classInHierarchy(a *object.Class, b *object.Class) bool {
	// Check if a is b or inherits from b
	curr := a
	for curr != nil {
		if curr == b {
			return true
		}
		curr = curr.Parent
	}
	// Check if b inherits from a
	curr = b
	for curr != nil {
		if curr == a {
			return true
		}
		curr = curr.Parent
	}
	return false
}

// findInterfaceConstant searches for a constant in an interface and its parents
// with lazy autoloading of parent interfaces
func (e *Evaluator) findInterfaceConstant(iface *object.Interface, name string, env *object.Environment, node ast.Node, out io.Writer) (object.Object, bool) {
	// Check this interface's constants first
	if val, ok := iface.Constants[name]; ok {
		return val, true
	}

	// Check resolved parent interfaces
	for _, parent := range iface.Parents {
		if val, ok := e.findInterfaceConstant(parent, name, env, node, out); ok {
			return val, true
		}
	}

	// If we still haven't found it, try lazy-loading parent interfaces
	// by parsing extends names stored during evaluation
	if len(iface.ExtendNames) > 0 && len(iface.Parents) < len(iface.ExtendNames) {
		rootEnv := env.GetRoot()
		for _, parentName := range iface.ExtendNames {
			// Check if already resolved
			found := false
			for _, p := range iface.Parents {
				if strings.EqualFold(p.Name, parentName) {
					found = true
					break
				}
			}
			if found {
				continue
			}

			// Try to load the parent interface
			parentObj, exists := rootEnv.GetClassOrInterface(parentName)
			if !exists {
				// Try autoloading
				for _, autoloader := range rootEnv.Autoloaders {
					e.applyFunction(node, autoloader, []object.Object{&object.String{Value: parentName}}, rootEnv, out)
					parentObj, exists = rootEnv.GetClassOrInterface(parentName)
					if exists {
						break
					}
				}
			}
			if exists {
				if parentIface, ok := parentObj.(*object.Interface); ok {
					iface.Parents = append(iface.Parents, parentIface)
					// Also inherit constants for future lookups
					for k, v := range parentIface.Constants {
						if _, exists := iface.Constants[k]; !exists {
							iface.Constants[k] = v
						}
					}
					if val, ok := e.findInterfaceConstant(parentIface, name, env, node, out); ok {
						return val, true
					}
				}
			}
		}
	}

	return nil, false
}

func (e *Evaluator) evalTraitStatement(ts *ast.TraitStatement, env *object.Environment, out io.Writer) object.Object {
	name := ts.Name.Value
	if env.Namespace != "" {
		name = env.Namespace + "\\" + name
	}
	trait := &object.Trait{
		Name:                 name,
		Methods:              make(map[string]*object.Function),
		MethodVisibility:     make(map[string]int),
		MethodIsStatic:       make(map[string]bool),
		Properties:           make(map[string]object.Object),
		PropVisibility:       make(map[string]int),
		StaticProperties:     make(map[string]object.Object),
		StaticPropVisibility: make(map[string]int),
	}

	// Apply Traits used by this trait (recursive traits)
	for _, traitIdent := range ts.Traits {
		obj := e.evalIdentifier(traitIdent, env)
		if isError(obj) {
			return obj
		}
		// If evalIdentifier returned a non-trait (e.g. a builtin function),
		// ignore it and try autoloading the actual trait.
		if _, isTrait := obj.(*object.Trait); !isTrait {
			obj = object.NULL
		}
		if obj == object.NULL {
			// Try autoloading the trait (same pattern as evalClassStatement)
			traitFQCN := e.resolveClassName(traitIdent.Value, env)
			traitNameLower := strings.ToLower(traitFQCN)
			e.resolveClass("\\"+traitFQCN, env, traitIdent, io.Discard)
			if loaded, found := env.GetRoot().Get(traitNameLower); found {
				obj = loaded
			} else if loaded, found := env.GetRoot().Get(traitFQCN); found {
				obj = loaded
			}
		}
		if obj == object.NULL {
			return e.newError(traitIdent, "Trait '%s' not found in source", traitIdent.Value)
		}
		t, ok := obj.(*object.Trait)
		if !ok {
			return e.newError(traitIdent, "'%s' is not a trait", traitIdent.Value)
		}
		e.applyTraitToTrait(trait, t)
	}

	for _, stmt := range ts.Body.Statements {
		switch s := stmt.(type) {
		case *ast.FunctionStatement:
			fn := &object.Function{
				Parameters:       s.Parameters,
				Body:             s.Body,
				Env:              env,
				IsAbstract:       s.IsAbstract,
				ReturnsReference: s.ReturnsReference,
				Namespace:        env.Namespace,
				Aliases:          env.Aliases,
				Name:             s.Name.Value,
			}
			traitMethodLower := strings.ToLower(s.Name.Value)
			trait.Methods[traitMethodLower] = fn

			// Set visibility
			visibility := object.VISIBILITY_PUBLIC
			if s.Modifier.Type == token.T_PROTECTED {
				visibility = object.VISIBILITY_PROTECTED
			} else if s.Modifier.Type == token.T_PRIVATE {
				visibility = object.VISIBILITY_PRIVATE
			}
			trait.MethodVisibility[traitMethodLower] = visibility
			trait.MethodIsStatic[traitMethodLower] = s.IsStatic

		case *ast.VariableStatement:
			val := e.Eval(s.Value, env, out)
			propName := strings.TrimPrefix(s.Name.Value, "$")

			// Set visibility
			visibility := object.VISIBILITY_PUBLIC
			if s.Modifier.Type == token.T_PROTECTED {
				visibility = object.VISIBILITY_PROTECTED
			} else if s.Modifier.Type == token.T_PRIVATE {
				visibility = object.VISIBILITY_PRIVATE
			}

			if s.IsStatic {
				trait.StaticProperties[propName] = val
				trait.StaticPropVisibility[propName] = visibility
			} else {
				trait.Properties[propName] = val
				trait.PropVisibility[propName] = visibility
			}
		}
	}

	env.GetRoot().Set(trait.Name, trait)
	// Also store under lowercase for case-insensitive lookup (PHP trait names are case-insensitive)
	lowerName := strings.ToLower(trait.Name)
	if lowerName != trait.Name {
		env.GetRoot().Set(lowerName, trait)
	}
	return trait
}

func (e *Evaluator) applyTraitToTrait(dst *object.Trait, src *object.Trait) {
	for name, fn := range src.Methods {
		dst.Methods[name] = fn
		dst.MethodVisibility[name] = src.MethodVisibility[name]
		dst.MethodIsStatic[name] = src.MethodIsStatic[name]
	}
	for name, val := range src.Properties {
		dst.Properties[name] = val
		dst.PropVisibility[name] = src.PropVisibility[name]
	}
	for name, val := range src.StaticProperties {
		dst.StaticProperties[name] = val
		dst.StaticPropVisibility[name] = src.StaticPropVisibility[name]
	}
}

func (e *Evaluator) applyTraitToClass(class *object.Class, trait *object.Trait) {
	for name, fn := range trait.Methods {
		// Deep copy function to set OwnerClass
		newFn := *fn
		newFn.OwnerClass = class
		class.Methods[name] = &newFn

		// Copy visibility info
		class.MethodVisibility[name] = trait.MethodVisibility[name]

		// If static, also add to static methods
		if trait.MethodIsStatic[name] {
			class.StaticMethods[name] = &newFn
		}
	}

	for name, val := range trait.Properties {
		class.Properties[name] = val
		class.PropVisibility[name] = trait.PropVisibility[name]
	}

	// Copy static properties from trait into the class's static storage
	for name, val := range trait.StaticProperties {
		class.StaticProperties[name] = val
		class.PropVisibility[name] = trait.StaticPropVisibility[name]
	}

	// Update magic method flags from trait methods
	if _, ok := trait.Methods["__call"]; ok {
		class.HasCall = true
	}
	if _, ok := trait.Methods["__get"]; ok {
		class.HasGet = true
	}
	if _, ok := trait.Methods["__set"]; ok {
		class.HasSet = true
	}
	if _, ok := trait.Methods["__tostring"]; ok {
		class.HasToString = true
	}
	if trait.MethodIsStatic["__callstatic"] {
		class.HasCallStatic = true
	}
}

func (e *Evaluator) evalInterfaceStatement(node *ast.InterfaceStatement, env *object.Environment) object.Object {
	name := node.Name.Value
	if env.Namespace != "" {
		name = env.Namespace + "\\" + name
	}
	inter := &object.Interface{
		Name:      name,
		Methods:   make(map[string]*object.FunctionSignature),
		Constants: make(map[string]object.Object),
	}

	// Process parent interfaces (extends)
	for _, ext := range node.Extends {
		parentName := e.resolveClassName(ext.Value, env)
		// Store for lazy resolution
		inter.ExtendNames = append(inter.ExtendNames, parentName)

		parentObj, found := env.GetClassOrInterface(parentName)
		if !found {
			// Try autoloading the parent interface
			rootEnv := env.GetRoot()
			for _, autoloader := range rootEnv.Autoloaders {
				e.applyFunction(node, autoloader, []object.Object{&object.String{Value: parentName}}, rootEnv, nil)
				parentObj, found = rootEnv.GetClassOrInterface(parentName)
				if found {
					break
				}
			}
		}
		if found {
			if parentIface, ok := parentObj.(*object.Interface); ok {
				inter.Parents = append(inter.Parents, parentIface)
				// Inherit constants from parent
				for k, v := range parentIface.Constants {
					inter.Constants[k] = v
				}
				// Inherit methods from parent
				for k, v := range parentIface.Methods {
					inter.Methods[k] = v
				}
			}
		}
	}

	for _, method := range node.Methods {
		inter.Methods[strings.ToLower(method.Name.Value)] = &object.FunctionSignature{
			Name:       method.Name.Value,
			ParamCount: len(method.Parameters),
		}
	}

	// Process constants
	for _, constStmt := range node.Constants {
		val := e.Eval(constStmt.Value, env, nil)
		inter.Constants[constStmt.Name.Value] = val
	}

	env.SetInterface(name, inter)
	return inter
}

func (e *Evaluator) evalInstanceofExpression(node *ast.InstanceofExpression, env *object.Environment, out io.Writer) object.Object {
	left := e.Eval(node.Left, env, out)
	if isError(left) {
		return left
	}

	instance, ok := left.(*object.Instance)
	if !ok {
		// Closures (Function objects) are instanceof Closure in PHP
		if _, isFn := left.(*object.Function); isFn {
			// Resolve the right side to check if it's "Closure"
			var targetName string
			if ident, isIdent := node.Right.(*ast.Identifier); isIdent {
				targetName = e.resolveClassName(ident.Value, env)
			} else {
				rightVal := e.Eval(node.Right, env, out)
				if s, isStr := rightVal.(*object.String); isStr {
					targetName = s.Value
				}
			}
			if strings.ToLower(targetName) == "closure" {
				return object.TRUE
			}
		}
		return object.FALSE
	}

	// For instanceof, the right side should always resolve as a class/interface name.
	// We handle Identifiers specially to avoid resolving to a same-named function.
	// BUT: if the identifier is a variable (T_VARIABLE, e.g. $cls), we must evaluate it
	// to get the string class name from the variable value.
	if ident, ok := node.Right.(*ast.Identifier); ok && ident.Token.Type != token.T_VARIABLE {
		className := e.resolveClassName(ident.Value, env)
		classNameLower := strings.ToLower(className)
		// Check class namespace first
		obj, found := env.GetRoot().GetClassOrInterface(classNameLower)
		if found {
			if cls, ok := obj.(*object.Class); ok {
				return nativeBoolToBooleanObject(e.instanceofClass(instance.Class, cls))
			}
			if inter, ok := obj.(*object.Interface); ok {
				return nativeBoolToBooleanObject(e.instanceofInterface(instance.Class, inter))
			}
		}
		// Try autoloading - className is already resolved, prefix with \\ to prevent double resolution
		lookupName := className
		if lookupName != "" && lookupName[0] != '\\' {
			lookupName = "\\" + lookupName
		}
		class, _ := e.resolveClass(lookupName, env, node, out)
		if class != nil {
			return nativeBoolToBooleanObject(e.instanceofClass(instance.Class, class))
		}
		return object.FALSE
	}

	right := e.Eval(node.Right, env, out)
	if isError(right) {
		return right
	}

	switch target := right.(type) {
	case *object.Class:
		return nativeBoolToBooleanObject(e.instanceofClass(instance.Class, target))
	case *object.Interface:
		return nativeBoolToBooleanObject(e.instanceofInterface(instance.Class, target))
	case *object.String:
		// Attempt to look up class by name string
		targetName := target.Value
		targetLower := strings.ToLower(targetName)
		obj, ok := env.GetRoot().GetClassOrInterface(targetLower)
		if ok && obj != nil {
			if cls, ok := obj.(*object.Class); ok {
				return nativeBoolToBooleanObject(e.instanceofClass(instance.Class, cls))
			}
			if inter, ok := obj.(*object.Interface); ok {
				return nativeBoolToBooleanObject(e.instanceofInterface(instance.Class, inter))
			}
		}
		// Try resolveClass (triggers autoloading if needed)
		resolveTarget := targetName
		if resolveTarget != "" && resolveTarget[0] != '\\' {
			resolveTarget = "\\" + resolveTarget
		}
		class, _ := e.resolveClass(resolveTarget, env, node, out)
		if class != nil {
			return nativeBoolToBooleanObject(e.instanceofClass(instance.Class, class))
		}
	}

	return object.FALSE
}

func (e *Evaluator) instanceofClass(class *object.Class, target *object.Class) bool {
	curr := class
	for curr != nil {
		if curr == target {
			return true
		}
		curr = curr.Parent
	}
	return false
}

func (e *Evaluator) instanceofInterface(class *object.Class, target *object.Interface) bool {
	curr := class
	for curr != nil {
		for _, inter := range curr.Implements {
			if e.interfaceExtends(inter, target) {
				return true
			}
		}
		curr = curr.Parent
	}
	return false
}

// interfaceExtends checks if iface is or extends target (recursive)
func (e *Evaluator) interfaceExtends(iface *object.Interface, target *object.Interface) bool {
	if iface == target {
		return true
	}
	// Name-based comparison as fallback (handles different pointer instances of the same interface)
	if strings.EqualFold(iface.Name, target.Name) {
		return true
	}
	// Strip leading backslash for comparison
	ifaceName := strings.TrimPrefix(strings.ToLower(iface.Name), "\\")
	targetName := strings.TrimPrefix(strings.ToLower(target.Name), "\\")
	if ifaceName == targetName {
		return true
	}
	for _, parent := range iface.Parents {
		if e.interfaceExtends(parent, target) {
			return true
		}
	}
	// Also check ExtendNames for unresolved parent interfaces
	for _, extName := range iface.ExtendNames {
		extNameLower := strings.TrimPrefix(strings.ToLower(extName), "\\")
		if extNameLower == targetName {
			return true
		}
	}
	return false
}
func (e *Evaluator) prepareValueForAssignment(val object.Object) object.Object {
	if _, ok := val.(*object.Reference); ok {
		return val
	}
	if arr, ok := val.(*object.Array); ok {
		return arr.DeepClone()
	}
	if hash, ok := val.(*object.Hash); ok {
		return hash.DeepClone()
	}
	return val
}
func (e *Evaluator) resolveClass(className string, env *object.Environment, node ast.Node, out io.Writer) (*object.Class, object.Object) {
	rootEnv := env.GetRoot()
	className = e.resolveClassName(className, env)
	classNameLower := strings.ToLower(className)

	// 1. Try class namespace lookup first (separate from function/variable namespace)
	obj, found := rootEnv.GetClassOrInterface(classNameLower)
	if found {
		if class, ok := obj.(*object.Class); ok {
			return class, nil
		}
	}

	// 2. Try autoloading if not found
	// Guard against recursive autoloading of the same class (PHP behavior).
	// Without this, autoloading class A -> requires file -> defines class B extends C ->
	// autoloads C -> autoloader references A -> autoloads A again -> infinite loop.
	if e.autoloadingClasses == nil {
		e.autoloadingClasses = make(map[string]bool)
	}
	if e.autoloadingClasses[classNameLower] {
		// Already trying to autoload this class; don't recurse
		return nil, e.newError(node, "Class not found: %s", className)
	}
	e.autoloadingClasses[classNameLower] = true
	defer delete(e.autoloadingClasses, classNameLower)

	// IMPORTANT: Autoloader callbacks must execute in global namespace context.
	// They were registered with class references resolved at registration time (e.g.
	// [AutoLoader::class, 'autoload'] stores "AutoLoader" as the class). If we invoke
	// them while currentNamespace is e.g. "MediaWiki\Settings\Config", class lookups
	// inside the callback would incorrectly resolve "AutoLoader" to
	// "MediaWiki\Settings\Config\AutoLoader". This is why CLI mode works (no namespace)
	// but web server mode fails (namespace is active during class-extends resolution).
	oldNamespace := env.Namespace
	oldAliases := env.Aliases
	env.Namespace = ""
	env.Aliases = make(map[string]string)
	defer func() {
		env.Namespace = oldNamespace
		env.Aliases = oldAliases
	}()

	// Pass original-cased className to autoloaders, not lowercased.
	// PHP autoloaders receive the exact class name as written in code to resolve file paths.
	autoloaders := rootEnv.Autoloaders
	if len(autoloaders) > 0 {
		for _, autoloader := range autoloaders {
			// Trigger autoloader with original case
			res := e.applyFunction(node, autoloader, []object.Object{&object.String{Value: className}}, rootEnv, out)
			if isError(res) {
				return nil, res
			}

			// Check class namespace first, then general store
			obj, found := rootEnv.GetClassOrInterface(classNameLower)
			if found {
				if class, ok := obj.(*object.Class); ok {
					return class, nil
				}
				// Found as interface - autoload was successful, the class/interface
				// is now registered. Return nil,nil so callers that need an interface
				// can re-check via GetClassOrInterface.
				return nil, nil
			}
		}
	} else {
		// FALLBACK: Legacy __autoload function
		if autoloadFn, ok := rootEnv.Get("__autoload"); ok {
			e.applyFunction(node, autoloadFn, []object.Object{&object.String{Value: className}}, rootEnv, out)

			// Check class namespace first, then general store
			obj, found := rootEnv.GetClassOrInterface(classNameLower)
			if found {
				if class, ok := obj.(*object.Class); ok {
					return class, nil
				}
			}
		}
	}

	return nil, e.newError(node, "Class not found: %s", className)
}

func (e *Evaluator) resolveClassName(name string, env *object.Environment) string {
	if name == "" {
		return ""
	}
	// PHP: namespace\func() means "current namespace\func()"
	if strings.HasPrefix(name, "namespace\\") {
		rest := name[len("namespace\\"):]
		if env.Namespace != "" {
			return env.Namespace + "\\" + rest
		}
		return rest
	}
	if name[0] == '\\' {
		name = strings.TrimLeft(name, "\\")
		if name == "" {
			return ""
		}
		return name
	}

	// Handle aliases (case-insensitive, since PHP class names are case-insensitive)
	parts := strings.Split(name, "\\")
	if alias, ok := env.Aliases[parts[0]]; ok {
		// Strip leading backslashes from alias value (FQCN uses \\ prefix but internal storage doesn't)
		alias = strings.TrimLeft(alias, "\\")
		if len(parts) > 1 {
			return alias + "\\" + strings.Join(parts[1:], "\\")
		}
		return alias
	}
	// Try case-insensitive alias lookup
	lowerFirst := strings.ToLower(parts[0])
	for aliasKey, aliasVal := range env.Aliases {
		if strings.ToLower(aliasKey) == lowerFirst {
			aliasVal = strings.TrimLeft(aliasVal, "\\")
			if len(parts) > 1 {
				return aliasVal + "\\" + strings.Join(parts[1:], "\\")
			}
			return aliasVal
		}
	}

	// Handle relative name - prepend namespace for both unqualified and
	// qualified names. In PHP, Data\Names in namespace MediaWiki\Languages
	// resolves to MediaWiki\Languages\Data\Names. Only fully-qualified names
	// (starting with \) bypass namespace resolution (handled at top of function).
	// NOTE: All string-based callers (call_user_func callbacks, dynamic new,
	// is_a, class_exists, etc.) now prefix with \ before calling resolveClass,
	// so they'll hit the HasPrefix check above and skip this.
	if env.Namespace != "" {
		return env.Namespace + "\\" + name
	}
	return name
}
