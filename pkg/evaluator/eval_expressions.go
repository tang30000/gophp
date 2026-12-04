package evaluator

import (
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"math"
	"strconv"
	"strings"
)

func (e *Evaluator) evalPrefixExpression(node ast.Node, operator string, right object.Object, env *object.Environment, out io.Writer) object.Object {
	switch operator {
	case "!":
		return e.evalBangOperatorExpression(right)
	case "+":
		// Unary plus: converts to number if string, otherwise returns as is
		if s, ok := right.(*object.String); ok {
			if strings.Contains(s.Value, ".") || strings.ContainsAny(s.Value, "eE") {
				if f, err := strconv.ParseFloat(s.Value, 64); err == nil {
					return &object.Float{Value: f}
				}
			}
			if i, err := strconv.ParseInt(s.Value, 0, 64); err == nil {
				return &object.Integer{Value: i}
			}
		}
		return right
	case "-":
		return e.evalMinusPrefixOperatorExpression(node, right)
	case "~":
		return e.evalBitwiseNotOperatorExpression(node, right)
	case "&":
		return object.NULL
	}
	return object.NULL
}

func (e *Evaluator) evalBitwiseNotOperatorExpression(node ast.Node, right object.Object) object.Object {
	switch r := right.(type) {
	case *object.Integer:
		return &object.Integer{Value: ^r.Value}
	case *object.Float:
		// PHP converts float to int for bitwise operations
		return &object.Integer{Value: ^toInt64(r)}
	case *object.String:
		// Apply bitwise NOT to each byte of the string
		bytes := []byte(r.Value)
		for i := 0; i < len(bytes); i++ {
			bytes[i] = ^bytes[i]
		}
		return &object.String{Value: string(bytes)}
	case *object.Boolean:
		// PHP converts boolean to int (true=1, false=0) for bitwise operations
		if r.Value {
			return &object.Integer{Value: ^int64(1)}
		}
		return &object.Integer{Value: ^int64(0)}
	case *object.Null:
		// PHP converts null to int (0) for bitwise operations
		return &object.Integer{Value: ^int64(0)}
	default:
		// For other types, convert to integer and apply bitwise NOT
		return &object.Integer{Value: ^toInt64(right)}
	}
}

