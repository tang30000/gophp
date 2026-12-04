package evaluator

import (
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"strings"
)

func (e *Evaluator) promoteArrayToHash(arrObj *object.Array) *object.Hash {
	newHash := &object.Hash{
		Data:    arrObj.Data,
		Pointer: arrObj.Pointer,
	}
	newHash.Detach()
	// Ensure Pairs map is initialized (Array objects don't use Pairs)
	if newHash.Data.Pairs == nil {
		newHash.Data.Pairs = make(map[object.HashKey]object.HashPair)
	}
	for i, el := range newHash.Data.Elements {
		key := &object.Integer{Value: int64(i)}
		hKey := key.HashKey()
		newHash.Data.Pairs[hKey] = object.HashPair{Key: key, Value: el}
		newHash.Data.Keys = append(newHash.Data.Keys, hKey)
	}
	newHash.Data.Elements = []object.Object{}
	return newHash
}

func (e *Evaluator) evalIssetExpression(node *ast.IssetExpression, env *object.Environment, out io.Writer) object.Object {
	for _, arg := range node.Arguments {
		switch expr := arg.(type) {
		case *ast.Identifier:
			val, ok := env.Get(expr.Value)
			if !ok || val == object.NULL {
				return object.FALSE
			}
		case *ast.VariableVariable:
			// isset($$key) — resolve the variable name, then check if that variable exists
			nameObj := e.Eval(expr.Name, env, out)
			if isError(nameObj) {
				return object.FALSE
			}
			varName := nameObj.ToPHPString()
			if !strings.HasPrefix(varName, "$") {
				varName = "$" + varName
			}
			val, ok := env.Get(varName)
			if !ok || val == object.NULL {
				return object.FALSE
			}
		case *ast.IndexExpression:
			// (cleaned comment)
			val := e.evalIndexExpressionSilent(expr, env, out)
			if isError(val) || val == object.NULL {
				return object.FALSE
			}
		case *ast.MemberIndexExpression:
			// (cleaned comment)
			val := e.Eval(expr, env, out)
			if isError(val) || val == nil || val == object.NULL {
				return object.FALSE
			}
			// Also check for MissingMember which means property doesn't exist
			if _, ok := val.(*object.MissingMember); ok {
				return object.FALSE
			}
		default:
			// (cleaned comment)
			return object.FALSE
		}
	}
	return object.TRUE
}

func (e *Evaluator) evalEmptyExpression(node *ast.EmptyExpression, env *object.Environment, out io.Writer) object.Object {
	// (cleaned comment)
	// (cleaned comment)
	// (cleaned comment)

	switch expr := node.Argument.(type) {
	case *ast.Identifier:
		val, ok := env.Get(expr.Value)
		if !ok || val == object.NULL {
			return object.TRUE
		}
		return nativeBoolToBooleanObject(isEmpty(val))
	case *ast.IndexExpression:
		val := e.Eval(expr, env, out)
		if isError(val) || val == object.NULL {
			return object.TRUE
		}
		return nativeBoolToBooleanObject(isEmpty(val))
	default:
		// (cleaned comment)
		val := e.Eval(expr, env, out)
		if isError(val) {
			return object.TRUE
		}
		return nativeBoolToBooleanObject(isEmpty(val))
	}
}

func isEmpty(obj object.Object) bool {
	switch o := obj.(type) {
	case *object.Null:
		return true
	case *object.Boolean:
		return !o.Value
	case *object.Integer:
		return o.Value == 0
	case *object.Float:
		return o.Value == 0.0
	case *object.String:
		return o.Value == "" || o.Value == "0"
	case *object.Array:
		return len(o.Data.Elements) == 0
	case *object.Hash:
		return len(o.Data.Pairs) == 0
	}
	return false
}

// ObjectToString is the public wrapper for objectToString, required by the object.Evaluator interface.
// It converts any PHP object to its string representation, calling __toString() on Instance objects.
func (e *Evaluator) ObjectToString(obj object.Object, env *object.Environment, out io.Writer) string {
	return e.objectToString(obj, env, out)
}

