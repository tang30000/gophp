package evaluator

import (
	"bytes"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/utils"
	"io"
	"strconv"
	"strings"
)

// resolveArrayIndex resolves $arr[key] in string interpolation context
func (e *Evaluator) resolveArrayIndex(val object.Object, key string) object.Object {
	// Strip surrounding quotes if present (for {$arr['key']} syntax)
	if len(key) >= 2 && ((key[0] == '\'' && key[len(key)-1] == '\'') || (key[0] == '"' && key[len(key)-1] == '"')) {
		key = key[1 : len(key)-1]
	}
	switch v := val.(type) {
	case *object.Hash:
		// Try string key first
		strKey := &object.String{Value: key}
		hk := strKey.HashKey()
		if pair, ok := v.Data.Pairs[hk]; ok {
			return pair.Value
		}
		// Try integer key
		if intVal, err := strconv.ParseInt(key, 10, 64); err == nil {
			intKey := &object.Integer{Value: intVal}
			hk := intKey.HashKey()
			if pair, ok := v.Data.Pairs[hk]; ok {
				return pair.Value
			}
		}
	case *object.Array:
		if intVal, err := strconv.ParseInt(key, 10, 64); err == nil {
			idx := int(intVal)
			if idx >= 0 && idx < len(v.Data.Elements) {
				return v.Data.Elements[idx]
			}
		}
	case *object.String:
		// String character access: $str[0]
		if intVal, err := strconv.ParseInt(key, 10, 64); err == nil {
			idx := int(intVal)
			if idx >= 0 && idx < len(v.Value) {
				return &object.String{Value: string([]byte{v.Value[idx]})}
			}
		}
	}
	return object.NULL
}

// resolveArrayIndexExpr evaluates a key expression (for {$var[expr]} syntax) and then resolves the array index.
// This supports constants, class constants, variables, and literal values.
func (e *Evaluator) resolveArrayIndexExpr(val object.Object, key string, env *object.Environment) object.Object {
	if len(key) == 0 {
		return object.NULL
	}

	// Fast path: quoted string (for {$arr['key']} syntax)
	if len(key) >= 2 && ((key[0] == '\'' && key[len(key)-1] == '\'') || (key[0] == '"' && key[len(key)-1] == '"')) {
		return e.resolveArrayIndex(val, key)
	}

	// Fast path: plain integer
	if _, err := strconv.ParseInt(key, 10, 64); err == nil {
		return e.resolveArrayIndex(val, key)
	}

	// Variable reference: $varname
	if key[0] == '$' {
		if varVal, ok := env.Get(key); ok {
			var buf bytes.Buffer
			resolvedKey := e.objectToString(varVal, env, &buf)
			return e.resolveArrayIndex(val, resolvedKey)
		}
		return object.NULL
	}

	// Class constant: ClassName::CONST_NAME
	if idx := strings.Index(key, "::"); idx > 0 {
		className := key[:idx]
		constName := key[idx+2:]
		// Resolve the class (use ioutil.Discard for output writer)
		var discardBuf bytes.Buffer
		class, errObj := e.resolveClass(className, env, nil, &discardBuf)
		if errObj == nil && class != nil {
			if constVal, _, found := e.findConstant(class, constName); found {
				var buf bytes.Buffer
				resolvedKey := e.objectToString(constVal, env, &buf)
				return e.resolveArrayIndex(val, resolvedKey)
			}
		}
		return object.NULL
	}

	// Defined constant: MY_CONST
	if constVal, ok := env.GetConstant(key); ok {
		var buf bytes.Buffer
		resolvedKey := e.objectToString(constVal, env, &buf)
		return e.resolveArrayIndex(val, resolvedKey)
	}

	// Fallback: try as a string literal key
	return e.resolveArrayIndex(val, key)
}