func (e *Evaluator) evalInfixExpression(node ast.Node, operator string, left, right object.Object, env *object.Environment, out io.Writer) object.Object {
	// Safety net: convert Go nil to PHP NULL. The root cause (empty function bodies
	// returning nil) is fixed in evalBlockStatement, but this guards against any
	// other code paths that might accidentally return Go nil instead of object.NULL.
	if left == nil {
		left = object.NULL
	}
	if right == nil {
		right = object.NULL
	}
	// Unwrap references: PHP references are transparent in comparisons and operations.
	// When an array element is referenced via =&, it becomes a *Reference wrapper.
	// All operations should see the underlying value, not the Reference object.
	left = object.Decell(left)
	right = object.Decell(right)

	switch operator {
	case "===":
		// PHP object identity: === means same instance (pointer equality)
		if leftInst, ok := left.(*object.Instance); ok {
			if rightInst, ok := right.(*object.Instance); ok {
				return nativeBoolToBooleanObject(leftInst == rightInst)
			}
			return object.FALSE
		}
		return nativeBoolToBooleanObject(left.Type() == right.Type() && left.Inspect() == right.Inspect())
	case "!==":
		// PHP object identity: !== means different instance
		if leftInst, ok := left.(*object.Instance); ok {
			if rightInst, ok := right.(*object.Instance); ok {
				return nativeBoolToBooleanObject(leftInst != rightInst)
			}
			return object.TRUE
		}
		return nativeBoolToBooleanObject(left.Type() != right.Type() || left.Inspect() != right.Inspect())
	case "==":
		return e.evalWeakEquality(left, right)
	case "!=":
		val := e.evalWeakEquality(left, right)
		if val == object.TRUE {
			return object.FALSE
		}
		return object.TRUE
	case ".":
		leftStr := e.objectToString(left, env, out)
		rightStr := e.objectToString(right, env, out)
		return &object.String{Value: leftStr + rightStr}
	case "<=>":
		// PHP 7+ spaceship operator: returns -1, 0, or 1
		lVal := toFloat64(left)
		rVal := toFloat64(right)
		if lVal < rVal {
			return &object.Integer{Value: -1}
		} else if lVal > rVal {
			return &object.Integer{Value: 1}
		}
		return &object.Integer{Value: 0}
	}

	// (cleaned comment)
	switch operator {
	case "&", "|", "^", "<<", ">>":
		if (operator == "&" || operator == "|" || operator == "^") && left.Type() == object.STRING_OBJ && right.Type() == object.STRING_OBJ {
			return e.evalBitwiseStringExpression(operator, left, right)
		}
		// Fallback to integer bitwise
		l := &object.Integer{Value: toInt64(left)}
		r := &object.Integer{Value: toInt64(right)}
		return e.evalIntegerInfixExpression(node, operator, l, r)

	case "+", "-", "*", "/", "%", "**", ">", ">=", "<", "<=":
		// Array union: in PHP, array1 + array2 merges arrays (left keys take precedence)
		if operator == "+" {
			leftIsArray := left.Type() == object.ARRAY_OBJ || left.Type() == object.HASH_OBJ
			rightIsArray := right.Type() == object.ARRAY_OBJ || right.Type() == object.HASH_OBJ
			if leftIsArray && rightIsArray {
				return e.evalArrayUnion(left, right)
			}
		}

		// (cleaned comment)
		useFloat := left.Type() == object.FLOAT_OBJ || right.Type() == object.FLOAT_OBJ
		if !useFloat {
			if s, ok := left.(*object.String); ok && (strings.Contains(s.Value, ".") || strings.Contains(strings.ToLower(s.Value), "e")) {
				useFloat = true
			} else if s, ok := right.(*object.String); ok && (strings.Contains(s.Value, ".") || strings.Contains(strings.ToLower(s.Value), "e")) {
				useFloat = true
			}
		}

		if useFloat {
			l := &object.Float{Value: toFloat64(left)}
			r := &object.Float{Value: toFloat64(right)}
			return e.evalFloatInfixExpression(node, operator, l, r)
		} else {
			l := &object.Integer{Value: toInt64(left)}
			r := &object.Integer{Value: toInt64(right)}
			return e.evalIntegerInfixExpression(node, operator, l, r)
		}
	}

	switch {
	case left.Type() == object.INTEGER_OBJ && right.Type() == object.INTEGER_OBJ:
		return e.evalIntegerInfixExpression(node, operator, left, right)
	case left.Type() == object.FLOAT_OBJ || right.Type() == object.FLOAT_OBJ:
		return e.evalFloatInfixExpression(node, operator, left, right)
	case left.Type() == object.STRING_OBJ && right.Type() == object.STRING_OBJ:
		return nativeBoolToBooleanObject(left.(*object.String).Value == right.(*object.String).Value)
	default:
		return object.NULL
	}
}

func (e *Evaluator) evalBitwiseStringExpression(operator string, left, right object.Object) object.Object {
	lVal := left.(*object.String).Value
	rVal := right.(*object.String).Value

	// (cleaned comment)
	minLen := len(lVal)
	if len(rVal) < minLen {
		minLen = len(rVal)
	}

	res := make([]byte, minLen)
	for i := 0; i < minLen; i++ {
		switch operator {
		case "&":
			res[i] = lVal[i] & rVal[i]
		case "|":
			res[i] = lVal[i] | rVal[i]
		case "^":
			res[i] = lVal[i] ^ rVal[i]
		}
	}

	return &object.String{Value: string(res)}
}

