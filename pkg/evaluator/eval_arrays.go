package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/token"
	"io"
	"regexp"
	"strconv"
	"strings"
)

func (e *Evaluator) evalHashLiteral(node *ast.HashLiteral, env *object.Environment, out io.Writer) object.Object {
	pairs := make(map[object.HashKey]object.HashPair)
	var keys []object.HashKey

	for _, pair := range node.Pairs {
		key := e.Eval(pair.Key, env, out)
		if isError(key) {
			return key
		}

		// Normalize key per PHP rules: false→0, true→1, null→"", float→int
		key = normalizeKey(key)

		hashKey, ok := key.(object.Hashable)
		if !ok {
			return e.newError(node, "unusable as hash key: %s", key.Type())
		}

		value := e.Eval(pair.Value, env, out)
		if isError(value) {
			return value
		}

		hashed := hashKey.HashKey()
		if _, ok := pairs[hashed]; !ok {
			keys = append(keys, hashed)
		}
		pairs[hashed] = object.HashPair{Key: key, Value: value}
	}

	return object.NewHashWithData(pairs, keys)
}

// evalArrayUnion implements PHP's array union operator ($a + $b).
// Left keys take precedence; keys from right that don't exist in left are added.
func (e *Evaluator) evalArrayUnion(left, right object.Object) object.Object {
	// Normalize both to Hash for uniform processing
	leftHash := e.arrayToHash(left)
	rightHash := e.arrayToHash(right)

	// Start with a copy of left
	pairs := make(map[object.HashKey]object.HashPair)
	keys := make([]object.HashKey, 0)

	for _, k := range leftHash.Data.Keys {
		pairs[k] = leftHash.Data.Pairs[k]
		keys = append(keys, k)
	}

	// Add keys from right that don't exist in left
	for _, k := range rightHash.Data.Keys {
		if _, exists := pairs[k]; !exists {
			pairs[k] = rightHash.Data.Pairs[k]
			keys = append(keys, k)
		}
	}

	return object.NewHashWithData(pairs, keys)
}

// arrayToHash converts an Array or Hash object to a Hash for uniform processing.
func (e *Evaluator) arrayToHash(obj object.Object) *object.Hash {
	switch v := obj.(type) {
	case *object.Hash:
		return v
	case *object.Array:
		pairs := make(map[object.HashKey]object.HashPair)
		keys := make([]object.HashKey, 0, len(v.Data.Elements))
		for i, el := range v.Data.Elements {
			key := &object.Integer{Value: int64(i)}
			hKey := key.HashKey()
			pairs[hKey] = object.HashPair{Key: key, Value: el}
			keys = append(keys, hKey)
		}
		return object.NewHashWithData(pairs, keys)
	default:
		return object.NewHash()
	}
}

func (e *Evaluator) evalIndexExpression(node ast.Node, left, index object.Object) object.Object {
	// Unwrap Reference: when an array element is bound via =&, reading through
	// the original array returns a *Reference. All index operations should
	// transparently see the underlying value.
	left = object.Decell(left)
	index = normalizeKey(index)
	switch {
	case left.Type() == object.ARRAY_OBJ:
		if index.Type() == object.INTEGER_OBJ {
			return e.evalArrayIndexExpression(node, left, index)
		}
		// PHP allows accessing sequential arrays with string keys (returns NULL)
		return object.NULL
	case left.Type() == object.HASH_OBJ:
		return e.evalHashIndexExpression(node, left, index)
	case left.Type() == object.GLOBAL_ARRAY_OBJ:
		// $GLOBALS['var'] -> read directly from GLOBAL_ARRAY internal Environment
		globalArr := left.(*object.GlobalArray)
		// (cleaned garbled comment)
		var key string
		switch idx := index.(type) {
		case *object.String:
			key = idx.Value
		default:
			// Strict check: PHP $GLOBALS key must be a string
			return e.newError(node, "Index for $GLOBALS must be a string")
		}
		// In PHP, $GLOBALS['a'] refers to $a.
		varName := key
		if !strings.HasPrefix(varName, "$") {
			varName = "$" + varName
		}
		val, ok := globalArr.Env.Get(varName)
		if !ok {
			return object.NULL // undefined variable
		}
		return val
	case left.Type() == object.STRING_OBJ && index.Type() == object.INTEGER_OBJ:
		str := left.(*object.String).Value
		idx := index.(*object.Integer).Value
		if idx >= 0 && idx < int64(len(str)) {
			return &object.String{Value: string([]byte{str[idx]})}
		}
		return &object.String{Value: ""} // PHP behavior: return empty string for out of bounds
	case left.Type() == object.STRING_OBJ:
		strVal := left.(*object.String).Value
		var idx int64

		switch index.Type() {
		case object.INTEGER_OBJ:
			idx = index.(*object.Integer).Value
		case object.STRING_OBJ:
			// PHP converts string index to int (e.g. "1" -> 1, "foo" -> 0)
			// Simple Atoi attempt
			i, err := strconv.ParseInt(index.(*object.String).Value, 10, 64)
			if err != nil {
				idx = 0 // Default to 0 if not a number
			} else {
				idx = i
			}
		case object.NULL_OBJ:
			idx = 0
		default:
			return e.newError(node, "Illegal string offset type")
		}

		if idx < 0 || int(idx) >= len(strVal) {
			// PHP warning: Uninitialized string offset -> returns empty string
			return &object.String{Value: ""}
		}
		return &object.String{Value: string([]byte{strVal[idx]})}
	default:
		// Check if it's an Instance implementing ArrayAccess (offsetGet)
		if instance, ok := left.(*object.Instance); ok {
			if method := e.findMethod(instance.Class, "offsetGet"); method != nil {
				bound := &object.BoundMethod{Instance: instance, Function: method}
				return e.applyFunction(node, bound, []object.Object{index}, nil, io.Discard)
			}
		}
		// PHP silently returns NULL when indexing non-array/non-string types
		return object.NULL
	}
}

