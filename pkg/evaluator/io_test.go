package evaluator

import (
	"bytes"
	"github.com/tang30000/gophp/pkg/object"
	"testing"
)

func TestEchoBuiltinIO(t *testing.T) {
	// Initialize buffer as the Writer
	var buf bytes.Buffer

	// manually construct builtin params
	builtin := builtins["echo"]
	if builtin == nil {
		t.Fatal("echo builtin not found")
	}

	inputStr := "Hello IO World"
	args := []object.Object{
		&object.String{Value: inputStr},
	}

	eval := New()
	params := object.BuiltinParams{
		Writer:  &buf,
		Args:    args,
		Context: eval,
	}

	// Execute
	builtin.Fn(params)

	// Verify buffer content
	if buf.String() != inputStr {
		t.Errorf("expected buffer content %q, got %q", inputStr, buf.String())
	}
}

func TestLegacyOutFieldRename(t *testing.T) {
	// This test ensures we invoke a builtin that definitely uses params.Writer
	// to check for runtime panics if something was missed (though compiler checks static)

	var buf bytes.Buffer
	builtin := builtins["print"] // print uses io.WriteString(params.Writer, ...)
	if builtin == nil {
		t.Fatal("print builtin not found")
	}

	args := []object.Object{
		&object.String{Value: "Legacy Check"},
	}

	eval := New()
	params := object.BuiltinParams{
		Writer:  &buf,
		Args:    args,
		Context: eval,
	}

	builtin.Fn(params)

	if buf.String() != "Legacy Check" {
		t.Errorf("expected buffer content 'Legacy Check', got %q", buf.String())
	}
}