func (e *Evaluator) objectToString(obj object.Object, env *object.Environment, out io.Writer) string {
	// (cleaned comment)
	if str, ok := obj.(*object.String); ok {
		if str.RawBytes != nil {
			return string(str.RawBytes)
		}
		return str.Value
	}
	if instance, ok := obj.(*object.Instance); ok {
		if instance.Class.HasToString && !instance.InToString {
			if method := e.findMethod(instance.Class, "__toString"); method != nil {
				instance.InToString = true
				defer func() { instance.InToString = false }()
				bound := &object.BoundMethod{Instance: instance, Function: method}
				res := e.applyFunction(nil, bound, []object.Object{}, env, out)
				if isError(res) {
					return res.Inspect()
				}
				if str, ok := res.(*object.String); ok {
					return str.Value
				}
			}
		}
	}
	return obj.ToPHPString()
}

func (e *Evaluator) objectToBytes(obj object.Object, env *object.Environment, out io.Writer) []byte {
	if instance, ok := obj.(*object.Instance); ok {
		if instance.Class.HasToString && !instance.InToString {
			if method := e.findMethod(instance.Class, "__toString"); method != nil {
				instance.InToString = true
				defer func() { instance.InToString = false }()

				bound := &object.BoundMethod{Instance: instance, Function: method}
				// We pass nil as node since this is an implicit conversion
				res := e.applyFunction(nil, bound, []object.Object{}, env, out)

				if isError(res) {
					// In case of error, return error message to prevent crash
					return []byte(res.Inspect())
				}

				if str, ok := res.(*object.String); ok {
					return []byte(str.Value)
				}
				// Security check: PHP __toString must return a string.
				// If not, we fallback to default behavior but this usually emits a fatal error in PHP.
			}
		}
	}
	// @PROTECTED: BINARY_SAFE_STRING - RawBytes must be checked first to avoid
	// corrupting compressed/binary data (gzip, LZW) through Go string conversion.
	if str, ok := obj.(*object.String); ok {
		if str.RawBytes != nil {
			return str.RawBytes
		}
		return []byte(str.Value)
	}
	return obj.ToPHPBytes()
}

func (e *Evaluator) evalExpressions(exps []ast.Expression, env *object.Environment, out io.Writer) []object.Object {
	result := make([]object.Object, 0, len(exps))

	for _, e_node := range exps {
		// Handle spread operator: ...$args
		if spread, ok := e_node.(*ast.SpreadExpression); ok {
			val := e.Eval(spread.Right, env, out)
			if isError(val) {
				return []object.Object{val}
			}
			switch arr := val.(type) {
			case *object.Array:
				if arr.Data != nil {
					result = append(result, arr.Data.Elements...)
				}
			case *object.Hash:
				if arr.Data != nil {
					for _, k := range arr.Data.Keys {
						pair := arr.Data.Pairs[k]
						result = append(result, pair.Value)
					}
				}
			case *object.Generator:
				for arr.Next() {
					result = append(result, arr.Current)
				}
			default:
				result = append(result, val)
			}
			continue
		}
		evaluated := e.Eval(e_node, env, out)
		if isError(evaluated) {
			return []object.Object{evaluated}
		}
		result = append(result, evaluated)
	}

	return result
}

