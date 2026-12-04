package object

import (
	"bytes"
	"fmt"
	"github.com/tang30000/gophp/pkg/ast"
	"io"
	"math"
	"net"
	"os"
	"strings"
	"time"
)

// (cleaned comment)
type ObjectType string

const (
	INTEGER_OBJ               = "INTEGER"
	FLOAT_OBJ                 = "FLOAT"
	STRING_OBJ                = "STRING"
	BOOLEAN_OBJ               = "BOOLEAN"
	NULL_OBJ                  = "NULL"
	FUNCTION_OBJ              = "FUNCTION"
	RETURN_OBJ                = "RETURN"
	BUILTIN_OBJ               = "BUILTIN"
	ERROR_OBJ                 = "ERROR"
	ARRAY_OBJ                 = "ARRAY"
	HASH_OBJ                  = "HASH"
	EXIT_OBJ                  = "EXIT"
	GLOBAL_ARRAY_OBJ          = "GLOBAL_ARRAY"
	CLASS_OBJ                 = "CLASS"
	INSTANCE_OBJ              = "INSTANCE"
	BOUND_METHOD_OBJ          = "BOUND_METHOD"
	BOUND_STATIC_METHOD_OBJ   = "BOUND_STATIC_METHOD"
	MISSING_MEMBER_OBJ        = "MISSING_MEMBER"
	MISSING_STATIC_MEMBER_OBJ = "MISSING_STATIC_MEMBER"
	INTERFACE_OBJ             = "INTERFACE"
	TRAIT_OBJ                 = "TRAIT"
	THROW_OBJ                 = "THROW"
	REFERENCE_OBJ             = "REFERENCE"
	RESOURCE_OBJ              = "RESOURCE"
	GENERATOR_OBJ             = "GENERATOR"
)

// Visibility levels
const (
	VISIBILITY_PUBLIC = iota
	VISIBILITY_PROTECTED
	VISIBILITY_PRIVATE
)

// (cleaned comment)
// (cleaned comment)
type Object interface {
	Type() ObjectType
	Inspect() string
	ToPHPString() string
	ToPHPBytes() []byte
}

// HashKey provides a unique value for objects that can be used as hash keys
type HashKey struct {
	Type  ObjectType
	Value uint64
}

type Hashable interface {
	HashKey() HashKey
}

// (cleaned comment)
type Integer struct {
	Value int64
}

func (i *Integer) Type() ObjectType    { return INTEGER_OBJ }
func (i *Integer) Inspect() string     { return fmt.Sprintf("%d", i.Value) }
func (i *Integer) ToPHPString() string { return fmt.Sprintf("%d", i.Value) }
func (i *Integer) HashKey() HashKey {
	return HashKey{Type: i.Type(), Value: uint64(i.Value)}
}
func (i *Integer) ToPHPBytes() []byte { return []byte(i.ToPHPString()) }

// Float represents a floating-point literal.
type Float struct {
	Value float64
}

func (f *Float) Type() ObjectType    { return FLOAT_OBJ }
func (f *Float) Inspect() string     { return fmt.Sprintf("%g", f.Value) }
func (f *Float) ToPHPString() string { return fmt.Sprintf("%g", f.Value) }
func (f *Float) HashKey() HashKey {
	// Use math.Float64bits to get uint64 representation for hashing
	return HashKey{Type: FLOAT_OBJ, Value: math.Float64bits(f.Value)}
}
func (f *Float) ToPHPBytes() []byte { return []byte(f.ToPHPString()) }

// (cleaned comment)
type String struct {
	Value    string
	RawBytes []byte // If set, binary-safe content (takes priority over Value)
}

func (s *String) Type() ObjectType    { return STRING_OBJ }
func (s *String) Inspect() string     { return s.Value }
func (s *String) ToPHPString() string { return s.Value }
func (s *String) HashKey() HashKey {
	h := uint64(0)
	for i := 0; i < len(s.Value); i++ {
		h = 31*h + uint64(s.Value[i])
	}
	return HashKey{Type: s.Type(), Value: h}
}

// @PROTECTED: BINARY_SAFE_STRING - RawBytes takes priority for binary content.
func (s *String) ToPHPBytes() []byte {
	if s.RawBytes != nil {
		return s.RawBytes
	}
	return []byte(s.Value)
}

// (cleaned comment)
type Boolean struct {
	Value bool
}

func (b *Boolean) Type() ObjectType { return BOOLEAN_OBJ }
func (b *Boolean) Inspect() string {
	if b.Value {
		return "1"
	}
	return ""
}
func (b *Boolean) ToPHPString() string {
	if b.Value {
		return "1"
	}
	return ""
}
func (b *Boolean) HashKey() HashKey {
	var value uint64
	if b.Value {
		value = 1
	} else {
		value = 0
	}
	return HashKey{Type: b.Type(), Value: value}
}
func (b *Boolean) ToPHPBytes() []byte { return []byte(b.ToPHPString()) }

