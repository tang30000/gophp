package object

import (
	"strings"
)

// (cleaned comment)
// (cleaned comment)
// (cleaned comment)
type Environment struct {
	store               map[string]Object
	indexedStore        []Object
	nameToIndex         map[string]int
	outer               *Environment
	isGlobal            map[string]bool
	IsLocalScope        bool
	CurrentContextClass *Class
	AllowLexicalLookup  bool
	ActiveFunction      *Function
	constants           map[string]Object
	classes             map[string]Object // Separate namespace for classes/interfaces (PHP has separate symbol tables)
	Autoloaders         []Object          // NEW: registered autoloaders
	AutoloadExtensions  []string          // NEW: spl_autoload extensions
	ActiveArgs          []Object          // NEW: arguments passed to the current function

	// Namespace context for the current execution scope.
	// These are set when entering a file or calling a function, avoiding shared mutable state.
	Namespace string            // PHP namespace for this scope (e.g. "Doctrine\Inflector\Rules")
	Aliases   map[string]string // use-imported aliases for this scope (alias -> FQCN)
}

// (cleaned comment)
func NewEnvironment() *Environment {
	return &Environment{
		store:               make(map[string]Object),
		indexedStore:        make([]Object, 0, 16),
		nameToIndex:         make(map[string]int),
		outer:               nil,
		isGlobal:            make(map[string]bool),
		IsLocalScope:        false,
		CurrentContextClass: nil,
		constants:           make(map[string]Object),
		classes:             make(map[string]Object),
		Autoloaders:         []Object{},
		AutoloadExtensions:  []string{".inc", ".php"},
		Aliases:             make(map[string]string),
	}
}

// (cleaned comment)
func NewEnclosedEnvironment(outer *Environment) *Environment {
	env := NewEnvironment()
	env.outer = outer
	return env
}

// (cleaned comment)
func (e *Environment) Get(name string) (Object, bool) {
	// (cleaned comment)
	if e.isGlobal[name] {
		return e.GetRoot().Get(name)
	}

	obj, ok := e.store[name]
	if ok {
		if ref, ok := obj.(*Reference); ok {
			return ref.Value.Value, true
		}
		return obj, true
	}

	// (cleaned comment)
	if e.IsLocalScope {
		// (cleaned comment)
		if !strings.HasPrefix(name, "$") {
			if e.outer != nil {
				return e.outer.Get(name)
			}
			return nil, false
		}

		// (cleaned comment)
		if name == "$GLOBALS" || name == "$_GET" || name == "$_POST" || name == "$_REQUEST" ||
			name == "$_SERVER" || name == "$_SESSION" || name == "$_COOKIE" || name == "$_FILES" || name == "$_ENV" {
			if e.outer != nil {
				return e.outer.Get(name)
			}
		}

		// (cleaned comment)
		// (cleaned comment)
		if !e.AllowLexicalLookup {
			return nil, false
		}
	}

	if e.outer != nil {
		return e.outer.Get(name)
	}

	return nil, false
}

// (cleaned comment)
func (e *Environment) Set(name string, val Object) (int, Object, Object) {
	// (cleaned comment)
	if e.isGlobal[name] {
		return e.GetRoot().Set(name, val)
	}

	// Superglobals ($_SESSION, $_GET, etc.) must always be set in the root scope,
	// just like Get() looks them up from the root. Without this, setting $_SESSION
	// inside a function would only modify the local scope, and the change would be
	// lost when the function returns. This was causing MediaWiki session data to
	// not persist between requests.
	if e.IsLocalScope && e.outer != nil {
		if name == "$GLOBALS" || name == "$_GET" || name == "$_POST" || name == "$_REQUEST" ||
			name == "$_SERVER" || name == "$_SESSION" || name == "$_COOKIE" || name == "$_FILES" || name == "$_ENV" {
			return e.GetRoot().Set(name, val)
		}
	}

	var oldVal Object
	// (cleaned comment)
	if current, ok := e.store[name]; ok {
		if ref, ok := current.(*Reference); ok {
			// If val is a Reference (from =& assignment), DON'T store
			// it inside the old Cell — fall through to replace the store
			// entry entirely. This prevents Ref→Cell→Ref nesting.
			if _, isRef := val.(*Reference); !isRef {
				oldVal = ref.Value.Value
				ref.Value.Value = val
				return e.nameToIndex[name], val, oldVal
			}
		}
	}

	oldVal = e.store[name]
	e.store[name] = val
	idx, ok := e.nameToIndex[name]
	if !ok {
		idx = len(e.indexedStore)
		e.nameToIndex[name] = idx
		e.indexedStore = append(e.indexedStore, val)
	} else {
		e.indexedStore[idx] = val
	}

	return idx, val, oldVal
}

