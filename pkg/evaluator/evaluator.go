package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/lexer"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/parser"
	"github.com/tang30000/gophp/pkg/session"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var regexCache = NewLRUCache(200) // LRU: cap 200 compiled regex patterns

// CachedScript stores a parsed AST and its file modification time.
type CachedScript struct {
	Program *ast.Program
	Mtime   time.Time
}

// ShutdownFunction represents a callback registered via register_shutdown_function
type ShutdownFunction struct {
	Callback object.Object
	Args     []object.Object
}

var opCache = NewLRUCache(500) // LRU: cap 500 parsed ASTs

// (cleaned comment)
type Evaluator struct {
	SessionManager  *session.Manager
	Request         *http.Request
	RootDir         string
	tempFiles       []string
	generators      []*object.Generator // Track generators for per-request cleanup
	includedFiles   map[string]bool
	fileStack       []string // Current file execution stack for error reporting
	ConfigOverrides map[string]string
	shutdownFuncs   []ShutdownFunction
	Timezone        *time.Location
	resourceCounter int
	resources       map[int]object.Object

	// Session data
	SessionID     string
	SessionData   map[string]object.Object
	SessionActive bool
	SessionName   string

	// Session cookie parameters (configurable via session_set_cookie_params)
	SessionCookieLifetime int64
	SessionCookiePath     string
	SessionCookieDomain   string
	SessionCookieSecure   bool
	SessionCookieHttpOnly bool
	SessionCookieSameSite string

	// Recursion tracking
	recursionDepth     int             // PHP-level function nesting depth
	evalStackDepth     int             // Go-level AST evaluation depth
	callStack          []string        // PHP function/method call stack for debug_backtrace
	autoloadingClasses map[string]bool // Prevent recursive autoloading of the same class

	// String state for strtok()
	StrtokState string

	// Output buffering
	obLevel    int
	obBuffers  [][]byte
	obHandlers []object.Object

	// HTTP response headers set by PHP header() calls
	ResponseHeaders    map[string][]string
	ResponseStatusCode int
	ResponseCookies    []http.Cookie

	// Temp directory isolation
	appTempDir     string // Per-app persistent temp dir (survives requests)
	requestTempDir string // Per-request temp dir (auto-cleaned on request end)

	// Raw HTTP request body for php://input support
	RawRequestBody []byte
}

// Helper methods for defer without closure allocation
func (e *Evaluator) decRecursionDepth() { e.recursionDepth-- }

func (e *Evaluator) pushCallStack(name string) {
	e.callStack = append(e.callStack, name)
}

func (e *Evaluator) popCallStack() {
	if len(e.callStack) > 0 {
		e.callStack = e.callStack[:len(e.callStack)-1]
	}
}
func (e *Evaluator) decEvalStackDepth() { e.evalStackDepth-- }

// (cleaned comment)
func New() *Evaluator {
	// (cleaned comment)
	sessionName := config.Get().GetValue("session.name")
	if sessionName == "" {
		sessionName = "PHPSESSID"
	}

	return &Evaluator{
		includedFiles:   make(map[string]bool),
		ConfigOverrides: make(map[string]string),
		Timezone:        time.UTC,

		resources:             make(map[int]object.Object),
		resourceCounter:       1,
		SessionData:           make(map[string]object.Object),
		SessionName:           sessionName,
		SessionCookiePath:     "/",
		SessionCookieHttpOnly: true,
		SessionCookieSameSite: "Lax",
		ResponseHeaders:       make(map[string][]string),
	}
}

// (cleaned comment)
func (e *Evaluator) Cleanup() {
	for _, path := range e.tempFiles {
		os.Remove(path)
	}
	e.tempFiles = nil

	// Close any open resources (like file handles)
	for id, res := range e.resources {
		if r, ok := res.(*object.Resource); ok {
			if r.Type() == object.RESOURCE_OBJ && r.TypeName == "stream" {
				if f, ok := r.Data.(*os.File); ok {
					f.Close()
				}
			}
		}
		delete(e.resources, id)
	}

	// Clean up per-request temp directory (and all files within it)
	if e.requestTempDir != "" {
		os.RemoveAll(e.requestTempDir)
		e.requestTempDir = ""
	}

	// Close all orphaned generators to prevent goroutine leaks
	for _, gen := range e.generators {
		gen.Close()
	}
	e.generators = nil
}

// (cleaned comment)
func (e *Evaluator) IsUploadedFile(path string) bool {
	absPath, _ := filepath.Abs(path)
	for _, f := range e.tempFiles {
		if f == absPath {
			return true
		}
	}
	return false
}

// (cleaned comment)
func (e *Evaluator) RemoveTempFile(path string) {
	absPath, _ := filepath.Abs(path)
	for i, f := range e.tempFiles {
		if f == absPath {
			e.tempFiles = append(e.tempFiles[:i], e.tempFiles[i+1:]...)
			break
		}
	}
}

// GetConfig returns a configuration value, checking overrides first
func (e *Evaluator) GetConfig(key string) string {
	key = strings.ToLower(key)
	if val, ok := e.ConfigOverrides[key]; ok {
		return val
	}
	return config.Get().GetValue(key)
}