// evalIndexExpressionSilent is a silent evaluator designed for isset
func (e *Evaluator) evalIndexExpressionSilent(node *ast.IndexExpression, env *object.Environment, out io.Writer) object.Object {
	// (cleaned garbled comment)
	// (cleaned garbled comment)
	// Variable lookup, return NULL if not found (silent)
	// (cleaned garbled comment)
	// If Left is IndexExpression, recursively call Silent

	var left object.Object

	switch l := node.Left.(type) {
	case *ast.Identifier:
		// Variable lookup, return NULL if not found (silent)
		val, ok := env.Get(l.Value)
		if !ok {
			return object.NULL
		}
		left = val
	case *ast.IndexExpression:
		// Variable lookup, return NULL if not found (silent)
		left = e.evalIndexExpressionSilent(l, env, out)
	default:
		// Other cases (e.g. function call returning array), evaluate normally
		// (cleaned garbled comment)
		left = e.Eval(node.Left, env, out)
	}

	if isError(left) || left == object.NULL {
		return object.NULL
	}

	// Index evaluation (index expression like $i in $a[$i]) must execute normally
	index := e.Eval(node.Index, env, out)
	if isError(index) {
		return object.NULL
	}
	// Normalize key: PHP casts false→0, true→1, null→"", float→int for array keys
	index = normalizeKey(index)

	// Unwrap Reference for silent index access (isset, ??)
	left = object.Decell(left)
	switch {
	case left.Type() == object.ARRAY_OBJ && index.Type() == object.INTEGER_OBJ:
		val := e.evalArrayIndexExpression(node, left, index)
		// (cleaned garbled comment)
		return val
	case left.Type() == object.HASH_OBJ:
		// evalHashIndexExpression Returns Error if key type invalid, or NULL if miss
		// We need to verify evalHashIndexExpression implementation
		// It returns Error "unusable as hash key". isset check should probably strictly check type?
		// PHP: isset($a[[]]) -> Warning: Illegal offset type. returns false.
		// (cleaned garbled comment)
		// (cleaned garbled comment)
		val := e.evalHashIndexExpression(node, left, index)
		if isError(val) {
			return object.NULL
		}
		return val
	case left.Type() == object.GLOBAL_ARRAY_OBJ:
		// $GLOBALS['var'] -> read from global environment (silent version for isset)
		globalArr := left.(*object.GlobalArray)
		strIdx, ok := index.(*object.String)
		if !ok {
			return object.NULL
		}
		varName := strIdx.Value
		if !strings.HasPrefix(varName, "$") {
			varName = "$" + varName
		}
		val, ok := globalArr.Env.Get(varName)
		if !ok {
			return object.NULL
		}
		return val
	case left.Type() == object.STRING_OBJ:
		// PHP: isset($str[$i]) is true if the string has a byte at that index
		strObj := left.(*object.String)
		var strBytes []byte
		if strObj.RawBytes != nil {
			strBytes = strObj.RawBytes
		} else {
			strBytes = []byte(strObj.Value)
		}
		idx := int64(0)
		switch idxObj := index.(type) {
		case *object.Integer:
			idx = idxObj.Value
		case *object.Float:
			idx = int64(idxObj.Value)
		}
		if idx < 0 {
			idx = int64(len(strBytes)) + idx
		}
		if idx < 0 || idx >= int64(len(strBytes)) {
			return object.NULL
		}
		// Return the byte as a string (non-null = isset is true)
		return &object.String{Value: string([]byte{strBytes[idx]})}
	default:
		// Check if it's an Instance implementing ArrayAccess (offsetExists)
		if instance, ok := left.(*object.Instance); ok {
			if method := e.findMethod(instance.Class, "offsetExists"); method != nil {
				bound := &object.BoundMethod{Instance: instance, Function: method}
				result := e.applyFunction(node, bound, []object.Object{index}, nil, io.Discard)
				if isTruthy(result) {
					// Key exists, now fetch the value via offsetGet to check for NULL
					if getMethod := e.findMethod(instance.Class, "offsetGet"); getMethod != nil {
						getBound := &object.BoundMethod{Instance: instance, Function: getMethod}
						return e.applyFunction(node, getBound, []object.Object{index}, nil, io.Discard)
					}
					return &object.Boolean{Value: true} // exists but can't get
				}
				return object.NULL // offsetExists returned false
			}
		}
		// Non-array/hash indexing -> NULL
		return object.NULL
	}
}

func (e *Evaluator) evalArrayIndexExpression(_ ast.Node, array, index object.Object) object.Object {
	arrayObject := array.(*object.Array)
	idx := index.(*object.Integer).Value
	max := int64(len(arrayObject.Data.Elements) - 1)

	if idx < 0 || idx > max {
		return object.NULL
	}

	return unwrapReference(arrayObject.Data.Elements[idx])
}

func (e *Evaluator) evalHashIndexExpression(node ast.Node, hash, index object.Object) object.Object {
	hashObject := hash.(*object.Hash)

	// PHP allows NULL as array index - convert to empty string
	if index.Type() == object.NULL_OBJ {
		index = &object.String{Value: ""}
	}

	key, ok := index.(object.Hashable)
	if !ok {
		// PHP: Illegal offset type -> Warning (not fatal), returns NULL
		return object.NULL
	}

	pair, ok := hashObject.Data.Pairs[key.HashKey()]
	if !ok {
		return object.NULL
	}

	return unwrapReference(pair.Value)
}

func (e *Evaluator) evalIndexAssignmentStatement(ias *ast.IndexAssignmentStatement, env *object.Environment, out io.Writer) object.Object {
	array := e.Eval(ias.Left.Left, env, out)
	if isError(array) {
		return array
	}

	// $arr[] syntax: ias.Left.Index is nil → pass nil to signal "append"
	// $arr[null] syntax: ias.Left.Index is NullLiteral → evaluates to object.NULL → key becomes ""
	var index object.Object
	if ias.Left.Index != nil {
		index = e.Eval(ias.Left.Index, env, out)
		if isError(index) {
			return index
		}
	}
	// index == nil means $arr[] (append); index == object.NULL means $arr[null] (key "")

	val := e.Eval(ias.Value, env, out)
	if isError(val) {
		return val
	}

	// Handle compound assignment (+=, -=, <<=, etc)
	if strings.HasSuffix(ias.Token.Literal, "=") && ias.Token.Literal != "=" {
		currentVal := e.evalIndexExpression(ias.Left, array, index)
		if isError(currentVal) {
			// (cleaned garbled comment)
			// (cleaned garbled comment)
			if currentVal.Type() == object.ERROR_OBJ {
				return currentVal
			}
		}
		newVal := e.applyAssignmentOp(ias, currentVal, val, ias.Token.Literal, env, out)
		if isError(newVal) {
			return newVal
		}
		val = newVal
	}

	res, newArray := e.evalIndexAssignment(ias, array, index, val)
	if isError(res) {
		return res
	}
	if newArray != array {
		// Update the variable or parent structure with the new array
		if ident, ok := ias.Left.Left.(*ast.Identifier); ok {
			env.Set(ident.Value, newArray)
		} else if idxExpr, ok := ias.Left.Left.(*ast.IndexExpression); ok {
			// Evaluate the parent container (e.g., $a) and index (e.g., 'b')
			parentContainer := e.Eval(idxExpr.Left, env, out)
			parentIndex := e.Eval(idxExpr.Index, env, out)

			// Recursively call evalIndexAssignment to update parentContainer with newArray at parentIndex
			_, newParent := e.evalIndexAssignment(ias, parentContainer, parentIndex, newArray)

			// Now we need to write newParent back to idxExpr.Left... this is recursive!
			// We can use a recursive helper function for write-back
			e.writeBackIndexExpression(idxExpr, newParent, env, out)
		} else if mie, ok := ias.Left.Left.(*ast.MemberIndexExpression); ok {
			// Handle object property assignment if needed
			leftVal := e.Eval(mie.Left, env, out)
			if instance, ok := leftVal.(*object.Instance); ok {
				memberName := ""
				if ident, ok := mie.Member.(*ast.Identifier); ok {
					memberName = ident.Value
				} else {
					mObj := e.Eval(mie.Member, env, out)
					memberName = e.objectToString(mObj, env, out)
				}
				e.setProperty(instance, memberName, newArray, env, out)
			}
		} else if sme, ok := ias.Left.Left.(*ast.StaticMemberExpression); ok {
			// Handle static property array index assignment: self::$prop[$key] = ...
			e.evalStaticMemberExpression(sme, env, out, newArray)
		}
	}
	return res
}

