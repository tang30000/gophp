package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"os"
	"path/filepath"
)

var sharedRecursiveDirectoryIteratorClass *object.Class
var sharedRecursiveIteratorIteratorClass *object.Class
var sharedSplFileInfoClass *object.Class

// Constants for RecursiveDirectoryIterator
const (
	RDI_SKIP_DOTS           = 0x1000
	RDI_FOLLOW_SYMLINKS     = 0x0200
	RDI_UNIX_PATHS          = 0x0800
	RDI_CURRENT_AS_SELF     = 0x10
	RDI_CURRENT_AS_PATHNAME = 0x20
)

// Constants for RecursiveIteratorIterator
const (
	RII_LEAVES_ONLY = 0
	RII_SELF_FIRST  = 1
	RII_CHILD_FIRST = 2
)

// --------
// RecursiveDirectoryIterator
// --------

func newRecursiveDirectoryIteratorClass() *object.Class {
	cls := &object.Class{
		Name:             "RecursiveDirectoryIterator",
		Methods:          make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
		Constants:        make(map[string]object.Object),
	}

	// Class constants
	cls.Constants["SKIP_DOTS"] = &object.Integer{Value: RDI_SKIP_DOTS}
	cls.Constants["FOLLOW_SYMLINKS"] = &object.Integer{Value: RDI_FOLLOW_SYMLINKS}
	cls.Constants["UNIX_PATHS"] = &object.Integer{Value: RDI_UNIX_PATHS}
	cls.Constants["CURRENT_AS_SELF"] = &object.Integer{Value: RDI_CURRENT_AS_SELF}
	cls.Constants["CURRENT_AS_PATHNAME"] = &object.Integer{Value: RDI_CURRENT_AS_PATHNAME}

	// __construct($path, $flags = 0)
	cls.Methods["__construct"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil || len(p.Args) < 1 {
				return object.NULL
			}
			arg := object.Decell(p.Args[0])
			var path string
			if s, ok := arg.(*object.String); ok {
				path = s.Value
			} else {
				path = arg.Inspect()
			}
			var flags int64
			if len(p.Args) > 1 {
				flags = toInt64(p.Args[1])
			}
			inst.Properties["__path"] = &object.String{Value: path}
			inst.Properties["__flags"] = &object.Integer{Value: flags}
			inst.Properties["__pos"] = &object.Integer{Value: 0}

			// Read directory entries
			entries := readDirEntries(path, flags)
			inst.Properties["__entries"] = entries

			return object.NULL
		},
	}

	// rewind()
	cls.Methods["rewind"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				p.Instance.Properties["__pos"] = &object.Integer{Value: 0}
			}
			return object.NULL
		},
	}

	// valid()
	cls.Methods["valid"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			pos := getIteratorPos(inst)
			entries := getRDIEntries(inst)
			if entries != nil && pos >= 0 && pos < int64(len(entries)) {
				return object.TRUE
			}
			return object.FALSE
		},
	}

	// current()
	cls.Methods["current"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			pos := getIteratorPos(inst)
			entries := getRDIEntries(inst)
			if entries != nil && pos >= 0 && pos < int64(len(entries)) {
				return entries[pos]
			}
			return object.FALSE
		},
	}

	// key()
	cls.Methods["key"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			pos := getIteratorPos(inst)
			entries := getRDIEntries(inst)
			if entries != nil && pos >= 0 && pos < int64(len(entries)) {
				entry := entries[pos]
				if sfi, ok := entry.(*object.Instance); ok {
					if pathProp, ok := sfi.Properties["__pathname"]; ok {
						return pathProp
					}
				}
				return &object.Integer{Value: pos}
			}
			return object.NULL
		},
	}

	// next()
	cls.Methods["next"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				pos := getIteratorPos(p.Instance)
				p.Instance.Properties["__pos"] = &object.Integer{Value: pos + 1}
			}
			return object.NULL
		},
	}

	// getFilename()
	cls.Methods["getfilename"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return &object.String{Value: ""}
			}
			pos := getIteratorPos(inst)
			entries := getRDIEntries(inst)
			if entries != nil && pos >= 0 && pos < int64(len(entries)) {
				if sfi, ok := entries[pos].(*object.Instance); ok {
					if v, ok := sfi.Properties["__filename"]; ok {
						return v
					}
				}
			}
			return &object.String{Value: ""}
		},
	}

	// getPath()
	cls.Methods["getpath"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return &object.String{Value: ""}
			}
			if pathProp, ok := inst.Properties["__path"]; ok {
				return pathProp
			}
			return &object.String{Value: ""}
		},
	}

	// getSubPath()
	cls.Methods["getsubpath"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return &object.String{Value: ""}
			}
			if sp, ok := inst.Properties["__subPath"]; ok {
				return sp
			}
			return &object.String{Value: ""}
		},
	}

	// hasChildren()
	cls.Methods["haschildren"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			pos := getIteratorPos(inst)
			entries := getRDIEntries(inst)
			if entries != nil && pos >= 0 && pos < int64(len(entries)) {
				if sfi, ok := entries[pos].(*object.Instance); ok {
					if isDirProp, ok := sfi.Properties["__isDir"]; ok {
						if b, ok := isDirProp.(*object.Boolean); ok && b.Value {
							return object.TRUE
						}
					}
				}
			}
			return object.FALSE
		},
	}

	// getChildren()
	cls.Methods["getchildren"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			pos := getIteratorPos(inst)
			entries := getRDIEntries(inst)
			if entries == nil || pos < 0 || pos >= int64(len(entries)) {
				return object.NULL
			}
			sfi, ok := entries[pos].(*object.Instance)
			if !ok {
				return object.NULL
			}
			pathProp, ok := sfi.Properties["__pathname"]
			if !ok {
				return object.NULL
			}

			// Build child RDI
			flagsObj, _ := inst.Properties["__flags"]
			var flags int64
			if fi, ok := flagsObj.(*object.Integer); ok {
				flags = fi.Value
			}

			childInst := &object.Instance{
				Class:      inst.Class,
				Properties: make(map[string]object.Object),
			}
			var childPath string
			if s, ok := pathProp.(*object.String); ok {
				childPath = s.Value
			} else {
				childPath = pathProp.Inspect()
			}
			childInst.Properties["__path"] = &object.String{Value: childPath}
			childInst.Properties["__flags"] = &object.Integer{Value: flags}
			childInst.Properties["__pos"] = &object.Integer{Value: 0}
			childInst.Properties["__entries"] = readDirEntries(childPath, flags)

			// Set rootPath for relative path tracking
			if rootPath, ok := inst.Properties["__rootPath"]; ok {
				childInst.Properties["__rootPath"] = rootPath
			} else {
				childInst.Properties["__rootPath"] = inst.Properties["__path"]
			}

			return childInst
		},
	}

	// isDir()
	cls.Methods["isdir"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			pos := getIteratorPos(inst)
			entries := getRDIEntries(inst)
			if entries != nil && pos >= 0 && pos < int64(len(entries)) {
				if sfi, ok := entries[pos].(*object.Instance); ok {
					if v, ok := sfi.Properties["__isDir"]; ok {
						return v
					}
				}
			}
			return object.FALSE
		},
	}

	// isFile()
	cls.Methods["isfile"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			pos := getIteratorPos(inst)
			entries := getRDIEntries(inst)
			if entries != nil && pos >= 0 && pos < int64(len(entries)) {
				if sfi, ok := entries[pos].(*object.Instance); ok {
					if v, ok := sfi.Properties["__isDir"]; ok {
						if b, ok := v.(*object.Boolean); ok && !b.Value {
							return object.TRUE
						}
					}
				}
			}
			return object.FALSE
		},
	}

	return cls
}

