package evaluator

import (
	"github.com/tang30000/gophp/pkg/mysqli"
	"github.com/tang30000/gophp/pkg/object"
	"sync"
)

var (
	mysqliClassOnce   sync.Once
	sharedMySQLiClass *object.Class
	sharedResultClass *object.Class
	sharedStmtClass   *object.Class
)

// RegisterMySQLi registers all mysqli related classes and functions.
// Classes are created only once (thread-safe) and reused across requests
// to prevent instanceof failures caused by different class pointer instances.
func RegisterMySQLi(env *object.Environment) {
	mysqliClassOnce.Do(func() {
		sharedMySQLiClass = mysqli.NewMySQLiClass()
		sharedResultClass = mysqli.NewMySQLiResultClass()
		sharedStmtClass = mysqli.NewMySQLiStmtClass()

		mysqli.SetResultClass(sharedResultClass)
		mysqli.SetStmtClass(sharedStmtClass)

		// Constants on the class
		sharedMySQLiClass.Constants = map[string]object.Object{
			"MYSQLI_ASSOC": &object.Integer{Value: 1},
			"MYSQLI_NUM":   &object.Integer{Value: 2},
			"MYSQLI_BOTH":  &object.Integer{Value: 3},
		}
	})

	env.SetClass("mysqli", sharedMySQLiClass)
	env.SetClass("mysqli_result", sharedResultClass)
	env.SetClass("mysqli_stmt", sharedStmtClass)

	// Also global constants
	env.SetBuiltin("MYSQLI_ASSOC", &object.Integer{Value: 1})
	env.SetBuiltin("MYSQLI_NUM", &object.Integer{Value: 2})
	env.SetBuiltin("MYSQLI_BOTH", &object.Integer{Value: 3})

	// NOTE: Procedural functions (mysqli_query, mysqli_connect, etc.)
	// are registered in builtins_mysqli.go via registerMySQLiBuiltins().
	// Do NOT register them here to avoid duplication.
}