func (e *Evaluator) writeBackIndexExpression(node *ast.IndexExpression, newArray object.Object, env *object.Environment, out io.Writer) {
	if ident, ok := node.Left.(*ast.Identifier); ok {
		env.Set(ident.Value, newArray)
	} else if idxExpr, ok := node.Left.(*ast.IndexExpression); ok {
		parentContainer := e.Eval(idxExpr.Left, env, out)
		parentIndex := e.Eval(idxExpr.Index, env, out)

		_, newParent := e.evalIndexAssignment(node, parentContainer, parentIndex, newArray)

		e.writeBackIndexExpression(idxExpr, newParent, env, out)
	} else if mie, ok := node.Left.(*ast.MemberIndexExpression); ok {
		leftVal := e.Eval(mie.Left, env, out)
		if instance, ok := leftVal.(*object.Instance); ok {
			memberName := ""
			if ident, ok := mie.Member.(*ast.Identifier); ok {
				memberName = ident.Value
			} else {
				mObj := e.Eval(mie.Member, env, out)
				memberName = e.objectToString(mObj, env, out)
			}
			e.setProperty(instance, memberName, newArray, env, out)
		}
	} else if sme, ok := node.Left.(*ast.StaticMemberExpression); ok {
		// Handle static property array index write-back: self::$prop[$key] = ...
		e.evalStaticMemberExpression(sme, env, out, newArray)
	}
}