func (e *Evaluator) interpolateString(s string, env *object.Environment) string {
	return utils.InterpolateString(s, func(data []byte, start int) (string, int, bool) {
		i := start
		// Handle {$var}, {$var[key]}, {$var->prop}, {$var->prop['key']}
		if data[i] == '{' && i+1 < len(data) && data[i+1] == '$' {
			end := i + 2
			if end < len(data) && (isLetterByte(data[end]) || data[end] == '_') {
				end++
				for end < len(data) && (isLetterByte(data[end]) || isDigitByte(data[end]) || data[end] == '_') {
					end++
				}
				varName := "$" + string(data[i+2:end])
				val, ok := env.Get(varName)
				if ok {
					// Resolve chained accesses: {$obj->prop['key']->other[0]}
					// Loop to handle ->prop and [key] in any order, any number of times
					for end < len(data) {
						if data[end] == '[' {
							// Array/hash index access: [key]
							closeIdx := end + 1
							for closeIdx < len(data) && data[closeIdx] != ']' {
								closeIdx++
							}
							if closeIdx >= len(data) {
								break
							}
							key := string(data[end+1 : closeIdx])
							// Evaluate the key as a PHP expression (supports constants, class constants, etc.)
							val = e.resolveArrayIndexExpr(val, key, env)
							end = closeIdx + 1
						} else if end+1 < len(data) && data[end] == '-' && data[end+1] == '>' {
							// Property or method access: ->prop or ->method()
							propStart := end + 2
							propEnd := propStart
							for propEnd < len(data) && (isLetterByte(data[propEnd]) || isDigitByte(data[propEnd]) || data[propEnd] == '_') {
								propEnd++
							}
							if propEnd > propStart {
								propName := string(data[propStart:propEnd])
								// Check for method call: ->method(...)
								if propEnd < len(data) && data[propEnd] == '(' {
									result, newEnd, ok := e.callMethodInInterpolation(val, propName, data, propEnd, env, nil)
									if ok {
										val = result
										end = newEnd
									} else {
										val = object.NULL
										end = propEnd
									}
								} else if inst, ok := val.(*object.Instance); ok {
									if propVal, exists := inst.Properties[propName]; exists {
										val = propVal
									} else if inst.Class.HasGet && !inst.InGet {
										// __get magic method fallback (e.g. Fluent, Eloquent, etc.)
										if method := e.findMethod(inst.Class, "__get"); method != nil {
											inst.InGet = true
											bound := &object.BoundMethod{Instance: inst, Function: method}
											var buf bytes.Buffer
											result := e.applyFunction(nil, bound, []object.Object{&object.String{Value: propName}}, env, &buf)
											inst.InGet = false
											val = result
										} else {
											val = object.NULL
										}
									} else {
										val = object.NULL
									}
									end = propEnd
								} else {
									val = object.NULL
									end = propEnd
								}
							} else {
								break
							}
						} else {
							break
						}
					}
					if end < len(data) && data[end] == '}' {
						var buf bytes.Buffer
						str := e.objectToString(val, env, &buf)
						return str, (end + 1) - start, true
					}
				}
				// Fallback: not a valid variable replacement, return false to treat as literal
			}
			return "", 0, false
		}

		// Handle ${$var} variable variable syntax: "${$varName}" evaluates $varName,
		// then looks up the variable whose name is that value.
		// Supports chained $: ${$$var}, ${$$$var}, etc.
		if data[i] == '$' && i+1 < len(data) && data[i+1] == '{' {
			// Find the closing brace
			end := i + 2
			braceDepth := 1
			for end < len(data) && braceDepth > 0 {
				if data[end] == '{' {
					braceDepth++
				} else if data[end] == '}' {
					braceDepth--
				}
				if braceDepth > 0 {
					end++
				}
			}
			if end < len(data) && data[end] == '}' {
				// Extract the expression inside braces
				innerExpr := string(data[i+2 : end])
				if len(innerExpr) > 0 && innerExpr[0] == '$' {
					// Variable variable with recursive $ resolution:
					// ${$a} → resolve $a, use as var name
					// ${$$a} → resolve $a, resolve $result, use as var name
					// Count leading $ signs
					dollarCount := 0
					for dollarCount < len(innerExpr) && innerExpr[dollarCount] == '$' {
						dollarCount++
					}
					// The base variable name is everything after the leading $'s
					baseVarName := "$" + innerExpr[dollarCount:]
					// Recursively resolve: each $ dereferences one level
					val, ok := env.Get(baseVarName)
					if ok {
						for level := 1; level < dollarCount; level++ {
							var buf bytes.Buffer
							resolvedName := "$" + e.objectToString(val, env, &buf)
							val, ok = env.Get(resolvedName)
							if !ok {
								return "", (end + 1) - start, true
							}
						}
						// Final dereference: use value as variable name
						var buf bytes.Buffer
						resolvedName := "$" + e.objectToString(val, env, &buf)
						if finalVal, ok := env.Get(resolvedName); ok {
							var buf2 bytes.Buffer
							str := e.objectToString(finalVal, env, &buf2)
							return str, (end + 1) - start, true
						}
						return "", (end + 1) - start, true
					}
				} else if len(innerExpr) > 0 {
					// Fallback: treat the inner expression as a variable name directly
					// ${varName} is equivalent to $varName
					resolvedName := "$" + innerExpr
					if finalVal, ok := env.Get(resolvedName); ok {
						var buf bytes.Buffer
						str := e.objectToString(finalVal, env, &buf)
						return str, (end + 1) - start, true
					}
					return "", (end + 1) - start, true
				}
			}
			return "", 0, false
		}

		// Handle $var, $var[key], $var->prop
		if data[i] == '$' {
			end := i + 1
			if end < len(data) && (isLetterByte(data[end]) || data[end] == '_') {
				end++
				for end < len(data) && (isLetterByte(data[end]) || isDigitByte(data[end]) || data[end] == '_') {
					end++
				}
				varName := string(data[i:end])
				val, ok := env.Get(varName)
				if ok {
					// Resolve array accesses: $arr[key]
					for end < len(data) && data[end] == '[' {
						closeIdx := end + 1
						for closeIdx < len(data) && data[closeIdx] != ']' {
							closeIdx++
						}
						if closeIdx >= len(data) {
							break
						}
						key := string(data[end+1 : closeIdx])
						val = e.resolveArrayIndex(val, key)
						end = closeIdx + 1
					}
					// Resolve property or method access: $obj->prop or $obj->method()
					if end+1 < len(data) && data[end] == '-' && data[end+1] == '>' {
						propStart := end + 2
						propEnd := propStart
						for propEnd < len(data) && (isLetterByte(data[propEnd]) || isDigitByte(data[propEnd]) || data[propEnd] == '_') {
							propEnd++
						}
						if propEnd > propStart {
							propName := string(data[propStart:propEnd])
							// Check for method call: ->method(...)
							if propEnd < len(data) && data[propEnd] == '(' {
								result, newEnd, ok := e.callMethodInInterpolation(val, propName, data, propEnd, env, nil)
								if ok {
									val = result
									end = newEnd
								} else {
									end = propEnd
								}
							} else if inst, ok := val.(*object.Instance); ok {
								if propVal, exists := inst.Properties[propName]; exists {
									val = propVal
								} else if inst.Class.HasGet && !inst.InGet {
									// __get magic method fallback
									if method := e.findMethod(inst.Class, "__get"); method != nil {
										inst.InGet = true
										bound := &object.BoundMethod{Instance: inst, Function: method}
										var buf bytes.Buffer
										result := e.applyFunction(nil, bound, []object.Object{&object.String{Value: propName}}, env, &buf)
										inst.InGet = false
										val = result
									}
								}
								end = propEnd
							} else {
								end = propEnd
							}
						}
					}
					var buf bytes.Buffer
					str := e.objectToString(val, env, &buf)
					return str, end - start, true
				}
				// Fallback: undefined variable?
				// PHP Notice: Undefined variable.
				// In string interpolation, PHP prints NOTHING (empty string) for undefined var,
				// BUT prints literal `$var` if it's NOT a variable (e.g. `$1`).
				// Adminer relies on `$var` being printed if it's NOT defined? No.
				// Preserving literal `$var` if undefined is safer for templates.
				// Also matches my previous "fix".
				return "", 0, false
			}
		}

		return "", 0, false
	})
}