// (cleaned comment)
type Function struct {
	Parameters       []*ast.Parameter
	FreeVariables    []*ast.Parameter
	Body             *ast.BlockStatement
	Env              *Environment
	OwnerClass       *Class
	BindScope        *Class                // Closure::bind scope (for accessing private/protected)
	BoundThis        *Instance             // Closure::bindTo $newThis (rebound $this)
	BuiltinFn        BuiltinFunction       // Built-in implementation (optional)
	IsAbstract       bool                  // Abstract method flag
	IsFinal          bool                  // NEW: Final method flag
	Namespace        string                // NEW: definition-time namespace
	Aliases          map[string]string     // NEW: definition-time use aliases
	StaticVars       map[string]*Reference // NEW: persistent static variables
	ReferenceArgs    []bool                // Which arguments are passed by reference (for builtins)
	ReturnsReference bool                  // NEW: Returns by reference (function &foo())
	ArrowExpr        ast.Expression        // NEW: arrow function body expression (fn($x) => expr)
	IsGenerator      bool                  // true if this function contains yield
	GeneratorChecked bool                  // true if we've already checked for yield
	Name             string                // function/method name for __FUNCTION__
	ReturnType       string                // return type hint (e.g. "string", "void", "?int")
}

func NewBuiltinMethod(fn BuiltinFunction, refArgs []bool) *Function {
	return &Function{
		BuiltinFn:     fn,
		ReferenceArgs: refArgs,
	}
}

func (f *Function) Type() ObjectType    { return FUNCTION_OBJ }
func (f *Function) ToPHPString() string { return "Closure" }
func (f *Function) ToPHPBytes() []byte  { return []byte(f.ToPHPString()) }

func (f *Function) Inspect() string {
	var out bytes.Buffer

	params := []string{}
	for _, p := range f.Parameters {
		params = append(params, p.String())
	}

	out.WriteString("function")
	out.WriteString("(")
	out.WriteString(strings.Join(params, ", "))
	out.WriteString(") ")

	if len(f.FreeVariables) > 0 {
		out.WriteString("use (")
		vars := []string{}
		for _, v := range f.FreeVariables {
			vars = append(vars, v.String())
		}
		out.WriteString(strings.Join(vars, ", "))
		out.WriteString(") ")
	}

	out.WriteString("{\n")
	out.WriteString(f.Body.String())
	out.WriteString("\n}")

	return out.String()
}

// (cleaned comment)
type ReturnValue struct {
	Value Object
}

func (rv *ReturnValue) Type() ObjectType    { return RETURN_OBJ }
func (rv *ReturnValue) Inspect() string     { return rv.Value.Inspect() }
func (rv *ReturnValue) ToPHPString() string { return rv.Value.ToPHPString() }
func (rv *ReturnValue) ToPHPBytes() []byte  { return rv.Value.ToPHPBytes() }

// (cleaned comment)
// BuiltinParams holds parameters for builtin functions
type BuiltinParams struct {
	Writer   io.Writer
	Args     []Object
	Env      *Environment
	Context  interface{}
	Instance *Instance
}

type Evaluator interface {
	CallConstructor(instance *Instance, args []Object, env *Environment, out io.Writer) Object
	ObjectToString(obj Object, env *Environment, out io.Writer) string
}

type BuiltinFunction func(params BuiltinParams) Object

// (cleaned comment)
type Builtin struct {
	Fn            BuiltinFunction
	MaxArgs       int
	IsNativeFast  bool
	ReferenceArgs []bool // Which arguments are passed by reference
}

func (b *Builtin) Type() ObjectType    { return BUILTIN_OBJ }
func (b *Builtin) Inspect() string     { return "builtin function" }
func (b *Builtin) ToPHPString() string { return "builtin function" }
func (b *Builtin) ToPHPBytes() []byte  { return []byte(b.ToPHPString()) }

// (cleaned comment)
type Error struct {
	Message  string
	Line     int
	Column   int
	Filename string
}

func (e *Error) Type() ObjectType { return ERROR_OBJ }
func (e *Error) Inspect() string {
	loc := ""
	if e.Line > 0 {
		loc = fmt.Sprintf(" in source on line %d, column %d", e.Line, e.Column)
	}
	if e.Filename != "" {
		if loc == "" {
			loc = " in " + e.Filename
		} else {
			loc += " in " + e.Filename
		}
	}
	return e.Message + loc
}
func (e *Error) ToPHPString() string { return e.Message }
func (e *Error) ToPHPBytes() []byte  { return []byte(e.ToPHPString()) }