func (e *Evaluator) evalAssignmentExpression(node *ast.AssignmentExpression, env *object.Environment, out io.Writer) object.Object {
	val := e.Eval(node.Value, env, out)
	if isError(val) {
		return val
	}

	switch left := node.Left.(type) {
	case *ast.Identifier:
		if left.Value == "$GLOBALS" {
			return e.newError(node, "Cannot re-assign $GLOBALS")
		}
		// (cleaned garbled comment)
		// Handle compound assignment (+=, -=, <<=, etc)
		if strings.HasSuffix(node.Token.Literal, "=") && node.Token.Literal != "=" {
			currentVal := e.evalIdentifier(left, env)
			if currentVal.Type() == object.ERROR_OBJ {
				currentVal = object.NULL
			}
			newVal := e.applyAssignmentOp(node, currentVal, val, node.Token.Literal, env, out)
			if isError(newVal) {
				return newVal
			}
			val = newVal
		}

		if ref, ok := val.(*object.Reference); ok {
			env.SetReference(left.Value, ref)
			return ref
		}

		val = e.prepareValueForAssignment(val)
		e.setVar(env, left.Value, val, out)
		// (cleaned garbled comment)
		return val
	case *ast.VariableVariable:
		nameObj := e.Eval(left.Name, env, out)
		if isError(nameObj) {
			return nameObj
		}
		varName := nameObj.ToPHPString()
		if !strings.HasPrefix(varName, "$") {
			varName = "$" + varName
		}
		if varName == "$GLOBALS" {
			return e.newError(node, "Cannot re-assign $GLOBALS")
		}

		// Handle compound assignment (+=, -=, <<=, etc)
		if strings.HasSuffix(node.Token.Literal, "=") && node.Token.Literal != "=" {
			currentVal, ok := env.Get(varName)
			if !ok {
				currentVal = object.NULL
			}
			newVal := e.applyAssignmentOp(node, currentVal, val, node.Token.Literal, env, out)
			if isError(newVal) {
				return newVal
			}
			val = newVal
		}

		if ref, ok := val.(*object.Reference); ok {
			env.SetReference(varName, ref)
			return ref
		}

		val = e.prepareValueForAssignment(val)
		e.setVar(env, varName, val, out)
		return val
	case *ast.IndexExpression:
		array := e.Eval(left.Left, env, out)
		if isError(array) {
			return array
		}
		// Same fix as evalIndexAssignmentStatement:
		// nil Index means $a[] (append sentinel), evaluated nil means $a[null] (key "")
		var index object.Object
		if left.Index != nil {
			index = e.Eval(left.Index, env, out)
			if isError(index) {
				return index
			}
		}
		// Handle compound assignment (+=, -=, <<=, etc)
		if strings.HasSuffix(node.Token.Literal, "=") && node.Token.Literal != "=" {
			currentVal := e.evalIndexExpression(left, array, index)
			if isError(currentVal) {
				return currentVal
			}
			newVal := e.applyAssignmentOp(node, currentVal, val, node.Token.Literal, env, out)
			if isError(newVal) {
				return newVal
			}
			val = newVal
		}
		res, newArray := e.evalIndexAssignment(node, array, index, val)
		if isError(res) {
			return res
		}
		if newArray != array {
			if ident, ok := left.Left.(*ast.Identifier); ok {
				// If the variable is a reference (e.g. foreach by-ref),
				// update through the reference Cell so changes propagate
				// back to the original container.
				if ref, ok := env.GetReference(ident.Value); ok {
					ref.Value.Value = newArray
				} else {
					env.Set(ident.Value, newArray)
				}
			} else if idxExpr, ok := left.Left.(*ast.IndexExpression); ok {
				// Recursive update for nested arrays: $a['b']['c'] = ...
				// We need to write newArray back to $a['b']

				// Evaluate the parent container (e.g., $a) and index (e.g., 'b')
				parentContainer := e.Eval(idxExpr.Left, env, out)
				parentIndex := e.Eval(idxExpr.Index, env, out)

				// Recursively call evalIndexAssignment to update parentContainer with newArray at parentIndex
				_, newParent := e.evalIndexAssignment(node, parentContainer, parentIndex, newArray)

				// Now we need to write newParent back to idxExpr.Left
				e.writeBackIndexExpression(idxExpr, newParent, env, out)
			} else if mie, ok := left.Left.(*ast.MemberIndexExpression); ok {
				// Nested write-back: $obj->prop[0] = 1
				// Trigger a recursive set logic
				leftVal := e.Eval(mie.Left, env, out)
				if instance, ok := leftVal.(*object.Instance); ok {
					memberName := ""
					if ident, ok := mie.Member.(*ast.Identifier); ok {
						memberName = ident.Value
					} else {
						mObj := e.Eval(mie.Member, env, out)
						memberName = e.objectToString(mObj, env, out)
					}
					e.setProperty(instance, memberName, newArray, env, out)
				}
			} else if sme, ok := left.Left.(*ast.StaticMemberExpression); ok {
				// Write-back for static property array index: self::$prop[$key] = value
				e.evalStaticMemberExpression(sme, env, out, newArray)
			}
		}
		return res
	case *ast.MemberIndexExpression:
		// Member assignment: $obj->prop = value
		// val is already evaluated above (line 369), so we must NOT re-evaluate node.Value.
		// Previously this delegated to evalMemberAssignmentStatement which would
		// call e.Eval(mas.Value) again, causing double execution of side-effects.

		// Handle compound assignment (+=, .=, etc)
		if strings.HasSuffix(node.Token.Literal, "=") && node.Token.Literal != "=" {
			currentVal := e.evalMemberIndexExpression(left, env, out, false)
			if isError(currentVal) {
				return currentVal
			}
			if mm, ok := currentVal.(*object.MissingMember); ok {
				if mm.Instance.Class.HasGet && !mm.Instance.InGet {
					if method := e.findMethod(mm.Instance.Class, "__get"); method != nil {
						mm.Instance.InGet = true
						bound := &object.BoundMethod{Instance: mm.Instance, Function: method}
						currentVal = e.applyFunction(node, bound, []object.Object{&object.String{Value: mm.Name}}, env, out)
						mm.Instance.InGet = false
					} else {
						currentVal = object.NULL
					}
				} else {
					currentVal = object.NULL
				}
			}
			newVal := e.applyAssignmentOp(node, currentVal, val, node.Token.Literal, env, out)
			if isError(newVal) {
				return newVal
			}
			val = newVal
		}

		leftObj := e.Eval(left.Left, env, out)
		if isError(leftObj) {
			return leftObj
		}
		inst, ok := leftObj.(*object.Instance)
		if !ok {
			memberName := "?"
			if ident, ok2 := left.Member.(*ast.Identifier); ok2 {
				memberName = ident.Value
			}
			return e.newError(node, "Attempt to assign member '%s' on non-object: %s (file=%s line=%d)", memberName, leftObj.Type(), left.Token.Filename, left.Token.Line)
		}
		memberName := ""
		if ident, ok := left.Member.(*ast.Identifier); ok && !strings.HasPrefix(ident.Value, "$") {
			memberName = ident.Value
		} else {
			mObj := e.Eval(left.Member, env, out)
			memberName = e.objectToString(mObj, env, out)
		}

		// PHP: __set() is run when writing data to inaccessible or non-existing properties.
		found := e.isPropertyDefined(inst.Class, memberName)
		accessible := e.checkMemberAccess(inst.Class, memberName, false, env)

		if (!found || !accessible) && inst.Class.HasSet && !inst.InSet {
			if method := e.findMethod(inst.Class, "__set"); method != nil {
				inst.InSet = true
				defer func() { inst.InSet = false }()

				bound := &object.BoundMethod{Instance: inst, Function: method}
				res := e.applyFunction(node, bound, []object.Object{&object.String{Value: memberName}, val}, env, out)
				if isError(res) {
					return res
				}
				return val
			}
		}

		// Check visibility before assignment
		if !accessible {
			return e.newError(node, "Cannot access property %s::$%s", inst.Class.Name, memberName)
		}

		e.setProperty(inst, memberName, val, env, out)
		return val
	case *ast.StaticMemberExpression:
		if !left.IsProperty {
			return e.newError(node, "Cannot assign to a static method call")
		}
		if node.Token.Type != token.ASSIGN {
			currentVal := e.evalStaticMemberExpression(left, env, out, nil)
			if isError(currentVal) {
				return currentVal
			}
			newVal := e.applyAssignmentOp(node, currentVal, val, node.Token.Literal, env, out)
			if isError(newVal) {
				return newVal
			}
			val = newVal
		}
		return e.evalStaticMemberExpression(left, env, out, val)
	case *ast.ListExpression:
		return e.evalDestructuring(left.Elements, val, env, out)
	case *ast.ArrayLiteral:
		return e.evalDestructuring(left.Elements, val, env, out)
	default:
		return e.newError(node, "Invalid assignment left-hand side")
	}
}

// getDestructureTargets extracts the list of target expressions from
// a ListExpression or ArrayLiteral used in destructuring (e.g. list($a, $b) or [$a, $b]).
func (e *Evaluator) getDestructureTargets(expr ast.Expression) []ast.Expression {
	switch v := expr.(type) {
	case *ast.ListExpression:
		return v.Elements
	case *ast.ArrayLiteral:
		return v.Elements
	default:
		return nil
	}
}

