package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
)

var sharedArrayIteratorClass *object.Class

func newArrayIteratorClass() *object.Class {
	cls := &object.Class{
		Name:             "ArrayIterator",
		Methods:          make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
	}

	// __construct($array)
	cls.Methods["__construct"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil || len(p.Args) < 1 {
				return object.NULL
			}
			// Store the array data in the instance
			arg := object.Decell(p.Args[0])
			switch arr := arg.(type) {
			case *object.Array:
				inst.Properties["__data"] = arr
			case *object.Hash:
				inst.Properties["__data"] = arr
			default:
				// Wrap scalar in a single-element array
				newArr := &object.Array{}
				newArr.Data.Elements = append(newArr.Data.Elements, arg)
				inst.Properties["__data"] = newArr
			}
			inst.Properties["__pos"] = &object.Integer{Value: 0}
			return object.NULL
		},
	}

	// count()
	cls.Methods["count"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return &object.Integer{Value: 0}
			}
			data := inst.Properties["__data"]
			switch arr := data.(type) {
			case *object.Array:
				return &object.Integer{Value: int64(len(arr.Data.Elements))}
			case *object.Hash:
				return &object.Integer{Value: int64(len(arr.Data.Keys))}
			}
			return &object.Integer{Value: 0}
		},
	}

	// getArrayCopy()
	cls.Methods["getarraycopy"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			return inst.Properties["__data"]
		},
	}

	// current() — returns the element at the current position
	cls.Methods["current"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			pos := getIteratorPos(inst)
			data := inst.Properties["__data"]
			switch arr := data.(type) {
			case *object.Array:
				if pos >= 0 && pos < int64(len(arr.Data.Elements)) {
					return arr.Data.Elements[pos]
				}
			case *object.Hash:
				if pos >= 0 && pos < int64(len(arr.Data.Keys)) {
					key := arr.Data.Keys[pos]
					return arr.Data.Pairs[key].Value
				}
			}
			return object.FALSE
		},
	}

	// key() — returns the current key
	cls.Methods["key"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			pos := getIteratorPos(inst)
			data := inst.Properties["__data"]
			switch arr := data.(type) {
			case *object.Array:
				if pos >= 0 && pos < int64(len(arr.Data.Elements)) {
					return &object.Integer{Value: pos}
				}
			case *object.Hash:
				if pos >= 0 && pos < int64(len(arr.Data.Keys)) {
					key := arr.Data.Keys[pos]
					return arr.Data.Pairs[key].Key
				}
			}
			return object.NULL
		},
	}

	// next() — advance the position
	cls.Methods["next"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			pos := getIteratorPos(inst)
			inst.Properties["__pos"] = &object.Integer{Value: pos + 1}
			return object.NULL
		},
	}

	// rewind() — reset position to 0
	cls.Methods["rewind"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			inst.Properties["__pos"] = &object.Integer{Value: 0}
			return object.NULL
		},
	}

	// valid() — returns true if current position is valid
	cls.Methods["valid"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			pos := getIteratorPos(inst)
			data := inst.Properties["__data"]
			switch arr := data.(type) {
			case *object.Array:
				if pos >= 0 && pos < int64(len(arr.Data.Elements)) {
					return object.TRUE
				}
			case *object.Hash:
				if pos >= 0 && pos < int64(len(arr.Data.Keys)) {
					return object.TRUE
				}
			}
			return object.FALSE
		},
	}

	// offsetExists($index)
	cls.Methods["offsetexists"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil || len(p.Args) < 1 {
				return object.FALSE
			}
			data := inst.Properties["__data"]
			switch arr := data.(type) {
			case *object.Array:
				idx := toInt64(p.Args[0])
				if idx >= 0 && idx < int64(len(arr.Data.Elements)) {
					return object.TRUE
				}
			case *object.Hash:
				if hashable, ok := p.Args[0].(object.Hashable); ok {
					hk := hashable.HashKey()
					if _, exists := arr.Data.Pairs[hk]; exists {
						return object.TRUE
					}
				}
			}
			return object.FALSE
		},
	}

	// offsetGet($index)
	cls.Methods["offsetget"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil || len(p.Args) < 1 {
				return object.NULL
			}
			data := inst.Properties["__data"]
			switch arr := data.(type) {
			case *object.Array:
				idx := toInt64(p.Args[0])
				if idx >= 0 && idx < int64(len(arr.Data.Elements)) {
					return arr.Data.Elements[idx]
				}
			case *object.Hash:
				if hashable, ok := p.Args[0].(object.Hashable); ok {
					hk := hashable.HashKey()
					if pair, exists := arr.Data.Pairs[hk]; exists {
						return pair.Value
					}
				}
			}
			return object.NULL
		},
	}

	return cls
}

// getIteratorPos reads the current position from an ArrayIterator instance.
func getIteratorPos(inst *object.Instance) int64 {
	if posObj, ok := inst.Properties["__pos"]; ok {
		if posInt, ok := posObj.(*object.Integer); ok {
			return posInt.Value
		}
	}
	return 0
}

// RegisterArrayIterator registers the ArrayIterator class in the environment.
func RegisterArrayIterator(env *object.Environment) {
	if sharedArrayIteratorClass == nil {
		sharedArrayIteratorClass = newArrayIteratorClass()
	}
	env.SetClass("ArrayIterator", sharedArrayIteratorClass)
	env.SetClass("arrayiterator", sharedArrayIteratorClass)
}

// GetArrayIteratorData extracts the underlying array/hash from an ArrayIterator instance.
// Returns nil if the instance is not an ArrayIterator or has no data.
func GetArrayIteratorData(inst *object.Instance) object.Object {
	if inst.Class == nil {
		return nil
	}
	// Walk up the class hierarchy to check if this is an ArrayIterator
	for cls := inst.Class; cls != nil; cls = cls.Parent {
		if cls.Name == "ArrayIterator" {
			if data, ok := inst.Properties["__data"]; ok {
				return data
			}
			return nil
		}
	}
	return nil
}
