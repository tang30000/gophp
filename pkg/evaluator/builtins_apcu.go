package evaluator

import (
	"github.com/tang30000/gophp/pkg/apcu"
	"github.com/tang30000/gophp/pkg/object"
)

func registerAPCuBuiltins(builtins map[string]*object.Builtin) {

	// apcu_enabled(): bool — always returns true
	registerBuiltin(builtins, "apcu_enabled", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.TRUE
		},
	})

	// apcu_store(string $key, mixed $var, int $ttl = 0): bool
	registerBuiltin(builtins, "apcu_store", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "apcu_store() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			serialized := phpSerialize(params.Args[1])

			ttl := 0
			if len(params.Args) >= 3 {
				ttl = int(toInt64(params.Args[2]))
			}

			apcu.Global().Store(key, []byte(serialized), ttl)
			return object.TRUE
		},
	})

	// apcu_fetch(string $key, bool &$success = null): mixed
	registerBuiltin(builtins, "apcu_fetch", &object.Builtin{
		ReferenceArgs: []bool{false, true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "apcu_fetch() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)

			data, ok := apcu.Global().Fetch(key)
			if !ok {
				// Set &$success = false
				if len(params.Args) >= 2 {
					if ref, isRef := params.Args[1].(*object.Reference); isRef {
						ref.Value.Value = object.FALSE
					}
				}
				return object.FALSE
			}

			// Unserialize
			u := &phpUnserializer{data: string(data)}
			result := u.unserialize(eval, params.Env)

			// Set &$success = true
			if len(params.Args) >= 2 {
				if ref, isRef := params.Args[1].(*object.Reference); isRef {
					ref.Value.Value = object.TRUE
				}
			}
			return result
		},
	})

	// apcu_add(string $key, mixed $var, int $ttl = 0): bool
	registerBuiltin(builtins, "apcu_add", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "apcu_add() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			serialized := phpSerialize(params.Args[1])

			ttl := 0
			if len(params.Args) >= 3 {
				ttl = int(toInt64(params.Args[2]))
			}

			if apcu.Global().Add(key, []byte(serialized), ttl) {
				return object.TRUE
			}
			return object.FALSE
		},
	})

	// apcu_delete(string $key): bool
	registerBuiltin(builtins, "apcu_delete", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "apcu_delete() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if apcu.Global().Delete(key) {
				return object.TRUE
			}
			return object.FALSE
		},
	})

	// apcu_exists(string $key): bool
	registerBuiltin(builtins, "apcu_exists", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "apcu_exists() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if apcu.Global().Exists(key) {
				return object.TRUE
			}
			return object.FALSE
		},
	})

	// apcu_clear_cache(): bool
	registerBuiltin(builtins, "apcu_clear_cache", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			apcu.Global().Clear()
			return object.TRUE
		},
	})

	// apcu_inc(string $key, int $step = 1, bool &$success = null): int|false
	registerBuiltin(builtins, "apcu_inc", &object.Builtin{
		ReferenceArgs: []bool{false, false, true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "apcu_inc() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)

			step := int64(1)
			if len(params.Args) >= 2 {
				step = toInt64(params.Args[1])
			}

			newVal, ok := apcu.Global().Inc(key, step)

			// Set &$success
			if len(params.Args) >= 3 {
				if ref, isRef := params.Args[2].(*object.Reference); isRef {
					ref.Value.Value = nativeBoolToBooleanObject(ok)
				}
			}

			if !ok {
				return object.FALSE
			}
			return &object.Integer{Value: newVal}
		},
	})

	// apcu_dec(string $key, int $step = 1, bool &$success = null): int|false
	registerBuiltin(builtins, "apcu_dec", &object.Builtin{
		ReferenceArgs: []bool{false, false, true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "apcu_dec() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)

			step := int64(1)
			if len(params.Args) >= 2 {
				step = toInt64(params.Args[1])
			}

			newVal, ok := apcu.Global().Dec(key, step)

			// Set &$success
			if len(params.Args) >= 3 {
				if ref, isRef := params.Args[2].(*object.Reference); isRef {
					ref.Value.Value = nativeBoolToBooleanObject(ok)
				}
			}

			if !ok {
				return object.FALSE
			}
			return &object.Integer{Value: newVal}
		},
	})

	// apcu_cas(string $key, int $old, int $new): bool
	registerBuiltin(builtins, "apcu_cas", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "apcu_cas() expects 3 parameters"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			oldVal := toInt64(params.Args[1])
			newVal := toInt64(params.Args[2])

			if apcu.Global().Cas(key, oldVal, newVal) {
				return object.TRUE
			}
			return object.FALSE
		},
	})

	// apcu_entry(string $key, callable $callback, int $ttl = 0): mixed
	registerBuiltin(builtins, "apcu_entry", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "apcu_entry() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			key := eval.objectToString(params.Args[0], params.Env, params.Writer)
			callback := params.Args[1]

			ttl := 0
			if len(params.Args) >= 3 {
				ttl = int(toInt64(params.Args[2]))
			}

			resultData := apcu.Global().Entry(key, func() []byte {
				// Call the PHP callback with the key as argument
				result := eval.applyFunction(nil, callback, []object.Object{
					&object.String{Value: key},
				}, params.Env, params.Writer)
				return []byte(phpSerialize(result))
			}, ttl)

			// Unserialize the result
			u := &phpUnserializer{data: string(resultData)}
			return u.unserialize(eval, params.Env)
		},
	})

	// apcu_cache_info(bool $limited = false): array
	registerBuiltin(builtins, "apcu_cache_info", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			numEntries, hits, misses := apcu.Global().Info()

			res := object.NewHash()
			addHashEntry := func(k string, v object.Object) {
				strKey := &object.String{Value: k}
				res.Data.Pairs[strKey.HashKey()] = object.HashPair{Key: strKey, Value: v}
				res.Data.Keys = append(res.Data.Keys, strKey.HashKey())
			}

			addHashEntry("num_slots", &object.Integer{Value: int64(apcu.NumShards * 64)})
			addHashEntry("ttl", &object.Integer{Value: 0})
			addHashEntry("num_hits", &object.Integer{Value: hits})
			addHashEntry("num_misses", &object.Integer{Value: misses})
			addHashEntry("num_inserts", &object.Integer{Value: numEntries})
			addHashEntry("num_entries", &object.Integer{Value: numEntries})
			addHashEntry("expunges", &object.Integer{Value: 0})
			addHashEntry("start_time", &object.Integer{Value: 0})
			addHashEntry("mem_size", &object.Integer{Value: 0})
			addHashEntry("memory_type", &object.String{Value: "mmap"})
			addHashEntry("cache_list", object.NewArray(nil))

			return res
		},
	})

	// apcu_sma_info(bool $limited = false): array
	registerBuiltin(builtins, "apcu_sma_info", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			res := object.NewHash()
			addHashEntry := func(k string, v object.Object) {
				strKey := &object.String{Value: k}
				res.Data.Pairs[strKey.HashKey()] = object.HashPair{Key: strKey, Value: v}
				res.Data.Keys = append(res.Data.Keys, strKey.HashKey())
			}

			addHashEntry("num_seg", &object.Integer{Value: 1})
			addHashEntry("seg_size", &object.Integer{Value: 33554432}) // 32MB default
			addHashEntry("avail_mem", &object.Integer{Value: 33554432})
			addHashEntry("block_lists", object.NewArray(nil))

			return res
		},
	})

}