// ArrayData holds the common data for both indexed and associative arrays
type ArrayData struct {
	Elements []Object
	Pairs    map[HashKey]HashPair
	Keys     []HashKey
	RefCount int
}

// (cleaned comment)
type Array struct {
	Data    *ArrayData
	Pointer int
}

func (ao *Array) Type() ObjectType    { return ARRAY_OBJ }
func (ao *Array) ToPHPString() string { return "Array" }
func (ao *Array) ToPHPBytes() []byte  { return []byte(ao.ToPHPString()) }

func (ao *Array) Inspect() string {
	var out bytes.Buffer

	elements := []string{}
	if ao.Data != nil {
		for _, e := range ao.Data.Elements {
			elements = append(elements, e.Inspect())
		}
	}

	out.WriteString("[")
	out.WriteString(strings.Join(elements, ", "))
	out.WriteString("]")

	return out.String()
}

// Clone returns a new Array pointing to the same data, incrementing RefCount
func (ao *Array) Clone() *Array {
	if ao.Data != nil {
		ao.Data.RefCount++
	}
	return &Array{
		Data:    ao.Data,
		Pointer: ao.Pointer,
	}
}

// Detach ensures the Array has its own unique copy of the data (CoW)
func (ao *Array) Detach() {
	if ao.Data == nil {
		ao.Data = &ArrayData{RefCount: 1}
		return
	}
	if ao.Data.RefCount <= 1 {
		return
	}

	ao.Data.RefCount--
	newElements := make([]Object, len(ao.Data.Elements))
	for i, el := range ao.Data.Elements {
		newElements[i] = cloneNestedValue(el)
	}

	newPairs := make(map[HashKey]HashPair)
	for k, v := range ao.Data.Pairs {
		newPairs[k] = HashPair{Key: v.Key, Value: cloneNestedValue(v.Value)}
	}
	newKeys := make([]HashKey, len(ao.Data.Keys))
	copy(newKeys, ao.Data.Keys)

	ao.Data = &ArrayData{
		Elements: newElements,
		Pairs:    newPairs,
		Keys:     newKeys,
		RefCount: 1,
	}
}

// GetReference returns a Reference to an element in the array.
func (ao *Array) GetReference(index int) *Reference {
	if ao.Data == nil || index < 0 || index >= len(ao.Data.Elements) {
		return nil
	}

	obj := ao.Data.Elements[index]
	if ref, ok := obj.(*Reference); ok {
		return ref
	}

	// (cleaned comment)
	ao.Detach()

	// (cleaned comment)
	obj = ao.Data.Elements[index]

	// (cleaned comment)
	ref := &Reference{Value: &Cell{Value: obj}}
	ao.Data.Elements[index] = ref
	return ref
}

// HashPair represents a key-value pair in a hash
type HashPair struct {
	Key   Object
	Value Object
}

// HashData is now an alias for ArrayData
type HashData = ArrayData

// Hash represents PHP associative arrays
type Hash struct {
	Data    *HashData
	Pointer int
}

func (h *Hash) Type() ObjectType    { return HASH_OBJ }
func (h *Hash) ToPHPString() string { return "Array" }
func (h *Hash) ToPHPBytes() []byte  { return []byte(h.ToPHPString()) }

func (h *Hash) Inspect() string {
	var out bytes.Buffer

	pairs := []string{}
	if h.Data != nil {
		for _, key := range h.Data.Keys {
			pair := h.Data.Pairs[key]
			pairs = append(pairs, fmt.Sprintf("%s => %s",
				pair.Key.Inspect(), pair.Value.Inspect()))
		}
	}

	out.WriteString("[")
	out.WriteString(strings.Join(pairs, ", "))
	out.WriteString("]")

	return out.String()
}

// Clone returns a new Hash pointing to the same data, incrementing RefCount
func (h *Hash) Clone() *Hash {
	if h.Data != nil {
		h.Data.RefCount++
	}
	return &Hash{
		Data:    h.Data,
		Pointer: h.Pointer,
	}
}

// Detach ensures the Hash has its own unique copy of the data (CoW)
func (h *Hash) Detach() {
	if h.Data == nil {
		h.Data = &HashData{
			Elements: []Object{},
			Pairs:    make(map[HashKey]HashPair),
			Keys:     []HashKey{},
			RefCount: 1,
		}
		return
	}
	if h.Data.RefCount <= 1 {
		return
	}

	h.Data.RefCount--

	newElements := make([]Object, len(h.Data.Elements))
	for i, el := range h.Data.Elements {
		newElements[i] = cloneNestedValue(el)
	}

	newPairs := make(map[HashKey]HashPair)
	for k, v := range h.Data.Pairs {
		newPairs[k] = HashPair{Key: v.Key, Value: cloneNestedValue(v.Value)}
	}
	newKeys := make([]HashKey, len(h.Data.Keys))
	copy(newKeys, h.Data.Keys)

	h.Data = &ArrayData{
		Elements: newElements,
		Pairs:    newPairs,
		Keys:     newKeys,
		RefCount: 1,
	}
}