func (e *Evaluator) evalDestructuring(elements []ast.Expression, val object.Object, env *object.Environment, out io.Writer) object.Object {
	var data []object.Object

	switch v := val.(type) {
	case *object.Array:
		data = v.Data.Elements
	case *object.Hash:
		// Collect elements in order of numeric keys 0, 1, 2...
		// This is a simplified version of PHP destructuring
		for i := 0; i < len(elements); i++ {
			key := &object.Integer{Value: int64(i)}
			if pair, ok := v.Data.Pairs[key.HashKey()]; ok {
				data = append(data, pair.Value)
			} else {
				data = append(data, object.NULL)
			}
		}
	case *object.Instance:
		// Support ArrayAccess-implementing objects (e.g., Collection)
		// Try offsetGet(0), offsetGet(1), etc.
		if offsetGet := e.findMethod(v.Class, "offsetGet"); offsetGet != nil {
			for i := 0; i < len(elements); i++ {
				bound := &object.BoundMethod{Instance: v, Function: offsetGet}
				result := e.applyFunction(nil, bound, []object.Object{&object.Integer{Value: int64(i)}}, env, out)
				if result != nil && !isError(result) {
					data = append(data, result)
				} else {
					data = append(data, object.NULL)
				}
			}
		} else {
			// No offsetGet: all NULL
			data = make([]object.Object, len(elements))
			for i := range data {
				data[i] = object.NULL
			}
		}
	default:
		// PHP allows destructuring non-arrays (they become NULL for all elements)
		// but usually it's an error or notice
		data = make([]object.Object, len(elements))
		for i := range data {
			data[i] = object.NULL
		}
	}

	for i, el := range elements {
		if el == nil {
			continue
		}

		var item object.Object = object.NULL
		if i < len(data) {
			item = data[i]
		}

		// Perform recursive assignment
		var res object.Object
		switch target := el.(type) {
		case *ast.Identifier:
			e.setVar(env, target.Value, item, out)
			res = item
		case *ast.VariableVariable:
			nameObj := e.Eval(target.Name, env, out)
			if isError(nameObj) {
				return nameObj
			}
			varName := nameObj.ToPHPString()
			if !strings.HasPrefix(varName, "$") {
				varName = "$" + varName
			}
			e.setVar(env, varName, item, out)
			res = item
		case *ast.IndexExpression:
			array := e.Eval(target.Left, env, out)
			index := e.Eval(target.Index, env, out)
			res, _ = e.evalIndexAssignment(nil, array, index, item)
		case *ast.ListExpression:
			res = e.evalDestructuring(target.Elements, item, env, out)
		case *ast.ArrayLiteral:
			res = e.evalDestructuring(target.Elements, item, env, out)
		case *ast.MemberIndexExpression:
			// Handle $obj->prop = item in list/destructuring context
			leftVal := e.Eval(target.Left, env, out)
			if isError(leftVal) {
				return leftVal
			}
			if instance, ok := leftVal.(*object.Instance); ok {
				memberName := ""
				if ident, ok := target.Member.(*ast.Identifier); ok {
					memberName = ident.Value
				} else {
					mObj := e.Eval(target.Member, env, out)
					memberName = e.objectToString(mObj, env, out)
				}
				e.setProperty(instance, memberName, item, env, out)
			}
			res = item
		default:
			return e.newError(nil, "Invalid list assignment target: %T", el)
		}

		if isError(res) {
			return res
		}
	}

	return val
}

func (e *Evaluator) evalPreIncDecExpression(node *ast.PreIncDecExpression, env *object.Environment, out io.Writer) object.Object {
	switch left := node.Right.(type) {
	case *ast.Identifier:
		val := e.evalIdentifier(left, env)
		if isError(val) {
			return val
		}
		newVal := e.applyIncDec(node, node.Operator, val)
		if isError(newVal) {
			return newVal
		}
		env.Set(left.Value, newVal)
		return newVal
	case *ast.IndexExpression:
		array := e.Eval(left.Left, env, out)
		if isError(array) {
			return array
		}
		index := e.Eval(left.Index, env, out)
		if isError(index) {
			return index
		}
		val := e.evalIndexExpression(left, array, index)
		if isError(val) {
			return val
		}
		newVal := e.applyIncDec(node, node.Operator, val)
		if isError(newVal) {
			return newVal
		}
		_, newArray := e.evalIndexAssignment(node, array, index, newVal)
		if newArray != array {
			if ident, ok := left.Left.(*ast.Identifier); ok {
				env.Set(ident.Value, newArray)
			} else if mie, ok := left.Left.(*ast.MemberIndexExpression); ok {
				leftVal := e.Eval(mie.Left, env, out)
				if instance, ok := leftVal.(*object.Instance); ok {
					memberName := ""
					if ident, ok := mie.Member.(*ast.Identifier); ok {
						memberName = ident.Value
					} else {
						mObj := e.Eval(mie.Member, env, out)
						memberName = e.objectToString(mObj, env, out)
					}
					e.setProperty(instance, memberName, newArray, env, out)
				}
			}
		}
		return newVal
	case *ast.MemberIndexExpression:
		val := e.evalMemberIndexExpression(left, env, out, false)
		if isError(val) {
			return val
		}
		// Handle MissingMember
		if mm, ok := val.(*object.MissingMember); ok {
			val = object.NULL
			_ = mm
		}

		newVal := e.applyIncDec(node, node.Operator, val)
		if isError(newVal) {
			return newVal
		}

		// Perform assignment
		leftVal := e.Eval(left.Left, env, out)
		if instance, ok := leftVal.(*object.Instance); ok {
			memberName := ""
			if ident, ok := left.Member.(*ast.Identifier); ok {
				memberName = ident.Value
			} else {
				mObj := e.Eval(left.Member, env, out)
				memberName = e.objectToString(mObj, env, out)
			}
			e.setProperty(instance, memberName, newVal, env, out)
		} else {
			return e.newError(node, "Attempt to increment member on non-object")
		}
		return newVal
	case *ast.StaticMemberExpression:
		if !left.IsProperty {
			return e.newError(node, "Cannot increment/decrement a static method call")
		}
		val := e.evalStaticMemberExpression(left, env, out, nil)
		if isError(val) {
			return val
		}
		newVal := e.applyIncDec(node, node.Operator, val)
		if isError(newVal) {
			return newVal
		}
		e.evalStaticMemberExpression(left, env, out, newVal)
		return newVal
	}
	return e.newError(node, "Invalid increment/decrement target")
}

func (e *Evaluator) evalPostIncDecExpression(node *ast.PostIncDecExpression, env *object.Environment, out io.Writer) object.Object {
	switch left := node.Left.(type) {
	case *ast.Identifier:
		val := e.evalIdentifier(left, env)
		if isError(val) {
			return val
		}
		newVal := e.applyIncDec(node, node.Operator, val)
		if isError(newVal) {
			return newVal
		}
		env.Set(left.Value, newVal)
		return val // Return old value
	case *ast.IndexExpression:
		array := e.Eval(left.Left, env, out)
		if isError(array) {
			return array
		}
		index := e.Eval(left.Index, env, out)
		if isError(index) {
			return index
		}
		val := e.evalIndexExpression(left, array, index)
		if isError(val) {
			return val
		}
		newVal := e.applyIncDec(node, node.Operator, val)
		if isError(newVal) {
			return newVal
		}
		_, newArray := e.evalIndexAssignment(node, array, index, newVal)
		if newArray != array {
			if ident, ok := left.Left.(*ast.Identifier); ok {
				env.Set(ident.Value, newArray)
			} else if mie, ok := left.Left.(*ast.MemberIndexExpression); ok {
				leftVal := e.Eval(mie.Left, env, out)
				if instance, ok := leftVal.(*object.Instance); ok {
					memberName := ""
					if ident, ok := mie.Member.(*ast.Identifier); ok {
						memberName = ident.Value
					} else {
						mObj := e.Eval(mie.Member, env, out)
						memberName = e.objectToString(mObj, env, out)
					}
					e.setProperty(instance, memberName, newArray, env, out)
				}
			}
		}
		return val // Return old value
	case *ast.StaticMemberExpression:
		if !left.IsProperty {
			return e.newError(node, "Cannot increment/decrement a static method call")
		}
		val := e.evalStaticMemberExpression(left, env, out, nil)
		if isError(val) {
			return val
		}
		newVal := e.applyIncDec(node, node.Operator, val)
		if isError(newVal) {
			return newVal
		}
		e.evalStaticMemberExpression(left, env, out, newVal)
		return val
	case *ast.MemberIndexExpression:
		val := e.evalMemberIndexExpression(left, env, out, false)
		if isError(val) {
			return val
		}
		// Handle MissingMember
		retVal := val
		if mm, ok := val.(*object.MissingMember); ok {
			val = object.NULL
			retVal = object.NULL
			_ = mm
		}

		newVal := e.applyIncDec(node, node.Operator, val)
		if isError(newVal) {
			return newVal
		}

		// Perform assignment
		leftVal := e.Eval(left.Left, env, out)
		if instance, ok := leftVal.(*object.Instance); ok {
			memberName := ""
			if ident, ok := left.Member.(*ast.Identifier); ok {
				memberName = ident.Value
			} else {
				mObj := e.Eval(left.Member, env, out)
				memberName = e.objectToString(mObj, env, out)
			}
			e.setProperty(instance, memberName, newVal, env, out)
		} else {
			return e.newError(node, "Attempt to increment member on non-object")
		}
		return retVal // Return old value
	}
	return e.newError(node, "Invalid increment/decrement target")
}