func (e *Evaluator) evalArguments(exps []ast.Expression, params []*ast.Parameter, env *object.Environment, out io.Writer) []object.Object {
	// Check if any named arguments are present
	hasNamed := false
	for _, exp := range exps {
		if _, ok := exp.(*ast.NamedArgument); ok {
			hasNamed = true
			break
		}
	}

	// If named arguments are present, reorder to match parameter positions
	if hasNamed && len(params) > 0 {
		reordered := make([]ast.Expression, len(params))
		// First pass: place positional arguments
		namedStart := len(exps) // index where named args start
		for i, exp := range exps {
			if _, ok := exp.(*ast.NamedArgument); ok {
				namedStart = i
				break
			}
			if i < len(params) {
				reordered[i] = exp
			}
		}
		// Second pass: place named arguments by matching parameter names
		for _, exp := range exps[namedStart:] {
			if na, ok := exp.(*ast.NamedArgument); ok {
				for j, param := range params {
					pname := param.Name.Value
					if len(pname) > 0 && pname[0] == '$' {
						pname = pname[1:]
					}
					if pname == na.Name {
						reordered[j] = na.Value
						break
					}
				}
			}
		}
		// Replace nil slots with nil markers (will use default values)
		exps = reordered
	}

	var result []object.Object

	for i, e_node := range exps {
		// Nil slot from named argument reordering: skip, let extendFunctionEnv use default
		if e_node == nil {
			result = append(result, nil)
			continue
		}
		// Handle spread operator: ...$args
		if spread, ok := e_node.(*ast.SpreadExpression); ok {
			val := e.Eval(spread.Right, env, out)
			if isError(val) {
				return []object.Object{val}
			}
			switch arr := val.(type) {
			case *object.Array:
				if arr.Data != nil {
					result = append(result, arr.Data.Elements...)
				}
			case *object.Hash:
				if arr.Data != nil {
					for _, k := range arr.Data.Keys {
						pair := arr.Data.Pairs[k]
						result = append(result, pair.Value)
					}
				}
			case *object.Generator:
				for arr.Next() {
					result = append(result, arr.Current)
				}
			default:
				result = append(result, val)
			}
			continue
		}

		isRef := false
		if i < len(params) && params[i].IsReference {
			isRef = true
		}

		var evaluated object.Object
		if isRef {
			evaluated = e.evalReferenceExpression(e_node, env, out)
		} else {
			evaluated = e.Eval(e_node, env, out)
		}

		if isError(evaluated) {
			return []object.Object{evaluated}
		}
		result = append(result, evaluated)
	}

	return result
}

func (e *Evaluator) evalBuiltinArguments(exps []ast.Expression, refArgs []bool, env *object.Environment, out io.Writer) []object.Object {
	result := make([]object.Object, 0, len(exps))

	for i, e_node := range exps {
		// Handle spread operator: ...$args
		if spread, ok := e_node.(*ast.SpreadExpression); ok {
			val := e.Eval(spread.Right, env, out)
			if isError(val) {
				return []object.Object{val}
			}
			switch arr := val.(type) {
			case *object.Array:
				if arr.Data != nil {
					result = append(result, arr.Data.Elements...)
				}
			case *object.Hash:
				if arr.Data != nil {
					for _, k := range arr.Data.Keys {
						pair := arr.Data.Pairs[k]
						result = append(result, pair.Value)
					}
				}
			case *object.Generator:
				for arr.Next() {
					result = append(result, arr.Current)
				}
			default:
				result = append(result, val)
			}
			continue
		}

		isRef := false
		if i < len(refArgs) && refArgs[i] {
			isRef = true
		}

		var evaluated object.Object
		if isRef {
			evaluated = e.evalReferenceExpression(e_node, env, out)
		} else {
			evaluated = e.Eval(e_node, env, out)
		}

		if isError(evaluated) {
			return []object.Object{evaluated}
		}
		result = append(result, evaluated)
	}

	return result
}