// cloneNestedValue performs a deep clone of Array/Hash values to ensure
// complete COW isolation. Unlike Clone() which shares Data with RefCount,
// this creates an entirely independent copy with its own Data.
// References PRESERVE their identity (same Cell) because PHP semantics
// require that array(&$x) copies still point to the same $x.
func cloneNestedValue(val Object) Object {
	switch v := val.(type) {
	case *Array:
		return v.DeepClone()
	case *Hash:
		return v.DeepClone()
	case *Reference:
		// Preserve the Reference identity: keep the same Cell so that
		// modifications through the copy affect the original variable.
		// This matches PHP semantics: $a = array(&$x); $b = $a;
		// $b[0] = 'new'; // also changes $x
		return v
	default:
		return val
	}
}

// DeepClone creates a fully independent copy of the Array with its own Data.
// Unlike Clone() which shares Data, this copies all elements recursively.
func (ao *Array) DeepClone() *Array {
	if ao.Data == nil {
		return &Array{Pointer: ao.Pointer}
	}
	newElements := make([]Object, len(ao.Data.Elements))
	for i, el := range ao.Data.Elements {
		newElements[i] = cloneNestedValue(el)
	}
	newPairs := make(map[HashKey]HashPair)
	for k, v := range ao.Data.Pairs {
		newPairs[k] = HashPair{Key: v.Key, Value: cloneNestedValue(v.Value)}
	}
	newKeys := make([]HashKey, len(ao.Data.Keys))
	copy(newKeys, ao.Data.Keys)
	return &Array{
		Data: &ArrayData{
			Elements: newElements,
			Pairs:    newPairs,
			Keys:     newKeys,
			RefCount: 1,
		},
		Pointer: ao.Pointer,
	}
}

// DeepClone creates a fully independent copy of the Hash with its own Data.
// Unlike Clone() which shares Data, this copies all elements recursively.
func (h *Hash) DeepClone() *Hash {
	if h.Data == nil {
		return &Hash{Pointer: h.Pointer}
	}
	newElements := make([]Object, len(h.Data.Elements))
	for i, el := range h.Data.Elements {
		newElements[i] = cloneNestedValue(el)
	}
	newPairs := make(map[HashKey]HashPair)
	for k, v := range h.Data.Pairs {
		newPairs[k] = HashPair{Key: v.Key, Value: cloneNestedValue(v.Value)}
	}
	newKeys := make([]HashKey, len(h.Data.Keys))
	copy(newKeys, h.Data.Keys)
	return &Hash{
		Data: &ArrayData{
			Elements: newElements,
			Pairs:    newPairs,
			Keys:     newKeys,
			RefCount: 1,
		},
		Pointer: h.Pointer,
	}
}

// GetReference returns a Reference to an element in the hash.
func (h *Hash) GetReference(key HashKey) (*Reference, bool) {
	if h.Data == nil {
		return nil, false
	}
	pair, ok := h.Data.Pairs[key]
	if !ok {
		return nil, false
	}

	if ref, ok := pair.Value.(*Reference); ok {
		return ref, true
	}

	// Ensure the container has its own data before creating a reference
	h.Detach()

	// Re-read pair after potential Detach
	pair, _ = h.Data.Pairs[key]

	// Create and store the reference
	ref := &Reference{Value: &Cell{Value: pair.Value}}
	pair.Value = ref
	h.Data.Pairs[key] = pair
	return ref, true
}

// (cleaned comment)
type Null struct{}

func (n *Null) Type() ObjectType    { return NULL_OBJ }
func (n *Null) Inspect() string     { return "null" }
func (n *Null) ToPHPString() string { return "" }
func (n *Null) ToPHPBytes() []byte  { return []byte("") }

// (cleaned comment)
var (
	TRUE  = &Boolean{Value: true}
	FALSE = &Boolean{Value: false}
	NULL  = &Null{}

	// Cached small integers (like Python/Java) to avoid heap allocation
	// WordPress uses 0, 1, 2 etc. millions of times
	intCache [256]*Integer

	// (cleaned comment)
	EmptyString = &String{Value: ""}
)

func init() {
	for i := 0; i < 256; i++ {
		intCache[i] = &Integer{Value: int64(i)}
	}
}

// CachedInteger returns a cached Integer object for small values, or allocates a new one.
func CachedInteger(val int64) *Integer {
	if val >= 0 && val < 256 {
		return intCache[val]
	}
	return &Integer{Value: val}
}