func (e *Evaluator) evalWeakEquality(left, right object.Object) object.Object {
	// 1. Same type: compare directly
	if left.Type() == right.Type() {
		// String: value comparison
		if left.Type() == object.STRING_OBJ {
			return nativeBoolToBooleanObject(left.(*object.String).Value == right.(*object.String).Value)
		}
		// Object: PHP == means same class and equal property values
		if leftInst, ok := left.(*object.Instance); ok {
			if rightInst, ok := right.(*object.Instance); ok {
				// Same class?
				if leftInst.Class.Name != rightInst.Class.Name {
					return object.FALSE
				}
				// Same number of properties?
				if len(leftInst.Properties) != len(rightInst.Properties) {
					return object.FALSE
				}
				// Compare each property value
				for name, leftVal := range leftInst.Properties {
					rightVal, exists := rightInst.Properties[name]
					if !exists {
						return object.FALSE
					}
					if leftVal.Inspect() != rightVal.Inspect() {
						return object.FALSE
					}
				}
				return object.TRUE
			}
		}
		return nativeBoolToBooleanObject(left.Inspect() == right.Inspect())
	}

	// 2. Null comparison: PHP converts null to the other operand's type
	// null -> "" for string, null -> 0 for int/float, null -> false for bool, null -> [] for array
	if left.Type() == object.NULL_OBJ || right.Type() == object.NULL_OBJ {
		// null == null is already handled by rule 1 (same type)
		other := right
		if right.Type() == object.NULL_OBJ {
			other = left
		}
		switch o := other.(type) {
		case *object.String:
			return nativeBoolToBooleanObject(o.Value == "") // null -> ""
		case *object.Integer:
			return nativeBoolToBooleanObject(o.Value == 0) // null -> 0
		case *object.Float:
			return nativeBoolToBooleanObject(o.Value == 0.0) // null -> 0.0
		case *object.Boolean:
			return nativeBoolToBooleanObject(!o.Value) // null -> false
		case *object.Array:
			return nativeBoolToBooleanObject(len(o.Data.Elements) == 0) // null -> []
		case *object.Hash:
			return nativeBoolToBooleanObject(len(o.Data.Pairs) == 0) // null -> empty hash
		default:
			return object.FALSE
		}
	}

	// 3. Boolean comparison (one side is bool; null already handled above)
	if left.Type() == object.BOOLEAN_OBJ || right.Type() == object.BOOLEAN_OBJ {
		return nativeBoolToBooleanObject(isTruthy(left) == isTruthy(right))
	}

	// 4. Numeric comparison: int/float/numeric-string all compare as float
	if isNumericType(left) && isNumericType(right) {
		lVal := toFloat64(left)
		rVal := toFloat64(right)
		return nativeBoolToBooleanObject(lVal == rVal)
	}

	// 5. Default: not equal
	return object.FALSE
}

func isNumericType(obj object.Object) bool {
	t := obj.Type()
	return t == object.INTEGER_OBJ || t == object.FLOAT_OBJ || t == object.STRING_OBJ
}

func extractLeadingNumber(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "0"
	}

	// (cleaned comment)
	// (cleaned comment)
	var sb strings.Builder
	foundDigit := false
	hasDot := false
	hasExponent := false

	for i := 0; i < len(s); i++ {
		r := s[i]
		if r == '+' || r == '-' {
			if i == 0 {
				sb.WriteByte(r)
				continue
			}
			// (cleaned comment)
			if hasExponent && (s[i-1] == 'e' || s[i-1] == 'E') {
				sb.WriteByte(r)
				continue
			}
			break
		}
		if r >= '0' && r <= '9' {
			sb.WriteByte(r)
			foundDigit = true
			continue
		}
		if r == '.' && !hasDot && !hasExponent {
			sb.WriteByte(r)
			hasDot = true
			continue
		}
		if (r == 'e' || r == 'E') && !hasExponent && foundDigit {
			sb.WriteByte(r)
			hasExponent = true
			continue
		}
		break
	}

	res := sb.String()
	if !foundDigit {
		return "0"
	}
	return res
}

func toFloat64(obj object.Object) float64 {
	switch obj := obj.(type) {
	case *object.Integer:
		return float64(obj.Value)
	case *object.Float:
		return obj.Value
	case *object.String:
		numStr := extractLeadingNumber(obj.Value)
		val, _ := strconv.ParseFloat(numStr, 64)
		return val
	case *object.Boolean:
		if obj.Value {
			return 1
		}
		return 0
	case *object.Null:
		return 0
	case *object.Reference:
		return toFloat64(obj.Value.Value)
	}
	return 0
}

func toInt64(obj object.Object) int64 {
	switch obj := obj.(type) {
	case *object.Integer:
		return obj.Value
	case *object.Float:
		return int64(obj.Value)
	case *object.String:
		numStr := extractLeadingNumber(obj.Value)
		// (cleaned comment)
		if strings.ContainsAny(numStr, ".eE") {
			f, _ := strconv.ParseFloat(numStr, 64)
			return int64(f)
		}
		val, _ := strconv.ParseInt(numStr, 10, 64)
		return val
	case *object.Boolean:
		if obj.Value {
			return 1
		}
		return 0
	case *object.Null:
		return 0
	case *object.Reference:
		return toInt64(obj.Value.Value)
	}
	return 0
}