func (e *Evaluator) applyFunction(node ast.Node, fn object.Object, args []object.Object, env *object.Environment, out io.Writer) object.Object {
	// PHP-level nesting limit
	e.recursionDepth++
	defer e.decRecursionDepth()

	// Xdebug default is 256; use 512 as a reasonable safety net.
	if e.recursionDepth > 512 {
		return e.newError(node, "Maximum function nesting level of '512' reached, aborting!")
	}

	if fn == nil {
		return e.newError(node, "Call to a member function on null")
	}

	// (cleaned comment)
	if callExpr, ok := node.(*ast.CallExpression); ok {
		if callExpr.CachedBuiltin != nil {
			fn = callExpr.CachedBuiltin.(*object.Builtin)
		}
	}

	// If it's a null/missing identifier, try checking builtins and root env by name
	if fn == object.NULL {
		if callExpr, ok := node.(*ast.CallExpression); ok {
			if ident, ok := callExpr.Function.(*ast.Identifier); ok {
				funcName := ident.Value
				if builtin, ok := builtins[funcName]; ok {
					fn = builtin
					if builtin.IsNativeFast {
						callExpr.CachedBuiltin = builtin
					}
				} else if builtin, ok := builtins[strings.ToLower(funcName)]; ok {
					fn = builtin
				}
				// Fallback: check root env for user-defined global functions
				// (e.g., Laravel helpers loaded via Composer autoload files)
				if fn == object.NULL {
					rootEnv := env.GetRoot()
					if val, ok := rootEnv.Get(funcName); ok {
						fn = val
					} else if val, ok := rootEnv.Get(strings.ToLower(funcName)); ok {
						fn = val
					}
				}
			}
		}
	}

	// Handle __call magic method if fn is a MissingMember from an instance
	if mm, ok := fn.(*object.MissingMember); ok {
		if mm.Instance.Class.HasCall {
			if method := e.findMethod(mm.Instance.Class, "__call"); method != nil {
				// Arguments for __call: (name, array $args)
				argsArray := object.NewArray(args)
				bound := &object.BoundMethod{Instance: mm.Instance, Function: method}
				return e.applyFunction(node, bound, []object.Object{
					&object.String{Value: mm.Name},
					argsArray,
				}, env, out)
			}
		}
		// If no __call, try DOM method handling
		if result, handled := e.handleDOMMethod(mm.Instance, mm.Name, args, env, out); handled {
			return result
		}
		// If no __call, throw fatal error
		return e.newError(node, "Call to undefined method %s::%s()", mm.Instance.Class.Name, mm.Name)
	}

	// Handle __callStatic magic method if fn is a MissingStaticMember
	if msm, ok := fn.(*object.MissingStaticMember); ok {
		if msm.Class.HasCallStatic {
			if method := e.findStaticMethod(msm.Class, "__callStatic"); method != nil {
				// Prevent infinite recursion if __callStatic itself is missing (should not happen if HasCallStatic is true)
				// Arguments for __callStatic: (name, array $args)
				argsArray := object.NewArray(args)
				bound := &object.BoundStaticMethod{CalledClass: msm.Class, Function: method}
				return e.applyFunction(node, bound, []object.Object{
					&object.String{Value: msm.Name},
					argsArray,
				}, env, out)
			}
		}
		// If no __callStatic, throw fatal error
		return e.newError(node, "Call to undefined method %s::%s()", msm.Class.Name, msm.Name)
	}

	switch fn := fn.(type) {
	case *object.Function:
		// Check if this is a generator function (contains yield)
		if fn.Body != nil && !fn.GeneratorChecked {
			fn.GeneratorChecked = true
			fn.IsGenerator = containsYield(fn.Body.Statements)
		}

		if fn.IsGenerator {
			// Generator function: return a Generator object instead of executing
			return e.createGenerator(fn, args, env, out, nil)
		}

		// Regular PHP function (not a method)
		extendedEnv := e.extendFunctionEnv(fn, args, out)
		extendedEnv.Namespace = fn.Namespace
		extendedEnv.Aliases = fn.Aliases
		defer e.cleanupScope(extendedEnv, io.Discard)
		// Track call stack for debug_backtrace
		e.pushCallStack(fn.Name)
		defer e.popCallStack()
		// Set __FUNCTION__ for the magic constant
		if fn.Name != "" {
			extendedEnv.Set("__FUNCTION__", &object.String{Value: fn.Name})
		}
		// If it has an owner class, it's a static method called directly or somehow
		if fn.OwnerClass != nil {
			extendedEnv.Set("__CLASS__", fn.OwnerClass)
			extendedEnv.Set("__STATIC_CLASS__", fn.OwnerClass)
			// Set __METHOD__ = ClassName::methodName
			if fn.Name != "" {
				extendedEnv.Set("__METHOD__", &object.String{Value: fn.OwnerClass.Name + "::" + fn.Name})
			}
		}
		// If this closure was bound via Closure::bind with a scope class,
		// grant it access to private/protected members of that class
		if fn.BindScope != nil {
			extendedEnv.CurrentContextClass = fn.BindScope
		}
		// If this closure was bound via Closure::bindTo with a $newThis,
		// inject it as $this so the closure can access the bound object.
		// This is essential for Laravel's Macroable::__call() which uses
		// $macro->bindTo($this, static::class) to rebind closures.
		if fn.BoundThis != nil {
			extendedEnv.Set("$this", fn.BoundThis)
		}
		// Arrow function: evaluate the expression and return implicitly
		if fn.ArrowExpr != nil {
			extendedEnv.AllowLexicalLookup = true
			return e.Eval(fn.ArrowExpr, extendedEnv, out)
		}
		evaluated := e.Eval(fn.Body, extendedEnv, out)
		return e.unwrapReturnValue(evaluated)
	case *object.BoundMethod:
		// Check if this is a built-in method
		if fn.Function.BuiltinFn != nil {
			params := object.BuiltinParams{
				Writer:   out,
				Args:     args,
				Env:      env,
				Context:  e,
				Instance: fn.Instance,
			}
			return fn.Function.BuiltinFn(params)
		}
		// Check if this is a generator method (contains yield)
		if fn.Function.Body != nil && !fn.Function.GeneratorChecked {
			fn.Function.GeneratorChecked = true
			fn.Function.IsGenerator = containsYield(fn.Function.Body.Statements)
		}
		if fn.Function.IsGenerator {
			return e.createGenerator(fn.Function, args, env, out, fn.Instance)
		}
		// Regular PHP method
		extendedEnv := e.extendFunctionEnv(fn.Function, args, out)
		extendedEnv.Namespace = fn.Function.Namespace
		extendedEnv.Aliases = fn.Function.Aliases
		defer e.cleanupScope(extendedEnv, io.Discard)
		extendedEnv.Set("$this", fn.Instance)
		// PHP 8.0 constructor promotion: assign promoted params to $this
		if fn.Function.Parameters != nil {
			for _, p := range fn.Function.Parameters {
				if p.PromotionVisibility != "" {
					paramName := p.Name.Value
					if len(paramName) > 0 && paramName[0] == '$' {
						paramName = paramName[1:]
					}
					if val, ok := extendedEnv.Get(p.Name.Value); ok {
						fn.Instance.Properties[paramName] = val
					}
				}
			}
		}
		extendedEnv.Set("__CLASS__", fn.Function.OwnerClass)
		extendedEnv.Set("__STATIC_CLASS__", fn.Instance.Class)
		// Track call stack for debug_backtrace
		e.pushCallStack(fn.Function.Name)
		defer e.popCallStack()
		// Set __FUNCTION__ and __METHOD__ for magic constants
		if fn.Function.Name != "" {
			extendedEnv.Set("__FUNCTION__", &object.String{Value: fn.Function.Name})
			if fn.Function.OwnerClass != nil {
				extendedEnv.Set("__METHOD__", &object.String{Value: fn.Function.OwnerClass.Name + "::" + fn.Function.Name})
			}
		}
		// Maintain compatibility with existing code
		extendedEnv.CurrentContextClass = fn.Function.OwnerClass
		evaluated := e.Eval(fn.Function.Body, extendedEnv, out)
		return e.unwrapReturnValue(evaluated)
	case *object.BoundStaticMethod:
		// Check if this is a builtin static method (e.g. Closure::bind, Normalizer::normalize)
		if fn.Function.BuiltinFn != nil {
			return fn.Function.BuiltinFn(object.BuiltinParams{
				Args:    args,
				Env:     env,
				Writer:  out,
				Context: e,
			})
		}
		// Check if this is a generator static method (contains yield)
		if fn.Function.Body != nil && !fn.Function.GeneratorChecked {
			fn.Function.GeneratorChecked = true
			fn.Function.IsGenerator = containsYield(fn.Function.Body.Statements)
		}
		if fn.Function.IsGenerator {
			return e.createGenerator(fn.Function, args, env, out, nil)
		}
		// Regular PHP static method with LSB context
		extendedEnv := e.extendFunctionEnv(fn.Function, args, out)
		extendedEnv.Namespace = fn.Function.Namespace
		extendedEnv.Aliases = fn.Function.Aliases
		defer e.cleanupScope(extendedEnv, io.Discard)
		extendedEnv.Set("__CLASS__", fn.Function.OwnerClass)
		extendedEnv.Set("__STATIC_CLASS__", fn.CalledClass)
		// Track call stack for debug_backtrace
		e.pushCallStack(fn.Function.Name)
		defer e.popCallStack()
		// Set __FUNCTION__ and __METHOD__ for magic constants
		if fn.Function.Name != "" {
			extendedEnv.Set("__FUNCTION__", &object.String{Value: fn.Function.Name})
			if fn.Function.OwnerClass != nil {
				extendedEnv.Set("__METHOD__", &object.String{Value: fn.Function.OwnerClass.Name + "::" + fn.Function.Name})
			}
		}
		extendedEnv.CurrentContextClass = fn.Function.OwnerClass
		// If the caller's env has $this and the instance belongs to this class hierarchy,
		// forward $this into the static method's env. This is essential for parent::__construct()
		// calls which need $this to be available for property assignment.
		if thisObj, ok := env.Get("$this"); ok && thisObj.Type() == object.INSTANCE_OBJ {
			inst := thisObj.(*object.Instance)
			if e.isInstanceOfClass(inst, fn.CalledClass) {
				extendedEnv.Set("$this", inst)
			}
		}
		evaluated := e.Eval(fn.Function.Body, extendedEnv, out)
		return e.unwrapReturnValue(evaluated)
	case *object.Builtin:
		// (cleaned comment)
		if fn.MaxArgs > 0 && len(args) > fn.MaxArgs {
			io.WriteString(out, "Warning: Optional parameters omitted\n")
		}
		params := object.BuiltinParams{
			Writer:  out,
			Args:    args,
			Env:     env,
			Context: e,
		}
		return fn.Fn(params)
	case *object.String:
		// Variable function call: $func_name()
		funcName := fn.Value

		// Handle 'Class::method' static callback syntax
		if colonIdx := strings.Index(funcName, "::"); colonIdx > 0 {
			className := funcName[:colonIdx]
			methodName := funcName[colonIdx+2:]
			// String-based class names are already FQCNs, prefix with \\ to bypass namespace resolution
			if className != "" && className[0] != '\\' {
				className = "\\" + className
			}
			class, errObj := e.resolveClass(className, env, node, out)
			if errObj != nil {
				return errObj
			}
			if class != nil {
				method := e.findStaticMethod(class, methodName)
				if method == nil {
					method = e.findMethod(class, methodName)
				}
				if method != nil {
					bound := &object.BoundStaticMethod{CalledClass: class, Function: method}
					return e.applyFunction(node, bound, args, env, out)
				}
				return e.newError(node, "Call to undefined method %s::%s()", className, methodName)
			}
		}

		callable, ok := env.Get(funcName)
		if !ok {
			// Look for builtin
			if builtin, ok := builtins[funcName]; ok {
				return e.applyFunction(node, builtin, args, env, out)
			}
			return e.newError(node, "Call to undefined function %s()", funcName)
		}
		return e.applyFunction(node, callable, args, env, out)
	case *object.Array:
		// PHP array callback: array('ClassName', 'method') or array($instance, 'method')
		return e.callArrayCallback(node, fn.Data.Elements, args, env, out)
	case *object.Hash:
		// PHP hash callback: same as array but from hash representation
		elements := make([]object.Object, 0, 2)
		for _, k := range fn.Data.Keys {
			pair := fn.Data.Pairs[k]
			elements = append(elements, pair.Value)
		}
		return e.callArrayCallback(node, elements, args, env, out)
	case *object.Instance:
		// Invokable object: $obj() calls __invoke()
		if invokeMethod := e.findMethod(fn.Class, "__invoke"); invokeMethod != nil {
			bound := &object.BoundMethod{Instance: fn, Function: invokeMethod}
			return e.applyFunction(node, bound, args, env, out)
		}
		return e.newError(node, "Call to undefined method %s::__invoke()", fn.Class.Name)
	default:
		if callExpr, ok := node.(*ast.CallExpression); ok {
			switch fnNode := callExpr.Function.(type) {
			case *ast.Identifier:
				return e.newError(node, "Call to undefined function %s()", fnNode.Value)
			case *ast.MemberIndexExpression:
				var memberName string
				if ident, ok := fnNode.Member.(*ast.Identifier); ok {
					memberName = ident.Value
				} else {
					memberName = "expression"
				}
				return e.newError(node, "Call to a member function %s() on %s", memberName, fn.Type())
			}
		}
		return e.newError(node, "not a function: %s", fn.Type())
	}
}