// GetConfigInt returns a configuration integer value, checking overrides first
func (e *Evaluator) GetConfigInt(key string) int {
	valStr := e.GetConfig(key)
	i, _ := strconv.Atoi(valStr)
	return i
}

// GetConfigBool returns a configuration boolean value, checking overrides first
func (e *Evaluator) GetConfigBool(key string) bool {
	val := strings.ToLower(e.GetConfig(key))
	return val == "on" || val == "1" || val == "true" || val == "yes"
}

// CheckSafePath verifies if the path is safe to access (within WebRoot).
// Implements PHP's include path resolution:
//   - Paths starting with ./ or ../ resolve relative to CWD (= entry script's directory)
//   - Bare relative paths: first try CWD, then the including file's directory
//   - Absolute paths: used directly
//
// Returns: absolutePath, relativePathForDisplay, isSafe
func (e *Evaluator) CheckSafePath(inputPath string) (string, string, bool) {
	// 1. CLI / Admin Mode: If RootDir is empty, bypass all security checks
	if e.RootDir == "" {
		if filepath.IsAbs(inputPath) {
			absPath, err := filepath.Abs(inputPath)
			if err != nil {
				return inputPath, inputPath, false
			}
			return absPath, inputPath, true
		}

		// In CLI mode, CWD = entry script's directory (first file on stack),
		// or OS working directory if no file stack
		cwd, _ := os.Getwd()
		if len(e.fileStack) > 0 {
			cwd = filepath.Dir(e.fileStack[0])
		}

		if strings.HasPrefix(inputPath, "./") || strings.HasPrefix(inputPath, "../") ||
			strings.HasPrefix(inputPath, `.\`) || strings.HasPrefix(inputPath, `..\`) {
			// ./ and ../ paths: resolve relative to CWD
			absPath, err := filepath.Abs(filepath.Join(cwd, inputPath))
			if err != nil {
				return inputPath, inputPath, false
			}
			return absPath, inputPath, true
		}

		// Bare relative path: try CWD first, then including file's directory
		candidate := filepath.Join(cwd, inputPath)
		if _, err := os.Stat(candidate); err == nil {
			absPath, _ := filepath.Abs(candidate)
			return absPath, inputPath, true
		}
		// Try including file's directory
		if curFile := e.currentFile(); curFile != "" {
			candidate = filepath.Join(filepath.Dir(curFile), inputPath)
			if _, err := os.Stat(candidate); err == nil {
				absPath, _ := filepath.Abs(candidate)
				return absPath, inputPath, true
			}
		}
		// Final fallback: resolve relative to OS cwd
		absPath, err := filepath.Abs(inputPath)
		if err != nil {
			return inputPath, inputPath, false
		}
		return absPath, inputPath, true
	}

	absRoot, _ := filepath.Abs(e.RootDir) // e.RootDir is WebRoot

	// Determine CWD: In PHP web mode, CWD is the directory of the entry script
	// (the first file on the file stack). This is what ./ and ../ are relative to.
	cwd := absRoot // Default to WebRoot if no file stack
	if len(e.fileStack) > 0 {
		cwd = filepath.Dir(e.fileStack[0]) // Entry script's directory
	}

	targetPath := inputPath
	if !filepath.IsAbs(inputPath) {
		if strings.HasPrefix(inputPath, "./") || strings.HasPrefix(inputPath, "../") ||
			strings.HasPrefix(inputPath, `.\`) || strings.HasPrefix(inputPath, `..\`) {
			// Paths with ./ or ../ : resolve relative to CWD (PHP behavior)
			targetPath = filepath.Join(cwd, inputPath)
		} else {
			// Bare relative path (e.g. "functions.inc.php"):
			// PHP search order: include_path (default "."), then calling file's directory
			// 1. First try: resolve relative to CWD (simulates include_path ".")
			candidate := filepath.Join(cwd, inputPath)
			if _, err := os.Stat(candidate); err == nil {
				targetPath = candidate
			} else {
				// 2. Then try: resolve relative to the including file's directory
				currentDir := ""
				if curFile := e.currentFile(); curFile != "" {
					currentDir = filepath.Dir(curFile)
				}
				if currentDir != "" {
					targetPath = filepath.Join(currentDir, inputPath)
				} else {
					// Fallback: resolve relative to WebRoot
					targetPath = filepath.Join(absRoot, inputPath)
				}
			}
		}
	}

	absPath, err := filepath.Abs(targetPath)
	if err != nil {
		return "", inputPath, false
	}

	// 1. Rel Check for Escape (Must be inside WebRoot or gophp_system/tmp)
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil || strings.HasPrefix(rel, "..") {
		// Allow access to gophp_system/tmp (sandboxed temp directory for PHP scripts)
		gophpTmp := filepath.Clean(e.getGoPHPTempDir())
		if strings.HasPrefix(strings.ToLower(absPath), strings.ToLower(gophpTmp)+string(filepath.Separator)) ||
			strings.EqualFold(absPath, gophpTmp) {
			return absPath, inputPath, true
		}

		// Attempt to sanitize rel for display if Rel failed
		if err != nil {
			return absPath, inputPath, false
		}
		// Strict isolation: Cannot access files outside WebRoot
		return absPath, rel, false
	}

	// 2. Extra safety: explicitly forbid gophp_system subdirs other than tmp
	absLower := strings.ToLower(absPath)
	if strings.Contains(absLower, "gophp_system") {
		// Allow gophp_system/tmp
		gophpTmp := filepath.Clean(e.getGoPHPTempDir())
		if strings.HasPrefix(strings.ToLower(absPath), strings.ToLower(gophpTmp)+string(filepath.Separator)) ||
			strings.EqualFold(absPath, gophpTmp) {
			return absPath, rel, true
		}
		return absPath, rel, false
	}

	return absPath, rel, true
}

// getGoPHPTempDir returns the persistent temp directory.
// This is used by sys_get_temp_dir() - files here persist across requests.
func (e *Evaluator) getGoPHPTempDir() string {
	// Return cached value if already computed
	if e.appTempDir != "" {
		return e.appTempDir
	}
	appRoot := config.Get().AppRoot
	if appRoot == "" {
		// CLI mode fallback: use directory of the executing script or current dir
		dir := filepath.Join(".", "gophp_system", "tmp")
		os.MkdirAll(dir, 0700)
		e.appTempDir = dir
		return dir
	}
	// (cleaned comment)
	dir := filepath.Join(appRoot, "gophp_system", "tmp")
	os.MkdirAll(dir, 0700)
	e.appTempDir = dir
	return dir
}

// getRequestTempDir returns a unique per-request temp directory.
// This directory is automatically deleted when Cleanup() is called.
// Used by tmpfile() for truly temporary files.
func (e *Evaluator) getRequestTempDir() string {
	if e.requestTempDir != "" {
		return e.requestTempDir
	}
	// Create under the app temp dir
	appDir := e.getGoPHPTempDir()
	reqDir, err := os.MkdirTemp(appDir, "req_")
	if err != nil {
		// Fallback to app dir itself
		return appDir
	}
	e.requestTempDir = reqDir
	return reqDir
}

// getAbsPath returns the absolute path for any input path.
// If RootDir is set (Web Sandbox), it anchors relative paths to RootDir.
// Otherwise, it uses the OS current working directory.
func (e *Evaluator) getAbsPath(path string) string {
	if filepath.IsAbs(path) {
		abs, _ := filepath.Abs(path)
		return abs
	}

	if e.RootDir != "" {
		absRoot, _ := filepath.Abs(e.RootDir)
		abs, _ := filepath.Abs(filepath.Join(absRoot, path))
		return abs
	}

	abs, _ := filepath.Abs(path)
	return abs
}

// LoadAndParse reads and parses a file, using OpCache if enabled.
func (e *Evaluator) LoadAndParse(filename string) (*ast.Program, error) {
	absPath := e.getAbsPath(filename)

	// Check if caching is enabled
	useCache := e.GetConfigBool("opcache.enable")
	if e.RootDir == "" && !e.GetConfigBool("opcache.enable_cli") {
		useCache = false
	}

	if useCache {
		info, err := os.Stat(absPath)
		if err == nil {
			if val, ok := opCache.Load(absPath); ok {
				cached := val.(*CachedScript)
				if cached.Mtime.Equal(info.ModTime()) {
					return cached.Program, nil
				}
			}
		}
	}

	// Load and parse
	content, err := os.ReadFile(absPath)
	if err != nil {
		return nil, err
	}

	l := lexer.New(string(content))
	l.SetFilename(absPath)
	p := parser.New(l)
	p.SetFilename(absPath)
	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		fmt.Fprintf(os.Stderr, "[PARSE-ERROR] %s: %v\n", absPath, p.Errors())
		return nil, fmt.Errorf("parser errors: %v", p.Errors())
	}

	if useCache {
		info, err := os.Stat(absPath)
		if err == nil {
			opCache.Store(absPath, &CachedScript{
				Program: program,
				Mtime:   info.ModTime(),
			})
		}
	}

	return program, nil
}

// ProcessExecution is the unified entry point for executing a PHP file.
// It handles OpCache lookups and future Bytecode VM dispatching.
func (e *Evaluator) ProcessExecution(filename string, env *object.Environment, out io.Writer) object.Object {
	// NOTE: File includes (require/include) do NOT count toward PHP's
	// function nesting depth. Only function calls in applyFunction do.

	engineMode := e.GetConfigInt("engine.mode")

	if engineMode == 1 {
		// FUTURE: Bytecode VM implementation
		// return e.runBytecode(filename, env, out)
		return e.newError(nil, "Bytecode VM (engine.mode=1) is not implemented yet")
	}

	e.pushFile(filename)
	defer e.popFile()

	// Each included file gets a fresh namespace scope.
	// No save/restore needed — env.Namespace/env.Aliases are per-scope.
	oldNamespace := env.Namespace
	oldAliases := env.Aliases
	env.Namespace = ""
	env.Aliases = make(map[string]string)
	defer func() {
		env.Namespace = oldNamespace
		env.Aliases = oldAliases
	}()

	// Default: AST mode (engine.mode=0)
	program, err := e.LoadAndParse(filename)
	if err != nil {
		// Attempting recursive error location for LoadAndParse
		return e.newError(nil, "Failed to load/parse %s: %v", filename, err)
	}

	res := e.Eval(program, env, out)

	// At the entry file level (top of the stack), handle Exit and run shutdown
	if len(e.fileStack) == 1 {
		// Handle uncaught exceptions: PHP outputs "Fatal error: Uncaught ..." message
		if thrown, ok := res.(*object.ThrownValue); ok {
			msg := "Unknown exception"
			file := filename
			line := 0
			if inst, ok := thrown.Value.(*object.Instance); ok {
				// Get exception class name
				className := "Exception"
				if inst.Class != nil {
					className = inst.Class.Name
				}
				// Get exception message via getMessage() or direct property
				if msgObj, ok := inst.Properties["message"]; ok {
					msg = e.objectToString(msgObj, env, out)
				}
				// Get file and line from exception properties
				if fileObj, ok := inst.Properties["file"]; ok {
					file = e.objectToString(fileObj, env, out)
				}
				if lineObj, ok := inst.Properties["line"]; ok {
					if li, ok := lineObj.(*object.Integer); ok {
						line = int(li.Value)
					}
				}
				msg = fmt.Sprintf("%s: %s", className, msg)
			} else {
				msg = thrown.Value.Inspect()
			}
			// Output the fatal error message (PHP behavior)
			errMsg := fmt.Sprintf("\n<br />\n<b>Fatal error</b>:  Uncaught %s in <b>%s</b> on line <b>%d</b>\n<br />\n", msg, file, line)
			fmt.Fprint(out, errMsg)
			fmt.Fprintf(os.Stderr, "[UNCAUGHT-EXCEPTION] %s in %s on line %d\n", msg, file, line)
		}

		e.RunShutdownFunctions(env, out)
		// PHP auto-flushes all ob buffers at script shutdown (LIFO order)
		e.flushAllOBBuffers(env, out)
		// Unwrap Exit at the very top level so the server/CLI gets a plain value
		if exitNode, ok := res.(*object.Exit); ok {
			return exitNode.Value
		}
	}
	return res
}

// (cleaned comment)
func (e *Evaluator) Eval(node ast.Node, env *object.Environment, out io.Writer) object.Object {
	if node == nil {
		return object.NULL
	}

	switch node := node.(type) {

	// (cleaned comment)
	case *ast.Program:
		return e.evalProgram(node, env, out)

	// (cleaned comment)
	case *ast.ExpressionStatement:
		return e.Eval(node.Expression, env, out)

	// (cleaned comment)
	case *ast.IntegerLiteral:
		return object.CachedInteger(node.Value)

	// (cleaned comment)
	case *ast.FloatLiteral:
		return &object.Float{Value: node.Value}

	// (cleaned comment)
	case *ast.Boolean:
		return nativeBoolToBooleanObject(node.Value)

	// (cleaned comment)
	case *ast.StringLiteral:
		if node.IsDouble {
			return &object.String{Value: e.interpolateString(node.Value, env)}
		}
		return &object.String{Value: node.Value}

	// (cleaned comment)
	case *ast.CastExpression:
		right := e.Eval(node.Value, env, out)
		if isError(right) {
			return right
		}
		return e.evalCastExpression(node.CastType, right, env, out)

	// (cleaned comment)
	case *ast.BraceExpression:
		return e.evalBraceExpression(node, env, out)

	// (cleaned comment)
	case *ast.PrefixExpression:
		if node.Operator == "&" {
			return e.evalReferenceExpression(node.Right, env, out)
		}
		if node.Operator == "@" {
			// (cleaned comment)
			// (cleaned comment)
			res := e.Eval(node.Right, env, out)
			if res == nil {
				return object.NULL
			}
			if res.Type() == object.ERROR_OBJ {
				return object.NULL
			}
			return res
		}
		right := e.Eval(node.Right, env, out)
		if isError(right) {
			return right
		}
		return e.evalPrefixExpression(node, node.Operator, right, env, out)

	case *ast.CloneExpression:
		return e.evalCloneExpression(node, env, out)

	case *ast.SpreadExpression:
		// Spread in non-call context: just evaluate the inner expression
		return e.Eval(node.Right, env, out)

	case *ast.NamedArgument:
		// Named argument in non-call context: just evaluate the value
		return e.Eval(node.Value, env, out)

	case *ast.MatchExpression:
		return e.evalMatchExpression(node, env, out)

	// Instanceof
	case *ast.InstanceofExpression:
		return e.evalInstanceofExpression(node, env, out)

	// (cleaned comment)
	case *ast.InfixExpression:
		if node.Operator == "&&" || node.Operator == "and" {
			left := e.Eval(node.Left, env, out)
			if isError(left) {
				return left
			}
			if !isTruthy(left) {
				return object.FALSE
			}
			right := e.Eval(node.Right, env, out)
			if isError(right) {
				return right
			}
			return nativeBoolToBooleanObject(isTruthy(right))
		}
		if node.Operator == "||" || node.Operator == "or" {
			left := e.Eval(node.Left, env, out)
			if isError(left) {
				return left
			}
			if isTruthy(left) {
				return object.TRUE
			}
			right := e.Eval(node.Right, env, out)
			if isError(right) {
				return right
			}
			return nativeBoolToBooleanObject(isTruthy(right))
		}
		if node.Operator == "xor" {
			left := e.Eval(node.Left, env, out)
			if isError(left) {
				return left
			}
			right := e.Eval(node.Right, env, out)
			if isError(right) {
				return right
			}
			return nativeBoolToBooleanObject(isTruthy(left) != isTruthy(right))
		}

		left := e.Eval(node.Left, env, out)
		if isError(left) {
			return left
		}
		right := e.Eval(node.Right, env, out)
		if isError(right) {
			return right
		}
		return e.evalInfixExpression(node, node.Operator, left, right, env, out)

	// (cleaned comment)
	case *ast.BlockStatement:
		return e.evalBlockStatement(node, env, out)

	// (cleaned comment)
	case *ast.IfExpression:
		return e.evalIfExpression(node, env, out)

	// (cleaned comment)
	case *ast.TernaryExpression:
		return e.evalTernaryExpression(node, env, out)

	// (cleaned comment)
	case *ast.NullCoalesceExpression:
		return e.evalNullCoalesceExpression(node, env, out)

	// (cleaned comment)
	case *ast.EchoStatement:
		var args []object.Object
		for _, expr := range node.Expressions {
			arg := e.Eval(expr, env, out)
			if isError(arg) {
				return arg
			}
			args = append(args, arg)
		}
		return e.Echo(out, env, args...)

	// (cleaned comment)
	case *ast.VariableStatement:
		// (cleaned comment)
		if node.Name.Value == "$GLOBALS" {
			return e.newError(node, "Cannot re-assign $GLOBALS")
		}

		val := e.Eval(node.Value, env, out)
		if isError(val) {
			return val
		}

		// (cleaned comment)
		if strings.HasSuffix(node.AssignToken.Literal, "=") && node.AssignToken.Literal != "=" {
			currentVal := e.evalIdentifier(node.Name, env)
			if isError(currentVal) {
				// (cleaned comment)
				// (cleaned comment)
				// (cleaned comment)
				// (cleaned comment)
				if currentVal.Type() == object.ERROR_OBJ {
					// Hack: Treat as NULL for standard PHP behavior (Undefined variable -> NULL)
					// Warning mechanism is not fully implemented here
					currentVal = object.NULL
				}
			}
			newVal := e.applyAssignmentOp(node, currentVal, val, node.AssignToken.Literal, env, out)
			if isError(newVal) {
				return newVal
			}
			val = newVal
		}

		// Handle reference assignment: $var = &expr
		if ref, ok := val.(*object.Reference); ok {
			env.SetReference(node.Name.Value, ref)
			return ref
		}

		val = e.prepareValueForAssignment(val)
		_, _ = e.setVar(env, node.Name.Value, val, out)
		// (cleaned comment)
		return val

	// (cleaned comment)
	case *ast.Identifier:
		return e.evalIdentifier(node, env)

	case *ast.VariableVariable:
		return e.evalVariableVariable(node, env, out)

	// (cleaned comment)
	case *ast.FunctionLiteral:
		return e.evalFunctionLiteral(node, env)

	// (cleaned comment)
	case *ast.FunctionStatement:
		return e.evalFunctionStatement(node, env, out)

	// (cleaned comment)
	case *ast.CallExpression:
		var function_obj object.Object
		if mie, ok := node.Function.(*ast.MemberIndexExpression); ok {
			// (cleaned comment)
			function_obj = e.evalMemberIndexExpression(mie, env, out, true)
		} else if sme, ok := node.Function.(*ast.StaticMemberExpression); ok && sme.IsProperty {
			// Dynamic static method call: ClassName::$method(...)
			// Parser marks $method as IsProperty=true (because it starts with $),
			// but in call context, $method is a variable holding the method name.
			// Resolve the variable to get the actual method name, then look up the method.
			memberIdent, isIdent := sme.Member.(*ast.Identifier)
			if isIdent {
				// Look up the variable $method in the environment
				varName := "$" + memberIdent.Value
				methodNameObj, ok := env.Get(varName)
				if ok {
					methodName := e.objectToString(methodNameObj, env, out)
					// Replace the member temporarily with the resolved method name
					origMember := sme.Member
					origIsProperty := sme.IsProperty
					sme.Member = &ast.Identifier{Token: memberIdent.Token, Value: methodName}
					sme.IsProperty = false
					function_obj = e.Eval(node.Function, env, out)
					sme.Member = origMember
					sme.IsProperty = origIsProperty
				} else {
					function_obj = e.Eval(node.Function, env, out)
				}
			} else {
				// For VariableVariable or other dynamic expressions, evaluate as-is
				sme.IsProperty = false
				function_obj = e.Eval(node.Function, env, out)
				sme.IsProperty = true
			}
		} else {
			function_obj = e.Eval(node.Function, env, out)
		}

		// PHP: `use Foo\Bar\User` only aliases classes, not functions.
		// If case-insensitive alias matching resolved a function call like user()
		// to a Class/Interface (e.g. BookStack\Auth\User), try the bare identifier
		// name as a global function instead.
		if ident, isIdent := node.Function.(*ast.Identifier); isIdent {
			if _, isClass := function_obj.(*object.Class); isClass {
				if fn, ok := env.GetRoot().Get(ident.Value); ok {
					function_obj = fn
				} else if fn, ok := env.GetRoot().Get(strings.ToLower(ident.Value)); ok {
					function_obj = fn
				}
			} else if _, isIface := function_obj.(*object.Interface); isIface {
				if fn, ok := env.GetRoot().Get(ident.Value); ok {
					function_obj = fn
				} else if fn, ok := env.GetRoot().Get(strings.ToLower(ident.Value)); ok {
					function_obj = fn
				}
			}
		}

		if isError(function_obj) {
			return function_obj
		}

		// Null-safe method call: $obj?->method() returns null if $obj is null
		if function_obj == object.NULL {
			if mie, ok := node.Function.(*ast.MemberIndexExpression); ok && mie.NullSafe {
				return object.NULL
			}
		}
		var args_obj []object.Object
		if fn, ok := function_obj.(*object.Function); ok {
			if fn.BuiltinFn != nil {
				args_obj = e.evalBuiltinArguments(node.Arguments, fn.ReferenceArgs, env, out)
			} else {
				args_obj = e.evalArguments(node.Arguments, fn.Parameters, env, out)
			}
		} else if builtin, ok := function_obj.(*object.Builtin); ok {
			args_obj = e.evalBuiltinArguments(node.Arguments, builtin.ReferenceArgs, env, out)
		} else if bound, ok := function_obj.(*object.BoundMethod); ok {
			if bound.Function.BuiltinFn != nil {
				args_obj = e.evalBuiltinArguments(node.Arguments, bound.Function.ReferenceArgs, env, out)
			} else {
				args_obj = e.evalArguments(node.Arguments, bound.Function.Parameters, env, out)
			}
		} else if bsm, ok := function_obj.(*object.BoundStaticMethod); ok {
			args_obj = e.evalArguments(node.Arguments, bsm.Function.Parameters, env, out)
		} else {
			args_obj = e.evalExpressions(node.Arguments, env, out)
		}

		if len(args_obj) == 1 && isError(args_obj[0]) {
			return args_obj[0]
		}
		return e.applyFunction(node, function_obj, args_obj, env, out)

	// isset(...)
	case *ast.IssetExpression:
		return e.evalIssetExpression(node, env, out)

	// empty(...)
	case *ast.EmptyExpression:
		return e.evalEmptyExpression(node, env, out)

	// exit(...)
	case *ast.ExitExpression:
		return e.evalExitExpression(node, env, out)

	// (cleaned comment)
	case *ast.ReturnStatement:
		var val object.Object
		if env.ActiveFunction != nil && env.ActiveFunction.ReturnsReference {
			val = e.evalReferenceExpression(node.ReturnValue, env, out)
		} else {
			val = e.Eval(node.ReturnValue, env, out)
		}

		if isError(val) {
			return val
		}
		return &object.ReturnValue{Value: val}

	// unset(...)
	case *ast.UnsetStatement:
		return e.evalUnsetStatement(node, env, out)

	// (cleaned comment)
	case *ast.TryCatchStatement:
		return e.evalTryCatchStatement(node, env, out)

	// (cleaned comment)
	case *ast.ThrowStatement:
		return e.evalThrowStatement(node, env, out)

	// (cleaned comment)
	case *ast.ArrayLiteral:
		elements := e.evalExpressions(node.Elements, env, out)
		if len(elements) == 1 && isError(elements[0]) {
			return elements[0]
		}
		return object.NewArray(elements)

	case *ast.HashLiteral:
		return e.evalHashLiteral(node, env, out)

	case *ast.WhileStatement:
		return e.evalWhileStatement(node, env, out)

	case *ast.ForStatement:
		return e.evalForStatement(node, env, out)

	case *ast.DoWhileStatement:
		return e.evalDoWhileStatement(node, env, out)

	case *ast.ForeachStatement:
		return e.evalForeachStatement(node, env, out)

	case *ast.SwitchStatement:
		return e.evalSwitchStatement(node, env, out)

	// (cleaned comment)
	case *ast.IndexExpression:
		left := e.Eval(node.Left, env, out)
		if isError(left) {
			return left
		}
		index := e.Eval(node.Index, env, out)
		if isError(index) {
			return index
		}
		return e.evalIndexExpression(node, left, index)

	// (cleaned comment)
	case *ast.IndexAssignmentStatement:
		return e.evalIndexAssignmentStatement(node, env, out)

	case *ast.AssignmentExpression:
		return e.evalAssignmentExpression(node, env, out)

	case *ast.PreIncDecExpression:
		return e.evalPreIncDecExpression(node, env, out)

	case *ast.PostIncDecExpression:
		return e.evalPostIncDecExpression(node, env, out)

	// Break & Continue
	case *ast.BreakStatement:
		return &object.Break{Level: node.Level}
	case *ast.ContinueStatement:
		return &object.Continue{Level: node.Level}
	case *ast.GlobalStatement:
		return e.evalGlobalStatement(node, env)
	case *ast.StaticStatement:
		return e.evalStaticStatement(node, env, out)
	case *ast.ClassStatement:
		return e.evalClassStatement(node, env)
	case *ast.InterfaceStatement:
		return e.evalInterfaceStatement(node, env)
	case *ast.TraitStatement:
		return e.evalTraitStatement(node, env, out)
	case *ast.NewExpression:
		return e.evalNewExpression(node, env, out)
	case *ast.SelfExpression:
		return e.evalSelfExpression(node, env)
	case *ast.ParentExpression:
		return e.evalParentExpression(node, env)
	case *ast.StaticExpression:
		return e.evalStaticExpression(node, env)
	case *ast.StaticMemberExpression:
		return e.evalStaticMemberExpression(node, env, out, nil)
	case *ast.MemberIndexExpression:
		res := e.evalMemberIndexExpression(node, env, out, false)
		if mm, ok := res.(*object.MissingMember); ok {
			// (cleaned comment)
			if mm.Instance.Class.HasGet && !mm.Instance.InGet {
				if method := e.findMethod(mm.Instance.Class, "__get"); method != nil {
					mm.Instance.InGet = true
					defer func() { mm.Instance.InGet = false }()

					bound := &object.BoundMethod{Instance: mm.Instance, Function: method}
					return e.applyFunction(node, bound, []object.Object{&object.String{Value: mm.Name}}, env, out)
				}
			}
			// Try DOM property access for DOM-like instances
			if domVal, handled := e.getDOMProperty(mm.Instance, mm.Name); handled {
				return domVal
			}
			return object.NULL
		}
		return res
	case *ast.MemberAssignmentStatement:
		return e.evalMemberAssignmentStatement(node, env, out)

	case *ast.IncludeExpression:
		return e.evalIncludeExpression(node, env, out)

	case *ast.NamespaceStatement:
		env.Namespace = ""
		if node.Name != nil {
			env.Namespace = node.Name.Value
		}
		if node.IsBracketed {
			oldNamespace := env.Namespace
			oldAliases := env.Aliases
			// Bracketed namespaces reset aliases at the start
			env.Aliases = make(map[string]string)

			res := e.Eval(node.Body, env, out)

			env.Namespace = oldNamespace
			env.Aliases = oldAliases
			return res
		}
		return object.NULL

	case *ast.ClassConstantStatement:
		val := e.Eval(node.Value, env, out)
		if isError(val) {
			return val
		}
		name := node.Name.Value
		if env.Namespace != "" {
			name = env.Namespace + "\\" + name
		}
		env.DefineConstant(name, val)
		return object.NULL

	case *ast.UseStatement:
		for _, u := range node.Uses {
			alias := u.Name.Value
			if lastIdx := strings.LastIndex(alias, "\\"); lastIdx != -1 {
				alias = alias[lastIdx+1:]
			}
			if u.Alias != nil {
				alias = u.Alias.Value
			}
			env.Aliases[alias] = u.Name.Value
		}
		return object.NULL

	case *ast.YieldExpression:
		return e.evalYieldExpression(node, env, out)

	case *ast.YieldFromExpression:
		return e.evalYieldFromExpression(node, env, out)
	}

	return object.NULL
}

func (e *Evaluator) CallConstructor(instance *object.Instance, args []object.Object, env *object.Environment, out io.Writer) object.Object {
	ctor := e.findMethod(instance.Class, "__construct")
	if ctor == nil {
		return object.NULL
	}
	bound := &object.BoundMethod{Instance: instance, Function: ctor}
	return e.applyFunction(nil, bound, args, env, out)
}

// (cleaned comment)
func (e *Evaluator) evalProgram(program *ast.Program, env *object.Environment, out io.Writer) object.Object {
	var result object.Object

	// 1. Pre-scan for hoisting (top-level functions, classes, interfaces, traits, and namespaces/uses)
	// hoistDeclarations returns the set of class statements that failed hoisting
	// (e.g., parent class not yet available because it's loaded by a require/include).
	// These deferred classes will be processed in the main execution pass.
	deferredClasses := make(map[ast.Statement]bool)
	if res := e.hoistDeclarations(program.Statements, env, out, deferredClasses); isError(res) {
		return res
	}

	// 2. Main execution pass
	for _, statement := range program.Statements {
		// Skip statements already handled in pre-scan
		switch s := statement.(type) {
		case *ast.FunctionStatement, *ast.InterfaceStatement, *ast.TraitStatement,
			*ast.UseStatement:
			continue
		case *ast.ClassStatement:
			// Only skip if successfully hoisted; deferred classes must be re-evaluated
			if !deferredClasses[statement] {
				continue
			}
		case *ast.NamespaceStatement:
			if !s.IsBracketed {
				continue
			}
		}

		result = e.Eval(statement, env, out)

		// (cleaned comment)
		if returnValue, ok := result.(*object.ReturnValue); ok {
			return returnValue.Value
		}
		// Handle Exit: propagate as-is so callers (include/require) also stop
		if _, ok := result.(*object.Exit); ok {
			return result
		}
		// (cleaned comment)
		if isError(result) {
			return result
		}

		// Cleanup statement result
		e.decRef(result, env, out)
	}

	return result
}

// hoistDeclarations pre-processes top-level declarations to support hoisting.
// It is namespace-aware and recursive for bracketed namespaces.
// ClassStatements that fail hoisting (e.g., parent class not found) are added
// to deferredClasses so they can be re-evaluated in the main execution pass.
func (e *Evaluator) hoistDeclarations(statements []ast.Statement, env *object.Environment, out io.Writer, deferredClasses map[ast.Statement]bool) object.Object {
	for _, statement := range statements {
		switch node := statement.(type) {
		case *ast.FunctionStatement, *ast.InterfaceStatement, *ast.TraitStatement,
			*ast.UseStatement:
			res := e.Eval(node, env, out)
			if isError(res) {
				return res
			}
		case *ast.ClassStatement:
			// Class hoisting: if a class fails (e.g., parent not found because
			// it's defined by a require/include that hasn't executed yet), defer
			// it to the main execution pass instead of treating it as fatal.
			res := e.Eval(node, env, out)
			if isError(res) {
				deferredClasses[statement] = true
			}
		case *ast.NamespaceStatement:
			if node.IsBracketed {
				oldNamespace := env.Namespace
				env.Namespace = ""
				if node.Name != nil {
					env.Namespace = node.Name.Value
				}
				// Recursive hoist without executing the body (no Eval call on body)
				res := e.hoistDeclarations(node.Body.Statements, env, out, deferredClasses)
				env.Namespace = oldNamespace
				if isError(res) {
					return res
				}
			} else {
				// Non-bracketed namespaces change the context for the rest of the file
				res := e.Eval(node, env, out)
				if isError(res) {
					return res
				}
			}
		}
	}
	return nil
}

func (e *Evaluator) evalBlockStatement(block *ast.BlockStatement, env *object.Environment, out io.Writer) object.Object {
	var result object.Object

	for _, statement := range block.Statements {
		result = e.Eval(statement, env, out)

		// (cleaned comment)
		if result != nil {
			rt := result.Type()
			if rt == object.RETURN_OBJ || rt == object.ERROR_OBJ || rt == object.EXIT_OBJ ||
				rt == object.BREAK_OBJ || rt == object.CONTINUE_OBJ || rt == object.THROW_OBJ {
				return result
			}
		}
		// Cleanup statement result
		e.decRef(result, env, out)
	}

	// In PHP, a function/block with no statements returns NULL (not Go nil).
	// Without this, empty function bodies like `function _x() {}` return Go nil,
	// which then causes nil pointer panics when used in expressions.
	if result == nil {
		return object.NULL
	}
	return result
}

func (e *Evaluator) evalCastExpression(castType string, right object.Object, env *object.Environment, out io.Writer) object.Object {
	switch castType {
	case "int", "integer":
		return &object.Integer{Value: toInt64(right)}
	case "float", "double", "real":
		return &object.Float{Value: toFloat64(right)}
	case "string", "binary":
		return &object.String{Value: e.objectToString(right, env, out)}
	case "bool", "boolean":
		return nativeBoolToBooleanObject(isTruthy(right))
	case "array":
		return e.castToArray(right)
	case "object":
		return e.castToObject(right)
	case "unset":
		return object.NULL
	default:
		return right
	}
}

func (e *Evaluator) castToArray(obj object.Object) object.Object {
	switch o := obj.(type) {
	case *object.Array, *object.Hash, *object.GlobalArray:
		return obj
	case *object.Instance:
		// Convert object properties to array
		pairs := make(map[object.HashKey]object.HashPair)
		keys := []object.HashKey{}
		for name, val := range o.Properties {
			key := &object.String{Value: name}
			hKey := key.HashKey()
			pairs[hKey] = object.HashPair{Key: key, Value: val}
			keys = append(keys, hKey)
		}
		return object.NewHashWithData(pairs, keys)
	case *object.Null:
		return object.NewArray([]object.Object{})
	default:
		return object.NewArray([]object.Object{obj})
	}
}

func (e *Evaluator) castToObject(obj object.Object) object.Object {
	switch o := obj.(type) {
	case *object.Instance:
		return o
	case *object.Hash:
		// Convert hash to stdClass: keys become property names
		props := make(map[string]object.Object)
		for _, k := range o.Data.Keys {
			pair := o.Data.Pairs[k]
			var propName string
			switch key := pair.Key.(type) {
			case *object.String:
				propName = key.Value
			case *object.Integer:
				propName = key.ToPHPString()
			default:
				propName = pair.Key.ToPHPString()
			}
			props[propName] = pair.Value
		}
		return &object.Instance{Class: sharedStdClass, Properties: props}
	case *object.Array:
		// Convert indexed array to stdClass: indices become property names
		props := make(map[string]object.Object)
		for i, el := range o.Data.Elements {
			propName := fmt.Sprintf("%d", i)
			props[propName] = el
		}
		return &object.Instance{Class: sharedStdClass, Properties: props}
	case *object.Null:
		// (object) null -> empty stdClass
		return &object.Instance{Class: sharedStdClass, Properties: make(map[string]object.Object)}
	default:
		// For scalars, PHP creates stdClass with a 'scalar' property
		props := map[string]object.Object{"scalar": obj}
		return &object.Instance{Class: sharedStdClass, Properties: props}
	}
}