// (cleaned comment)
type Exit struct {
	Value Object // exit status or message
}

func (e *Exit) Type() ObjectType    { return EXIT_OBJ }
func (e *Exit) Inspect() string     { return "exit" }
func (e *Exit) ToPHPString() string { return "" }
func (e *Exit) ToPHPBytes() []byte  { return []byte("") }

// (cleaned comment)
type ThrownValue struct {
	Value Object
}

func (t *ThrownValue) Type() ObjectType    { return THROW_OBJ }
func (t *ThrownValue) Inspect() string     { return t.Value.Inspect() }
func (t *ThrownValue) ToPHPString() string { return t.Value.ToPHPString() }
func (t *ThrownValue) ToPHPBytes() []byte  { return t.Value.ToPHPBytes() }

// (cleaned comment)
// (cleaned comment)

const (
	BREAK_OBJ    = "BREAK"
	CONTINUE_OBJ = "CONTINUE"
)

type Break struct {
	Level int // How many levels to break out of (1 = current loop)
}

func (b *Break) Type() ObjectType    { return BREAK_OBJ }
func (b *Break) Inspect() string     { return "break" }
func (b *Break) ToPHPString() string { return "break" }
func (b *Break) ToPHPBytes() []byte  { return []byte(b.ToPHPString()) }

type Continue struct {
	Level int // How many levels to continue (1 = current loop)
}

func (c *Continue) Type() ObjectType    { return CONTINUE_OBJ }
func (c *Continue) Inspect() string     { return "continue" }
func (c *Continue) ToPHPString() string { return "continue" }
func (c *Continue) ToPHPBytes() []byte  { return []byte(c.ToPHPString()) }

// MissingStaticMember represents a static method not found on a class,
// used to trigger __callStatic magic method.
type MissingStaticMember struct {
	Class *Class
	Name  string
}

func (msm *MissingStaticMember) Type() ObjectType    { return MISSING_STATIC_MEMBER_OBJ }
func (msm *MissingStaticMember) Inspect() string     { return "missing static member " + msm.Name }
func (msm *MissingStaticMember) ToPHPString() string { return "" }
func (msm *MissingStaticMember) ToPHPBytes() []byte  { return []byte("") }

// (cleaned comment)
type GlobalArray struct {
	Env *Environment
}

func (g *GlobalArray) Type() ObjectType    { return GLOBAL_ARRAY_OBJ }
func (g *GlobalArray) Inspect() string     { return "Array\n(\n    [GLOBALS] => *RECURSION*\n)" }
func (g *GlobalArray) ToPHPString() string { return "Array" }
func (g *GlobalArray) ToPHPBytes() []byte  { return []byte(g.ToPHPString()) }

// (cleaned comment)
type Class struct {
	Name             string
	Parent           *Class
	Methods          map[string]*Function
	MethodVisibility map[string]int
	Properties       map[string]Object
	PropVisibility   map[string]int
	Constants        map[string]Object
	ConstVisibility  map[string]int // 0=public, 1=protected, 2=private

	// Static members (class-level, not instance-level)
	StaticProperties map[string]Object    // NEW
	StaticMethods    map[string]*Function // NEW
	MethodOrigNames  map[string]string    // lowercase → original case method name

	// Magic methods cache
	HasGet        bool
	HasSet        bool
	HasCall       bool
	HasCallStatic bool
	HasToString   bool

	// NEW: Interfaces this class implements
	Implements []*Interface
	Traits     []*Trait // NEW: Traits this class uses
	IsAbstract bool     // Abstract class flag
	IsFinal    bool     // NEW: Final class flag
}

// GetMethod searches for a method in the class and its parents
func (c *Class) GetMethod(name string) (*Function, bool) {
	name = strings.ToLower(name)
	if method, ok := c.Methods[name]; ok {
		return method, true
	}
	if method, ok := c.StaticMethods[name]; ok {
		return method, true
	}
	if c.Parent != nil {
		return c.Parent.GetMethod(name)
	}
	return nil, false
}

// GetProperty searches for a property in the class and its parents
func (c *Class) GetProperty(name string) (Object, bool) {
	if val, ok := c.Properties[name]; ok {
		return val, true
	}
	if val, ok := c.StaticProperties[name]; ok {
		return val, true
	}
	if c.Parent != nil {
		return c.Parent.GetProperty(name)
	}
	return nil, false
}

func (c *Class) Type() ObjectType    { return CLASS_OBJ }
func (c *Class) Inspect() string     { return fmt.Sprintf("Class(%s)", c.Name) }
func (c *Class) ToPHPString() string { return c.Name } // Class name as string?
func (c *Class) ToPHPBytes() []byte  { return []byte(c.ToPHPString()) }