// (cleaned comment)
func (e *Environment) GetRaw(name string) (Object, bool) {
	if e.isGlobal[name] {
		return e.GetRoot().GetRaw(name)
	}

	obj, ok := e.store[name]
	if ok {
		return obj, true
	}

	if e.outer != nil && (!e.IsLocalScope || e.AllowLexicalLookup) {
		return e.outer.GetRaw(name)
	}

	return nil, false
}

// (cleaned comment)
func (e *Environment) SetRaw(name string, val Object) Object {
	oldVal, _ := e.store[name]
	if current, ok := e.store[name]; ok {
		if ref, ok := current.(*Reference); ok {
			oldVal = ref.Value.Value
		}
	}

	e.store[name] = val
	if idx, ok := e.nameToIndex[name]; ok {
		e.indexedStore[idx] = val
	} else {
		idx := len(e.indexedStore)
		e.nameToIndex[name] = idx
		e.indexedStore = append(e.indexedStore, val)
	}
	return oldVal
}

// (cleaned comment)
func (e *Environment) Unset(name string) Object {
	if e.isGlobal[name] {
		return e.GetRoot().Unset(name)
	}

	oldVal, _ := e.store[name]
	if current, ok := e.store[name]; ok {
		if ref, ok := current.(*Reference); ok {
			oldVal = ref.Value.Value
		}
	}

	delete(e.store, name)
	// (cleaned comment)
	// (cleaned comment)
	if idx, ok := e.nameToIndex[name]; ok {
		e.indexedStore[idx] = NULL
	}

	return oldVal
}

// (cleaned comment)
func (e *Environment) GetReference(name string) (*Reference, bool) {
	if e.isGlobal[name] && e.outer != nil {
		return e.GetRoot().GetReference(name)
	}

	// (cleaned comment)
	if obj, ok := e.store[name]; ok {
		if ref, ok := obj.(*Reference); ok {
			return ref, true
		}
		// (cleaned comment)
		ref := &Reference{Value: &Cell{Value: obj}}
		e.store[name] = ref
		if idx, ok := e.nameToIndex[name]; ok {
			e.indexedStore[idx] = ref
		}
		return ref, true
	}

	// (cleaned comment)
	if e.outer != nil && (!e.IsLocalScope || e.AllowLexicalLookup) {
		ref, ok := e.outer.GetReference(name)
		if ok {
			return ref, true
		}
	}

	// (cleaned comment)
	ref := &Reference{Value: &Cell{Value: NULL}}
	e.store[name] = ref
	idx := len(e.indexedStore)
	e.nameToIndex[name] = idx
	e.indexedStore = append(e.indexedStore, ref)
	return ref, true
}

// (cleaned comment)
func (e *Environment) SetReference(name string, ref *Reference) {
	if e.isGlobal[name] {
		e.GetRoot().SetReference(name, ref)
		return
	}

	// Flatten nested references: if ref.Value.Value is itself a *Reference,
	// follow the chain to the innermost Reference so we never store
	// Ref→Cell→Ref→Cell→… chains. This prevents O(N²) traversal when
	// code like $accum =& $stack->getAccum() is called in a loop.
	// Use pointer-identity check to break circular self-references.
	seen := map[*Reference]bool{ref: true}
	for {
		if inner, ok := ref.Value.Value.(*Reference); ok {
			if seen[inner] {
				break // circular reference
			}
			seen[inner] = true
			ref = inner
		} else {
			break
		}
	}

	e.store[name] = ref
	idx, ok := e.nameToIndex[name]
	if !ok {
		idx = len(e.indexedStore)
		e.nameToIndex[name] = idx
		e.indexedStore = append(e.indexedStore, ref)
	} else {
		e.indexedStore[idx] = ref
	}
}

// (cleaned comment)
func (e *Environment) GetIndex(name string) (int, bool) {
	idx, ok := e.nameToIndex[name]
	return idx, ok
}