// callArrayCallback handles PHP array callables: array('ClassName', 'method') or array($instance, 'method')
func (e *Evaluator) callArrayCallback(node ast.Node, elements []object.Object, args []object.Object, env *object.Environment, out io.Writer) object.Object {
	if len(elements) != 2 {
		return e.newError(node, "Array callback must have exactly 2 elements")
	}

	methodStr, ok := elements[1].(*object.String)
	if !ok {
		return e.newError(node, "Array callback second element must be a string method name")
	}
	methodName := methodStr.Value

	// Dereference the target if it's a Reference (e.g., array(&$this, 'method'))
	target := elements[0]
	if ref, ok := target.(*object.Reference); ok {
		target = ref.Value.Value
	}

	switch target := target.(type) {
	case *object.String:
		// Static method call: array('ClassName', 'method')
		className := target.Value
		// String-based class names are already FQCNs, prefix with \\ to bypass namespace resolution
		if className != "" && className[0] != '\\' {
			className = "\\" + className
		}
		class, err := e.resolveClass(className, env, node, out)
		if err != nil {
			return err
		}
		if class == nil {
			return e.newError(node, "Class not found: %s", className)
		}
		// Find the static method
		method := e.findStaticMethod(class, methodName)
		if method == nil {
			// Also try regular methods (PHP allows calling non-static methods statically in some contexts)
			method = e.findMethod(class, methodName)
		}
		if method == nil {
			return e.newError(node, "Call to undefined method %s::%s()", className, methodName)
		}
		bound := &object.BoundStaticMethod{CalledClass: class, Function: method}
		return e.applyFunction(node, bound, args, env, out)
	case *object.Instance:
		// Instance method call: array($instance, 'method')
		method := e.findMethod(target.Class, methodName)
		if method == nil {
			return e.newError(node, "Call to undefined method %s::%s()", target.Class.Name, methodName)
		}
		bound := &object.BoundMethod{Instance: target, Function: method}
		return e.applyFunction(node, bound, args, env, out)
	case *object.Class:
		// Static method call with Class object: array(ClassName::class, 'method')
		method := e.findStaticMethod(target, methodName)
		if method == nil {
			// Also try regular methods (PHP allows calling non-static methods statically in some contexts)
			method = e.findMethod(target, methodName)
		}
		if method == nil {
			return e.newError(node, "Call to undefined method %s::%s()", target.Name, methodName)
		}
		bound := &object.BoundStaticMethod{CalledClass: target, Function: method}
		return e.applyFunction(node, bound, args, env, out)
	default:
		// PHP: invalid callback targets silently return null (e.g. when target is FALSE)
		warning(out, "Invalid callback: array target is %s, expected object or string", target.Type())
		return object.NULL
	}
}