func (e *Evaluator) applyIncDec(node ast.Node, operator string, obj object.Object) object.Object {
	switch obj := obj.(type) {
	case *object.Integer:
		if operator == "++" {
			return &object.Integer{Value: obj.Value + 1}
		} else {
			return &object.Integer{Value: obj.Value - 1}
		}
	case *object.Float:
		if operator == "++" {
			return &object.Float{Value: obj.Value + 1.0}
		} else {
			return &object.Float{Value: obj.Value - 1.0}
		}
	case *object.Null:
		// PHP: null++ = 1, null-- = null
		if operator == "++" {
			return &object.Integer{Value: 1}
		}
		return object.NULL
	case *object.Boolean:
		// PHP: bool++ and bool-- have no effect
		return obj
	case *object.String:
		// PHP: string increment (e.g., "a"++ = "b", "z"++ = "aa")
		// For simplicity, try numeric conversion first
		if operator == "++" {
			// Try to parse as number
			if val, err := strconv.ParseInt(obj.Value, 10, 64); err == nil {
				return &object.Integer{Value: val + 1}
			}
			if val, err := strconv.ParseFloat(obj.Value, 64); err == nil {
				return &object.Float{Value: val + 1.0}
			}
			// PHP string increment: "a" -> "b", "z" -> "aa", "A9" -> "B0"
			if len(obj.Value) > 0 {
				runes := []rune(obj.Value)
				carry := true
				for i := len(runes) - 1; i >= 0 && carry; i-- {
					c := runes[i]
					if c >= 'a' && c <= 'z' {
						if c == 'z' {
							runes[i] = 'a'
						} else {
							runes[i] = c + 1
							carry = false
						}
					} else if c >= 'A' && c <= 'Z' {
						if c == 'Z' {
							runes[i] = 'A'
						} else {
							runes[i] = c + 1
							carry = false
						}
					} else if c >= '0' && c <= '9' {
						if c == '9' {
							runes[i] = '0'
						} else {
							runes[i] = c + 1
							carry = false
						}
					} else {
						carry = false
					}
				}
				result := string(runes)
				if carry {
					// PHP prepends the same type as the first character
					first := runes[0]
					if first >= 'A' && first <= 'Z' {
						result = "A" + result
					} else if first >= '0' && first <= '9' {
						result = "1" + result
					} else {
						result = "a" + result
					}
				}
				return &object.String{Value: result}
			}
			return &object.String{Value: "1"}
		}
		// PHP: string-- has no effect
		return obj
	}
	// For any other type, return the object unchanged instead of error
	return obj
}

func normalizeKey(index object.Object) object.Object {
	switch v := index.(type) {
	case *object.String:
		// Valid base-10 integer (no leading zeros unless it's just "0")
		if val, err := strconv.ParseInt(v.Value, 10, 64); err == nil {
			if strconv.FormatInt(val, 10) == v.Value {
				return &object.Integer{Value: val}
			}
		}
	case *object.Boolean:
		// PHP: false => 0, true => 1
		if v.Value {
			return &object.Integer{Value: 1}
		}
		return &object.Integer{Value: 0}
	case *object.Null:
		// NOTE: Null→"" conversion is handled inline in read/write paths.
		// normalizeKey is only called for non-nil, non-NULL indices (append sentinel
		// is handled before normalizeKey is called).
		return &object.String{Value: ""}
	case *object.Float:
		// PHP: float is truncated to int
		return &object.Integer{Value: int64(v.Value)}
	}
	return index
}

func (e *Evaluator) evalIndexAssignment(node ast.Node, array, index, value object.Object) (object.Object, object.Object) {
	// Unwrap REFERENCE: when $accum =& $stack->getAccum(), $accum is a reference.
	// Passing $accum by ref to addLiteral(array &$accum, ...) can create nested references.
	// $accum[] = $text needs to append to the underlying array, not the reference wrapper.
	if ref, ok := array.(*object.Reference); ok {
		// Follow the reference chain to the innermost (non-reference) value.
		// SetReference flattens chains at assignment time, so this loop
		// mostly handles references from Instance.GetReference or similar.
		outerRef := ref
		innerRef := ref
		inner := ref.Value.Value
		seen := map[*object.Reference]bool{ref: true}
		for {
			if nextRef, ok := inner.(*object.Reference); ok {
				if seen[nextRef] {
					break // circular reference
				}
				seen[nextRef] = true
				innerRef = nextRef
				inner = nextRef.Value.Value
			} else {
				break
			}
		}
		// If inner is still a Reference after the loop (circular case),
		// use innerRef's Cell value for the operation
		if _, stillRef := inner.(*object.Reference); stillRef {
			inner = innerRef.Value.Value
		}
		result, newInner := e.evalIndexAssignmentInner(node, inner, index, value)
		// Update the innermost reference if the underlying value changed (e.g. null promoted to array)
		if newInner != inner {
			innerRef.Value.Value = newInner
		}
		return result, outerRef
	}

	return e.evalIndexAssignmentInner(node, array, index, value)
}