// Interface represents a PHP interface (OOP contract)
type Interface struct {
	Name        string
	Methods     map[string]*FunctionSignature
	Constants   map[string]Object
	Parents     []*Interface // Interfaces this interface extends (resolved)
	ExtendNames []string     // FQCN of parent interfaces for lazy resolution
}

// FunctionSignature represents a method signature in an interface
type FunctionSignature struct {
	Name       string
	ParamCount int
	// Future: parameter types, return type for strict type checking
}

func (i *Interface) Type() ObjectType    { return INTERFACE_OBJ }
func (i *Interface) Inspect() string     { return "interface " + i.Name }
func (i *Interface) ToPHPString() string { return i.Inspect() }
func (i *Interface) ToPHPBytes() []byte  { return []byte(i.ToPHPString()) }

// (cleaned comment)
type Instance struct {
	Class      *Class
	Properties map[string]Object

	RefCount int
	// Recursion guards
	InGet        bool
	InSet        bool
	InCall       bool
	InToString   bool
	InDestruct   bool
	InternalData interface{} // For built-in classes (e.g. PDO, MySQLi)
}

func (i *Instance) IncRef() {
	i.RefCount++
}

func (i *Instance) Clone() *Instance {
	newProps := make(map[string]Object)
	for k, v := range i.Properties {
		// Deep copy array/hash values so cloned objects don't share mutable state
		switch val := v.(type) {
		case *Array:
			newProps[k] = val.DeepClone()
		case *Hash:
			newProps[k] = val.DeepClone()
		default:
			newProps[k] = v
		}
	}
	return &Instance{
		Class:        i.Class,
		Properties:   newProps,
		InternalData: i.InternalData,
		RefCount:     1,
	}
}

func (i *Instance) GetReference(name string) *Reference {
	if val, ok := i.Properties[name]; ok {
		if ref, ok := val.(*Reference); ok {
			return ref
		}
		ref := &Reference{Value: &Cell{Value: val}}
		i.Properties[name] = ref
		return ref
	}

	ref := &Reference{Value: &Cell{Value: NULL}}
	i.Properties[name] = ref
	return ref
}

// DecRef is defined in evaluator to avoid circular dependency or use interface
// Actually, object package shouldn't know about Evaluator.
// We might need a Destructor interface or handle it in Evaluator.
// For now, let's just add the field and let Evaluator handle the logic.

func (i *Instance) Type() ObjectType    { return INSTANCE_OBJ }
func (i *Instance) ToPHPString() string { return "Object" }
func (i *Instance) ToPHPBytes() []byte {
	if i.Class.HasToString && !i.InToString {
		// This should technically be handled by Evaluator as it requires environment and writer.
		// For now, return basic "Object" if not in evaluator context.
		// Evaluator's objectToString will handle the magic method.
	}
	return []byte("Object")
}

func (i *Instance) Inspect() string {
	// Guard against circular references (Instance -> Hash -> Instance -> ...)
	if i.InToString {
		return fmt.Sprintf("object(%s) *RECURSION*", i.Class.Name)
	}
	i.InToString = true
	defer func() { i.InToString = false }()

	var out bytes.Buffer
	out.WriteString(fmt.Sprintf("object(%s) (%d) {\n", i.Class.Name, len(i.Properties)))
	for name, val := range i.Properties {
		out.WriteString(fmt.Sprintf("  [\"%s\"]=>\n  %s\n", name, val.Inspect()))
	}
	out.WriteString("}")
	return out.String()
}

// (cleaned comment)
type BoundMethod struct {
	Instance *Instance
	Function *Function
}

func (bm *BoundMethod) Type() ObjectType    { return BOUND_METHOD_OBJ }
func (bm *BoundMethod) Inspect() string     { return bm.Function.Inspect() }
func (bm *BoundMethod) ToPHPString() string { return "Object" }
func (bm *BoundMethod) ToPHPBytes() []byte  { return []byte(bm.ToPHPString()) }

// BoundStaticMethod represents a static method bound to the class it was called on (for LSB)
type BoundStaticMethod struct {
	CalledClass *Class
	Function    *Function
}

func (bsm *BoundStaticMethod) Type() ObjectType    { return BOUND_STATIC_METHOD_OBJ }
func (bsm *BoundStaticMethod) Inspect() string     { return bsm.Function.Inspect() }
func (bsm *BoundStaticMethod) ToPHPString() string { return "Object" }
func (bsm *BoundStaticMethod) ToPHPBytes() []byte  { return []byte(bsm.ToPHPString()) }

// MissingMember represents a property or method not found on an instance,
// allowing deferred magic method dispatch (__get or __call).
type MissingMember struct {
	Instance *Instance
	Name     string
}