func (e *Evaluator) extendFunctionEnv(fn *object.Function, args []object.Object, out io.Writer) *object.Environment {
	env := object.NewEnclosedEnvironment(fn.Env)
	env.IsLocalScope = true
	env.ActiveFunction = fn
	env.ActiveArgs = args

	// (cleaned comment)
	if len(fn.FreeVariables) > 0 {
		env.AllowLexicalLookup = true
		// (cleaned comment)
		for _, fv := range fn.FreeVariables {
			if obj, ok := fn.Env.GetRaw(fv.Name.Value); ok {
				e.setRawVar(env, fv.Name.Value, obj, out)
			}
		}
	}

	// If the closure was defined inside a class method, $this was captured in fn.Env.
	// We must explicitly bind it so $this->prop works (IsLocalScope blocks $ lookups).
	if thisObj, ok := fn.Env.Get("$this"); ok {
		env.Set("$this", thisObj)
	}

	for paramIdx, param := range fn.Parameters {
		if param.IsVariadic {
			variadicArgs := []object.Object{}
			if paramIdx < len(args) {
				for _, arg := range args[paramIdx:] {
					variadicArgs = append(variadicArgs, e.prepareValueForAssignment(arg))
				}
			}
			e.setVar(env, param.Name.Value, &object.Array{Data: &object.ArrayData{Elements: variadicArgs, RefCount: 1}}, out)
			break // Variadic must be the last parameter
		}

		if paramIdx < len(args) && args[paramIdx] != nil {
			arg := args[paramIdx]
			if ref, ok := arg.(*object.Reference); ok {
				env.SetReference(param.Name.Value, ref)
			} else {
				e.setVar(env, param.Name.Value, e.prepareValueForAssignment(arg), out)
			}
		} else {
			if param.Default != nil {
				// Evaluate default in function's definition scope.
				// Temporarily set namespace and aliases to match function's definition context
				// so class references like OutputInterface::CONST resolve correctly.
				oldNs := fn.Env.Namespace
				oldAliases := fn.Env.Aliases
				if fn.Namespace != "" {
					fn.Env.Namespace = fn.Namespace
				}
				if fn.Aliases != nil {
					fn.Env.Aliases = fn.Aliases
				}
				// If the function belongs to a class, ensure __CLASS__ is set
				// so self::CONST references in default values resolve correctly.
				if fn.OwnerClass != nil {
					oldClass, hadClass := fn.Env.Get("__CLASS__")
					fn.Env.Set("__CLASS__", fn.OwnerClass)
					val := e.Eval(param.Default, fn.Env, nil)
					if hadClass {
						fn.Env.Set("__CLASS__", oldClass)
					} else {
						fn.Env.Set("__CLASS__", object.NULL)
					}
					e.setVar(env, param.Name.Value, e.prepareValueForAssignment(val), out)
				} else {
					val := e.Eval(param.Default, fn.Env, nil)
					e.setVar(env, param.Name.Value, e.prepareValueForAssignment(val), out)
				}
				// Restore namespace and aliases
				fn.Env.Namespace = oldNs
				fn.Env.Aliases = oldAliases
			} else {
				e.setVar(env, param.Name.Value, object.NULL, out)
			}
		}
	}

	return env
}

func (e *Evaluator) unwrapReturnValue(obj object.Object) object.Object {
	if returnValue, ok := obj.(*object.ReturnValue); ok {
		return returnValue.Value
	}

	// In PHP, a function without an explicit "return" statement always returns null.
	// Propagate errors, exits, and throws so they aren't swallowed.
	if obj != nil {
		rt := obj.Type()
		if rt == object.ERROR_OBJ || rt == object.EXIT_OBJ || rt == object.THROW_OBJ {
			return obj
		}
	}

	return object.NULL
}