func (e *Evaluator) evalIntegerInfixExpression(node ast.Node, operator string, left, right object.Object) object.Object {
	leftVal := left.(*object.Integer).Value
	rightVal := right.(*object.Integer).Value

	switch operator {
	case "+":
		return &object.Integer{Value: leftVal + rightVal}
	case "-":
		return &object.Integer{Value: leftVal - rightVal}
	case "*":
		return &object.Integer{Value: leftVal * rightVal}
	case "**":
		res := math.Pow(float64(leftVal), float64(rightVal))
		// (cleaned comment)
		// (cleaned comment)
		if res == math.Trunc(res) && res < float64(math.MaxInt64) && res >= float64(math.MinInt64) {
			return &object.Integer{Value: int64(res)}
		}
		return &object.Float{Value: res}
	case "/":
		if rightVal == 0 {
			return e.newError(node, "division by zero")
		}
		// PHP division: returns integer only if result is exact, otherwise float
		if leftVal%rightVal == 0 {
			return &object.Integer{Value: leftVal / rightVal}
		}
		return &object.Float{Value: float64(leftVal) / float64(rightVal)}
	case "%":
		if rightVal == 0 {
			return e.newError(node, "division by zero")
		}
		return &object.Integer{Value: leftVal % rightVal}
	case "<":
		return nativeBoolToBooleanObject(leftVal < rightVal)
	case ">":
		return nativeBoolToBooleanObject(leftVal > rightVal)
	case "<=":
		return nativeBoolToBooleanObject(leftVal <= rightVal)
	case ">=":
		return nativeBoolToBooleanObject(leftVal >= rightVal)
	case "==":
		return nativeBoolToBooleanObject(leftVal == rightVal)
	case "!=":
		return nativeBoolToBooleanObject(leftVal != rightVal)
	case "&":
		return &object.Integer{Value: leftVal & rightVal}
	case "|":
		return &object.Integer{Value: leftVal | rightVal}
	case "^":
		return &object.Integer{Value: leftVal ^ rightVal}
	case "<<":
		return &object.Integer{Value: leftVal << uint64(rightVal)}
	case ">>":
		return &object.Integer{Value: leftVal >> uint64(rightVal)}
	default:
		return object.NULL
	}
}

func (e *Evaluator) evalFloatInfixExpression(node ast.Node, operator string, left, right object.Object) object.Object {
	var leftVal, rightVal float64

	switch l := left.(type) {
	case *object.Float:
		leftVal = l.Value
	case *object.Integer:
		leftVal = float64(l.Value)
	default:
		return object.NULL
	}

	switch r := right.(type) {
	case *object.Float:
		rightVal = r.Value
	case *object.Integer:
		rightVal = float64(r.Value)
	default:
		return object.NULL
	}

	switch operator {
	case "+":
		return &object.Float{Value: leftVal + rightVal}
	case "-":
		return &object.Float{Value: leftVal - rightVal}
	case "*":
		return &object.Float{Value: leftVal * rightVal}
	case "**":
		return &object.Float{Value: math.Pow(leftVal, rightVal)}
	case "/":
		if rightVal == 0 {
			return e.newError(node, "division by zero")
		}
		return &object.Float{Value: leftVal / rightVal}
	case "<":
		return nativeBoolToBooleanObject(leftVal < rightVal)
	case ">":
		return nativeBoolToBooleanObject(leftVal > rightVal)
	case "<=":
		return nativeBoolToBooleanObject(leftVal <= rightVal)
	case ">=":
		return nativeBoolToBooleanObject(leftVal >= rightVal)
	case "==":
		return nativeBoolToBooleanObject(leftVal == rightVal)
	case "!=":
		return nativeBoolToBooleanObject(leftVal != rightVal)
	default:
		return object.NULL
	}
}

func (e *Evaluator) evalBangOperatorExpression(right object.Object) object.Object {
	if isTruthy(right) {
		return object.FALSE
	}
	return object.TRUE
}

