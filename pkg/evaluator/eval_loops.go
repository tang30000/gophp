package evaluator

import (
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"strings"
)

// consumeBreak checks if a result is a Break signal and handles multi-level break.
// Returns (shouldBreak, propagatedResult).
// If Level == 1, the break is consumed here (shouldBreak=true, result=nil).
// If Level > 1, the break is decremented and propagated (shouldBreak=true, result=decremented Break).
func consumeBreak(result object.Object) (bool, object.Object) {
	if b, ok := result.(*object.Break); ok {
		if b.Level <= 1 {
			return true, nil // Consumed at this level
		}
		return true, &object.Break{Level: b.Level - 1} // Propagate with decremented level
	}
	return false, nil
}

// consumeContinue checks if a result is a Continue signal and handles multi-level continue.
// Returns (shouldContinue, propagatedResult).
// If Level == 1, the continue is consumed here (shouldContinue=true, result=nil).
// If Level > 1, the continue becomes a break at Level-1 and propagates.
func consumeContinue(result object.Object) (bool, object.Object) {
	if c, ok := result.(*object.Continue); ok {
		if c.Level <= 1 {
			return true, nil // Consumed at this level
		}
		// Multi-level continue: propagate as continue with decremented level
		return true, &object.Continue{Level: c.Level - 1}
	}
	return false, nil
}

func (e *Evaluator) evalWhileStatement(node *ast.WhileStatement, env *object.Environment, out io.Writer) object.Object {
	for {
		condition := e.Eval(node.Condition, env, out)
		if isError(condition) {
			return condition
		}

		if isTruthy(condition) {
			result := e.evalLoopBody(node.Body, env, out)
			if result != nil {
				if broke, propagated := consumeBreak(result); broke {
					if propagated != nil {
						return propagated
					}
					return object.NULL
				}
				if cont, propagated := consumeContinue(result); cont {
					if propagated != nil {
						return propagated
					}
					continue
				}
				if result.Type() == object.RETURN_OBJ || result.Type() == object.ERROR_OBJ || result.Type() == object.EXIT_OBJ || result.Type() == object.THROW_OBJ {
					return result
				}
				// continue
			}
		} else {
			break
		}
	}

	return object.NULL
}

func (e *Evaluator) evalDoWhileStatement(node *ast.DoWhileStatement, env *object.Environment, out io.Writer) object.Object {
	for {
		result := e.evalLoopBody(node.Body, env, out)
		if result != nil {
			if broke, propagated := consumeBreak(result); broke {
				if propagated != nil {
					return propagated
				}
				return object.NULL
			}
			if cont, propagated := consumeContinue(result); cont {
				if propagated != nil {
					return propagated
				}
				// Fall through to condition check
			} else if rt := result.Type(); rt == object.RETURN_OBJ || rt == object.ERROR_OBJ || rt == object.EXIT_OBJ || rt == object.THROW_OBJ {
				return result
			}
		}

		condition := e.Eval(node.Condition, env, out)
		if isError(condition) {
			return condition
		}
		if !isTruthy(condition) {
			break
		}
	}

	return object.NULL
}

func (e *Evaluator) evalForStatement(node *ast.ForStatement, env *object.Environment, out io.Writer) object.Object {
	for _, init := range node.Init {
		res := e.Eval(init, env, out)
		if isError(res) {
			return res
		}
	}

	for {
		if len(node.Condition) > 0 {
			var lastCondition object.Object
			for _, cond := range node.Condition {
				lastCondition = e.Eval(cond, env, out)
				if isError(lastCondition) {
					return lastCondition
				}
			}
			if !isTruthy(lastCondition) {
				break
			}
		}

		result := e.evalLoopBody(node.Body, env, out)

		// Handle control flow
		if result != nil {
			if broke, propagated := consumeBreak(result); broke {
				if propagated != nil {
					return propagated
				}
				return object.NULL
			}
			if cont, propagated := consumeContinue(result); cont {
				if propagated != nil {
					return propagated
				}
				// Fall through to Iter
			} else if rt := result.Type(); rt == object.RETURN_OBJ || rt == object.ERROR_OBJ || rt == object.EXIT_OBJ || rt == object.THROW_OBJ {
				return result
			}
		}

		for _, iter := range node.Iter {
			res := e.Eval(iter, env, out)
			if isError(res) {
				return res
			}
		}
	}

	return object.NULL
}

