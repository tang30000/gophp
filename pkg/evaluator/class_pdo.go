package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/pdo"
	"sync"
)

var (
	builtinClassesOnce      sync.Once
	sharedPdoStmtClass      *object.Class
	sharedPdoClass          *object.Class
	sharedExceptionClass    *object.Class
	sharedInvalidArgExClass *object.Class
	sharedPdoExceptionClass *object.Class
	sharedStdClass          *object.Class
	sharedClosureClass      *object.Class
)

// RegisterBuiltinClasses registers PDO and PDOStatement classes to the environment.
// Classes are created only once (thread-safe) and reused across requests to prevent
// lazy-load race conditions and instanceof failures.
func RegisterBuiltinClasses(env *object.Environment) {
	builtinClassesOnce.Do(func() {
		// Pre-initialize PDOStatement class
		sharedPdoStmtClass = pdo.NewPDOStatementClass()
		pdo.SetPDOStatementClass(sharedPdoStmtClass)

		sharedExceptionClass = NewExceptionClass()
		sharedInvalidArgExClass = NewInvalidArgumentExceptionClass(sharedExceptionClass)

		// Register PDOException
		sharedPdoExceptionClass = &object.Class{
			Name:             "PDOException",
			Parent:           sharedExceptionClass,
			Methods:          make(map[string]*object.Function),
			MethodVisibility: make(map[string]int),
			Properties:       make(map[string]object.Object),
			PropVisibility:   make(map[string]int),
		}

		sharedPdoClass = pdo.NewPDOClass()

		// Register stdClass
		sharedStdClass = &object.Class{
			Name:             "stdClass",
			Methods:          make(map[string]*object.Function),
			MethodVisibility: make(map[string]int),
			Properties:       make(map[string]object.Object),
			PropVisibility:   make(map[string]int),
		}
		// Register Closure class with bind/fromCallable static methods
		sharedClosureClass = &object.Class{
			Name:             "Closure",
			Methods:          make(map[string]*object.Function),
			MethodVisibility: make(map[string]int),
			Properties:       make(map[string]object.Object),
			PropVisibility:   make(map[string]int),
			StaticProperties: make(map[string]object.Object),
			StaticMethods:    make(map[string]*object.Function),
			Constants:        make(map[string]object.Object),
		}

		// Closure::bind($closure, $newThis, $newScope = 'static')
		// Duplicates a closure with a particular bound object and class scope
		closureBindFn := &object.Function{
			BuiltinFn: func(p object.BuiltinParams) object.Object {
				if len(p.Args) < 2 {
					return object.NULL
				}
				fn, ok := p.Args[0].(*object.Function)
				if !ok {
					return object.NULL
				}

				// Clone the function struct to avoid mutating the original
				newFn := *fn

				// Apply $newThis (arg[1])
				if p.Args[1] != nil && p.Args[1].Type() != object.NULL_OBJ {
					if inst, ok2 := p.Args[1].(*object.Instance); ok2 {
						newFn.BoundThis = inst
					}
				} else {
					newFn.BoundThis = nil
				}

				// arg[2] = $newScope (class name or class object)
				if len(p.Args) >= 3 && p.Args[2] != nil && p.Args[2].Type() != object.NULL_OBJ {
					eval := p.Context.(*Evaluator)
					scopeName := eval.objectToString(p.Args[2], p.Env, p.Writer)
					if scopeName != "" && scopeName != "static" {
						scopeClass := p.Env.GetClass(scopeName)
						if scopeClass != nil {
							newFn.BindScope = scopeClass
						}
					}
				} else if newFn.BoundThis != nil {
					// If $newScope not given, default to class of $newThis
					newFn.BindScope = newFn.BoundThis.Class
				}

				return &newFn
			},
		}
		sharedClosureClass.StaticMethods["bind"] = closureBindFn
		sharedClosureClass.Methods["bind"] = closureBindFn

		// Closure::fromCallable — Converts a callable into a Closure
		closureFromCallableFn := &object.Function{
			BuiltinFn: func(p object.BuiltinParams) object.Object {
				if len(p.Args) < 1 {
					return object.NULL
				}
				return p.Args[0]
			},
		}
		sharedClosureClass.StaticMethods["fromcallable"] = closureFromCallableFn
		sharedClosureClass.Methods["fromcallable"] = closureFromCallableFn

		// Closure::bindTo($newThis, $newScope = 'static')
		// Same as bind but called as instance method on a closure
		closureBindToFn := &object.Function{
			BuiltinFn: func(p object.BuiltinParams) object.Object {
				// args[0] = the closure itself (prepended by wrapper in evalMemberIndexExpression)
				// args[1] = $newThis, args[2] = $newScope
				if len(p.Args) < 1 {
					return object.NULL
				}
				fn, ok := p.Args[0].(*object.Function)
				if !ok {
					return object.NULL
				}

				// Clone the function
				newFn := *fn

				// Apply $newThis (args[1])
				if len(p.Args) >= 2 && p.Args[1] != nil && p.Args[1].Type() != object.NULL_OBJ {
					if inst, ok2 := p.Args[1].(*object.Instance); ok2 {
						newFn.BoundThis = inst
					}
				} else {
					newFn.BoundThis = nil
				}

				// Apply $newScope if provided (args[2])
				if len(p.Args) >= 3 && p.Args[2] != nil && p.Args[2].Type() != object.NULL_OBJ {
					eval := p.Context.(*Evaluator)
					scopeName := eval.objectToString(p.Args[2], p.Env, p.Writer)
					if scopeName != "" && scopeName != "static" {
						scopeClass := p.Env.GetClass(scopeName)
						if scopeClass != nil {
							newFn.BindScope = scopeClass
						}
					}
				} else if newFn.BoundThis != nil {
					// Default $newScope = class of $newThis
					newFn.BindScope = newFn.BoundThis.Class
				}

				return &newFn
			},
		}
		sharedClosureClass.Methods["bindto"] = closureBindToFn
	})

	env.SetClass("Closure", sharedClosureClass)

	RegisterCoreInterfaces(env)

	// Link Exception to Throwable interface so catch (Throwable $e) works
	if sharedExceptionClass.Implements == nil {
		sharedExceptionClass.Implements = []*object.Interface{sharedThrowable}
	}

	env.SetClass("Exception", sharedExceptionClass)
	env.SetClass("InvalidArgumentException", sharedInvalidArgExClass)
	RegisterSPLExceptions(env, sharedExceptionClass)
	env.SetClass("PDOException", sharedPdoExceptionClass)
	env.SetClass("PDO", sharedPdoClass)
	env.SetClass("PDOStatement", sharedPdoStmtClass)

	// Register MySQLi
	RegisterMySQLi(env)

	// Register stdClass
	env.SetClass("stdClass", sharedStdClass)

	// Standard PHP constants (E_ERROR, etc.)
	RegisterStandardConstants(env)

	// DateTime / DateTimeZone / DateTimeImmutable
	RegisterDateTimeClasses(env)

	// Intl: Normalizer
	RegisterIntlClasses(env)

	// SPL: ArrayIterator
	RegisterArrayIterator(env)

	// SPL: FilterIterator
	RegisterFilterIterator(env)

	// SPL: RecursiveDirectoryIterator, RecursiveIteratorIterator
	RegisterRecursiveIterators(env)
}