// --------
// RecursiveIteratorIterator — lazily flattens a recursive iterator tree.
// Uses a stack of iterators; delegates all calls through CallIteratorMethod
// so PHP-level method overrides (like Symfony's) are respected.
// --------

// riiState holds the lazy iteration state for RecursiveIteratorIterator
type riiState struct {
	eval   *Evaluator
	env    *object.Environment
	writer io.Writer
	mode   int64
	// stack of iterators; stack[0] is root, stack[len-1] is deepest current level
	stack []*object.Instance
	valid bool
}

func (s *riiState) rewind(innerIter *object.Instance) {
	s.stack = s.stack[:0]
	CallIteratorMethod(s.eval, s.env, s.writer, innerIter, "rewind", nil)
	validResult := CallIteratorMethod(s.eval, s.env, s.writer, innerIter, "valid", nil)
	if !isTruthy(validResult) {
		s.valid = false
		return
	}
	s.stack = append(s.stack, innerIter)
	// Position at first yieldable element
	if !s.shouldYieldCurrent() {
		s.moveToNext()
	} else {
		s.valid = true
	}
}

// shouldYieldCurrent returns true if the current top-of-stack entry should be yielded
func (s *riiState) shouldYieldCurrent() bool {
	if len(s.stack) == 0 {
		return false
	}
	top := s.stack[len(s.stack)-1]
	hasChildrenResult := CallIteratorMethod(s.eval, s.env, s.writer, top, "hasChildren", nil)
	isDir := isTruthy(hasChildrenResult)

	switch s.mode {
	case RII_LEAVES_ONLY:
		return !isDir
	case RII_SELF_FIRST:
		return true // yield directories before their children
	case RII_CHILD_FIRST:
		return !isDir // directories yielded when popping (handled in moveToNext)
	}
	return !isDir
}