// assignForeachTarget assigns a value to a foreach key/value target.
// Supports simple Identifier ($var) and MemberIndexExpression ($obj->prop).
func (e *Evaluator) assignForeachTarget(target ast.Expression, val object.Object, env *object.Environment, out io.Writer) {
	switch t := target.(type) {
	case *ast.Identifier:
		t.Index = -1
		e.setVar(env, t.Value, val, out)
	case *ast.MemberIndexExpression:
		leftObj := e.Eval(t.Left, env, out)
		if instance, ok := leftObj.(*object.Instance); ok {
			memberName := ""
			if ident, ok := t.Member.(*ast.Identifier); ok {
				memberName = ident.Value
			} else {
				mObj := e.Eval(t.Member, env, out)
				memberName = e.objectToString(mObj, env, out)
			}
			e.setProperty(instance, memberName, val, env, out)
		}
	case *ast.IndexExpression:
		// $arr[$key] target
		arrayObj := e.Eval(t.Left, env, out)
		var index object.Object
		if t.Index != nil {
			index = e.Eval(t.Index, env, out)
		}
		e.evalIndexAssignment(nil, arrayObj, index, val)
	}
}

func (e *Evaluator) evalForeachStatement(node *ast.ForeachStatement, env *object.Environment, out io.Writer) object.Object {
	// (cleaned comment)
	val := e.Eval(node.Array, env, out)
	if isError(val) {
		return val
	}

	var keys []object.Object
	var elements []object.Object

	switch obj := val.(type) {
	case *object.Array:
		for i, el := range obj.Data.Elements {
			keys = append(keys, &object.Integer{Value: int64(i)})
			elements = append(elements, el)
		}
	case *object.Hash:
		for _, k := range obj.Data.Keys {
			pair := obj.Data.Pairs[k]
			keys = append(keys, pair.Key)
			elements = append(elements, pair.Value)
		}
	case *object.Generator:
		// Iterate over a generator using its Next() method
		return e.evalForeachGenerator(node, obj, env, out)
	case *object.Instance:
		// Check if this is an ArrayIterator or similar iterable object
		data := GetArrayIteratorData(obj)
		if data != nil {
			switch arr := data.(type) {
			case *object.Array:
				for i, el := range arr.Data.Elements {
					keys = append(keys, &object.Integer{Value: int64(i)})
					elements = append(elements, el)
				}
			case *object.Hash:
				for _, k := range arr.Data.Keys {
					pair := arr.Data.Pairs[k]
					keys = append(keys, pair.Key)
					elements = append(elements, pair.Value)
				}
			}
		} else {
			// Try DOMNodeList-like objects that store items in __items
			if items, ok := obj.Properties["__items"]; ok {
				switch arr := items.(type) {
				case *object.Array:
					for i, el := range arr.Data.Elements {
						keys = append(keys, &object.Integer{Value: int64(i)})
						elements = append(elements, el)
					}
				case *object.Hash:
					for _, k := range arr.Data.Keys {
						pair := arr.Data.Pairs[k]
						keys = append(keys, pair.Key)
						elements = append(elements, pair.Value)
					}
				}
			} else if hasIteratorMethod(obj, "valid") && hasIteratorMethod(obj, "current") {
				// Try iterating using Iterator interface methods (rewind/valid/current/key/next)
				return e.evalForeachIterator(node, obj, env, out)
			} else if hasIteratorMethod(obj, "getIterator") {
				// Try IteratorAggregate: call getIterator() and iterate the returned object
				iterObj := CallIteratorMethod(e, env, out, obj, "getIterator", nil)
				if iterInst, ok := iterObj.(*object.Instance); ok {
					if hasIteratorMethod(iterInst, "valid") && hasIteratorMethod(iterInst, "current") {
						return e.evalForeachIterator(node, iterInst, env, out)
					}
				}
			} else {
				// Non-iterable object, silently skip
				return object.NULL
			}
		}
	default:
		// PHP: foreach on non-iterable types silently skips (with a warning)
		return object.NULL
	}

	// Snapshot the element count so that modifications to the iterated variable
	// inside the loop body (e.g. $arr += [...]) do not extend the iteration.
	// PHP foreach semantics: iterate over a CoW snapshot taken at loop start.
	n := len(elements)
	for i := 0; i < n; i++ {
		// (cleaned comment)

		// (cleaned comment)
		if node.Key != nil {
			e.assignForeachTarget(node.Key, e.prepareValueForAssignment(keys[i]), env, out)
		}

		// Handle value assignment - could be simple variable or destructuring
		if ident, ok := node.Value.(*ast.Identifier); ok {
			ident.Index = -1
			if node.IsReference {
				switch obj := val.(type) {
				case *object.Array:
					ref := obj.GetReference(i)
					env.SetReference(ident.Value, ref)
				case *object.Hash:
					if hashable, ok := keys[i].(object.Hashable); ok {
						hKey := hashable.HashKey()
						ref, _ := obj.GetReference(hKey)
						env.SetReference(ident.Value, ref)
					}
				}
			} else {
				elem := elements[i]
				// Non-reference foreach: unwrap Reference to get the actual value
				if ref, ok := elem.(*object.Reference); ok {
					elem = ref.Value.Value
				}
				e.setVar(env, ident.Value, e.prepareValueForAssignment(elem), out)
			}
		} else if _, ok := node.Value.(*ast.MemberIndexExpression); ok {
			// Value is a member access expression like $stub->position
			elem := elements[i]
			if ref, ok := elem.(*object.Reference); ok {
				elem = ref.Value.Value
			}
			e.assignForeachTarget(node.Value, e.prepareValueForAssignment(elem), env, out)
		} else {
			// Destructuring: list($a, $b) or [$a, $b]
			elem := elements[i]
			if ref, ok := elem.(*object.Reference); ok {
				elem = ref.Value.Value
			}
			e.evalDestructuring(e.getDestructureTargets(node.Value), elem, env, out)
		}

		// (cleaned comment)
		result := e.evalLoopBody(node.Body, env, out)

		// (cleaned comment)
		if result != nil {
			if broke, propagated := consumeBreak(result); broke {
				if propagated != nil {
					return propagated
				}
				return object.NULL
			}
			if cont, propagated := consumeContinue(result); cont {
				if propagated != nil {
					return propagated
				}
				continue
			}
			if rt := result.Type(); rt == object.RETURN_OBJ || rt == object.ERROR_OBJ || rt == object.EXIT_OBJ || rt == object.THROW_OBJ {
				return result
			}
		}
	}

	return object.NULL
}