func (e *Evaluator) evalMinusPrefixOperatorExpression(node ast.Node, right object.Object) object.Object {
	switch r := right.(type) {
	case *object.Integer:
		return &object.Integer{Value: -r.Value}
	case *object.Float:
		return &object.Float{Value: -r.Value}
	case *object.String:
		// PHP: -"3.14" => -3.14, -"5" => -5, -"abc" => 0
		numStr := extractLeadingNumber(r.Value)
		if strings.ContainsAny(numStr, ".eE") {
			f, _ := strconv.ParseFloat(numStr, 64)
			return &object.Float{Value: -f}
		}
		i, _ := strconv.ParseInt(numStr, 10, 64)
		return &object.Integer{Value: -i}
	case *object.Boolean:
		if r.Value {
			return &object.Integer{Value: -1}
		}
		return &object.Integer{Value: 0}
	case *object.Null:
		return &object.Integer{Value: 0}
	default:
		return &object.Integer{Value: 0}
	}
}

func (e *Evaluator) evalIfExpression(ie *ast.IfExpression, env *object.Environment, out io.Writer) object.Object {
	condition := e.Eval(ie.Condition, env, out)
	if isError(condition) {
		return condition
	}

	if isTruthy(condition) {
		return e.Eval(ie.Consequence, env, out)
	}

	// Evaluate elseif chains
	for _, elseif := range ie.ElseIfs {
		cond := e.Eval(elseif.Condition, env, out)
		if isError(cond) {
			return cond
		}
		if isTruthy(cond) {
			return e.Eval(elseif.Consequence, env, out)
		}
	}

	if ie.Alternative != nil {
		return e.Eval(ie.Alternative, env, out)
	}

	return object.NULL
}

func (e *Evaluator) evalTernaryExpression(te *ast.TernaryExpression, env *object.Environment, out io.Writer) object.Object {
	condition := e.Eval(te.Condition, env, out)
	if isError(condition) {
		return condition
	}

	if te.Consequence == nil {
		// (cleaned comment)
		if isTruthy(condition) {
			return condition
		}
		return e.Eval(te.Alternative, env, out)
	}

	// (cleaned comment)
	if isTruthy(condition) {
		return e.Eval(te.Consequence, env, out)
	}

	return e.Eval(te.Alternative, env, out)
}

func (e *Evaluator) evalNullCoalesceExpression(nce *ast.NullCoalesceExpression, env *object.Environment, out io.Writer) object.Object {
	var left object.Object

	switch l := nce.Left.(type) {
	case *ast.Identifier:
		val, ok := env.Get(l.Value)
		if !ok {
			left = object.NULL
		} else {
			left = val
		}
	case *ast.IndexExpression:
		left = e.evalIndexExpressionSilent(l, env, out)
	default:
		left = e.Eval(nce.Left, env, out)
	}

	if isError(left) {
		return left
	}

	if left == object.NULL {
		return e.Eval(nce.Right, env, out)
	}

	return left
}

func unwrapReference(obj object.Object) object.Object {
	if ref, ok := obj.(*object.Reference); ok {
		return ref.Value.Value
	}
	return obj
}