// moveToNext advances to the next yieldable element
func (s *riiState) moveToNext() {
	for len(s.stack) > 0 {
		top := s.stack[len(s.stack)-1]

		// Try descending into children
		hasChildrenResult := CallIteratorMethod(s.eval, s.env, s.writer, top, "hasChildren", nil)
		isDir := isTruthy(hasChildrenResult)

		if isDir {
			childIter := CallIteratorMethod(s.eval, s.env, s.writer, top, "getChildren", nil)
			if childInst, ok := childIter.(*object.Instance); ok {
				CallIteratorMethod(s.eval, s.env, s.writer, childInst, "rewind", nil)
				childValid := CallIteratorMethod(s.eval, s.env, s.writer, childInst, "valid", nil)
				if isTruthy(childValid) {
					s.stack = append(s.stack, childInst)
					if s.shouldYieldCurrent() {
						s.valid = true
						return
					}
					continue // recurse deeper
				}
			}
			// No valid children — fall through to advance at this level
		}

		// Move forward at current level
		CallIteratorMethod(s.eval, s.env, s.writer, top, "next", nil)
		validResult := CallIteratorMethod(s.eval, s.env, s.writer, top, "valid", nil)
		if isTruthy(validResult) {
			if s.shouldYieldCurrent() {
				s.valid = true
				return
			}
			continue
		}

		// Current level exhausted — pop up
		s.stack = s.stack[:len(s.stack)-1]
		if len(s.stack) > 0 {
			parent := s.stack[len(s.stack)-1]
			if s.mode == RII_CHILD_FIRST {
				// Yield the parent directory after all its children
				s.valid = true
				return
			}
			// Advance parent to next sibling
			CallIteratorMethod(s.eval, s.env, s.writer, parent, "next", nil)
			parentValid := CallIteratorMethod(s.eval, s.env, s.writer, parent, "valid", nil)
			if isTruthy(parentValid) {
				if s.shouldYieldCurrent() {
					s.valid = true
					return
				}
				continue
			}
			// Parent also exhausted — continue popping
			continue
		}
	}
	s.valid = false
}

func getRIIState(inst *object.Instance) *riiState {
	if stateObj, ok := inst.Properties["__riiState"]; ok {
		if res, ok := stateObj.(*object.Resource); ok {
			return res.Data.(*riiState)
		}
	}
	return nil
}