func (e *Evaluator) evalIndexAssignmentInner(node ast.Node, array, index, value object.Object) (object.Object, object.Object) {
	// (cleaned garbled comment)
	if array.Type() == object.GLOBAL_ARRAY_OBJ {
		globalArr := array.(*object.GlobalArray)

		// (cleaned garbled comment)
		key, ok := index.(*object.String)
		if !ok {
			return e.newError(node, "Index for $GLOBALS must be a string"), array
		}

		// In PHP, $GLOBALS['a'] = 1 refers to $a = 1.
		varName := key.Value
		if !strings.HasPrefix(varName, "$") {
			varName = "$" + varName
		}

		// (cleaned garbled comment)
		if ref, ok := value.(*object.Reference); ok {
			globalArr.Env.SetReference(varName, ref)
			return ref, array
		}

		// (cleaned garbled comment)
		globalArr.Env.Set(varName, value)
		return value, array
	}

	// nil sentinel = $arr[] append; object.NULL = $arr[null] (key "").
	// normalizeKey handles object.NULL → "" for the explicit-null-key case.
	if index != nil {
		index = normalizeKey(index)
	}

	// SPECIAL: Handle String Index Assignment (e.g. $str[0] = 'a')
	if index != nil && array.Type() == object.STRING_OBJ {
		strVal := []rune(array.(*object.String).Value)
		var idx int64

		switch index.Type() {
		case object.INTEGER_OBJ:
			idx = index.(*object.Integer).Value
		case object.STRING_OBJ:
			// "1" -> 1
			i, err := strconv.ParseInt(index.(*object.String).Value, 10, 64)
			// PHP treats non-numeric string index as 0 with warning (or sometimes error in strict mode)
			// Adminer uses string keys for array logic, but if it accidentally does it on string...
			if err != nil {
				idx = 0
			} else {
				idx = i
			}
		case object.NULL_OBJ:
			idx = 0
		default:
			return e.newError(node, "Illegal string offset type"), array
		}

		// Prepare char to assign
		var assignChar string
		switch v := value.(type) {
		case *object.String:
			assignChar = v.Value
		case *object.Integer:
			assignChar = strconv.FormatInt(v.Value, 10)
		default:
			assignChar = value.ToPHPString()
		}

		if len(assignChar) == 0 {
			// Cannot assign empty string to string offset
			return e.newError(node, "Cannot assign empty string to string offset"), array
		}

		charToAssign := []rune(assignChar)[0]

		if idx < 0 {
			// Warning + ignore
			return value, array
		}

		if int(idx) >= len(strVal) {
			// Pad with spaces
			padding := int(idx) - len(strVal)
			for i := 0; i < padding; i++ {
				strVal = append(strVal, ' ')
			}
			strVal = append(strVal, charToAssign)
		} else {
			strVal[idx] = charToAssign
		}

		return value, &object.String{Value: string(strVal)}
	}

	if array.Type() == object.ARRAY_OBJ {
		arrObj := array.(*object.Array)

		// $a[] = ... (Go nil index = $arr[] append sentinel from evalIndexAssignmentStatement)
		if index == nil {
			arrObj.Detach() // COW
			arrObj.Data.Elements = append(arrObj.Data.Elements, e.prepareValueForAssignment(value))
			return value, array
		}

		if index.Type() != object.INTEGER_OBJ {
			// Convert ARRAY_OBJ to HASH_OBJ
			newHash := e.promoteArrayToHash(arrObj)
			return e.evalIndexAssignment(node, newHash, index, value)
		}
		idx := index.(*object.Integer).Value

		if idx >= 0 && idx < int64(len(arrObj.Data.Elements)) {
			// (cleaned garbled comment)
			arrObj.Detach()

			// (cleaned garbled comment)
			if ref, ok := value.(*object.Reference); ok {
				arrObj.Data.Elements[idx] = ref
				return ref, array
			}

			// (cleaned garbled comment)
			if ref, ok := arrObj.Data.Elements[idx].(*object.Reference); ok {
				ref.Value.Value = value
				return value, array
			}

			arrObj.Data.Elements[idx] = e.prepareValueForAssignment(value)
		} else if idx == int64(len(arrObj.Data.Elements)) {
			arrObj.Detach() // COW
			arrObj.Data.Elements = append(arrObj.Data.Elements, e.prepareValueForAssignment(value))
		} else {
			// Gaps or negative index: Convert to HASH
			newHash := &object.Hash{
				Data:    arrObj.Data,
				Pointer: arrObj.Pointer,
			}
			newHash.Detach()
			for i, el := range newHash.Data.Elements {
				key := &object.Integer{Value: int64(i)}
				hKey := key.HashKey()
				newHash.Data.Pairs[hKey] = object.HashPair{Key: key, Value: el}
				newHash.Data.Keys = append(newHash.Data.Keys, hKey)
			}
			newHash.Data.Elements = []object.Object{}
			return e.evalIndexAssignment(node, newHash, index, value)
		}
		return value, array
	}

	if array.Type() == object.HASH_OBJ {
		hashObj := array.(*object.Hash)

		// $a[] = ... (Go nil index = $arr[] append sentinel from evalIndexAssignmentStatement)
		if index == nil {
			// Find max integer key
			var maxKey int64 = -1
			for _, k := range hashObj.Data.Keys {
				if intKey, ok := hashObj.Data.Pairs[k].Key.(*object.Integer); ok {
					if intKey.Value > maxKey {
						maxKey = intKey.Value
					}
				}
			}
			index = &object.Integer{Value: maxKey + 1}
		}

		hashKey, ok := index.(object.Hashable)
		if !ok {
			// PHP: Illegal offset type -> Warning, skip assignment
			return object.NULL, array
		}
		hKey := hashKey.HashKey()

		hashObj.Detach()

		_, exists := hashObj.Data.Pairs[hKey]
		if !exists {
			hashObj.Data.Keys = append(hashObj.Data.Keys, hKey)
		}

		// (cleaned garbled comment)
		if ref, ok := value.(*object.Reference); ok {
			pair, ok := hashObj.Data.Pairs[hKey]
			if ok {
				pair.Value = ref
				hashObj.Data.Pairs[hKey] = pair
			} else {
				hashObj.Data.Pairs[hKey] = object.HashPair{Key: index, Value: ref}
			}
			return ref, array
		}

		// (cleaned garbled comment)
		if pair, ok := hashObj.Data.Pairs[hKey]; ok {
			if ref, ok := pair.Value.(*object.Reference); ok {
				ref.Value.Value = value
				return value, array
			}
		}

		hashObj.Data.Pairs[hKey] = object.HashPair{Key: index, Value: e.prepareValueForAssignment(value)}
		return value, array
	}

	if array.Type() == object.STRING_OBJ {
		strObj := array.(*object.String)
		// PHP allows NULL as string index - convert to 0
		if index == nil || index.Type() == object.NULL_OBJ {
			index = &object.Integer{Value: 0}
		}
		if index.Type() != object.INTEGER_OBJ {
			return e.newError(node, "string index must be INTEGER, got %s", index.Type()), array
		}
		idx := index.(*object.Integer).Value
		if idx < 0 {
			return e.newError(node, "string index cannot be negative: %d", idx), array
		}

		valStr := value.ToPHPString()
		var charByte byte = ' '
		if len(valStr) > 0 {
			charByte = valStr[0]
		}

		bytes := []byte(strObj.Value)
		if idx < int64(len(bytes)) {
			bytes[idx] = charByte
			strObj.Value = string(bytes)
		} else {
			// Pad with spaces if out of bounds
			for int64(len(bytes)) < idx {
				bytes = append(bytes, ' ')
			}
			bytes = append(bytes, charByte)
			strObj.Value = string(bytes)
		}
		return &object.String{Value: string([]byte{charByte})}, array
	}
	if array.Type() == object.NULL_OBJ || array.Type() == object.BOOLEAN_OBJ {
		// PHP auto-promotes null and false to empty array on index assignment
		var newArray object.Object
		if index == nil || index == object.NULL || index.Type() == object.INTEGER_OBJ {
			newArray = object.NewArray([]object.Object{})
		} else {
			newArray = object.NewHash()
		}
		return e.evalIndexAssignment(node, newArray, index, value)
	}

	// Check if it's an Instance implementing ArrayAccess (offsetSet)
	if instance, ok := array.(*object.Instance); ok {
		if method := e.findMethod(instance.Class, "offsetSet"); method != nil {
			bound := &object.BoundMethod{Instance: instance, Function: method}
			idxArg := index
			if idxArg == nil {
				idxArg = object.NULL
			}
			e.applyFunction(node, bound, []object.Object{idxArg, value}, nil, io.Discard)
			return value, array
		}
	}

	return e.newError(node, "index assignment not supported for %s", array.Type()), array
}

