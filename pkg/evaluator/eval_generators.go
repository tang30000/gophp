package evaluator

import (
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
	"io"
)

// containsYield checks if a block of statements contains any yield or yield from expressions.
// This is used to determine if a function should return a Generator object.
func containsYield(stmts []ast.Statement) bool {
	for _, stmt := range stmts {
		if containsYieldInNode(stmt) {
			return true
		}
	}
	return false
}

// containsYieldInNode recursively checks if an AST node contains yield expressions.
func containsYieldInNode(node ast.Node) bool {
	if node == nil {
		return false
	}

	switch n := node.(type) {
	case *ast.YieldExpression:
		return true
	case *ast.YieldFromExpression:
		return true

	// Statements
	case *ast.ExpressionStatement:
		return containsYieldInNode(n.Expression)
	case *ast.BlockStatement:
		return containsYield(n.Statements)
	case *ast.IfExpression:
		if containsYieldInNode(n.Consequence) {
			return true
		}
		for _, eif := range n.ElseIfs {
			if containsYieldInNode(eif.Consequence) {
				return true
			}
		}
		if n.Alternative != nil && containsYieldInNode(n.Alternative) {
			return true
		}
	case *ast.WhileStatement:
		return containsYieldInNode(n.Body)
	case *ast.DoWhileStatement:
		return containsYieldInNode(n.Body)
	case *ast.ForStatement:
		return containsYieldInNode(n.Body)
	case *ast.ForeachStatement:
		return containsYieldInNode(n.Body)
	case *ast.SwitchStatement:
		for _, cs := range n.Cases {
			for _, s := range cs.Body {
				if containsYieldInNode(s) {
					return true
				}
			}
		}
	case *ast.TryCatchStatement:
		if containsYieldInNode(n.Try) {
			return true
		}
		for _, cb := range n.Catches {
			if containsYieldInNode(cb.Body) {
				return true
			}
		}
		if n.Finally != nil && containsYieldInNode(n.Finally) {
			return true
		}
	case *ast.ReturnStatement:
		return containsYieldInNode(n.ReturnValue)
	case *ast.EchoStatement:
		for _, expr := range n.Expressions {
			if containsYieldInNode(expr) {
				return true
			}
		}
	case *ast.VariableStatement:
		return containsYieldInNode(n.Value)

	// Expressions that may contain yield
	case *ast.InfixExpression:
		return containsYieldInNode(n.Left) || containsYieldInNode(n.Right)
	case *ast.PrefixExpression:
		return containsYieldInNode(n.Right)
	case *ast.CallExpression:
		for _, arg := range n.Arguments {
			if containsYieldInNode(arg) {
				return true
			}
		}
	case *ast.AssignmentExpression:
		return containsYieldInNode(n.Value)
	case *ast.TernaryExpression:
		return containsYieldInNode(n.Consequence) || containsYieldInNode(n.Alternative)

	// Don't recurse into nested function definitions - they have their own scope
	case *ast.FunctionLiteral:
		return false
	case *ast.FunctionStatement:
		return false
	}

	return false
}

// createGenerator creates a Generator object for a function that contains yield.
// It launches the function body in a goroutine and returns immediately.
func (e *Evaluator) createGenerator(fn *object.Function, args []object.Object, env *object.Environment, out io.Writer, thisObj object.Object) *object.Generator {
	gen := object.NewGenerator()

	// Track for per-request cleanup (prevents goroutine leaks)
	e.generators = append(e.generators, gen)

	extendedEnv := e.extendFunctionEnv(fn, args, out)
	// Set namespace context on the generator's own environment.
	// This is the key architectural improvement: each generator has its own
	// per-scope namespace, so no shared state races are possible.
	extendedEnv.Namespace = fn.Namespace
	extendedEnv.Aliases = fn.Aliases
	if fn.OwnerClass != nil {
		extendedEnv.Set("__CLASS__", fn.OwnerClass)
		extendedEnv.Set("__STATIC_CLASS__", fn.OwnerClass)
		extendedEnv.CurrentContextClass = fn.OwnerClass
	}
	// Set $this for bound method generators
	if thisObj != nil {
		extendedEnv.Set("$this", thisObj)
	}

	// Store the generator in the environment so yield expressions can access it
	extendedEnv.Set("__GENERATOR__", gen)

	// Launch the generator body in a goroutine
	go func() {
		defer func() {
			// Recover from any panics to avoid crashing the main goroutine
			if r := recover(); r != nil {
				// Generator panicked; mark as finished
			}
			close(gen.DoneCh())
		}()

		// Wait for the consumer to signal us to start (via Next() or Send()).
		<-gen.StartCh()

		result := e.Eval(fn.Body, extendedEnv, out)

		// If the function returned with a value, save it as the generator's return value
		if rv, ok := result.(*object.ReturnValue); ok {
			gen.ReturnVal = rv.Value
		}
		// If there was an error, store it
		if result != nil && result.Type() == object.ERROR_OBJ {
			gen.Err = result
		}
	}()

	return gen
}