func newRecursiveIteratorIteratorClass() *object.Class {
	cls := &object.Class{
		Name:             "RecursiveIteratorIterator",
		Methods:          make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
		Constants:        make(map[string]object.Object),
	}

	cls.Constants["LEAVES_ONLY"] = &object.Integer{Value: RII_LEAVES_ONLY}
	cls.Constants["SELF_FIRST"] = &object.Integer{Value: RII_SELF_FIRST}
	cls.Constants["CHILD_FIRST"] = &object.Integer{Value: RII_CHILD_FIRST}

	// __construct($iterator, $mode = LEAVES_ONLY)
	cls.Methods["__construct"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil || len(p.Args) < 1 {
				return object.NULL
			}
			innerObj := object.Decell(p.Args[0])
			innerInst, ok := innerObj.(*object.Instance)
			if !ok {
				return object.NULL
			}
			inst.Properties["__innerIterator"] = innerInst
			var mode int64 = RII_LEAVES_ONLY
			if len(p.Args) > 1 {
				mode = toInt64(p.Args[1])
			}
			inst.Properties["__mode"] = &object.Integer{Value: mode}

			state := &riiState{
				eval:   p.Context.(*Evaluator),
				env:    p.Env,
				writer: p.Writer,
				mode:   mode,
			}
			inst.Properties["__riiState"] = &object.Resource{Data: state}
			state.rewind(innerInst)

			return object.NULL
		},
	}

	// rewind()
	cls.Methods["rewind"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			state := getRIIState(inst)
			if state == nil {
				return object.NULL
			}
			innerInst, ok := inst.Properties["__innerIterator"].(*object.Instance)
			if !ok {
				return object.NULL
			}
			state.rewind(innerInst)
			return object.NULL
		},
	}

	// valid()
	cls.Methods["valid"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			state := getRIIState(inst)
			if state == nil || !state.valid {
				return object.FALSE
			}
			return object.TRUE
		},
	}

	// current() — delegates to the topmost iterator in the stack
	cls.Methods["current"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.FALSE
			}
			state := getRIIState(inst)
			if state == nil || !state.valid || len(state.stack) == 0 {
				return object.FALSE
			}
			top := state.stack[len(state.stack)-1]
			return CallIteratorMethod(state.eval, state.env, state.writer, top, "current", nil)
		},
	}

	// key() — delegates to the topmost iterator
	cls.Methods["key"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			state := getRIIState(inst)
			if state == nil || !state.valid || len(state.stack) == 0 {
				return object.NULL
			}
			top := state.stack[len(state.stack)-1]
			return CallIteratorMethod(state.eval, state.env, state.writer, top, "key", nil)
		},
	}

	// next()
	cls.Methods["next"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return object.NULL
			}
			state := getRIIState(inst)
			if state == nil {
				return object.NULL
			}
			state.moveToNext()
			return object.NULL
		},
	}

	// getDepth()
	cls.Methods["getdepth"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil {
				return &object.Integer{Value: 0}
			}
			state := getRIIState(inst)
			if state == nil {
				return &object.Integer{Value: 0}
			}
			depth := len(state.stack) - 1
			if depth < 0 {
				depth = 0
			}
			return &object.Integer{Value: int64(depth)}
		},
	}

	return cls
}

// --------
// Helpers
// --------

// readDirEntries reads directory entries and returns them as SplFileInfo-like instances
func readDirEntries(path string, flags int64) *object.Array {
	dirEntries, err := os.ReadDir(path)
	if err != nil {
		return &object.Array{Data: &object.ArrayData{RefCount: 1}}
	}

	skipDots := (flags & RDI_SKIP_DOTS) != 0
	arr := &object.Array{Data: &object.ArrayData{RefCount: 1}}

	if sharedSplFileInfoClass == nil {
		sharedSplFileInfoClass = newSplFileInfoClass()
	}

	for _, entry := range dirEntries {
		name := entry.Name()
		if skipDots && (name == "." || name == "..") {
			continue
		}
		fullPath := filepath.Join(path, name)

		sfi := &object.Instance{
			Class:      sharedSplFileInfoClass,
			Properties: make(map[string]object.Object),
		}
		sfi.Properties["__pathname"] = &object.String{Value: fullPath}
		sfi.Properties["__filename"] = &object.String{Value: name}
		sfi.Properties["__isDir"] = &object.Boolean{Value: entry.IsDir()}
		sfi.Properties["__path"] = &object.String{Value: path}

		arr.Data.Elements = append(arr.Data.Elements, sfi)
	}

	return arr
}

// getRDIEntries extracts the directory entries from a RecursiveDirectoryIterator instance
func getRDIEntries(inst *object.Instance) []object.Object {
	if entriesObj, ok := inst.Properties["__entries"]; ok {
		if arr, ok := entriesObj.(*object.Array); ok {
			return arr.Data.Elements
		}
	}
	return nil
}

