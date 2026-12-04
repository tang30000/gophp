package object

import "testing"

func TestEnvironment(t *testing.T) {
	env := NewEnvironment()

	// (cleaned comment)
	env.Set("foo", &Integer{Value: 5})
	val, ok := env.Get("foo")
	if !ok {
		t.Errorf("expected to find 'foo' in environment")
	}

	intVal, ok := val.(*Integer)
	if !ok {
		t.Errorf("expected val to be *Integer, got %T", val)
	}

	if intVal.Value != 5 {
		t.Errorf("expected val to be 5, got %d", intVal.Value)
	}

	// (cleaned comment)
	_, ok = env.Get("bar")
	if ok {
		t.Errorf("expected 'bar' to be undefined")
	}
}

func TestConstants(t *testing.T) {
	if TRUE.Value != true {
		t.Errorf("TRUE should be true")
	}
	if FALSE.Value != false {
		t.Errorf("FALSE should be false")
	}
	if NULL.Type() != NULL_OBJ {
		t.Errorf("NULL should be NULL_OBJ")
	}
}