// callMethodInInterpolation handles ->method() calls inside string interpolation.
// It parses the argument list starting at data[parenStart] (which should be '('),
// finds and calls the method on the object, and returns the result.
func (e *Evaluator) callMethodInInterpolation(obj object.Object, methodName string, data []byte, parenStart int, env *object.Environment, out io.Writer) (object.Object, int, bool) {
	inst, ok := obj.(*object.Instance)
	if !ok {
		return object.NULL, 0, false
	}

	method := e.findMethod(inst.Class, methodName)
	if method == nil {
		// Try __call magic method
		if inst.Class.HasCall {
			// Parse args first, then dispatch via __call
		} else {
			return object.NULL, 0, false
		}
	}

	// Parse arguments from data[parenStart] which is '('
	args, closePos, ok := e.parseInterpolationArgs(data, parenStart, env)
	if !ok {
		return object.NULL, 0, false
	}

	// Call the method
	var buf bytes.Buffer
	writer := out
	if writer == nil {
		writer = &buf
	}
	bound := &object.BoundMethod{Instance: inst, Function: method}
	result := e.applyFunction(nil, bound, args, env, writer)
	if isError(result) {
		return object.NULL, closePos, true
	}
	return result, closePos, true
}

// parseInterpolationArgs parses the argument list in a method call like ('exists', 42, $var)
// starting at data[pos] which should be '('. Returns parsed args, position after ')', and success.
func (e *Evaluator) parseInterpolationArgs(data []byte, pos int, env *object.Environment) ([]object.Object, int, bool) {
	if pos >= len(data) || data[pos] != '(' {
		return nil, pos, false
	}

	// Find matching closing paren, respecting nested parens and string literals
	depth := 1
	i := pos + 1
	for i < len(data) && depth > 0 {
		ch := data[i]
		if ch == '(' {
			depth++
		} else if ch == ')' {
			depth--
			if depth == 0 {
				break
			}
		} else if ch == '\'' || ch == '"' {
			// Skip string literal
			quote := ch
			i++
			for i < len(data) && data[i] != quote {
				if data[i] == '\\' {
					i++ // skip escaped char
				}
				i++
			}
		}
		i++
	}

	if depth != 0 {
		return nil, pos, false
	}

	// Extract the content between parens
	argsStr := strings.TrimSpace(string(data[pos+1 : i]))
	closePos := i + 1 // position after ')'

	if argsStr == "" {
		return []object.Object{}, closePos, true
	}

	// Split arguments by comma (respecting strings and nested parens)
	var args []object.Object
	argStart := 0
	nestDepth := 0
	inStr := byte(0)

	for j := 0; j <= len(argsStr); j++ {
		if j == len(argsStr) || (argsStr[j] == ',' && nestDepth == 0 && inStr == 0) {
			argVal := strings.TrimSpace(argsStr[argStart:j])
			if argVal != "" {
				args = append(args, e.parseInterpolationArg(argVal, env))
			}
			argStart = j + 1
		} else if inStr == 0 && (argsStr[j] == '(' || argsStr[j] == '[') {
			nestDepth++
		} else if inStr == 0 && (argsStr[j] == ')' || argsStr[j] == ']') {
			nestDepth--
		} else if inStr == 0 && (argsStr[j] == '\'' || argsStr[j] == '"') {
			inStr = argsStr[j]
		} else if argsStr[j] == inStr && (j == 0 || argsStr[j-1] != '\\') {
			inStr = 0
		}
	}

	return args, closePos, true
}

