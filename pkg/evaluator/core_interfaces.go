package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"sync"
)

var (
	coreInterfacesOnce      sync.Once
	sharedTraversable       *object.Interface
	sharedIterator          *object.Interface
	sharedIteratorAggregate *object.Interface
	sharedArrayAccess       *object.Interface
	sharedCountable         *object.Interface
	sharedSerializable      *object.Interface
	sharedThrowable         *object.Interface
)

// RegisterCoreInterfaces registers standard PHP interfaces like Iterator, ArrayAccess, etc.
// Interfaces are created only once (thread-safe) and reused across requests.
func RegisterCoreInterfaces(env *object.Environment) {
	coreInterfacesOnce.Do(func() {
		sharedTraversable = &object.Interface{
			Name:    "Traversable",
			Methods: make(map[string]*object.FunctionSignature),
		}

		sharedIterator = &object.Interface{
			Name: "Iterator",
			Methods: map[string]*object.FunctionSignature{
				"current": {Name: "current", ParamCount: 0},
				"key":     {Name: "key", ParamCount: 0},
				"next":    {Name: "next", ParamCount: 0},
				"rewind":  {Name: "rewind", ParamCount: 0},
				"valid":   {Name: "valid", ParamCount: 0},
			},
		}

		sharedIteratorAggregate = &object.Interface{
			Name: "IteratorAggregate",
			Methods: map[string]*object.FunctionSignature{
				"getiterator": {Name: "getIterator", ParamCount: 0},
			},
		}

		sharedArrayAccess = &object.Interface{
			Name: "ArrayAccess",
			Methods: map[string]*object.FunctionSignature{
				"offsetexists": {Name: "offsetExists", ParamCount: 1},
				"offsetget":    {Name: "offsetGet", ParamCount: 1},
				"offsetset":    {Name: "offsetSet", ParamCount: 2},
				"offsetunset":  {Name: "offsetUnset", ParamCount: 1},
			},
		}

		sharedCountable = &object.Interface{
			Name: "Countable",
			Methods: map[string]*object.FunctionSignature{
				"count": {Name: "count", ParamCount: 0},
			},
		}

		sharedSerializable = &object.Interface{
			Name: "Serializable",
			Methods: map[string]*object.FunctionSignature{
				"serialize":   {Name: "serialize", ParamCount: 0},
				"unserialize": {Name: "unserialize", ParamCount: 1},
			},
		}

		sharedThrowable = &object.Interface{
			Name: "Throwable",
			Methods: map[string]*object.FunctionSignature{
				"getmessage":       {Name: "getMessage", ParamCount: 0},
				"getcode":          {Name: "getCode", ParamCount: 0},
				"getfile":          {Name: "getFile", ParamCount: 0},
				"getline":          {Name: "getLine", ParamCount: 0},
				"gettrace":         {Name: "getTrace", ParamCount: 0},
				"gettraceasstring": {Name: "getTraceAsString", ParamCount: 0},
				"getprevious":      {Name: "getPrevious", ParamCount: 0},
				"__tostring":       {Name: "__toString", ParamCount: 0},
			},
		}
	})

	env.SetInterface("Traversable", sharedTraversable)
	env.SetInterface("Iterator", sharedIterator)
	env.SetInterface("IteratorAggregate", sharedIteratorAggregate)
	env.SetInterface("ArrayAccess", sharedArrayAccess)
	env.SetInterface("Countable", sharedCountable)
	env.SetInterface("Serializable", sharedSerializable)
	env.SetInterface("Throwable", sharedThrowable)
}
