package evaluator

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"time"
)

// orderedMap preserves key insertion order for JSON encoding (PHP arrays are ordered)
type orderedMap struct {
	keys   []string
	values map[string]interface{}
}

func (om *orderedMap) MarshalJSON() ([]byte, error) {
	buf := []byte{'{'}
	for i, key := range om.keys {
		if i > 0 {
			buf = append(buf, ',')
		}
		keyBytes, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		buf = append(buf, keyBytes...)
		buf = append(buf, ':')
		valBytes, err := json.Marshal(om.values[key])
		if err != nil {
			return nil, err
		}
		buf = append(buf, valBytes...)
	}
	buf = append(buf, '}')
	return buf, nil
}

func objectToRaw(obj object.Object) interface{} {
	// Unwrap Reference (e.g. from foreach by-ref)
	if ref, ok := obj.(*object.Reference); ok {
		obj = ref.Value.Value
	}
	switch o := obj.(type) {
	case *object.Integer:
		return o.Value
	case *object.Float:
		return o.Value
	case *object.String:
		return o.Value
	case *object.Boolean:
		return o.Value
	case *object.Null:
		return nil
	case *object.Array:
		results := make([]interface{}, len(o.Data.Elements))
		for i, el := range o.Data.Elements {
			results[i] = objectToRaw(el)
		}
		return results
	case *object.Hash:
		om := &orderedMap{keys: make([]string, 0, len(o.Data.Keys)), values: make(map[string]interface{})}
		for _, hk := range o.Data.Keys {
			pair := o.Data.Pairs[hk]
			key := pair.Key.ToPHPString()
			om.keys = append(om.keys, key)
			om.values[key] = objectToRaw(pair.Value)
		}
		return om
	case *object.Instance:
		// PHP objects (e.g. stdClass from (object)$array) serialize as JSON objects
		om := &orderedMap{keys: make([]string, 0, len(o.Properties)), values: make(map[string]interface{})}
		for k, v := range o.Properties {
			om.keys = append(om.keys, k)
			om.values[k] = objectToRaw(v)
		}
		return om
	default:
		return o.ToPHPString()
	}
}

// ObjectToRawKey converts an object to a string suitable for a hash key without Inspect() quotes
func ObjectToRawKey(obj object.Object) string {
	switch o := obj.(type) {
	case *object.String:
		return o.Value
	case *object.Integer:
		return fmt.Sprintf("%d", o.Value)
	case *object.Boolean:
		if o.Value {
			return "1"
		}
		return "0"
	case *object.Null:
		return ""
	case *object.Float:
		return fmt.Sprintf("%g", o.Value)
	default:
		return o.ToPHPString()
	}
}

// ObjectToRaw converts an object to raw Go types
func ObjectToRaw(obj object.Object) interface{} {
	switch o := obj.(type) {
	case *object.Integer:
		return o.Value
	case *object.String:
		return o.Value
	case *object.Boolean:
		return o.Value
	case *object.Null:
		return nil
	case *object.Array:
		results := make([]interface{}, len(o.Data.Elements))
		for i, el := range o.Data.Elements {
			results[i] = ObjectToRaw(el)
		}
		return results
	case *object.Hash:
		results := make(map[string]interface{})
		for _, pair := range o.Data.Pairs {
			results[ObjectToRawKey(pair.Key)] = ObjectToRaw(pair.Value)
		}
		return results
	default:
		return o.ToPHPString()
	}
}

func rawToObject(val interface{}) object.Object {
	switch v := val.(type) {
	case int64:
		return &object.Integer{Value: v}
	case int:
		return &object.Integer{Value: int64(v)}
	case float64:
		// JSON numbers are decoded as float64 by Go's json.Unmarshal
		// If the value is a whole number, treat it as Integer (PHP behavior)
		if v == float64(int64(v)) {
			return &object.Integer{Value: int64(v)}
		}
		return &object.Float{Value: v}
	case string:
		return &object.String{Value: v}
	case bool:
		if v {
			return object.TRUE
		}
		return object.FALSE
	case nil:
		return object.NULL
	case []interface{}:
		elements := make([]object.Object, len(v))
		for i, item := range v {
			elements[i] = rawToObject(item)
		}
		return object.NewArray(elements)
	case map[string]interface{}:
		hash := object.NewHash()
		for k, item := range v {
			key := &object.String{Value: k}
			hKey := key.HashKey()
			hash.Data.Pairs[hKey] = object.HashPair{Key: key, Value: rawToObject(item)}
			hash.Data.Keys = append(hash.Data.Keys, hKey)
		}
		return hash
	default:
		return &object.String{Value: fmt.Sprintf("%v", v)}
	}
}

func rawToInstanceRecursive(val interface{}) object.Object {
	switch v := val.(type) {
	case map[string]interface{}:
		instance := &object.Instance{Class: sharedStdClass, Properties: make(map[string]object.Object)}
		for k, item := range v {
			instance.Properties[k] = rawToInstanceRecursive(item)
		}
		return instance
	case []interface{}:
		elements := make([]object.Object, len(v))
		for i, item := range v {
			elements[i] = rawToInstanceRecursive(item)
		}
		return object.NewArray(elements)
	default:
		return rawToObject(val)
	}
}