// parseInterpolationArg converts a single argument string to a PHP object.
func (e *Evaluator) parseInterpolationArg(arg string, env *object.Environment) object.Object {
	// Quoted string: 'value' or "value"
	if len(arg) >= 2 {
		if (arg[0] == '\'' && arg[len(arg)-1] == '\'') || (arg[0] == '"' && arg[len(arg)-1] == '"') {
			return &object.String{Value: arg[1 : len(arg)-1]}
		}
	}

	// Integer
	if intVal, err := strconv.ParseInt(arg, 10, 64); err == nil {
		return &object.Integer{Value: intVal}
	}

	// Float
	if floatVal, err := strconv.ParseFloat(arg, 64); err == nil {
		return &object.Float{Value: floatVal}
	}

	// Boolean and null
	switch strings.ToLower(arg) {
	case "true":
		return object.TRUE
	case "false":
		return object.FALSE
	case "null":
		return object.NULL
	}

	// Variable: $varName or $varName[key] or $varName[key1][key2]
	if arg[0] == '$' {
		// Check for array index access: $var[key]
		bracketIdx := strings.Index(arg, "[")
		varName := arg
		if bracketIdx > 0 {
			varName = arg[:bracketIdx]
		}
		if val, ok := env.Get(varName); ok {
			// Resolve chained array index accesses: [key1][key2]...
			if bracketIdx > 0 {
				remaining := arg[bracketIdx:]
				for len(remaining) > 0 && remaining[0] == '[' {
					closeIdx := strings.Index(remaining, "]")
					if closeIdx < 0 {
						break
					}
					key := remaining[1:closeIdx]
					val = e.resolveArrayIndexExpr(val, key, env)
					remaining = remaining[closeIdx+1:]
				}
			}
			return val
		}
		return object.NULL
	}

	// Constant
	if val, ok := env.GetConstant(arg); ok {
		return val
	}

	// Fallback: treat as string
	return &object.String{Value: arg}
}

func isLetter(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' || (ch >= 0x7f && ch <= 0xff)
}

func isDigit(ch rune) bool {
	return ch >= '0' && ch <= '9'
}

func isHexDigitRune(ch rune) bool {
	return (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}

func isLetterByte(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' || ch >= 0x7f
}

func isDigitByte(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isHexDigitByte(ch byte) bool {
	return (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}
