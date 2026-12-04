package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"math/rand"
	"sort"
	"strconv"
	"strings"
)

// @verified
func registerArrayBuiltins(builtins map[string]*object.Builtin) {
	builtins["array_push"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_push() expects at least 2 parameters"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}
			arr.Data.Elements = append(arr.Data.Elements, params.Args[1:]...)
			return &object.Integer{Value: int64(len(arr.Data.Elements))}
		},
	}
	builtins["array_pop"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "array_pop() expects 1 parameter"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}
			if len(arr.Data.Elements) == 0 {
				return object.NULL
			}
			last := arr.Data.Elements[len(arr.Data.Elements)-1]
			arr.Data.Elements = arr.Data.Elements[:len(arr.Data.Elements)-1]
			return last
		},
	}

	builtins["current"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch arr := arg.(type) {
			case *object.Array:
				if arr.Pointer >= 0 && arr.Pointer < len(arr.Data.Elements) {
					res := arr.Data.Elements[arr.Pointer]
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			case *object.Hash:
				if arr.Pointer >= 0 && arr.Pointer < len(arr.Data.Keys) {
					hashed := arr.Data.Keys[arr.Pointer]
					pair := arr.Data.Pairs[hashed]
					res := pair.Value
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			default:
				return object.FALSE
			}
		},
	}
	builtins["next"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch arr := arg.(type) {
			case *object.Array:
				arr.Pointer++
				if arr.Pointer >= 0 && arr.Pointer < len(arr.Data.Elements) {
					res := arr.Data.Elements[arr.Pointer]
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			case *object.Hash:
				arr.Pointer++
				if arr.Pointer >= 0 && arr.Pointer < len(arr.Data.Keys) {
					hashed := arr.Data.Keys[arr.Pointer]
					pair := arr.Data.Pairs[hashed]
					res := pair.Value
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			default:
				return object.FALSE
			}
		},
	}
	builtins["prev"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch arr := arg.(type) {
			case *object.Array:
				arr.Pointer--
				if arr.Pointer >= 0 && arr.Pointer < len(arr.Data.Elements) {
					res := arr.Data.Elements[arr.Pointer]
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			case *object.Hash:
				arr.Pointer--
				if arr.Pointer >= 0 && arr.Pointer < len(arr.Data.Keys) {
					hashed := arr.Data.Keys[arr.Pointer]
					pair := arr.Data.Pairs[hashed]
					res := pair.Value
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			default:
				return object.FALSE
			}
		},
	}
	builtins["reset"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch arr := arg.(type) {
			case *object.Array:
				arr.Pointer = 0
				if len(arr.Data.Elements) > 0 {
					res := arr.Data.Elements[0]
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			case *object.Hash:
				arr.Pointer = 0
				if len(arr.Data.Keys) > 0 {
					hashed := arr.Data.Keys[0]
					pair := arr.Data.Pairs[hashed]
					res := pair.Value
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			default:
				return object.FALSE
			}
		},
	}
	builtins["end"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch arr := arg.(type) {
			case *object.Array:
				if len(arr.Data.Elements) > 0 {
					arr.Pointer = len(arr.Data.Elements) - 1
					res := arr.Data.Elements[arr.Pointer]
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			case *object.Hash:
				if len(arr.Data.Keys) > 0 {
					arr.Pointer = len(arr.Data.Keys) - 1
					hashed := arr.Data.Keys[arr.Pointer]
					pair := arr.Data.Pairs[hashed]
					res := pair.Value
					if r, ok := res.(*object.Reference); ok {
						return r.Value.Value
					}
					return res
				}
				return object.FALSE
			default:
				return object.FALSE
			}
		},
	}
	builtins["key"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.NULL
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch arr := arg.(type) {
			case *object.Array:
				if arr.Pointer >= 0 && arr.Pointer < len(arr.Data.Elements) {
					return &object.Integer{Value: int64(arr.Pointer)}
				}
				return object.NULL
			case *object.Hash:
				if arr.Pointer >= 0 && arr.Pointer < len(arr.Data.Keys) {
					hashed := arr.Data.Keys[arr.Pointer]
					pair := arr.Data.Pairs[hashed]
					return pair.Key
				}
				return object.NULL
			default:
				return object.NULL
			}
		},
	}
	builtins["count"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			arg := params.Args[0]
			switch a := arg.(type) {
			case *object.Array:
				return &object.Integer{Value: int64(len(a.Data.Elements))}
			case *object.Hash:
				return &object.Integer{Value: int64(len(a.Data.Pairs))}
			case *object.Null:
				return &object.Integer{Value: 0}
			default:
				return &object.Integer{Value: 1}
			}
		},
	}
	builtins["array_slice"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_slice() expects at least 2 parameters"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}
			offset := int(toInt64(params.Args[1]))
			length := len(arr.Data.Elements)
			if len(params.Args) >= 3 {
				length = int(toInt64(params.Args[2]))
			}
			start := offset
			if start < 0 {
				start = len(arr.Data.Elements) + start
				if start < 0 {
					start = 0
				}
			}
			if start > len(arr.Data.Elements) {
				return object.NewArray([]object.Object{})
			}
			end := start + length
			if length < 0 {
				end = len(arr.Data.Elements) + length
			}
			if end < start {
				end = start
			}
			if end > len(arr.Data.Elements) {
				end = len(arr.Data.Elements)
			}
			slice := make([]object.Object, end-start)
			copy(slice, arr.Data.Elements[start:end])
			return object.NewArray(slice)
		},
	}
	builtins["array_reverse"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "array_reverse() expects at least 1 parameter"}
			}
			switch a := params.Args[0].(type) {
			case *object.Array:
				res := make([]object.Object, len(a.Data.Elements))
				for i, el := range a.Data.Elements {
					res[len(a.Data.Elements)-1-i] = el
				}
				return object.NewArray(res)
			case *object.Hash:
				res := object.NewHash()
				for i := len(a.Data.Keys) - 1; i >= 0; i-- {
					hk := a.Data.Keys[i]
					pair := a.Data.Pairs[hk]
					res.Data.Pairs[hk] = pair
					res.Data.Keys = append(res.Data.Keys, hk)
				}
				return res
			default:
				return object.NULL
			}
		},
	}
	builtins["array_unique"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "array_unique() expects 1 parameter"}
			}
			switch a := params.Args[0].(type) {
			case *object.Array:
				seen := make(map[string]bool)
				res := []object.Object{}
				for _, el := range a.Data.Elements {
					s := el.ToPHPString()
					if !seen[s] {
						seen[s] = true
						res = append(res, el)
					}
				}
				return object.NewArray(res)
			case *object.Hash:
				seen := make(map[string]bool)
				res := object.NewHash()
				for _, hk := range a.Data.Keys {
					pair := a.Data.Pairs[hk]
					s := pair.Value.ToPHPString()
					if !seen[s] {
						seen[s] = true
						res.Data.Pairs[hk] = pair
						res.Data.Keys = append(res.Data.Keys, hk)
					}
				}
				return res
			default:
				return object.NULL
			}
		},
	}
	builtins["array_search"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_search() expects at least 2 parameters"}
			}
			needle := params.Args[0]
			strict := false
			if len(params.Args) >= 3 {
				strict = isTruthy(params.Args[2])
			}
			compareFn := objectsLooseEqual
			if strict {
				compareFn = objectsEqual
			}
			switch h := params.Args[1].(type) {
			case *object.Array:
				for i, el := range h.Data.Elements {
					if compareFn(needle, el) {
						return &object.Integer{Value: int64(i)}
					}
				}
			case *object.Hash:
				for _, hk := range h.Data.Keys {
					pair := h.Data.Pairs[hk]
					if compareFn(needle, pair.Value) {
						return pair.Key
					}
				}
			}
			return object.FALSE
		},
	}
	builtins["sort"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "sort() expects 1 parameter"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.FALSE
			}
			sort.Slice(arr.Data.Elements, func(i, j int) bool {
				return compareObjects(arr.Data.Elements[i], arr.Data.Elements[j]) < 0
			})
			return object.TRUE
		},
	}
	builtins["rsort"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "rsort() expects 1 parameter"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.FALSE
			}
			sort.Slice(arr.Data.Elements, func(i, j int) bool {
				return compareObjects(arr.Data.Elements[i], arr.Data.Elements[j]) > 0
			})
			return object.TRUE
		},
	}
	builtins["array_chunk"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_chunk() expects at least 2 parameters"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				// Try Hash (associative array)
				hash, hashOk := params.Args[0].(*object.Hash)
				if !hashOk {
					return object.NULL
				}
				size := int(toInt64(params.Args[1]))
				if size <= 0 {
					return &object.Error{Message: "array_chunk(): size must be greater than 0"}
				}
				preserveKeys := false
				if len(params.Args) >= 3 {
					preserveKeys = isTruthy(params.Args[2])
				}
				res := []object.Object{}
				var chunk *object.Hash
				count := 0
				for _, hk := range hash.Data.Keys {
					if count%size == 0 {
						if chunk != nil {
							res = append(res, chunk)
						}
						chunk = object.NewHash()
					}
					pair := hash.Data.Pairs[hk]
					if preserveKeys {
						chunk.Data.Pairs[hk] = pair
						chunk.Data.Keys = append(chunk.Data.Keys, hk)
					} else {
						newKey := &object.Integer{Value: int64(count % size)}
						chunk.Data.Pairs[newKey.HashKey()] = object.HashPair{Key: newKey, Value: pair.Value}
						chunk.Data.Keys = append(chunk.Data.Keys, newKey.HashKey())
					}
					count++
				}
				if chunk != nil && len(chunk.Data.Keys) > 0 {
					res = append(res, chunk)
				}
				return object.NewArray(res)
			}
			size := int(toInt64(params.Args[1]))
			if size <= 0 {
				return &object.Error{Message: "array_chunk(): size must be greater than 0"}
			}
			res := []object.Object{}
			for i := 0; i < len(arr.Data.Elements); i += size {
				end := i + size
				if end > len(arr.Data.Elements) {
					end = len(arr.Data.Elements)
				}
				chunk := make([]object.Object, end-i)
				copy(chunk, arr.Data.Elements[i:end])
				res = append(res, object.NewArray(chunk))
			}
			return object.NewArray(res)
		},
	}
	builtins["array_keys"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "array_keys() expects 1 parameter"}
			}
			arg := params.Args[0]
			res := []object.Object{}
			switch a := arg.(type) {
			case *object.Array:
				for i := 0; i < len(a.Data.Elements); i++ {
					res = append(res, &object.Integer{Value: int64(i)})
				}
			case *object.Hash:
				for _, k := range a.Data.Keys {
					pair := a.Data.Pairs[k]
					res = append(res, pair.Key)
				}
			}
			return object.NewArray(res)
		},
	}
	builtins["array_values"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "array_values() expects 1 parameter"}
			}
			arg := params.Args[0]
			res := []object.Object{}
			switch a := arg.(type) {
			case *object.Array:
				res = append(res, a.Data.Elements...)
			case *object.Hash:
				for _, k := range a.Data.Keys {
					pair := a.Data.Pairs[k]
					res = append(res, pair.Value)
				}
			}
			return object.NewArray(res)
		},
	}
	builtins["in_array"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "in_array() expects at least 2 parameters"}
			}
			needle := params.Args[0]
			haystack := params.Args[1]
			strict := false
			if len(params.Args) >= 3 {
				strict = isTruthy(params.Args[2])
			}
			compareFn := objectsLooseEqual
			if strict {
				compareFn = objectsEqual
			}
			switch h := haystack.(type) {
			case *object.Array:
				for _, el := range h.Data.Elements {
					if compareFn(needle, el) {
						return object.TRUE
					}
				}
			case *object.Hash:
				for _, pair := range h.Data.Pairs {
					if compareFn(needle, pair.Value) {
						return object.TRUE
					}
				}
			}
			return object.FALSE
		},
	}
	builtins["array_key_exists"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_key_exists() expects 2 parameters"}
			}
			key := normalizeKey(params.Args[0])
			arr := params.Args[1]
			switch a := arr.(type) {
			case *object.Array:
				if k, ok := key.(*object.Integer); ok {
					return nativeBoolToBooleanObject(k.Value >= 0 && k.Value < int64(len(a.Data.Elements)))
				}
			case *object.Hash:
				if hk, ok := key.(object.Hashable); ok {
					_, ok := a.Data.Pairs[hk.HashKey()]
					return nativeBoolToBooleanObject(ok)
				}
			case *object.GlobalArray:
				// $GLOBALS is a proxy to the global environment
				if strKey, ok := key.(*object.String); ok {
					varName := strKey.Value
					if !strings.HasPrefix(varName, "$") {
						varName = "$" + varName
					}
					_, exists := a.Env.Get(varName)
					return nativeBoolToBooleanObject(exists)
				}
			}
			return object.FALSE
		},
	}
	builtins["array_merge"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Check if any argument is a Hash (associative array)
			hasHash := false
			for _, arg := range params.Args {
				if _, ok := arg.(*object.Hash); ok {
					hasHash = true
					break
				}
			}
			if !hasHash {
				// All indexed arrays - simple merge
				res := object.NewArray([]object.Object{})
				for _, arg := range params.Args {
					if a, ok := arg.(*object.Array); ok {
						res.Data.Elements = append(res.Data.Elements, a.Data.Elements...)
					}
				}
				return res
			}
			// Has at least one Hash - merge preserving string keys
			eval := params.Context.(*Evaluator)
			res := object.NewHash()
			nextIdx := 0
			for _, arg := range params.Args {
				switch a := arg.(type) {
				case *object.Array:
					for _, el := range a.Data.Elements {
						eval.setHashValue(res, strconv.Itoa(nextIdx), el)
						nextIdx++
					}
				case *object.Hash:
					for _, hk := range a.Data.Keys {
						pair := a.Data.Pairs[hk]
						if _, isInt := pair.Key.(*object.Integer); isInt {
							// Integer keys get renumbered
							eval.setHashValue(res, strconv.Itoa(nextIdx), pair.Value)
							nextIdx++
						} else {
							// String keys are preserved (later overwrites earlier)
							eval.setHashValue(res, eval.objectToString(pair.Key, params.Env, params.Writer), pair.Value)
						}
					}
				}
			}
			return res
		},
	}
	builtins["array_map"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_map() expects at least 2 parameters"}
			}
			callback := params.Args[0]
			eval := params.Context.(*Evaluator)

			// Handle null callback (identity)
			if callback == object.NULL {
				// With null callback and single array, return the array as-is
				return params.Args[1]
			}

			// Multi-array mode: array_map($callback, $arr1, $arr2, ...)
			// Zip corresponding elements and pass as separate args to callback
			if len(params.Args) > 2 {
				// Collect all arrays as slices of elements
				arrays := make([][]object.Object, len(params.Args)-1)
				maxLen := 0
				for i := 1; i < len(params.Args); i++ {
					switch a := params.Args[i].(type) {
					case *object.Array:
						arrays[i-1] = a.Data.Elements
					case *object.Hash:
						elems := make([]object.Object, 0, len(a.Data.Keys))
						for _, hk := range a.Data.Keys {
							elems = append(elems, a.Data.Pairs[hk].Value)
						}
						arrays[i-1] = elems
					default:
						arrays[i-1] = []object.Object{}
					}
					if len(arrays[i-1]) > maxLen {
						maxLen = len(arrays[i-1])
					}
				}
				res := make([]object.Object, maxLen)
				for i := 0; i < maxLen; i++ {
					callArgs := make([]object.Object, len(arrays))
					for j := range arrays {
						if i < len(arrays[j]) {
							callArgs[j] = arrays[j][i]
						} else {
							callArgs[j] = object.NULL
						}
					}
					item := eval.applyFunction(nil, callback, callArgs, params.Env, params.Writer)
					if isError(item) {
						return item
					}
					res[i] = item
				}
				return object.NewArray(res)
			}

			// Single-array mode (original behavior)
			switch arg := params.Args[1].(type) {
			case *object.Array:
				res := []object.Object{}
				for _, el := range arg.Data.Elements {
					item := eval.applyFunction(nil, callback, []object.Object{el}, params.Env, params.Writer)
					if isError(item) {
						return item
					}
					res = append(res, item)
				}
				return object.NewArray(res)
			case *object.Hash:
				res := object.NewHash()
				for _, hk := range arg.Data.Keys {
					pair := arg.Data.Pairs[hk]
					item := eval.applyFunction(nil, callback, []object.Object{pair.Value}, params.Env, params.Writer)
					if isError(item) {
						return item
					}
					eval.setHashValue(res, pair.Key.ToPHPString(), item)
				}
				return res
			default:
				return object.NULL
			}
		},
	}

	builtins["array_merge_recursive"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NewArray(nil)
			}
			eval := params.Context.(*Evaluator)

			// Start with the first argument as a deep copy
			res := object.NewHash()

			for _, arg := range params.Args {
				switch a := arg.(type) {
				case *object.Array:
					for _, el := range a.Data.Elements {
						// Find next integer key
						nextIdx := len(res.Data.Keys)
						eval.setHashValue(res, strconv.Itoa(nextIdx), el)
					}
				case *object.Hash:
					for _, hk := range a.Data.Keys {
						pair := a.Data.Pairs[hk]
						keyStr := eval.objectToString(pair.Key, params.Env, params.Writer)

						// Check if key already exists in result
						existing, exists := eval.getHashValue(res, keyStr)
						if exists {
							// Merge: wrap both values in an array if not already
							var arr *object.Array
							if existArr, ok := existing.(*object.Array); ok {
								arr = existArr
							} else {
								arr = object.NewArray([]object.Object{existing})
							}
							arr.Data.Elements = append(arr.Data.Elements, pair.Value)
							eval.setHashValue(res, keyStr, arr)
						} else {
							eval.setHashValue(res, keyStr, pair.Value)
						}
					}
				}
			}
			return res
		},
	}

	builtins["array_replace"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			res := object.NewHash()

			for _, arg := range params.Args {
				if h, ok := arg.(*object.Hash); ok {
					for _, k := range h.Data.Keys {
						pair := h.Data.Pairs[k]
						eval.setHashValue(res, pair.Key.ToPHPString(), pair.Value)
					}
				} else if a, ok := arg.(*object.Array); ok {
					for i, el := range a.Data.Elements {
						eval.setHashValue(res, strconv.Itoa(i), el)
					}
				}
			}
			return res
		},
	}

	builtins["array_replace_recursive"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Simplified to array_replace for now
			return builtins["array_replace"].Fn(params)
		},
	}

	builtins["array_filter"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "array_filter() expects at least 1 parameter"}
			}
			var callback object.Object
			if len(params.Args) >= 2 {
				callback = params.Args[1]
			}
			// Mode: 0=default (pass value), 1=ARRAY_FILTER_USE_BOTH, 2=ARRAY_FILTER_USE_KEY
			mode := 0
			if len(params.Args) >= 3 {
				if m, ok := params.Args[2].(*object.Integer); ok {
					mode = int(m.Value)
				}
			}
			eval := params.Context.(*Evaluator)

			switch a := params.Args[0].(type) {
			case *object.Array:
				res := object.NewHash()
				for i, el := range a.Data.Elements {
					keep := false
					if callback != nil && callback != object.NULL {
						var callArgs []object.Object
						switch mode {
						case 2: // ARRAY_FILTER_USE_KEY
							callArgs = []object.Object{&object.Integer{Value: int64(i)}}
						case 1: // ARRAY_FILTER_USE_BOTH
							callArgs = []object.Object{el, &object.Integer{Value: int64(i)}}
						default:
							callArgs = []object.Object{el}
						}
						result := eval.applyFunction(nil, callback, callArgs, params.Env, params.Writer)
						if isError(result) {
							return result
						}
						keep = isTruthy(result)
					} else {
						keep = isTruthy(el)
					}
					if keep {
						k := &object.Integer{Value: int64(i)}
						res.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: el}
						res.Data.Keys = append(res.Data.Keys, k.HashKey())
					}
				}
				return res
			case *object.Hash:
				res := object.NewHash()
				for _, hk := range a.Data.Keys {
					pair := a.Data.Pairs[hk]
					if callback != nil && callback != object.NULL {
						var callArgs []object.Object
						switch mode {
						case 2: // ARRAY_FILTER_USE_KEY
							callArgs = []object.Object{pair.Key}
						case 1: // ARRAY_FILTER_USE_BOTH
							callArgs = []object.Object{pair.Value, pair.Key}
						default:
							callArgs = []object.Object{pair.Value}
						}
						keep := eval.applyFunction(nil, callback, callArgs, params.Env, params.Writer)
						if isError(keep) {
							return keep
						}
						if isTruthy(keep) {
							eval.setHashValue(res, eval.objectToString(pair.Key, params.Env, params.Writer), pair.Value)
						}
					} else {
						if isTruthy(pair.Value) {
							eval.setHashValue(res, eval.objectToString(pair.Key, params.Env, params.Writer), pair.Value)
						}
					}
				}
				return res
			default:
				return object.NULL
			}
		},
	}
	builtins["array_column"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_column() expects at least 2 parameters"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			columnKey := eval.objectToString(params.Args[1], params.Env, params.Writer)
			res := []object.Object{}
			for _, el := range arr.Data.Elements {
				if hash, ok := el.(*object.Hash); ok {
					for _, k := range hash.Data.Keys {
						pair := hash.Data.Pairs[k]
						if pair.Key.ToPHPString() == columnKey {
							res = append(res, pair.Value)
						}
					}
				}
			}
			return object.NewArray(res)
		},
	}
	builtins["array_fill"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "array_fill() expects 3 parameters"}
			}
			startIndex := int(toInt64(params.Args[0]))
			count := int(toInt64(params.Args[1]))
			val := params.Args[2]
			if count < 0 {
				return &object.Error{Message: "array_fill(): count must be non-negative"}
			}
			// When starting from 0, return a simple indexed array
			if startIndex == 0 {
				elements := make([]object.Object, count)
				for i := 0; i < count; i++ {
					elements[i] = val
				}
				return object.NewArray(elements)
			}
			// Otherwise return a hash with explicit integer keys
			res := object.NewHash()
			for i := 0; i < count; i++ {
				k := &object.Integer{Value: int64(startIndex + i)}
				res.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: val}
				res.Data.Keys = append(res.Data.Keys, k.HashKey())
			}
			return res
		},
	}
	builtins["array_combine"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_combine() expects 2 parameters"}
			}
			// Extract key elements from Array or Hash
			var keyElements []object.Object
			switch k := params.Args[0].(type) {
			case *object.Array:
				keyElements = k.Data.Elements
			case *object.Hash:
				for _, hk := range k.Data.Keys {
					keyElements = append(keyElements, k.Data.Pairs[hk].Value)
				}
			default:
				return object.FALSE
			}
			// Extract value elements from Array or Hash
			var valElements []object.Object
			switch v := params.Args[1].(type) {
			case *object.Array:
				valElements = v.Data.Elements
			case *object.Hash:
				for _, hk := range v.Data.Keys {
					valElements = append(valElements, v.Data.Pairs[hk].Value)
				}
			default:
				return object.FALSE
			}
			if len(keyElements) != len(valElements) {
				return object.FALSE
			}
			res := object.NewHash()
			for i := 0; i < len(keyElements); i++ {
				k := keyElements[i]
				v := valElements[i]
				if hk, ok := k.(object.Hashable); ok {
					res.Data.Pairs[hk.HashKey()] = object.HashPair{Key: k, Value: v}
					res.Data.Keys = append(res.Data.Keys, hk.HashKey())
				}
			}
			return res
		},
	}

	builtins["array_shift"] = &object.Builtin{
		ReferenceArgs: []bool{true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "array_shift() expects 1 parameter"}
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch a := arg.(type) {
			case *object.Array:
				if len(a.Data.Elements) == 0 {
					return object.NULL
				}
				first := a.Data.Elements[0]
				// Create a new ArrayData to avoid CoW violation when two variables
				// share the same Data pointer (e.g. $this->b = $this->a; array_shift($this->b))
				newElems := make([]object.Object, len(a.Data.Elements)-1)
				copy(newElems, a.Data.Elements[1:])
				a.Data = &object.ArrayData{Elements: newElems}
				return first
			case *object.Hash:
				if len(a.Data.Keys) == 0 {
					return object.NULL
				}
				firstKey := a.Data.Keys[0]
				firstPair := a.Data.Pairs[firstKey]
				first := firstPair.Value
				// Remove first element
				a.Data.Keys = a.Data.Keys[1:]
				delete(a.Data.Pairs, firstKey)
				// Re-index: PHP re-numbers integer keys from 0
				newKeys := make([]object.HashKey, 0, len(a.Data.Keys))
				newPairs := make(map[object.HashKey]object.HashPair, len(a.Data.Keys))
				idx := int64(0)
				for _, k := range a.Data.Keys {
					pair := a.Data.Pairs[k]
					numKey := &object.Integer{Value: idx}
					newHK := numKey.HashKey()
					newKeys = append(newKeys, newHK)
					newPairs[newHK] = object.HashPair{Key: numKey, Value: pair.Value}
					idx++
				}
				a.Data.Keys = newKeys
				a.Data.Pairs = newPairs
				return first
			default:
				return object.NULL
			}
		},
	}
	builtins["array_unshift"] = &object.Builtin{
		ReferenceArgs: []bool{true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_unshift() expects at least 2 parameters"}
			}
			arg := params.Args[0]
			if ref, ok := arg.(*object.Reference); ok {
				arg = ref.Value.Value
			}
			switch a := arg.(type) {
			case *object.Array:
				a.Data.Elements = append(params.Args[1:], a.Data.Elements...)
				return &object.Integer{Value: int64(len(a.Data.Elements))}
			case *object.Hash:
				// PHP behavior: prepend values with integer keys 0, 1, ...
				// existing string keys are preserved, existing integer keys are renumbered
				newHash := object.NewHash()
				// First, add the new values with integer keys
				idx := 0
				for _, val := range params.Args[1:] {
					k := &object.Integer{Value: int64(idx)}
					newHash.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: val}
					newHash.Data.Keys = append(newHash.Data.Keys, k.HashKey())
					idx++
				}
				// Then, add existing entries: renumber integer keys, preserve string keys
				for _, hk := range a.Data.Keys {
					pair := a.Data.Pairs[hk]
					if _, isInt := pair.Key.(*object.Integer); isInt {
						k := &object.Integer{Value: int64(idx)}
						newHash.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: pair.Value}
						newHash.Data.Keys = append(newHash.Data.Keys, k.HashKey())
						idx++
					} else {
						newHash.Data.Pairs[hk] = pair
						newHash.Data.Keys = append(newHash.Data.Keys, hk)
					}
				}
				a.Data = newHash.Data
				return &object.Integer{Value: int64(len(a.Data.Keys))}
			default:
				return object.NULL
			}
		},
	}
	builtins["array_sum"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			var elements []object.Object
			switch a := params.Args[0].(type) {
			case *object.Array:
				elements = a.Data.Elements
			case *object.Hash:
				for _, k := range a.Data.Keys {
					elements = append(elements, a.Data.Pairs[k].Value)
				}
			default:
				return &object.Integer{Value: 0}
			}
			var sumFloat float64 = 0
			var sumInt int64 = 0
			isFloat := false
			for _, el := range elements {
				if f, ok := el.(*object.Float); ok {
					sumFloat += f.Value
					isFloat = true
				} else if i, ok := el.(*object.Integer); ok {
					sumInt += i.Value
					sumFloat += float64(i.Value)
				}
			}
			if isFloat {
				return &object.Float{Value: sumFloat}
			}
			return &object.Integer{Value: sumInt}
		},
	}
	builtins["array_product"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 1}
			}
			var elements []object.Object
			switch a := params.Args[0].(type) {
			case *object.Array:
				elements = a.Data.Elements
			case *object.Hash:
				for _, k := range a.Data.Keys {
					elements = append(elements, a.Data.Pairs[k].Value)
				}
			default:
				return &object.Integer{Value: 1}
			}
			if len(elements) == 0 {
				return &object.Integer{Value: 0}
			}
			var prodFloat float64 = 1
			var prodInt int64 = 1
			isFloat := false
			for _, el := range elements {
				if f, ok := el.(*object.Float); ok {
					prodFloat *= f.Value
					isFloat = true
				} else if i, ok := el.(*object.Integer); ok {
					prodInt *= i.Value
					prodFloat *= float64(i.Value)
				}
			}
			if isFloat {
				return &object.Float{Value: prodFloat}
			}
			return &object.Integer{Value: prodInt}
		},
	}
	builtins["array_flip"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "array_flip() expects 1 parameter"}
			}
			res := object.NewHash()
			switch a := params.Args[0].(type) {
			case *object.Array:
				for i, el := range a.Data.Elements {
					if hk, ok := el.(object.Hashable); ok {
						res.Data.Pairs[hk.HashKey()] = object.HashPair{Key: el, Value: &object.Integer{Value: int64(i)}}
						res.Data.Keys = append(res.Data.Keys, hk.HashKey())
					}
				}
			case *object.Hash:
				for _, k := range a.Data.Keys {
					pair := a.Data.Pairs[k]
					if hk, ok := pair.Value.(object.Hashable); ok {
						res.Data.Pairs[hk.HashKey()] = object.HashPair{Key: pair.Value, Value: pair.Key}
						res.Data.Keys = append(res.Data.Keys, hk.HashKey())
					}
				}
			}
			return res
		},
	}
	builtins["array_change_key_case"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "array_change_key_case() expects at least 1 parameter"}
			}
			hash, ok := params.Args[0].(*object.Hash)
			if !ok {
				return object.NULL
			}
			toUpper := false
			if len(params.Args) >= 2 {
				toUpper = isTruthy(params.Args[1])
			}
			res := object.NewHash()
			for _, k := range hash.Data.Keys {
				pair := hash.Data.Pairs[k]
				keyStr := pair.Key.ToPHPString()
				newKey := keyStr
				if toUpper {
					newKey = strings.ToUpper(keyStr)
				} else {
					newKey = strings.ToLower(keyStr)
				}
				keyObj := &object.String{Value: newKey}
				res.Data.Pairs[keyObj.HashKey()] = object.HashPair{Key: keyObj, Value: pair.Value}
				res.Data.Keys = append(res.Data.Keys, keyObj.HashKey())
			}
			return res
		},
	}
	builtins["array_fill_keys"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_fill_keys() expects 2 parameters"}
			}
			keys, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}
			val := params.Args[1]
			res := object.NewHash()
			for _, k := range keys.Data.Elements {
				if hk, ok := k.(object.Hashable); ok {
					res.Data.Pairs[hk.HashKey()] = object.HashPair{Key: k, Value: val}
					res.Data.Keys = append(res.Data.Keys, hk.HashKey())
				}
			}
			return res
		},
	}
	builtins["array_count_values"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "array_count_values() expects 1 parameter"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}
			counts := make(map[string]int64)
			order := []string{}
			for _, el := range arr.Data.Elements {
				val := el.ToPHPString()
				if _, ok := counts[val]; !ok {
					order = append(order, val)
				}
				counts[val]++
			}
			res := object.NewHash()
			for _, val := range order {
				k := &object.String{Value: val}
				v := &object.Integer{Value: counts[val]}
				res.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: v}
				res.Data.Keys = append(res.Data.Keys, k.HashKey())
			}
			return res
		},
	}
	builtins["ksort"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "ksort() expects 1 parameter"}
			}
			hash, ok := params.Args[0].(*object.Hash)
			if !ok {
				return object.FALSE
			}
			sort.Slice(hash.Data.Keys, func(i, j int) bool {
				ki := hash.Data.Pairs[hash.Data.Keys[i]].Key
				kj := hash.Data.Pairs[hash.Data.Keys[j]].Key
				return compareObjects(ki, kj) < 0
			})
			return object.TRUE
		},
	}
	builtins["krsort"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "krsort() expects 1 parameter"}
			}
			hash, ok := params.Args[0].(*object.Hash)
			if !ok {
				return object.FALSE
			}
			sort.Slice(hash.Data.Keys, func(i, j int) bool {
				ki := hash.Data.Pairs[hash.Data.Keys[i]].Key
				kj := hash.Data.Pairs[hash.Data.Keys[j]].Key
				return compareObjects(ki, kj) > 0
			})
			return object.TRUE
		},
	}
	builtins["asort"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "asort() expects 1 parameter"}
			}
			switch a := params.Args[0].(type) {
			case *object.Hash:
				sort.Slice(a.Data.Keys, func(i, j int) bool {
					vi := a.Data.Pairs[a.Data.Keys[i]].Value
					vj := a.Data.Pairs[a.Data.Keys[j]].Value
					return compareObjects(vi, vj) < 0
				})
				return object.TRUE
			case *object.Array:
				// PHP asort on indexed arrays: sort by value, maintain key association
				// We need to sort while keeping track of original indices
				type indexedVal struct {
					idx int
					val object.Object
				}
				items := make([]indexedVal, len(a.Data.Elements))
				for i, el := range a.Data.Elements {
					items[i] = indexedVal{idx: i, val: el}
				}
				sort.SliceStable(items, func(i, j int) bool {
					return compareObjects(items[i].val, items[j].val) < 0
				})
				// Rebuild the array elements in sorted order
				for i, item := range items {
					a.Data.Elements[i] = item.val
					_ = item.idx // key association maintained implicitly for indexed arrays
				}
				return object.TRUE
			default:
				return object.FALSE
			}
		},
	}
	builtins["arsort"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "arsort() expects 1 parameter"}
			}
			switch a := params.Args[0].(type) {
			case *object.Hash:
				sort.Slice(a.Data.Keys, func(i, j int) bool {
					vi := a.Data.Pairs[a.Data.Keys[i]].Value
					vj := a.Data.Pairs[a.Data.Keys[j]].Value
					return compareObjects(vi, vj) > 0
				})
				return object.TRUE
			case *object.Array:
				sort.SliceStable(a.Data.Elements, func(i, j int) bool {
					return compareObjects(a.Data.Elements[i], a.Data.Elements[j]) > 0
				})
				return object.TRUE
			default:
				return object.FALSE
			}
		},
	}
	builtins["array_pad"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "array_pad() expects 3 parameters"}
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}
			size := int(toInt64(params.Args[1]))
			val := params.Args[2]

			absSize := size
			if absSize < 0 {
				absSize = -size
			}

			if absSize <= len(arr.Data.Elements) {
				res := make([]object.Object, len(arr.Data.Elements))
				copy(res, arr.Data.Elements)
				return object.NewArray(res)
			}

			padding := make([]object.Object, absSize-len(arr.Data.Elements))
			for i := range padding {
				padding[i] = val
			}

			resElements := append(arr.Data.Elements, padding...)
			if size < 0 {
				resElements = append(padding, arr.Data.Elements...)
			}
			return object.NewArray(resElements)
		},
	}

	builtins["array_diff"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_diff() expects at least 2 parameters"}
			}
			arr1, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}

			res := object.NewHash()
			for idx, el1 := range arr1.Data.Elements {
				found := false
				for i := 1; i < len(params.Args); i++ {
					if arr, ok := params.Args[i].(*object.Array); ok {
						for _, el2 := range arr.Data.Elements {
							if objectsEqual(el1, el2) {
								found = true
								break
							}
						}
					}
					if found {
						break
					}
				}
				if !found {
					k := &object.Integer{Value: int64(idx)}
					res.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: el1}
					res.Data.Keys = append(res.Data.Keys, k.HashKey())
				}
			}
			return res
		},
	}

	builtins["array_diff_assoc"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_diff_assoc() expects at least 2 parameters"}
			}
			arr1, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}

			res := []object.Object{}
			for i, el1 := range arr1.Data.Elements {
				found := false
				for j := 1; j < len(params.Args); j++ {
					if arr, ok := params.Args[j].(*object.Array); ok {
						if i < len(arr.Data.Elements) && objectsEqual(el1, arr.Data.Elements[i]) {
							found = true
							break
						}
					}
				}
				if !found {
					res = append(res, el1)
				}
			}
			return object.NewArray(res)
		},
	}

	builtins["array_diff_key"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_diff_key() expects at least 2 parameters"}
			}

			// First arg can be Hash or Array
			var firstKeys []object.HashKey
			var firstHash *object.Hash

			switch a := params.Args[0].(type) {
			case *object.Hash:
				firstHash = a
				firstKeys = a.Data.Keys
			case *object.Array:
				// Convert array to hash for uniform processing
				firstHash = object.NewHash()
				for i, el := range a.Data.Elements {
					key := &object.Integer{Value: int64(i)}
					hKey := key.HashKey()
					firstHash.Data.Keys = append(firstHash.Data.Keys, hKey)
					firstHash.Data.Pairs[hKey] = object.HashPair{Key: key, Value: el}
				}
				firstKeys = firstHash.Data.Keys
			default:
				return object.NULL
			}

			// Collect all keys from the other arrays
			excludeKeys := make(map[object.HashKey]bool)
			for j := 1; j < len(params.Args); j++ {
				switch a := params.Args[j].(type) {
				case *object.Hash:
					for _, k := range a.Data.Keys {
						excludeKeys[k] = true
					}
				case *object.Array:
					for i := range a.Data.Elements {
						key := &object.Integer{Value: int64(i)}
						excludeKeys[key.HashKey()] = true
					}
				}
			}

			// Build result with keys from first array that are NOT in any other array
			res := object.NewHash()
			for _, hKey := range firstKeys {
				if !excludeKeys[hKey] {
					pair := firstHash.Data.Pairs[hKey]
					res.Data.Keys = append(res.Data.Keys, hKey)
					res.Data.Pairs[hKey] = pair
				}
			}
			return res
		},
	}

	builtins["array_intersect"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_intersect() expects at least 2 parameters"}
			}
			arr1, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}

			res := object.NewHash()
			for idx, el1 := range arr1.Data.Elements {
				allFound := true
				for i := 1; i < len(params.Args); i++ {
					if arr, ok := params.Args[i].(*object.Array); ok {
						foundInThis := false
						for _, el2 := range arr.Data.Elements {
							if objectsEqual(el1, el2) {
								foundInThis = true
								break
							}
						}
						if !foundInThis {
							allFound = false
							break
						}
					}
				}
				if allFound {
					k := &object.Integer{Value: int64(idx)}
					res.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: el1}
					res.Data.Keys = append(res.Data.Keys, k.HashKey())
				}
			}
			return res
		},
	}

	builtins["array_intersect_assoc"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_intersect_assoc() expects at least 2 parameters"}
			}
			arr1, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}

			res := []object.Object{}
			for i, el1 := range arr1.Data.Elements {
				allFound := true
				for j := 1; j < len(params.Args); j++ {
					if arr, ok := params.Args[j].(*object.Array); ok {
						if i >= len(arr.Data.Elements) || !objectsEqual(el1, arr.Data.Elements[i]) {
							allFound = false
							break
						}
					}
				}
				if allFound {
					res = append(res, el1)
				}
			}
			return object.NewArray(res)
		},
	}

	builtins["array_intersect_key"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "array_intersect_key() expects at least 2 parameters"}
			}

			// Extract keys from an argument into a string set
			getKeys := func(arg object.Object) map[string]bool {
				keys := make(map[string]bool)
				switch a := arg.(type) {
				case *object.Hash:
					for _, hk := range a.Data.Keys {
						pair := a.Data.Pairs[hk]
						keys[pair.Key.ToPHPString()] = true
					}
				case *object.Array:
					for i := range a.Data.Elements {
						keys[fmt.Sprintf("%d", i)] = true
					}
				}
				return keys
			}

			// Build key sets for all comparison arrays
			compareSets := make([]map[string]bool, 0, len(params.Args)-1)
			for i := 1; i < len(params.Args); i++ {
				compareSets = append(compareSets, getKeys(params.Args[i]))
			}

			res := object.NewHash()

			switch arr1 := params.Args[0].(type) {
			case *object.Hash:
				for _, hk := range arr1.Data.Keys {
					pair := arr1.Data.Pairs[hk]
					keyStr := pair.Key.ToPHPString()
					allFound := true
					for _, cSet := range compareSets {
						if !cSet[keyStr] {
							allFound = false
							break
						}
					}
					if allFound {
						res.Data.Pairs[hk] = pair
						res.Data.Keys = append(res.Data.Keys, hk)
					}
				}
			case *object.Array:
				for i, el := range arr1.Data.Elements {
					keyStr := fmt.Sprintf("%d", i)
					allFound := true
					for _, cSet := range compareSets {
						if !cSet[keyStr] {
							allFound = false
							break
						}
					}
					if allFound {
						k := &object.Integer{Value: int64(i)}
						res.Data.Pairs[k.HashKey()] = object.HashPair{Key: k, Value: el}
						res.Data.Keys = append(res.Data.Keys, k.HashKey())
					}
				}
			default:
				return object.NULL
			}

			return res
		},
	}

	builtins["array_rand"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.NULL
			}
			num := 1
			if len(params.Args) >= 2 {
				num = int(toInt64(params.Args[1]))
			}

			if num <= 0 || num > len(arr.Data.Elements) {
				return object.NULL
			}

			indices := rand.Perm(len(arr.Data.Elements))[:num]
			if num == 1 {
				return &object.Integer{Value: int64(indices[0])}
			}

			res := make([]object.Object, num)
			for i, idx := range indices {
				res[i] = &object.Integer{Value: int64(idx)}
			}
			return object.NewArray(res)
		},
	}

	builtins["array_walk"] = &object.Builtin{
		ReferenceArgs: []bool{true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			// Dereference if passed by reference
			arrObj := params.Args[0]
			if ref, ok := arrObj.(*object.Reference); ok {
				arrObj = ref.Value.Value
			}
			callback := params.Args[1]
			eval := params.Context.(*Evaluator)

			// Check if callback expects first param by reference
			isByRef := false
			if fn, ok := callback.(*object.Function); ok && len(fn.Parameters) > 0 {
				isByRef = fn.Parameters[0].IsReference
			}

			switch arr := arrObj.(type) {
			case *object.Array:
				for i, el := range arr.Data.Elements {
					if isByRef {
						ref := &object.Reference{Value: &object.Cell{Value: el}}
						eval.applyFunction(nil, callback, []object.Object{ref, &object.Integer{Value: int64(i)}}, params.Env, params.Writer)
						arr.Data.Elements[i] = ref.Value.Value
					} else {
						eval.applyFunction(nil, callback, []object.Object{el, &object.Integer{Value: int64(i)}}, params.Env, params.Writer)
					}
				}
			case *object.Hash:
				for _, hk := range arr.Data.Keys {
					pair := arr.Data.Pairs[hk]
					if isByRef {
						ref := &object.Reference{Value: &object.Cell{Value: pair.Value}}
						eval.applyFunction(nil, callback, []object.Object{ref, pair.Key}, params.Env, params.Writer)
						arr.Data.Pairs[hk] = object.HashPair{Key: pair.Key, Value: ref.Value.Value}
					} else {
						eval.applyFunction(nil, callback, []object.Object{pair.Value, pair.Key}, params.Env, params.Writer)
					}
				}
			default:
				return object.FALSE
			}
			return object.TRUE
		},
	}

	builtins["array_reduce"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.NULL
			}
			callback := params.Args[1]
			var initial object.Object = object.NULL
			if len(params.Args) >= 3 {
				initial = params.Args[2]
			}

			eval := params.Context.(*Evaluator)
			res := initial

			switch a := params.Args[0].(type) {
			case *object.Array:
				for _, el := range a.Data.Elements {
					res = eval.applyFunction(nil, callback, []object.Object{res, el}, params.Env, params.Writer)
				}
			case *object.Hash:
				// Iterate hash values in insertion order
				for _, hk := range a.Data.Keys {
					el := a.Data.Pairs[hk].Value
					res = eval.applyFunction(nil, callback, []object.Object{res, el}, params.Env, params.Writer)
				}
			default:
				return object.NULL
			}
			return res
		},
	}
	builtins["array_splice"] = &object.Builtin{
		ReferenceArgs: []bool{true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.NULL
			}
			// Unwrap reference to get the underlying array
			arg0 := params.Args[0]
			ref, isRef := arg0.(*object.Reference)
			if isRef {
				arg0 = ref.Value.Value
			}

			switch arr := arg0.(type) {
			case *object.Array:
				offset := int(toInt64(params.Args[1]))
				length := len(arr.Data.Elements)
				if len(params.Args) >= 3 {
					length = int(toInt64(params.Args[2]))
				}

				start := offset
				if start < 0 {
					start = len(arr.Data.Elements) + start
					if start < 0 {
						start = 0
					}
				}
				if start > len(arr.Data.Elements) {
					start = len(arr.Data.Elements)
				}

				end := start + length
				if length < 0 {
					end = len(arr.Data.Elements) + length
				}
				if end < start {
					end = start
				}
				if end > len(arr.Data.Elements) {
					end = len(arr.Data.Elements)
				}

				removed := make([]object.Object, end-start)
				copy(removed, arr.Data.Elements[start:end])

				replacement := []object.Object{}
				if len(params.Args) >= 4 {
					repl := params.Args[3]
					if ra, ok := repl.(*object.Array); ok {
						replacement = ra.Data.Elements
					} else if rh, ok := repl.(*object.Hash); ok {
						for _, k := range rh.Data.Keys {
							replacement = append(replacement, rh.Data.Pairs[k].Value)
						}
					} else {
						replacement = []object.Object{repl}
					}
				}

				newElements := append(arr.Data.Elements[:start], append(replacement, arr.Data.Elements[end:]...)...)
				arr.Data.Elements = newElements
				return object.NewArray(removed)

			case *object.Hash:
				// PHP array_splice works on hash arrays too.
				// Convert hash to ordered slice, splice, then write back.
				keys := arr.Data.Keys
				n := len(keys)

				offset := int(toInt64(params.Args[1]))
				length := n
				if len(params.Args) >= 3 {
					length = int(toInt64(params.Args[2]))
				}

				start := offset
				if start < 0 {
					start = n + start
					if start < 0 {
						start = 0
					}
				}
				if start > n {
					start = n
				}

				end := start + length
				if length < 0 {
					end = n + length
				}
				if end < start {
					end = start
				}
				if end > n {
					end = n
				}

				// Build removed slice
				removedPairs := make([]object.HashPair, end-start)
				copy(removedPairs, func() []object.HashPair {
					sl := make([]object.HashPair, 0, end-start)
					for _, k := range keys[start:end] {
						sl = append(sl, arr.Data.Pairs[k])
					}
					return sl
				}())
				removedObjs := make([]object.Object, len(removedPairs))
				for i, p := range removedPairs {
					removedObjs[i] = p.Value
				}

				// Build replacement pairs
				var replPairs []object.HashPair
				if len(params.Args) >= 4 {
					repl := params.Args[3]
					switch rv := repl.(type) {
					case *object.Array:
						for i, el := range rv.Data.Elements {
							k := &object.Integer{Value: int64(i)}
							replPairs = append(replPairs, object.HashPair{Key: k, Value: el})
						}
					case *object.Hash:
						for _, k := range rv.Data.Keys {
							replPairs = append(replPairs, rv.Data.Pairs[k])
						}
					default:
						k := &object.Integer{Value: 0}
						replPairs = append(replPairs, object.HashPair{Key: k, Value: repl})
					}
				}

				// Rebuild the hash in-place
				// Keep before-start, insert replacements, keep after-end
				beforeKeys := keys[:start]
				afterKeys := keys[end:]

				newPairs := make(map[object.HashKey]object.HashPair)
				newKeys := []object.HashKey{}

				for _, k := range beforeKeys {
					newPairs[k] = arr.Data.Pairs[k]
					newKeys = append(newKeys, k)
				}
				for i, rp := range replPairs {
					// Use sequential integer keys for inserted elements
					intKey := &object.Integer{Value: int64(start + i)}
					hk := intKey.HashKey()
					newPairs[hk] = object.HashPair{Key: intKey, Value: rp.Value}
					newKeys = append(newKeys, hk)
				}
				for _, k := range afterKeys {
					newPairs[k] = arr.Data.Pairs[k]
					newKeys = append(newKeys, k)
				}

				arr.Data.Pairs = newPairs
				arr.Data.Keys = newKeys

				return object.NewArray(removedObjs)

			default:
				return object.NULL
			}
		},
	}

	builtins["array_walk_recursive"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			arr, ok := params.Args[0].(*object.Array)
			if !ok {
				return object.FALSE
			}
			callback := params.Args[1]
			eval := params.Context.(*Evaluator)

			var walk func(elements []object.Object)
			walk = func(elements []object.Object) {
				for i, el := range elements {
					if child, ok := el.(*object.Array); ok {
						walk(child.Data.Elements)
					} else {
						eval.applyFunction(nil, callback, []object.Object{el, &object.Integer{Value: int64(i)}}, params.Env, params.Writer)
					}
				}
			}
			walk(arr.Data.Elements)
			return object.TRUE
		},
	}

	builtins["each"] = &object.Builtin{
		ReferenceArgs: []bool{true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			ref, ok := params.Args[0].(*object.Reference)
			if !ok {
				return object.FALSE
			}

			val := ref.Value.Value
			if arr, ok := val.(*object.Array); ok {
				if arr.Pointer >= len(arr.Data.Elements) {
					return object.FALSE
				}
				key := int64(arr.Pointer)
				value := arr.Data.Elements[arr.Pointer]
				arr.Pointer++

				res := object.NewHash()
				eval := params.Context.(*Evaluator)
				eval.setHashValue(res, "1", value)
				eval.setHashValue(res, "value", value)
				eval.setHashValue(res, "0", &object.Integer{Value: key})
				eval.setHashValue(res, "key", &object.Integer{Value: key})
				return res
			}

			if hash, ok := val.(*object.Hash); ok {
				if hash.Pointer >= len(hash.Data.Keys) {
					return object.FALSE
				}
				hKey := hash.Data.Keys[hash.Pointer]
				pair := hash.Data.Pairs[hKey]
				hash.Pointer++

				res := object.NewHash()
				eval := params.Context.(*Evaluator)
				eval.setHashValue(res, "1", pair.Value)
				eval.setHashValue(res, "value", pair.Value)
				eval.setHashValue(res, "0", pair.Key)
				eval.setHashValue(res, "key", pair.Key)
				return res
			}

			return object.FALSE
		},
	}

	// compact() - Create an array from variables and their values
	builtins["compact"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			res := object.NewHash()
			eval := params.Context.(*Evaluator)
			for _, arg := range params.Args {
				switch a := arg.(type) {
				case *object.String:
					val, ok := params.Env.Get("$" + a.Value)
					if ok {
						eval.setHashValue(res, a.Value, val)
					}
				case *object.Array:
					for _, el := range a.Data.Elements {
						if s, ok := el.(*object.String); ok {
							val, exists := params.Env.Get("$" + s.Value)
							if exists {
								eval.setHashValue(res, s.Value, val)
							}
						}
					}
				}
			}
			return res
		},
	}

	// extract() - Import variables into the current symbol table from an array
	builtins["extract"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			eval := params.Context.(*Evaluator)
			count := int64(0)
			switch a := params.Args[0].(type) {
			case *object.Hash:
				for _, k := range a.Data.Keys {
					pair := a.Data.Pairs[k]
					keyStr := eval.objectToString(pair.Key, params.Env, params.Writer)
					params.Env.Set("$"+keyStr, pair.Value)
					count++
				}
			}
			return &object.Integer{Value: count}
		},
	}

	// array_key_first() - Gets the first key of an array
	builtins["array_key_first"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			switch a := params.Args[0].(type) {
			case *object.Array:
				if len(a.Data.Elements) == 0 {
					return object.NULL
				}
				return &object.Integer{Value: 0}
			case *object.Hash:
				if len(a.Data.Keys) == 0 {
					return object.NULL
				}
				return a.Data.Pairs[a.Data.Keys[0]].Key
			}
			return object.NULL
		},
	}

	// array_key_last() - Gets the last key of an array
	builtins["array_key_last"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			switch a := params.Args[0].(type) {
			case *object.Array:
				if len(a.Data.Elements) == 0 {
					return object.NULL
				}
				return &object.Integer{Value: int64(len(a.Data.Elements) - 1)}
			case *object.Hash:
				if len(a.Data.Keys) == 0 {
					return object.NULL
				}
				return a.Data.Pairs[a.Data.Keys[len(a.Data.Keys)-1]].Key
			}
			return object.NULL
		},
	}
}
