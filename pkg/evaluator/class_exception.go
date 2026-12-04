package evaluator

import (
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
)

// NewExceptionClass creates the built-in Exception class.
func NewExceptionClass() *object.Class {
	exceptionClass := &object.Class{
		Name:             "Exception",
		Methods:          make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
	}

	// Constructor: public function __construct($message = "", $code = 0)
	exceptionClass.Methods["__construct"] = &object.Function{
		Parameters: []*ast.Parameter{
			{Name: &ast.Identifier{Value: "message"}, Default: &ast.StringLiteral{Value: ""}},
			{Name: &ast.Identifier{Value: "code"}, Default: &ast.IntegerLiteral{Value: 0}},
			{Name: &ast.Identifier{Value: "previous"}},
		},
		Body: &ast.BlockStatement{}, // Empty body for built-in
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			instance := params.Instance
			if instance != nil {
				if len(params.Args) > 0 {
					instance.Properties["message"] = params.Args[0]
				} else {
					instance.Properties["message"] = &object.String{Value: ""}
				}
				if len(params.Args) > 1 {
					instance.Properties["code"] = params.Args[1]
				} else {
					instance.Properties["code"] = &object.Integer{Value: 0}
				}
				if len(params.Args) > 2 && params.Args[2] != object.NULL {
					instance.Properties["previous"] = params.Args[2]
				}
			}
			return object.NULL
		},
	}
	exceptionClass.MethodVisibility["__construct"] = object.VISIBILITY_PUBLIC

	// getMessage: public function getMessage()
	exceptionClass.Methods["getmessage"] = &object.Function{
		Parameters: []*ast.Parameter{},
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			instance := params.Instance
			if instance != nil {
				if msg, ok := instance.Properties["message"]; ok {
					return msg
				}
			}
			return &object.String{Value: ""}
		},
	}
	exceptionClass.MethodVisibility["getmessage"] = object.VISIBILITY_PUBLIC

	// getCode: public function getCode()
	exceptionClass.Methods["getcode"] = &object.Function{
		Parameters: []*ast.Parameter{},
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			instance := params.Instance
			if instance != nil {
				if code, ok := instance.Properties["code"]; ok {
					return code
				}
			}
			return &object.Integer{Value: 0}
		},
	}
	exceptionClass.MethodVisibility["getcode"] = object.VISIBILITY_PUBLIC

	// getFile: public function getFile()
	exceptionClass.Methods["getfile"] = &object.Function{
		Parameters: []*ast.Parameter{},
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			instance := params.Instance
			if instance != nil {
				if file, ok := instance.Properties["file"]; ok {
					return file
				}
			}
			return &object.String{Value: ""}
		},
	}
	exceptionClass.MethodVisibility["getfile"] = object.VISIBILITY_PUBLIC

	// getLine: public function getLine()
	exceptionClass.Methods["getline"] = &object.Function{
		Parameters: []*ast.Parameter{},
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			instance := params.Instance
			if instance != nil {
				if line, ok := instance.Properties["line"]; ok {
					return line
				}
			}
			return &object.Integer{Value: 0}
		},
	}
	exceptionClass.MethodVisibility["getline"] = object.VISIBILITY_PUBLIC

	// getTrace: public function getTrace()
	exceptionClass.Methods["gettrace"] = &object.Function{
		Parameters: []*ast.Parameter{},
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			return object.NewArray([]object.Object{})
		},
	}
	exceptionClass.MethodVisibility["gettrace"] = object.VISIBILITY_PUBLIC

	// getTraceAsString: public function getTraceAsString()
	exceptionClass.Methods["gettraceasstring"] = &object.Function{
		Parameters: []*ast.Parameter{},
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: ""}
		},
	}
	exceptionClass.MethodVisibility["gettraceasstring"] = object.VISIBILITY_PUBLIC

	// getPrevious: public function getPrevious()
	exceptionClass.Methods["getprevious"] = &object.Function{
		Parameters: []*ast.Parameter{},
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			instance := params.Instance
			if instance != nil {
				if prev, ok := instance.Properties["previous"]; ok {
					return prev
				}
			}
			return object.NULL
		},
	}
	exceptionClass.MethodVisibility["getprevious"] = object.VISIBILITY_PUBLIC

	// __toString: public function __toString()
	exceptionClass.Methods["__tostring"] = &object.Function{
		Parameters: []*ast.Parameter{},
		BuiltinFn: func(params object.BuiltinParams) object.Object {
			instance := params.Instance
			if instance != nil {
				if msg, ok := instance.Properties["message"]; ok {
					return &object.String{Value: msg.ToPHPString()}
				}
			}
			return &object.String{Value: ""}
		},
	}
	exceptionClass.MethodVisibility["__tostring"] = object.VISIBILITY_PUBLIC
	exceptionClass.HasToString = true

	return exceptionClass
}

// NewInvalidArgumentExceptionClass creates the built-in InvalidArgumentException class.
func NewInvalidArgumentExceptionClass(parent *object.Class) *object.Class {
	return newSimpleExceptionSubclass("InvalidArgumentException", parent)
}

// newSimpleExceptionSubclass creates a simple exception subclass that inherits everything from its parent.
func newSimpleExceptionSubclass(name string, parent *object.Class) *object.Class {
	return &object.Class{
		Name:             name,
		Parent:           parent,
		Methods:          make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
	}
}

// RegisterSPLExceptions registers the full SPL exception class hierarchy.
func RegisterSPLExceptions(env *object.Environment, exceptionClass *object.Class) {
	// LogicException branch
	logicExClass := newSimpleExceptionSubclass("LogicException", exceptionClass)
	env.SetClass("LogicException", logicExClass)

	env.SetClass("BadFunctionCallException", newSimpleExceptionSubclass("BadFunctionCallException", logicExClass))
	env.SetClass("BadMethodCallException", newSimpleExceptionSubclass("BadMethodCallException", logicExClass))
	env.SetClass("DomainException", newSimpleExceptionSubclass("DomainException", logicExClass))
	// InvalidArgumentException is already registered separately, but re-parent it under LogicException
	env.SetClass("InvalidArgumentException", newSimpleExceptionSubclass("InvalidArgumentException", logicExClass))
	env.SetClass("LengthException", newSimpleExceptionSubclass("LengthException", logicExClass))
	env.SetClass("OutOfRangeException", newSimpleExceptionSubclass("OutOfRangeException", logicExClass))

	// RuntimeException branch
	runtimeExClass := newSimpleExceptionSubclass("RuntimeException", exceptionClass)
	env.SetClass("RuntimeException", runtimeExClass)

	env.SetClass("OutOfBoundsException", newSimpleExceptionSubclass("OutOfBoundsException", runtimeExClass))
	env.SetClass("OverflowException", newSimpleExceptionSubclass("OverflowException", runtimeExClass))
	env.SetClass("RangeException", newSimpleExceptionSubclass("RangeException", runtimeExClass))
	env.SetClass("UnderflowException", newSimpleExceptionSubclass("UnderflowException", runtimeExClass))
	env.SetClass("UnexpectedValueException", newSimpleExceptionSubclass("UnexpectedValueException", runtimeExClass))

	// PDO exceptions
	env.SetClass("PDOException", newSimpleExceptionSubclass("PDOException", runtimeExClass))
}
