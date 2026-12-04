package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"testing"
)

func TestUseClosure(t *testing.T) {
	tests := []struct {
		input    string
		expected int64
	}{
		{
			input: `
			$x = 10;
			$f = function() use ($x) { return $x + 5; };
			$f();`,
			expected: 15,
		},
		{
			input: `
			$x = 10;
			$f = function($y) use ($x) { return $x + $y; };
			$f(5);`,
			expected: 15,
		},
	}

	for _, tt := range tests {
		testIntegerObject(t, testEval(tt.input), tt.expected)
	}
}

func TestBuiltinFunctions(t *testing.T) {
	tests := []struct {
		input    string
		expected interface{}
	}{
		{`strlen("hello")`, 5},
		{`strlen("")`, 0},
		// PHP 7.4: count() on a non-Countable value returns 1 and emits a warning.
		{`count("abc")`, 1},
		{`count("")`, 1},
	}

	for _, tt := range tests {
		evaluated := testEval(tt.input)

		switch expected := tt.expected.(type) {
		case int:
			testIntegerObject(t, evaluated, int64(expected))
		case string:
			errObj, ok := evaluated.(*object.Error)
			if !ok {
				t.Errorf("object is not Error. got=%T (%+v)", evaluated, evaluated)
				continue
			}
			if errObj.Message != expected {
				t.Errorf("wrong error message. expected=%q, got=%q", expected, errObj.Message)
			}
		}
	}
}

func TestTryCatch(t *testing.T) {
	input := `
	try {
		throw "custom error";
	} catch ($e) {
		$e;
	}
	`
	evaluated := testEval(input)
	strObj, ok := evaluated.(*object.String)
	if !ok {
		t.Fatalf("object is not String. got=%T (%+v)", evaluated, evaluated)
	}

	if strObj.Value != "custom error" {
		t.Errorf("wrong message. got=%q", strObj.Value)
	}
}

func TestNestedTryCatch(t *testing.T) {
	input := `
	$x = 0;
	try {
		try {
			throw "inner";
		} catch ($e) {
			$x = 1;
			throw "outer";
		}
	} catch ($e) {
		$x = 2;
	}
	$x;
	`
	testIntegerObject(t, testEval(input), 2)
}