// RegisterRecursiveIterators registers RecursiveDirectoryIterator, RecursiveIteratorIterator, and SplFileInfo
func RegisterRecursiveIterators(env *object.Environment) {
	if sharedRecursiveDirectoryIteratorClass == nil {
		sharedRecursiveDirectoryIteratorClass = newRecursiveDirectoryIteratorClass()
	}
	env.SetClass("RecursiveDirectoryIterator", sharedRecursiveDirectoryIteratorClass)
	env.SetClass("recursivedirectoryiterator", sharedRecursiveDirectoryIteratorClass)

	if sharedRecursiveIteratorIteratorClass == nil {
		sharedRecursiveIteratorIteratorClass = newRecursiveIteratorIteratorClass()
	}
	env.SetClass("RecursiveIteratorIterator", sharedRecursiveIteratorIteratorClass)
	env.SetClass("recursiveiteratoriterator", sharedRecursiveIteratorIteratorClass)

	if sharedSplFileInfoClass == nil {
		sharedSplFileInfoClass = newSplFileInfoClass()
	}
	env.SetClass("SplFileInfo", sharedSplFileInfoClass)
	env.SetClass("splfileinfo", sharedSplFileInfoClass)
}

// --------
// SplFileInfo — minimal implementation for directory entries
// --------

func newSplFileInfoClass() *object.Class {
	cls := &object.Class{
		Name:             "SplFileInfo",
		Methods:          make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
	}

	// __construct($filename)
	cls.Methods["__construct"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			inst := p.Instance
			if inst == nil || len(p.Args) < 1 {
				return object.NULL
			}
			arg := object.Decell(p.Args[0])
			var path string
			if s, ok := arg.(*object.String); ok {
				path = s.Value
			} else {
				path = arg.Inspect()
			}
			inst.Properties["__pathname"] = &object.String{Value: path}
			inst.Properties["__filename"] = &object.String{Value: filepath.Base(path)}
			inst.Properties["__path"] = &object.String{Value: filepath.Dir(path)}
			info, err := os.Stat(path)
			if err == nil {
				inst.Properties["__isDir"] = &object.Boolean{Value: info.IsDir()}
			} else {
				inst.Properties["__isDir"] = object.FALSE
			}
			return object.NULL
		},
	}

	// getFilename()
	cls.Methods["getfilename"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__filename"]; ok {
					return v
				}
			}
			return &object.String{Value: ""}
		},
	}

	// getPathname()
	cls.Methods["getpathname"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__pathname"]; ok {
					return v
				}
			}
			return &object.String{Value: ""}
		},
	}

	// getRealPath()
	cls.Methods["getrealpath"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__pathname"]; ok {
					absPath, err := filepath.Abs(v.(*object.String).Value)
					if err == nil {
						return &object.String{Value: absPath}
					}
					return v
				}
			}
			return &object.String{Value: ""}
		},
	}

	// getPath()
	cls.Methods["getpath"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__path"]; ok {
					return v
				}
			}
			return &object.String{Value: ""}
		},
	}

	// isDir()
	cls.Methods["isdir"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__isDir"]; ok {
					return v
				}
			}
			return object.FALSE
		},
	}

	// isFile()
	cls.Methods["isfile"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__isDir"]; ok {
					if b, ok := v.(*object.Boolean); ok {
						return &object.Boolean{Value: !b.Value}
					}
				}
			}
			return object.FALSE
		},
	}

	// getExtension()
	cls.Methods["getextension"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__filename"]; ok {
					ext := filepath.Ext(v.(*object.String).Value)
					if len(ext) > 0 {
						ext = ext[1:] // remove leading dot
					}
					return &object.String{Value: ext}
				}
			}
			return &object.String{Value: ""}
		},
	}

	// getBasename($suffix = "")
	cls.Methods["getbasename"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__filename"]; ok {
					return v
				}
			}
			return &object.String{Value: ""}
		},
	}

	// __toString()
	cls.Methods["__tostring"] = &object.Function{
		BuiltinFn: func(p object.BuiltinParams) object.Object {
			if p.Instance != nil {
				if v, ok := p.Instance.Properties["__pathname"]; ok {
					return v
				}
			}
			return &object.String{Value: ""}
		},
	}

	cls.HasToString = true

	return cls
}
