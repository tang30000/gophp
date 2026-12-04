package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"strings"
)

func isTruthy(obj object.Object) bool {
	if obj == nil {
		return false
	}
	switch obj := obj.(type) {
	case *object.Boolean:
		return obj.Value
	case *object.Integer:
		return obj.Value != 0
	case *object.Float:
		return obj.Value != 0.0
	case *object.String:
		return obj.Value != "" && obj.Value != "0"
	case *object.Array:
		return len(obj.Data.Elements) > 0
	case *object.Hash:
		return len(obj.Data.Pairs) > 0
	case *object.Null:
		return false
	default:
		return true
	}
}

func nativeBoolToBooleanObject(input bool) *object.Boolean {
	if input {
		return object.TRUE
	}
	return object.FALSE
}

func (e *Evaluator) evalExitExpression(node *ast.ExitExpression, env *object.Environment, out io.Writer) object.Object {
	if node.Argument != nil {
		val := e.Eval(node.Argument, env, out)
		if isError(val) {
			return val
		}
		// (cleaned comment)
		// (cleaned comment)
		if val.Type() == object.STRING_OBJ {
			io.WriteString(out, val.(*object.String).Value)
		} else if val.Type() == object.INTEGER_OBJ {
			// io.WriteString(out, val.Inspect()) // PHP exit(1) doesn't print 1, it sets status
			// For now, we just pass it in Exit object
		} else {
			// Catch-all: PHP exit($var) prints string representation
			io.WriteString(out, e.objectToString(val, env, out))
		}
		return &object.Exit{Value: val}
	}
	return &object.Exit{Value: object.NULL}
}

func isError(obj object.Object) bool {
	if obj != nil {
		t := obj.Type()
		return t == object.ERROR_OBJ || t == object.EXIT_OBJ || t == object.THROW_OBJ
	}
	return false
}

func (e *Evaluator) evalFunctionStatement(node *ast.FunctionStatement, env *object.Environment, out io.Writer) object.Object {
	returnType := ""
	if node.ReturnType != nil {
		returnType = node.ReturnType.Value
		if node.IsReturnTypeNullable {
			returnType = "?" + returnType
		}
	}
	fn := &object.Function{
		Parameters:       node.Parameters,
		Body:             node.Body,
		Env:              env,
		Namespace:        env.Namespace,
		Aliases:          make(map[string]string),
		ReturnsReference: node.ReturnsReference,
		Name:             node.Name.Value,
		ReturnType:       returnType,
	}
	for k, v := range env.Aliases {
		fn.Aliases[k] = v
	}
	name := node.Name.Value
	if env.Namespace != "" {
		name = env.Namespace + "\\" + name
	}
	root := env.GetRoot()
	root.Set(name, fn)
	// PHP function names are case-insensitive; also store under lowercase key
	lowerName := strings.ToLower(name)
	if lowerName != name {
		root.Set(lowerName, fn)
	}
	return object.NULL
}

func (e *Evaluator) evalGlobalStatement(node *ast.GlobalStatement, env *object.Environment) object.Object {
	root := env.GetRoot()
	for _, v := range node.Variables {
		name := v.Value
		if !strings.HasPrefix(name, "$") {
			name = "$" + name
		}

		// Handle variable variables: global $$var
		if strings.HasPrefix(name, "$$") {
			// The inner variable name is the part after the first $
			innerVarName := name[1:] // e.g., "$$var" -> "$var"
			innerVal, ok := env.Get(innerVarName)
			if !ok {
				continue
			}
			// The inner variable's value is the name of the global variable
			actualName := "$" + e.objectToString(innerVal, env, nil)
			ref, _ := root.GetReference(actualName)
			env.SetReference(actualName, ref)
			continue
		}

		// (cleaned comment)
		ref, _ := root.GetReference(name)
		// (cleaned comment)
		env.SetReference(name, ref)
	}
	return object.NULL
}

func (e *Evaluator) evalStaticStatement(node *ast.StaticStatement, env *object.Environment, out io.Writer) object.Object {
	fn := env.ActiveFunction
	if fn == nil {
		return e.newError(node, "Static variables can only be defined in functions")
	}

	// Store static vars in the root Environment under a unique key per function+varname.
	// The root Environment is recreated each request, so static vars naturally reset
	// per request. Using fn.Body pointer identifies the specific function definition.
	root := env.GetRoot()

	for _, decl := range node.Declarations {
		varName := decl.Name.Value
		if !strings.HasPrefix(varName, "$") {
			varName = "$" + varName
		}

		// Unique key: __staticvar__<fn_body_ptr>::<varname>
		storeKey := fmt.Sprintf("__staticvar__%p::%s", fn.Body, varName)

		// Check if this static variable was already initialized for this request.
		// We must use GetRaw (not GetReference) because GetReference always
		// returns ok=true, creating a NULL reference for missing keys.
		existing, alreadyInit := root.GetRaw(storeKey)
		var ref *object.Reference
		if alreadyInit {
			if r, ok := existing.(*object.Reference); ok {
				ref = r
			} else {
				ref = &object.Reference{Value: &object.Cell{Value: existing}}
			}
		} else {
			// Initialize static variable only once per request
			var val object.Object = object.NULL
			if decl.Value != nil {
				val = e.Eval(decl.Value, env, out)
				if isError(val) {
					return val
				}
			}
			ref = &object.Reference{Value: &object.Cell{Value: val}}
			root.SetReference(storeKey, ref)
		}

		// Bind the reference to the current local scope
		env.SetReference(varName, ref)
	}

	return object.NULL
}

