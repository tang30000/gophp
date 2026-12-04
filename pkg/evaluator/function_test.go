package evaluator

import (
	"github.com/tang30000/gophp/pkg/lexer"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/parser"
	"io"
	"testing"
)

func testEval(input string) object.Object {
	l := lexer.New(input)
	l.SetPHPMode(true)
	p := parser.New(l)
	program := p.ParseProgram()
	eval := New()
	env := object.NewEnvironment()

	return eval.Eval(program, env, io.Discard)
}

func TestFunctionObject(t *testing.T) {
	input := "function($x) { return $x + 2; };"

	evaluated := testEval(input)
	fn, ok := evaluated.(*object.Function)
	if !ok {
		t.Fatalf("object is not Function. got=%T (%+v)", evaluated, evaluated)
	}

	if len(fn.Parameters) != 1 {
		t.Fatalf("function has wrong parameters. Parameters=%+v", fn.Parameters)
	}

	if fn.Parameters[0].String() != "$x" {
		t.Fatalf("parameter is not '$x'. got=%q", fn.Parameters[0])
	}

	expectedBody := "{return ($x + 2);}"
	if fn.Body.String() != expectedBody {
		t.Fatalf("body is not %q. got=%q", expectedBody, fn.Body.String())
	}
}

func TestFunctionApplication(t *testing.T) {
	tests := []struct {
		input    string
		expected int64
	}{
		{"$identity = function($x) { return $x; }; $identity(5);", 5},
		{"$identity = function($x) { return $x; }; $identity(5);", 5},
		{"$double = function($x) { return $x * 2; }; $double(5);", 10},
		{"$add = function($x, $y) { return $x + $y; }; $add(5, 5);", 10},
		{"$add = function($x, $y) { return $x + $y; }; $add(5 + 5, $add(5, 5));", 20},
		{"$f = function($x) { return 10; }; $f(5);", 10},
	}

	for _, tt := range tests {
		testIntegerObject(t, testEval(tt.input), tt.expected)
	}
}

func TestClosures(t *testing.T) {
	input := `
	$newAdder = function($x) {
	  return function($y) use ($x) { return $x + $y; };
	};

	$addTwo = $newAdder(2);
	$addTwo(2);`

	testIntegerObject(t, testEval(input), 4)
}

func testIntegerObject(t *testing.T, obj object.Object, expected int64) bool {
	result, ok := obj.(*object.Integer)
	if !ok {
		t.Errorf("object is not Integer. got=%T (%+v)", obj, obj)
		return false
	}
	if result.Value != expected {
		t.Errorf("object has wrong value. got=%d, want=%d", result.Value, expected)
		return false
	}
	return true
}