// (cleaned garbled comment)
func compileRegexp(phpPattern string) (*regexp.Regexp, error) {
	if val, ok := regexCache.Load(phpPattern); ok {
		return val.(*regexp.Regexp), nil
	}

	if len(phpPattern) < 2 {
		return nil, fmt.Errorf("pattern too short")
	}

	// (cleaned garbled comment)
	delimiter := phpPattern[0]
	lastDelimIdx := strings.LastIndexByte(phpPattern, delimiter)
	if lastDelimIdx <= 0 {
		return nil, fmt.Errorf("invalid pattern delimiters")
	}

	pattern := phpPattern[1:lastDelimIdx]
	flags := phpPattern[lastDelimIdx+1:]

	goPattern := ""
	if strings.Contains(flags, "i") {
		goPattern += "(?i)"
	}
	if strings.Contains(flags, "m") {
		goPattern += "(?m)"
	}
	if strings.Contains(flags, "s") {
		goPattern += "(?s)"
	}
	// (cleaned garbled comment)
	// (cleaned garbled comment)

	goPattern += pattern

	re, err := regexp.Compile(goPattern)
	if err != nil {
		return nil, err
	}

	regexCache.Store(phpPattern, re)
	return re, nil
}

// (cleaned garbled comment)
func (e *Evaluator) Echo(w io.Writer, env *object.Environment, args ...object.Object) object.Object {
	for _, arg := range args {
		if arg == nil {
			continue
		}
		bytes := e.objectToBytes(arg, env, w)

		// Check if output buffering is active
		if e.obLevel > 0 {
			// Write to output buffer
			e.obBuffers[len(e.obBuffers)-1] = append(e.obBuffers[len(e.obBuffers)-1], bytes...)
		} else {
			// Write directly to output
			w.Write(bytes)
		}
	}
	return object.NULL
}

func (e *Evaluator) evalUnsetStatement(node *ast.UnsetStatement, env *object.Environment, out io.Writer) object.Object {
	for _, v := range node.Variables {
		switch expr := v.(type) {
		case *ast.Identifier:
			e.unsetVar(env, expr.Value, out)
		case *ast.IndexExpression:
			collection := e.Eval(expr.Left, env, out)
			if isError(collection) {
				continue
			}
			index := e.Eval(expr.Index, env, out)
			if isError(index) {
				continue
			}

			newCollection := e.evalIndexUnset(node, collection, index)
			if newCollection != collection {
				e.evalWriteBack(expr.Left, newCollection, env, out)
			}
		case *ast.MemberIndexExpression:
			// Handle unset($obj->prop)
			left := e.Eval(expr.Left, env, out)
			if isError(left) {
				continue
			}
			instance, ok := left.(*object.Instance)
			if !ok {
				continue
			}
			// Get property name
			var propName string
			switch m := expr.Member.(type) {
			case *ast.Identifier:
				propName = m.Value
			default:
				propName = e.objectToString(e.Eval(expr.Member, env, out), env, out)
			}
			// If property exists directly, delete it
			if _, exists := instance.Properties[propName]; exists {
				delete(instance.Properties, propName)
			}
			// Also try __unset magic method
			if method := e.findMethod(instance.Class, "__unset"); method != nil {
				bound := &object.BoundMethod{Instance: instance, Function: method}
				e.applyFunction(node, bound, []object.Object{
					&object.String{Value: propName},
				}, env, out)
			}
		}
	}
	return object.NULL
}

func (e *Evaluator) evalWriteBack(node ast.Expression, val object.Object, env *object.Environment, out io.Writer) {
	switch n := node.(type) {
	case *ast.Identifier:
		e.setVar(env, n.Value, val, out)
	case *ast.IndexExpression:
		container := e.Eval(n.Left, env, out)
		if isError(container) {
			return
		}
		index := e.Eval(n.Index, env, out)
		if isError(index) {
			return
		}

		_, newContainer := e.evalIndexAssignment(n, container, index, val)
		if newContainer != container {
			e.evalWriteBack(n.Left, newContainer, env, out)
		}
	case *ast.MemberIndexExpression:
		// TODO: Handle member write-back if needed (usually member objects are reference-like anyway)
	}
}

func (e *Evaluator) evalIndexUnset(node ast.Node, array object.Object, index object.Object) object.Object {
	switch arr := array.(type) {
	case *object.Array:
		arr.Detach()
		if index.Type() == object.INTEGER_OBJ {
			idx := index.(*object.Integer).Value
			if idx >= 0 && idx < int64(len(arr.Data.Elements)) {
				// (cleaned garbled comment)
				// (cleaned garbled comment)
				newHash := e.promoteArrayToHash(arr)
				return e.evalIndexUnset(node, newHash, index)
			}
		}
		return array
	case *object.Hash:
		arr.Detach()
		hashKey, ok := index.(object.Hashable)
		if !ok {
			return array
		}
		hKey := hashKey.HashKey()
		if _, exists := arr.Data.Pairs[hKey]; exists {
			delete(arr.Data.Pairs, hKey)
			// (cleaned garbled comment)
			for i, k := range arr.Data.Keys {
				if k == hKey {
					arr.Data.Keys = append(arr.Data.Keys[:i], arr.Data.Keys[i+1:]...)
					break
				}
			}
		}
		return array
	}
	return array
}