func (e *Evaluator) evalSwitchStatement(node *ast.SwitchStatement, env *object.Environment, out io.Writer) object.Object {
	discriminant := e.Eval(node.Discriminant, env, out)
	if isError(discriminant) {
		return discriminant
	}

	matchIdx := -1
	defaultIdx := -1

	// (cleaned comment)
	for i, caseStmt := range node.Cases {
		if caseStmt.Value != nil {
			caseVal := e.Eval(caseStmt.Value, env, out)
			if isError(caseVal) {
				return caseVal
			}

			// (cleaned comment)
			if e.evalWeakEquality(discriminant, caseVal) == object.TRUE {
				matchIdx = i
				break
			}
		} else {
			// (cleaned comment)
			defaultIdx = i
		}
	}

	// (cleaned comment)
	if matchIdx == -1 {
		matchIdx = defaultIdx
	}

	// (cleaned comment)
	if matchIdx != -1 {
		for i := matchIdx; i < len(node.Cases); i++ {
			res := e.evalSwitchCaseBody(node.Cases[i].Body, env, out)
			if res != nil {
				// Handle break with possible multi-level
				if broke, propagated := consumeBreak(res); broke {
					if propagated != nil {
						return propagated // Propagate to outer loop
					}
					return object.NULL // Consumed at switch level
				}
				// In PHP, continue inside switch acts like break
				if cont, propagated := consumeContinue(res); cont {
					if propagated != nil {
						return propagated
					}
					return object.NULL
				}
				// (cleaned comment)
				t := res.Type()
				if t == object.RETURN_OBJ || t == object.ERROR_OBJ || t == object.EXIT_OBJ || t == object.THROW_OBJ {
					return res
				}
			}
		}
	}

	return object.NULL
}

func (e *Evaluator) evalSwitchCaseBody(stmts []ast.Statement, env *object.Environment, out io.Writer) object.Object {
	var result object.Object
	for _, statement := range stmts {
		result = e.Eval(statement, env, out)
		if result != nil {
			t := result.Type()
			// (cleaned comment)
			if t == object.RETURN_OBJ || t == object.ERROR_OBJ || t == object.BREAK_OBJ || t == object.CONTINUE_OBJ || t == object.EXIT_OBJ || t == object.THROW_OBJ {
				return result
			}
		}
	}
	return result
}

func (e *Evaluator) evalCloneExpression(node *ast.CloneExpression, env *object.Environment, out io.Writer) object.Object {
	obj := e.Eval(node.Value, env, out)
	if isError(obj) {
		return obj
	}

	switch target := obj.(type) {
	case *object.Instance:
		newObj := target.Clone()
		// Call __clone magic method if it exists
		if cloneMethod := e.findMethod(newObj.Class, "__clone"); cloneMethod != nil {
			bound := &object.BoundMethod{Instance: newObj, Function: cloneMethod}
			e.applyFunction(node, bound, []object.Object{}, env, out)
		}
		return newObj
	case *object.Hash:
		// Clone a hash (used when stdClass is represented as hash via (object) cast)
		return target.Clone()
	case *object.Array:
		return target.Clone()
	default:
		return e.newError(node, "clone: Only objects can be cloned")
	}
}

func (e *Evaluator) evalMatchExpression(node *ast.MatchExpression, env *object.Environment, out io.Writer) object.Object {
	condVal := e.Eval(node.Condition, env, out)
	if isError(condVal) {
		return condVal
	}

	var defaultArm *ast.MatchArm

	for _, arm := range node.Arms {
		if arm.IsDefault {
			defaultArm = arm
			continue
		}

		for _, conditionExpr := range arm.Conditions {
			armCondVal := e.Eval(conditionExpr, env, out)
			if isError(armCondVal) {
				return armCondVal
			}

			// PHP match uses strict comparison (===)
			if e.evalInfixExpression(node, "===", condVal, armCondVal, env, out) == object.TRUE {
				return e.Eval(arm.Body, env, out)
			}
		}
	}

	if defaultArm != nil {
		return e.Eval(defaultArm.Body, env, out)
	}

	return e.newError(node, "Unhandled match expression")
}

