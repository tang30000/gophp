package evaluator

import (
	"bytes"
	"github.com/tang30000/gophp/pkg/object"
	"testing"
)

func TestEcho(t *testing.T) {
	tests := []struct {
		input    []object.Object
		expected string
	}{
		{
			[]object.Object{&object.Integer{Value: 5}},
			"5",
		},
		{
			[]object.Object{&object.String{Value: "Hello"}},
			"Hello",
		},
		{
			[]object.Object{object.TRUE},
			"1",
		},
		{
			[]object.Object{object.FALSE},
			"",
		},
		{
			[]object.Object{object.NULL},
			"",
		},
		{
			[]object.Object{
				&object.String{Value: "The answer is "},
				&object.Integer{Value: 42},
			},
			"The answer is 42",
		},
	}

	eval := New()

	for _, tt := range tests {
		var out bytes.Buffer
		env := object.NewEnvironment()
		eval.Echo(&out, env, tt.input...)
		if out.String() != tt.expected {
			t.Errorf("expected %q, got %q", tt.expected, out.String())
		}
	}
}