func (e *Evaluator) evalIdentifier(node *ast.Identifier, env *object.Environment) object.Object {
	// Variables always start with $
	if len(node.Value) > 0 && node.Value[0] == '$' {
		// (cleaned comment)
		// NOTE: AST node index caching disabled - unsound with OpCache
		// (shared AST across requests means cached indices point to wrong env slots)
		val, ok := env.Get(node.Value)
		if ok {
			return unwrapReference(val)
		}
		return object.NULL
	}

	// For non-variable identifiers (classes, functions, constants), resolve name
	name := e.resolveClassName(node.Value, env)

	// Check if the name was resolved via a use-alias. If so, we must NOT fall back
	// to bare-name lookups, because the alias is explicit and should take precedence
	// over built-in types (e.g. use Foo\Serializable should not resolve to \Serializable).
	aliasResolved := false
	if name != node.Value && !strings.HasPrefix(node.Value, "\\") {
		parts := strings.Split(node.Value, "\\")
		if _, hasAlias := env.Aliases[parts[0]]; hasAlias {
			aliasResolved = true
		} else {
			// Case-insensitive alias check
			lowerFirst := strings.ToLower(parts[0])
			for aliasKey := range env.Aliases {
				if strings.ToLower(aliasKey) == lowerFirst {
					aliasResolved = true
					break
				}
			}
		}
	}

	// Try namespaced/aliased name (exact case)
	val, ok := env.Get(name)
	if ok {
		return unwrapReference(val)
	}

	// Check global constants BEFORE case-insensitive function/class lookup.
	// PHP constants are case-sensitive (SID != sid), so this must come first
	// to prevent e.g. constant SID being resolved to function sid().
	if val, ok := env.GetConstant(name); ok {
		return val
	}
	if name != node.Value {
		if val, ok := env.GetConstant(node.Value); ok {
			return val
		}
	}

	// PHP class/function names are case-insensitive; classes are stored lowercase
	lowerName := strings.ToLower(name)
	if lowerName != name {
		val, ok = env.Get(lowerName)
		if ok {
			return unwrapReference(val)
		}
	}

	// Fallback to global for functions/constants if not already tried (PHP behavior)
	// Skip this fallback when an alias resolved the name — alias takes precedence
	if !aliasResolved && name != node.Value && !strings.Contains(node.Value, "\\") {
		val, ok = env.Get(node.Value)
		if ok {
			return unwrapReference(val)
		}
	}

	// Check class/interface namespace (classes are stored separately from functions/variables)
	if classObj, ok := env.GetRoot().GetClassOrInterface(lowerName); ok {
		return classObj
	}
	// Skip bare-name class/interface fallback when alias resolved — prevents
	// built-in interfaces (e.g. \Serializable) from shadowing aliased custom interfaces
	if !aliasResolved && lowerName != strings.ToLower(node.Value) {
		if classObj, ok := env.GetRoot().GetClassOrInterface(strings.ToLower(node.Value)); ok {
			return classObj
		}
	}

	// Check built-in functions (builtins keys are lowercase)
	if builtin, ok := builtins[lowerName]; ok {
		return builtin
	}
	// Skip bare-name builtin fallback when alias resolved
	if !aliasResolved && lowerName != strings.ToLower(node.Value) {
		if builtin, ok := builtins[strings.ToLower(node.Value)]; ok {
			return builtin
		}
	}

	return object.NULL
}

func (e *Evaluator) evalVariableVariable(vv *ast.VariableVariable, env *object.Environment, out io.Writer) object.Object {
	// 1. Evaluate Name to get the variable name
	nameObj := e.Eval(vv.Name, env, out)
	if isError(nameObj) {
		return nameObj
	}

	// 2. Coerce to string
	varName := nameObj.ToPHPString()

	// (cleaned comment)
	if !strings.HasPrefix(varName, "$") {
		varName = "$" + varName
	}

	val, ok := env.Get(varName)
	if !ok {
		// (cleaned comment)
		return object.NULL
	}
	return unwrapReference(val)
}