func (mm *MissingMember) Type() ObjectType    { return MISSING_MEMBER_OBJ }
func (mm *MissingMember) Inspect() string     { return "missing member " + mm.Name }
func (mm *MissingMember) ToPHPString() string { return "" }
func (mm *MissingMember) ToPHPBytes() []byte  { return []byte("") }

// Trait represents a PHP trait
type Trait struct {
	Name                 string
	Methods              map[string]*Function
	MethodVisibility     map[string]int
	MethodIsStatic       map[string]bool
	Properties           map[string]Object
	PropVisibility       map[string]int
	StaticProperties     map[string]Object // static properties defined in this trait
	StaticPropVisibility map[string]int    // visibility for static properties
}

func (t *Trait) Type() ObjectType    { return TRAIT_OBJ }
func (t *Trait) Inspect() string     { return fmt.Sprintf("Trait(%s)", t.Name) }
func (t *Trait) ToPHPString() string { return t.Name }
func (t *Trait) ToPHPBytes() []byte  { return []byte(t.ToPHPString()) }

// Cell holds the actual Object value for shared storage (references).
type Cell struct {
	Value Object
}

// Reference wraps a Cell to support PHP-style aliases.
type Reference struct {
	Value *Cell
}

func (r *Reference) Type() ObjectType    { return REFERENCE_OBJ }
func (r *Reference) Inspect() string     { return r.Value.Value.Inspect() }
func (r *Reference) ToPHPString() string { return r.Value.Value.ToPHPString() }
func (r *Reference) ToPHPBytes() []byte  { return r.Value.Value.ToPHPBytes() }

// NewArray creates a new Array with the given elements
func NewArray(elements []Object) *Array {
	if elements == nil {
		elements = []Object{}
	}
	return &Array{
		Data: &ArrayData{
			Elements: elements,
			Pairs:    make(map[HashKey]HashPair),
			Keys:     []HashKey{},
			RefCount: 1,
		},
	}
}

// NewHash creates a new empty Hash
func NewHash() *Hash {
	return &Hash{
		Data: &HashData{
			Elements: []Object{},
			Pairs:    make(map[HashKey]HashPair),
			Keys:     []HashKey{},
			RefCount: 1,
		},
	}
}

// NewHashWithData creates a new Hash with the given pairs and keys
func NewHashWithData(pairs map[HashKey]HashPair, keys []HashKey) *Hash {
	return &Hash{
		Data: &HashData{
			Pairs:    pairs,
			Keys:     keys,
			RefCount: 1,
		},
	}
}

// Decell returns the inner value if obj is a Reference, otherwise returns obj.
func Decell(obj Object) Object {
	if ref, ok := obj.(*Reference); ok {
		return ref.Value.Value
	}
	return obj
}

// Resource handles PHP resources like file handles
type Resource struct {
	Id       int
	TypeName string
	Data     interface{}
}

func (r *Resource) Type() ObjectType    { return RESOURCE_OBJ }
func (r *Resource) Inspect() string     { return fmt.Sprintf("Resource id #%d", r.Id) }
func (r *Resource) ToPHPString() string { return fmt.Sprintf("Resource id #%d", r.Id) }
func (r *Resource) ToPHPBytes() []byte  { return []byte(r.ToPHPString()) }

// FileResource handles file-specific resource data
type FileResource struct {
	File *os.File
	Name string
}

func (fr *FileResource) Type() ObjectType    { return RESOURCE_OBJ }
func (fr *FileResource) Inspect() string     { return fmt.Sprintf("Resource id #%p", fr.File) }
func (fr *FileResource) ToPHPString() string { return fmt.Sprintf("Resource id #%p", fr.File) }
func (fr *FileResource) ToPHPBytes() []byte  { return []byte(fr.ToPHPString()) }

// DirResource handles directory-specific resource data
type DirResource struct {
	Path    string
	Entries []os.DirEntry
	Pointer int
}

func (dr *DirResource) Type() ObjectType    { return RESOURCE_OBJ }
func (dr *DirResource) Inspect() string     { return fmt.Sprintf("Directory Resource id #%p", dr) }
func (dr *DirResource) ToPHPString() string { return fmt.Sprintf("Directory Resource id #%p", dr) }
func (dr *DirResource) ToPHPBytes() []byte  { return []byte(dr.ToPHPString()) }

// SocketResource handles network socket resources for fread/fwrite/feof/fclose
type SocketResource struct {
	Conn     net.Conn
	TimedOut bool
	Eof      bool
	Timeout  time.Duration
}

func (sr *SocketResource) Type() ObjectType    { return RESOURCE_OBJ }
func (sr *SocketResource) Inspect() string     { return "Socket Resource" }
func (sr *SocketResource) ToPHPString() string { return "Socket Resource" }
func (sr *SocketResource) ToPHPBytes() []byte  { return []byte(sr.ToPHPString()) }