func (e *Evaluator) evalLoopBody(body *ast.BlockStatement, env *object.Environment, out io.Writer) object.Object {
	result := e.Eval(body, env, out)
	if result != nil {
		rt := result.Type()
		if rt == object.RETURN_OBJ || rt == object.ERROR_OBJ || rt == object.EXIT_OBJ || rt == object.BREAK_OBJ || rt == object.CONTINUE_OBJ || rt == object.THROW_OBJ {
			return result
		}
	}
	return result
}

// hasIteratorMethod checks if an instance has a method with the given name.
func hasIteratorMethod(inst *object.Instance, methodName string) bool {
	if inst == nil || inst.Class == nil {
		return false
	}
	lowerName := strings.ToLower(methodName)
	for cls := inst.Class; cls != nil; cls = cls.Parent {
		if _, ok := cls.Methods[lowerName]; ok {
			return true
		}
	}
	return false
}

// evalForeachIterator iterates over an object that implements the Iterator interface
// using the protocol: rewind() → while valid(): current()/key() → next()
func (e *Evaluator) evalForeachIterator(node *ast.ForeachStatement, obj *object.Instance, env *object.Environment, out io.Writer) object.Object {
	// rewind
	CallIteratorMethod(e, env, out, obj, "rewind", nil)

	for {
		// valid?
		validResult := CallIteratorMethod(e, env, out, obj, "valid", nil)
		if !isTruthy(validResult) {
			break
		}

		// current
		currentVal := CallIteratorMethod(e, env, out, obj, "current", nil)
		// key
		keyVal := CallIteratorMethod(e, env, out, obj, "key", nil)

		// Assign key if foreach has $key => $value
		if node.Key != nil {
			e.assignForeachTarget(node.Key, e.prepareValueForAssignment(keyVal), env, out)
		}

		// Assign value
		if ident, ok := node.Value.(*ast.Identifier); ok {
			ident.Index = -1
			e.setVar(env, ident.Value, e.prepareValueForAssignment(currentVal), out)
		} else {
			// Destructuring
			e.evalDestructuring(e.getDestructureTargets(node.Value), currentVal, env, out)
		}

		// Execute loop body
		result := e.evalLoopBody(node.Body, env, out)

		if result != nil {
			if broke, propagated := consumeBreak(result); broke {
				if propagated != nil {
					return propagated
				}
				return object.NULL
			}
			if cont, propagated := consumeContinue(result); cont {
				if propagated != nil {
					return propagated
				}
				// Fall through to next()
			} else if rt := result.Type(); rt == object.RETURN_OBJ || rt == object.ERROR_OBJ || rt == object.EXIT_OBJ || rt == object.THROW_OBJ {
				return result
			}
		}

		// next
		CallIteratorMethod(e, env, out, obj, "next", nil)
	}

	return object.NULL
}