// (cleaned comment)
func (e *Environment) GetByIndex(index int) Object {
	if index >= 0 && index < len(e.indexedStore) {
		obj := e.indexedStore[index]
		if ref, ok := obj.(*Reference); ok {
			return ref.Value.Value
		}
		return obj
	}
	return nil
}

// (cleaned comment)
func (e *Environment) SetByIndex(index int, name string, val Object) {
	if e.isGlobal[name] {
		e.GetRoot().SetByIndex(index, name, val)
		return
	}

	if index >= 0 && index < len(e.indexedStore) {
		current := e.indexedStore[index]
		if ref, ok := current.(*Reference); ok {
			// Don't nest Ref→Cell→Ref: if val is a Reference, replace the entry
			if _, isRef := val.(*Reference); !isRef {
				ref.Value.Value = val
				return
			}
		}
		e.indexedStore[index] = val
		e.store[name] = val
	}
}

// (cleaned comment)
func (e *Environment) GetRoot() *Environment {
	curr := e
	for curr.outer != nil {
		curr = curr.outer
	}
	return curr
}

// (cleaned comment)
func (e *Environment) MarkGlobal(name string) {
	if e.isGlobal == nil {
		e.isGlobal = make(map[string]bool)
	}
	e.isGlobal[name] = true
}

// (cleaned comment)
func (e *Environment) GetCurrentContextClass() *Class {
	if e.CurrentContextClass != nil {
		return e.CurrentContextClass
	}
	if e.outer != nil {
		return e.outer.GetCurrentContextClass()
	}
	return nil
}

// SetClass registers a Class object in the separate class namespace (case-insensitive)
// NOTE: Classes are ONLY stored in the classes map, NOT in the main store.
// PHP has separate namespaces for functions and classes, so a class name
// (e.g. WP_Roles) must not overwrite a function with the same lowercase
// name (e.g. wp_roles()). Use GetClassOrInterface() to look up classes.
func (e *Environment) SetClass(name string, c *Class) {
	key := strings.ToLower(name)
	root := e.GetRoot()
	root.classes[key] = c
}

// SetInterface registers an Interface object in the separate class namespace
// NOTE: Interfaces are ONLY stored in the classes map, NOT in the main store.
// See SetClass for rationale.
func (e *Environment) SetInterface(name string, i *Interface) {
	key := strings.ToLower(name)
	root := e.GetRoot()
	root.classes[key] = i
}

// GetClass retrieves a class by name from the class namespace (case-insensitive)
func (e *Environment) GetClass(name string) *Class {
	key := strings.ToLower(name)
	root := e.GetRoot()
	obj, ok := root.classes[key]
	if ok {
		if c, ok := obj.(*Class); ok {
			return c
		}
	}
	return nil
}

// GetClassOrInterface retrieves a class or interface by name from the class namespace (case-insensitive)
func (e *Environment) GetClassOrInterface(name string) (Object, bool) {
	key := strings.ToLower(name)
	root := e.GetRoot()
	obj, ok := root.classes[key]
	return obj, ok
}

// SetBuiltin registers a value as a builtin (usually global)
func (e *Environment) SetBuiltin(name string, val Object) {
	e.GetRoot().Set(name, val)
}

// GetConstant retrieves a constant value by name
func (e *Environment) GetConstant(name string) (Object, bool) {
	// Check current environment
	if val, ok := e.constants[name]; ok {
		return val, true
	}

	// Constants are usually global, check outer if not found and not root
	if e.outer != nil {
		return e.outer.GetConstant(name)
	}

	return nil, false
}

// DefineConstant sets a constant value if it's not already defined
func (e *Environment) DefineConstant(name string, val Object) bool {
	// Constants defined via define() are always global in PHP
	root := e.GetRoot()

	if _, ok := root.constants[name]; ok {
		return false // Already defined
	}

	root.constants[name] = val
	return true
}

// AllVars returns all variables in the current environment
func (e *Environment) AllVars() map[string]Object {
	res := make(map[string]Object)
	for k, v := range e.store {
		res[k] = v
	}
	return res
}

// AllConstants returns all constants in the environment
func (e *Environment) AllConstants() map[string]Object {
	res := make(map[string]Object)
	for k, v := range e.constants {
		res[k] = v
	}
	return res
}

// LocalStore returns the raw store map for the current scope only.
// This is used by the evaluator to clean up local variables at scope exit,
// triggering __destruct on objects whose reference count drops to zero.
func (e *Environment) LocalStore() map[string]Object {
	return e.store
}