// YieldValue represents a single yielded key-value pair from a generator.
type YieldValue struct {
	Key   Object
	Value Object
}

// Generator represents a PHP Generator object created by calling a function
// that contains yield expressions. It uses goroutines and channels to
// implement the coroutine-like suspend/resume behavior of PHP generators.
type Generator struct {
	// Communication channels
	yieldCh  chan YieldValue // generator sends yielded values here
	sendCh   chan Object     // caller sends values to generator here (via send())
	doneCh   chan struct{}   // closed when generator finishes
	startCh  chan struct{}   // closed by consumer to signal goroutine to start executing
	cancelCh chan struct{}   // closed to signal generator goroutine to abort (for cleanup)

	// State
	Started    bool   // whether the generator has been started (first next() call)
	Finished   bool   // whether the generator has finished
	Current    Object // current yielded value
	CurrentKey Object // current yielded key
	ReturnVal  Object // return value after generator finishes
	KeyIdx     int64  // auto-increment key index

	// For error propagation
	Err Object // error or thrown exception from generator body
}

// NewGenerator creates a new Generator with initialized channels.
func NewGenerator() *Generator {
	return &Generator{
		yieldCh:    make(chan YieldValue),
		sendCh:     make(chan Object),
		doneCh:     make(chan struct{}),
		startCh:    make(chan struct{}),
		cancelCh:   make(chan struct{}),
		Current:    NULL,
		CurrentKey: CachedInteger(0),
		ReturnVal:  NULL,
		KeyIdx:     0,
	}
}

// YieldCh returns the yield channel for the generator goroutine to send values on.
func (g *Generator) YieldCh() chan<- YieldValue { return g.yieldCh }

// SendCh returns the send channel for the generator goroutine to receive values on.
func (g *Generator) SendCh() <-chan Object { return g.sendCh }

// DoneCh returns the done channel.
func (g *Generator) DoneCh() chan struct{} { return g.doneCh }

// StartCh returns the start channel. The goroutine waits on this before executing.
func (g *Generator) StartCh() <-chan struct{} { return g.startCh }

// CancelCh returns the cancel channel for detecting generator abandonment.
func (g *Generator) CancelCh() <-chan struct{} { return g.cancelCh }

// Close cancels the generator goroutine. Call this to clean up generators
// that were not fully iterated. Safe to call multiple times.
func (g *Generator) Close() {
	if g.Finished {
		return
	}
	g.Finished = true
	// Signal the goroutine to abort
	select {
	case <-g.cancelCh:
		// Already closed
	default:
		close(g.cancelCh)
	}
	// If not started yet, also close startCh so the goroutine doesn't block
	if !g.Started {
		g.Started = true
		select {
		case <-g.startCh:
		default:
			close(g.startCh)
		}
	}
}

// Next advances the generator to the next yield point.
// Returns true if a value was yielded, false if the generator finished.
func (g *Generator) Next() bool {
	if g.Finished {
		return false
	}

	if !g.Started {
		g.Started = true
		// Signal the goroutine to start executing
		close(g.startCh)
	} else {
		// Send nil to resume the generator (no value sent via send())
		g.sendCh <- NULL
	}

	// Wait for the next yield or completion
	select {
	case yv, ok := <-g.yieldCh:
		if !ok {
			// Channel closed - generator finished
			g.Finished = true
			return false
		}
		g.Current = yv.Value
		g.CurrentKey = yv.Key
		return true
	case <-g.doneCh:
		g.Finished = true
		return false
	}
}

// Send sends a value to the generator and advances to the next yield point.
func (g *Generator) Send(val Object) bool {
	if g.Finished {
		return false
	}

	if !g.Started {
		// First call to send() starts the generator, value is ignored per PHP spec
		g.Started = true
		close(g.startCh)
	} else {
		g.sendCh <- val
	}

	select {
	case yv, ok := <-g.yieldCh:
		if !ok {
			g.Finished = true
			return false
		}
		g.Current = yv.Value
		g.CurrentKey = yv.Key
		return true
	case <-g.doneCh:
		g.Finished = true
		return false
	}
}

// Valid returns true if the generator has a current value (not finished).
func (g *Generator) Valid() bool {
	if !g.Started {
		// PHP: calling valid() on a not-yet-started generator starts it
		return g.Next()
	}
	return !g.Finished
}

func (g *Generator) Type() ObjectType    { return GENERATOR_OBJ }
func (g *Generator) Inspect() string     { return "Generator Object" }
func (g *Generator) ToPHPString() string { return "Generator Object" }
func (g *Generator) ToPHPBytes() []byte  { return []byte(g.ToPHPString()) }