func (e *Evaluator) evalReferenceExpression(node ast.Node, env *object.Environment, out io.Writer) object.Object {
	switch n := node.(type) {
	case *ast.Identifier:
		ref, _ := env.GetReference(n.Value)
		// Flatten nested references: if the Cell holds another Reference,
		// return the inner one so callers always get Ref→Cell→Value.
		// SetReference already flattens at assignment time, so this is
		// just a safety net for References created elsewhere.
		if ref != nil {
			seen := map[*object.Reference]bool{ref: true}
			for {
				if innerRef, ok := ref.Value.Value.(*object.Reference); ok {
					if seen[innerRef] {
						break // circular reference
					}
					seen[innerRef] = true
					ref = innerRef
				} else {
					break
				}
			}
		}
		return ref

	case *ast.VariableVariable:
		nameObj := e.Eval(n.Name, env, out)
		if isError(nameObj) {
			return nameObj
		}
		varName := nameObj.ToPHPString()
		if !strings.HasPrefix(varName, "$") {
			varName = "$" + varName
		}
		ref, _ := env.GetReference(varName)
		// Flatten nested references (same as Identifier case above)
		if ref != nil {
			seen := map[*object.Reference]bool{ref: true}
			for {
				if innerRef, ok := ref.Value.Value.(*object.Reference); ok {
					if seen[innerRef] {
						break // circular reference detected
					}
					seen[innerRef] = true
					ref = innerRef
				} else {
					break
				}
			}
		}
		return ref

	case *ast.IndexExpression:
		left := e.Eval(n.Left, env, out)
		if isError(left) {
			return left
		}

		index := e.Eval(n.Index, env, out)
		if isError(index) {
			return index
		}
		index = normalizeKey(index)

		switch container := left.(type) {
		case *object.Array:
			idx := toInt64(index)
			ref := container.GetReference(int(idx))
			if ref == nil {
				// (cleaned comment)
				// (cleaned comment)
				// (cleaned comment)
				return e.newError(n, "Cannot create reference to non-existent array index")
			}
			return ref
		case *object.Hash:
			hashable, ok := index.(object.Hashable)
			if !ok {
				// Handle NULL key or other non-hashable types
				if index == object.NULL {
					hashable = &object.String{Value: ""}
				} else {
					return e.newError(n, "Illegal offset type")
				}
			}
			hashKey := hashable.HashKey()
			ref, ok := container.GetReference(hashKey)
			if !ok {
				// (cleaned comment)
				newRef := &object.Reference{Value: &object.Cell{Value: object.NULL}}
				container.Data.Pairs[hashKey] = object.HashPair{Key: index, Value: newRef}
				return newRef
			}
			return ref
		default:
			// PHP silently returns NULL when accessing index of non-array types
			if container == nil || container == object.NULL {
				return &object.Reference{Value: &object.Cell{Value: object.NULL}}
			}
			return e.newError(n, "Expected array or hash for reference")
		}

	case *ast.CallExpression:
		val := e.Eval(n, env, out)
		if isError(val) {
			return val
		}
		if ref, ok := val.(*object.Reference); ok {
			return ref
		}
		return e.newError(n, "Only variable and function/method return-by-reference can be used as references")

	case *ast.MemberIndexExpression:
		left := e.Eval(n.Left, env, out)
		if isError(left) {
			return left
		}
		instance, ok := left.(*object.Instance)
		if !ok {
			return e.newError(n, "Attempt to take reference of member on non-object: %s", left.Type())
		}
		var name string
		if ident, ok := n.Member.(*ast.Identifier); ok {
			name = ident.Value
		} else {
			// Evaluated member name (e.g. $obj->{$propName})
			memberEvaluated := e.Eval(n.Member, env, out)
			if isError(memberEvaluated) {
				return memberEvaluated
			}
			name = e.objectToString(memberEvaluated, env, out)
		}

		return instance.GetReference(name)

	case *ast.StaticMemberExpression:
		if !n.IsProperty {
			return e.newError(node, "Cannot take reference of a static method")
		}
		ident, ok := n.Member.(*ast.Identifier)
		if !ok {
			return e.newError(node, "Cannot take reference of this expression")
		}
		memberName := ident.Value

		// Resolve the class
		classObj := e.Eval(n.Class, env, out)
		if isError(classObj) {
			return classObj
		}
		var class *object.Class
		switch co := classObj.(type) {
		case *object.Class:
			class = co
		case *object.Instance:
			class = co.Class
		default:
			if classIdent, isIdent := n.Class.(*ast.Identifier); isIdent {
				class, _ = e.resolveClass(classIdent.Value, env, n, out)
			}
		}
		if class == nil {
			return e.newError(node, "Cannot resolve class for static property reference")
		}

		// Check visibility
		if !e.checkMemberAccess(class, memberName, false, env) {
			return e.newError(node, "Cannot access property %s::$%s", class.Name, memberName)
		}

		// Find the defining class
		_, defClass := e.findStaticProperty(class, memberName)
		if defClass == nil {
			defClass = class
		}

		// Check if already stored as a reference
		if existing, ok := defClass.StaticProperties[memberName]; ok {
			if ref, isRef := existing.(*object.Reference); isRef {
				return ref
			}
		}

		// Create a reference cell and replace the static property with it
		val := defClass.StaticProperties[memberName]
		if val == nil {
			val = object.NULL
		}
		cell := &object.Cell{Value: val}
		ref := &object.Reference{Value: cell}
		if defClass.StaticProperties == nil {
			defClass.StaticProperties = make(map[string]object.Object)
		}
		defClass.StaticProperties[memberName] = ref
		return ref

	default:
		return e.newError(node, "Cannot take reference of this expression")
	}
}
