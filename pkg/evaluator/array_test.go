package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"testing"
)

func TestArrayLiterals(t *testing.T) {
	input := "[1, 2 * 2, 3 + 3]"

	evaluated := testEval(input)
	result, ok := evaluated.(*object.Array)
	if !ok {
		t.Fatalf("object is not Array. got=%T (%+v)", evaluated, evaluated)
	}

	if len(result.Data.Elements) != 3 {
		t.Fatalf("array has wrong num of elements. got=%d", len(result.Data.Elements))
	}

	testIntegerObject(t, result.Data.Elements[0], 1)
	testIntegerObject(t, result.Data.Elements[1], 4)
	testIntegerObject(t, result.Data.Elements[2], 6)
}

func TestArrayIndexExpressions(t *testing.T) {
	tests := []struct {
		input    string
		expected interface{}
	}{
		{
			"[1, 2, 3][0]",
			1,
		},
		{
			"[1, 2, 3][1]",
			2,
		},
		{
			"[1, 2, 3][2]",
			3,
		},
		{
			"$a = [1, 2, 3]; $a[2];",
			3,
		},
		{
			"$a = [1, 2, 3]; $a[0] + $a[1] + $a[2];",
			6,
		},
		{
			"$a = [1, 2, 3]; $i = $a[0]; $a[$i];",
			2,
		},
		{
			"[1, 2, 3][3]",
			nil,
		},
		{
			"[1, 2, 3][-1]",
			nil,
		},
	}

	for _, tt := range tests {
		evaluated := testEval(tt.input)
		integer, ok := tt.expected.(int)
		if ok {
			testIntegerObject(t, evaluated, int64(integer))
		} else {
			testNullObject(t, evaluated)
		}
	}
}

func TestArrayAssignment(t *testing.T) {
	input := `
	$a = [1, 2, 3];
	$a[0] = 10;
	$a[1] = 20;
	$a[2] = 30;
	$a;
	`
	evaluated := testEval(input)
	result, ok := evaluated.(*object.Array)
	if !ok {
		t.Fatalf("object is not Array. got=%T (%+v)", evaluated, evaluated)
	}

	testIntegerObject(t, result.Data.Elements[0], 10)
	testIntegerObject(t, result.Data.Elements[1], 20)
	testIntegerObject(t, result.Data.Elements[2], 30)
}

func TestArrayAppend(t *testing.T) {
	input := `
	$a = [1, 2];
	$a[2] = 3;
	$a;
	`
	evaluated := testEval(input)
	result, ok := evaluated.(*object.Array)
	if !ok {
		t.Fatalf("object is not Array. got=%T (%+v)", evaluated, evaluated)
	}

	if len(result.Data.Elements) != 3 {
		t.Fatalf("array has wrong length. got=%d", len(result.Data.Elements))
	}
	testIntegerObject(t, result.Data.Elements[2], 3)
}

func testNullObject(t *testing.T, obj object.Object) bool {
	if obj != object.NULL {
		t.Errorf("object is not NULL. got=%T (%+v)", obj, obj)
		return false
	}
	return true
}