func (e *Evaluator) evalFunctionLiteral(node *ast.FunctionLiteral, env *object.Environment) object.Object {
	if node.IsArrow {
		return e.evalArrowFunction(node, env)
	}
	// (cleaned comment)
	// (cleaned comment)
	// (cleaned comment)
	closureEnv := object.NewEnclosedEnvironment(env)

	// PHP closures defined inside class methods automatically capture $this
	if thisObj, ok := env.Get("$this"); ok {
		closureEnv.Set("$this", thisObj)
	}

	for _, fv := range node.FreeVariables {
		if fv.IsReference {
			ref, _ := env.GetReference(fv.Name.Value)
			closureEnv.SetReference(fv.Name.Value, ref)
		} else {
			val, ok := env.Get(fv.Name.Value)
			if ok {
				closureEnv.Set(fv.Name.Value, val)
			} else {
				return e.newError(node, "undefined variable: %s", fv.Name.Value)
			}
		}
	}

	returnType := ""
	if node.ReturnType != nil {
		returnType = node.ReturnType.Value
		if node.IsReturnTypeNullable {
			returnType = "?" + returnType
		}
	}
	fn := &object.Function{
		Parameters:    node.Parameters,
		FreeVariables: node.FreeVariables,
		Body:          node.Body,
		Env:           closureEnv,
		Namespace:     env.Namespace,
		Aliases:       make(map[string]string),
		ReturnType:    returnType,
	}
	for k, v := range env.Aliases {
		fn.Aliases[k] = v
	}
	return fn
}

func (e *Evaluator) evalThrowStatement(node *ast.ThrowStatement, env *object.Environment, out io.Writer) object.Object {
	val := e.Eval(node.Expression, env, out)
	if isError(val) {
		return val
	}
	return &object.ThrownValue{Value: val}
}

func (e *Evaluator) evalTryCatchStatement(tcs *ast.TryCatchStatement, env *object.Environment, out io.Writer) object.Object {
	// (cleaned comment)
	result := e.Eval(tcs.Try, env, out)

	var finalResult object.Object = result

	// (cleaned comment)
	if result != nil && result.Type() == object.THROW_OBJ {
		thrown := result.(*object.ThrownValue)
		caught := false

		for _, cb := range tcs.Catches {
			// (cleaned comment)
			if cb.Type != nil {
				// Resolve the catch type against use aliases and current namespace
				resolvedType := e.resolveClassName(cb.Type.Value, env)
				if !e.isInstanceOf(thrown.Value, resolvedType) {
					continue
				}
			}

			// (cleaned comment)
			caught = true
			if cb.ExceptionVar != nil {
				e.setVar(env, cb.ExceptionVar.Value, thrown.Value, out)
			}
			finalResult = e.Eval(cb.Body, env, out)
			break
		}

		// (cleaned comment)
		if !caught {
			finalResult = result
		}
	}

	// (cleaned comment)
	if tcs.Finally != nil {
		finallyRes := e.Eval(tcs.Finally, env, out)
		// (cleaned comment)
		if finallyRes != nil {
			t := finallyRes.Type()
			if t == object.RETURN_OBJ || t == object.ERROR_OBJ || t == object.EXIT_OBJ || t == object.THROW_OBJ {
				return finallyRes
			}
		}
	}

	return finalResult
}

func (e *Evaluator) isInstanceOf(obj object.Object, className string) bool {
	instance, ok := obj.(*object.Instance)
	if !ok {
		// Closures are instanceof Closure
		if _, isFn := obj.(*object.Function); isFn {
			return strings.EqualFold(className, "Closure")
		}
		return false
	}

	// Normalize: strip leading backslash from FQCN (PHP treats \Foo\Bar and Foo\Bar the same)
	className = strings.TrimPrefix(className, "\\")

	curr := instance.Class
	for curr != nil {
		currName := strings.TrimPrefix(curr.Name, "\\")
		if currName == className {
			return true
		}
		// Check implemented interfaces (and their parents) at each level
		for _, iface := range curr.Implements {
			if e.interfaceNameMatches(iface, className) {
				return true
			}
		}
		curr = curr.Parent
	}
	return false
}

// interfaceNameMatches checks if iface or any of its parents matches the given name
func (e *Evaluator) interfaceNameMatches(iface *object.Interface, name string) bool {
	ifaceName := strings.TrimPrefix(iface.Name, "\\")
	if ifaceName == name {
		return true
	}
	for _, parent := range iface.Parents {
		if e.interfaceNameMatches(parent, name) {
			return true
		}
	}
	return false
}

// interfaceNameMatchesFold is like interfaceNameMatches but case-insensitive
func (e *Evaluator) interfaceNameMatchesFold(iface *object.Interface, name string) bool {
	if strings.EqualFold(iface.Name, name) {
		return true
	}
	for _, parent := range iface.Parents {
		if e.interfaceNameMatchesFold(parent, name) {
			return true
		}
	}
	return false
}

// evalArrowFunction handles fn($x) => expr
// Arrow functions automatically capture all variables from the outer scope by value
func (e *Evaluator) evalArrowFunction(node *ast.FunctionLiteral, env *object.Environment) object.Object {
	closureEnv := object.NewEnclosedEnvironment(env)

	// Copy all variables from the current scope
	for name, val := range env.AllVars() {
		closureEnv.Set(name, val)
	}

	fn := &object.Function{
		Parameters: node.Parameters,
		ArrowExpr:  node.ArrowExpr,
		Env:        closureEnv,
		Namespace:  env.Namespace,
		Aliases:    make(map[string]string),
	}
	for k, v := range env.Aliases {
		fn.Aliases[k] = v
	}
	return fn
}
