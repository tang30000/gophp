package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"strings"
)

var sharedFilterIteratorClass *object.Class

func newFilterIteratorClass() *object.Class {
	cls := &object.Class{
		Name:             "FilterIterator",
		Methods:          make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
		IsAbstract:       true,
	}

	// __construct($iterator)
	cls.Methods["__construct"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil || len(p.Args) < 1 {
				return object.NULL
			}
			inner := object.Decell(p.Args[0])
			inst.Properties["__innerIterator"] = inner
			return object.NULL
		},
	}

	// getInnerIterator()
	cls.Methods["getinneriterator"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			if inner, ok := inst.Properties["__innerIterator"]; ok {
				return inner
			}
			return object.NULL
		},
	}

	// current() — delegate to inner iterator
	cls.Methods["current"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			inner, ok := inst.Properties["__innerIterator"]
			if !ok {
				return object.FALSE
			}
			innerInst, ok := inner.(*object.Instance)
			if !ok {
				return object.FALSE
			}
			return CallIteratorMethod(p.Context.(*Evaluator), p.Env, p.Writer, innerInst, "current", nil)
		},
	}

	// key() — delegate to inner iterator
	cls.Methods["key"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			inner, ok := inst.Properties["__innerIterator"]
			if !ok {
				return object.NULL
			}
			innerInst, ok := inner.(*object.Instance)
			if !ok {
				return object.NULL
			}
			return CallIteratorMethod(p.Context.(*Evaluator), p.Env, p.Writer, innerInst, "key", nil)
		},
	}

	// next() — advance inner iterator, then skip non-accepted entries
	cls.Methods["next"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			inner, ok := inst.Properties["__innerIterator"]
			if !ok {
				return object.NULL
			}
			innerInst, ok := inner.(*object.Instance)
			if !ok {
				return object.NULL
			}
			eval := p.Context.(*Evaluator)
			CallIteratorMethod(eval, p.Env, p.Writer, innerInst, "next", nil)
			filterIteratorSkipRejected(eval, p.Env, p.Writer, inst, innerInst)
			return object.NULL
		},
	}

	// rewind() — rewind inner iterator and skip to first accepted entry
	cls.Methods["rewind"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			inner, ok := inst.Properties["__innerIterator"]
			if !ok {
				return object.NULL
			}
			innerInst, ok := inner.(*object.Instance)
			if !ok {
				return object.NULL
			}
			eval := p.Context.(*Evaluator)
			CallIteratorMethod(eval, p.Env, p.Writer, innerInst, "rewind", nil)
			filterIteratorSkipRejected(eval, p.Env, p.Writer, inst, innerInst)
			return object.NULL
		},
	}

	// valid() — delegate to inner iterator
	cls.Methods["valid"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			inner, ok := inst.Properties["__innerIterator"]
			if !ok {
				return object.FALSE
			}
			innerInst, ok := inner.(*object.Instance)
			if !ok {
				return object.FALSE
			}
			return CallIteratorMethod(p.Context.(*Evaluator), p.Env, p.Writer, innerInst, "valid", nil)
		},
	}

	return cls
}

// filterIteratorSkipRejected advances the inner iterator past entries that
// don't pass the FilterIterator's accept() method.
func filterIteratorSkipRejected(eval *Evaluator, env *object.Environment, writer io.Writer, filterInst *object.Instance, innerInst *object.Instance) {
	for {
		validResult := CallIteratorMethod(eval, env, writer, innerInst, "valid", nil)
		if !isTruthy(validResult) {
			return
		}
		acceptResult := CallIteratorMethod(eval, env, writer, filterInst, "accept", nil)
		if isTruthy(acceptResult) {
			return
		}
		CallIteratorMethod(eval, env, writer, innerInst, "next", nil)
	}
}

// CallIteratorMethod calls a method on an instance, looking up the class hierarchy.
// Works for both builtin and PHP-defined methods.
func CallIteratorMethod(eval *Evaluator, env *object.Environment, writer io.Writer, inst *object.Instance, methodName string, args []object.Object) object.Object {
	if inst == nil || inst.Class == nil {
		return object.NULL
	}
	lowerName := strings.ToLower(methodName)
	// Look up the method in the class hierarchy
	for cls := inst.Class; cls != nil; cls = cls.Parent {
		if fn, ok := cls.Methods[lowerName]; ok {
			if fn.BuiltinFn != nil {
				return fn.BuiltinFn(object.BuiltinParams{
					Instance: inst,
					Args:     args,
					Context:  eval,
					Env:      env,
					Writer:   writer,
				})
			}
			// PHP-defined method — call via applyFunction with BoundMethod
			bound := &object.BoundMethod{Instance: inst, Function: fn}
			return eval.applyFunction(nil, bound, args, env, writer)
		}
	}
	return object.NULL
}

// RegisterFilterIterator registers the FilterIterator class in the environment.
func RegisterFilterIterator(env *object.Environment) {
	if sharedFilterIteratorClass == nil {
		sharedFilterIteratorClass = newFilterIteratorClass()
	}
	env.SetClass("FilterIterator", sharedFilterIteratorClass)
	env.SetClass("filteriterator", sharedFilterIteratorClass)
}