// evalYieldExpression handles the yield expression inside a generator body.
// It sends the yielded value through the generator's channel and waits for resumption.
func (e *Evaluator) evalYieldExpression(node *ast.YieldExpression, env *object.Environment, out io.Writer) object.Object {
	genObj, ok := env.Get("__GENERATOR__")
	if !ok {
		return e.newError(node, "yield can only be used inside a generator function")
	}

	gen, ok := genObj.(*object.Generator)
	if !ok {
		return e.newError(node, "yield can only be used inside a generator function")
	}

	// Evaluate the value to yield
	var yieldVal object.Object = object.NULL
	if node.Value != nil {
		yieldVal = e.Eval(node.Value, env, out)
		if isError(yieldVal) {
			return yieldVal
		}
	}

	// Determine the key
	var yieldKey object.Object
	if node.Key != nil {
		yieldKey = e.Eval(node.Key, env, out)
		if isError(yieldKey) {
			return yieldKey
		}
	} else {
		yieldKey = object.CachedInteger(gen.KeyIdx)
		gen.KeyIdx++
	}

	// Send the yielded value to the consumer.
	// No namespace save/restore needed — the generator's extendedEnv already
	// contains the correct Namespace and Aliases fields.
	// Use select to allow cancellation if the generator is abandoned (Close() called).
	select {
	case gen.YieldCh() <- object.YieldValue{
		Key:   yieldKey,
		Value: yieldVal,
	}:
		// Value was consumed by the caller
	case <-gen.CancelCh():
		// Generator was cancelled (abandoned without being fully iterated)
		return object.NULL
	}

	// Wait for the consumer to resume us (via next() or send())
	select {
	case sentVal := <-gen.SendCh():
		// The sent value is the result of the yield expression
		return sentVal
	case <-gen.CancelCh():
		// Generator was cancelled
		return object.NULL
	}
}

// evalYieldFromExpression handles yield from delegation.
func (e *Evaluator) evalYieldFromExpression(node *ast.YieldFromExpression, env *object.Environment, out io.Writer) object.Object {
	genObj, ok := env.Get("__GENERATOR__")
	if !ok {
		return e.newError(node, "yield from can only be used inside a generator function")
	}

	gen, ok := genObj.(*object.Generator)
	if !ok {
		return e.newError(node, "yield from can only be used inside a generator function")
	}

	// Evaluate the inner expression
	inner := e.Eval(node.Value, env, out)
	if isError(inner) {
		return inner
	}

	// Delegate to inner generator or iterable
	switch innerObj := inner.(type) {
	case *object.Generator:
		// Delegate to another generator
		for innerObj.Valid() {
			// Forward the yielded value
			select {
			case gen.YieldCh() <- object.YieldValue{
				Key:   innerObj.CurrentKey,
				Value: innerObj.Current,
			}:
			case <-gen.CancelCh():
				return object.NULL
			}
			// Wait for resume
			var sentVal object.Object
			select {
			case sentVal = <-gen.SendCh():
			case <-gen.CancelCh():
				return object.NULL
			}
			// Forward the sent value to the inner generator
			if sentVal != object.NULL {
				innerObj.Send(sentVal)
			} else {
				innerObj.Next()
			}
		}
		// The return value of yield from is the inner generator's return value
		return innerObj.ReturnVal

	case *object.Array:
		// Iterate over an array
		if innerObj.Data != nil {
			for i, el := range innerObj.Data.Elements {
				select {
				case gen.YieldCh() <- object.YieldValue{
					Key:   object.CachedInteger(int64(i)),
					Value: el,
				}:
				case <-gen.CancelCh():
					return object.NULL
				}
				select {
				case <-gen.SendCh():
				case <-gen.CancelCh():
					return object.NULL
				}
			}
		}
		return object.NULL

	case *object.Hash:
		// Iterate over a hash
		if innerObj.Data != nil {
			for _, k := range innerObj.Data.Keys {
				pair := innerObj.Data.Pairs[k]
				select {
				case gen.YieldCh() <- object.YieldValue{
					Key:   pair.Key,
					Value: pair.Value,
				}:
				case <-gen.CancelCh():
					return object.NULL
				}
				select {
				case <-gen.SendCh():
				case <-gen.CancelCh():
					return object.NULL
				}
			}
		}
		return object.NULL

	default:
		return e.newError(node, "Can use \"yield from\" only with arrays and Traversables")
	}
}

// evalForeachGenerator handles iterating over a Generator in a foreach loop.
func (e *Evaluator) evalForeachGenerator(node *ast.ForeachStatement, gen *object.Generator, env *object.Environment, out io.Writer) object.Object {
	// No namespace save/restore needed — generators have their own env.Namespace,
	// and the caller's env.Namespace is unaffected by generator execution.
	for gen.Valid() {
		// Set the key variable if requested
		if node.Key != nil {
			e.assignForeachTarget(node.Key, e.prepareValueForAssignment(gen.CurrentKey), env, out)
		}

		// Set the value variable
		if ident, ok := node.Value.(*ast.Identifier); ok {
			ident.Index = -1
			e.setVar(env, ident.Value, e.prepareValueForAssignment(gen.Current), out)
		} else {
			e.evalDestructuring(e.getDestructureTargets(node.Value), gen.Current, env, out)
		}

		// Execute loop body
		result := e.evalLoopBody(node.Body, env, out)

		if result != nil {
			if result.Type() == object.BREAK_OBJ {
				return object.NULL
			}
			if result.Type() == object.RETURN_OBJ || result.Type() == object.ERROR_OBJ || result.Type() == object.EXIT_OBJ {
				return result
			}
			// continue
		}

		// Advance generator to next yield
		gen.Next()
	}

	return object.NULL
}