func (e *Evaluator) SessionStart(out io.Writer) {
	if e.SessionID == "" {
		e.SessionID = generateSessionID()
	}

	// In a real implementation, we would load data from SessionManager based on SessionID
	// For now, it's just in-memory
	if e.SessionData == nil {
		e.SessionData = make(map[string]object.Object)
	}

	// Populate $_SESSION if we haven't already
	// (Typically handled by the web environment injector, but start can trigger it)
}

func generateSessionID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (e *Evaluator) newError(node ast.Node, format string, a ...interface{}) *object.Error {
	line, col := 0, 0
	filename := e.currentFile()
	if node != nil {
		line, col = node.Position()
		if node.Filename() != "" {
			filename = node.Filename()
		}
	}
	return &object.Error{
		Message:  fmt.Sprintf(format, a...),
		Line:     line,
		Column:   col,
		Filename: filename,
	}
}

// RunShutdownFunctions executes all registered shutdown functions
func (e *Evaluator) RunShutdownFunctions(env *object.Environment, out io.Writer) {
	rootEnv := env.GetRoot()

	// Shutdown functions can register more shutdown functions
	for len(e.shutdownFuncs) > 0 {
		funcs := e.shutdownFuncs
		e.shutdownFuncs = nil // Clear for this iteration

		for _, sf := range funcs {
			e.applyFunction(nil, sf.Callback, sf.Args, rootEnv, out)
		}
	}
}

// @PROTECTED: OB_AUTO_FLUSH - PHP auto-flushes all ob buffers at script shutdown.
// This is essential for Adminer and any PHP script that relies on implicit ob_end_flush.
// Buffers are flushed in LIFO order, each handler is called if registered.
func (e *Evaluator) flushAllOBBuffers(env *object.Environment, out io.Writer) {
	for e.obLevel > 0 {
		content := e.obBuffers[len(e.obBuffers)-1]
		handler := e.obHandlers[len(e.obHandlers)-1]

		e.obBuffers = e.obBuffers[:len(e.obBuffers)-1]
		e.obHandlers = e.obHandlers[:len(e.obHandlers)-1]
		e.obLevel--

		output := content
		if handler != nil && handler != object.NULL {
			// Resolve string handler name to builtin function
			hFunc := handler
			if hStr, ok := handler.(*object.String); ok {
				if b, found := builtins[hStr.Value]; found {
					hFunc = b
				}
			}
			// Call handler with buffer content
			res := e.applyFunction(nil, hFunc, []object.Object{&object.String{RawBytes: content}}, env, out)
			output = e.objectToBytes(res, env, out)
		}

		// Write to parent buffer or directly to output
		if e.obLevel > 0 {
			e.obBuffers[len(e.obBuffers)-1] = append(e.obBuffers[len(e.obBuffers)-1], output...)
		} else {
			out.Write(output)
		}
	}
}

func (e *Evaluator) pushFile(filename string) {
	e.fileStack = append(e.fileStack, filename)
}

func (e *Evaluator) popFile() {
	if len(e.fileStack) > 0 {
		e.fileStack = e.fileStack[:len(e.fileStack)-1]
	}
}

func (e *Evaluator) currentFile() string {
	if len(e.fileStack) > 0 {
		return e.fileStack[len(e.fileStack)-1]
	}
	return ""
}

func (e *Evaluator) evalIncludeExpression(node *ast.IncludeExpression, env *object.Environment, out io.Writer) object.Object {
	pathObj := e.Eval(node.Path, env, out)
	if isError(pathObj) {
		return pathObj
	}

	pathStr := e.objectToString(pathObj, env, out)

	return e.evalInclude(pathStr, env, out, node.Once, node.MustExist)
}

// (cleaned comment)
func (e *Evaluator) evalInclude(path string, env *object.Environment, out io.Writer, once bool, mustExist bool) object.Object {
	absPath, relPath, safe := e.CheckSafePath(path)
	if !safe {
		// (cleaned comment)
		if mustExist {
			return &object.Error{Message: fmt.Sprintf("require(%s): Failed to open stream: Operation not permitted", relPath)}
		}
		fmt.Fprintf(out, "<br /><b>Warning</b>: include(%s): Failed to open stream: Operation not permitted<br />\n", relPath)
		return object.FALSE
	}

	// (cleaned comment)
	if once && e.includedFiles[absPath] {
		return object.TRUE
	}

	// (cleaned comment)
	e.includedFiles[absPath] = true

	// (cleaned comment)
	res := e.ProcessExecution(absPath, env, out)

	// Exit must always propagate - it's not a regular error
	if _, ok := res.(*object.Exit); ok {
		return res
	}

	if isError(res) {
		if mustExist {
			return res
		}
		// Convert fatal error to warning for include
		fmt.Fprintf(out, "<br /><b>Warning</b>: include(%s): %s<br />\n", path, res.Inspect())
		return object.FALSE
	}

	return res
}
