package evaluator

import (
	"encoding/csv"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func registerFSBuiltins(builtins map[string]*object.Builtin) {
	builtins["file_put_contents"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "file_put_contents() expects at least 2 parameters"}
			}
			filename, ok := params.Args[0].(*object.String)
			if !ok {
				return &object.Error{Message: "file_put_contents() filename must be string"}
			}
			eval := params.Context.(*Evaluator)
			// @PROTECTED: Use objectToBytes for binary safety (adminer.php self-writes)
			data := eval.objectToBytes(params.Args[1], params.Env, params.Writer)
			absPath, relPath, safe := eval.CheckSafePath(filename.Value)
			if !safe {
				warning(params.Writer, "file_put_contents(%s): Operation not permitted", relPath)
				return object.FALSE
			}
			flags := int64(0)
			if len(params.Args) >= 3 {
				if f, ok := params.Args[2].(*object.Integer); ok {
					flags = f.Value
				}
			}
			const FILE_APPEND = 8
			openFlags := os.O_WRONLY | os.O_CREATE
			if flags&FILE_APPEND != 0 {
				openFlags |= os.O_APPEND
			} else {
				openFlags |= os.O_TRUNC
			}
			f, err := os.OpenFile(absPath, openFlags, 0644)
			if err != nil {
				warning(params.Writer, "file_put_contents(%s): failed to open stream", relPath)
				return object.FALSE
			}
			defer f.Close()
			n, err := f.Write(data)
			if err != nil {
				return object.FALSE
			}
			return &object.Integer{Value: int64(n)}
		},
	}
	builtins["file_exists"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			path, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(path.Value)
			if !safe {
				return object.FALSE
			}
			_, err := os.Stat(absPath)
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["is_readable"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			path, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(path.Value)
			if !safe {
				return object.FALSE
			}
			_, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return object.TRUE
		},
	}
	builtins["is_writable"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			path, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(path.Value)
			if !safe {
				return object.FALSE
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return nativeBoolToBooleanObject(info.Mode().Perm()&0200 != 0)
		},
	}
	builtins["is_writeable"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if b, ok := builtins["is_writable"]; ok {
				return b.Fn(params)
			}
			return object.FALSE
		},
	}
	builtins["is_file"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			path, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(path.Value)
			if !safe {
				return object.FALSE
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return nativeBoolToBooleanObject(!info.IsDir())
		},
	}
	builtins["is_dir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			path, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(path.Value)
			if !safe {
				return object.FALSE
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return nativeBoolToBooleanObject(info.IsDir())
		},
	}
	builtins["mkdir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			path, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(path.Value)
			if !safe {
				return object.FALSE
			}
			recursive := false
			if len(params.Args) >= 3 {
				recursive = isTruthy(params.Args[2])
			}
			var err error
			if recursive {
				err = os.MkdirAll(absPath, 0755)
			} else {
				err = os.Mkdir(absPath, 0755)
			}
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["rmdir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			path, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(path.Value)
			if !safe {
				return object.FALSE
			}
			err := os.Remove(absPath)
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["rename"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			oldName := eval.objectToString(params.Args[0], params.Env, params.Writer)
			newName := eval.objectToString(params.Args[1], params.Env, params.Writer)
			oldAbs, _, oldSafe := eval.CheckSafePath(oldName)
			newAbs, _, newSafe := eval.CheckSafePath(newName)
			if !oldSafe || !newSafe {
				return object.FALSE
			}
			err := os.Rename(oldAbs, newAbs)
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["copy"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			src := eval.objectToString(params.Args[0], params.Env, params.Writer)
			dst := eval.objectToString(params.Args[1], params.Env, params.Writer)
			srcAbs, _, srcSafe := eval.CheckSafePath(src)
			dstAbs, _, dstSafe := eval.CheckSafePath(dst)
			if !srcSafe || !dstSafe {
				return object.FALSE
			}
			err := copyFile(srcAbs, dstAbs)
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["tempnam"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			dir := eval.objectToString(params.Args[0], params.Env, params.Writer)
			prefix := eval.objectToString(params.Args[1], params.Env, params.Writer)
			absDir, _, safe := eval.CheckSafePath(dir)
			if !safe {
				// PHP fallback: if specified dir is not accessible, use system temp dir
				absDir = eval.getGoPHPTempDir()
			}
			f, err := os.CreateTemp(absDir, prefix)
			if err != nil {
				return object.FALSE
			}
			name := f.Name()
			f.Close()
			return &object.String{Value: name}
		},
	}
	builtins["sys_get_temp_dir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.getGoPHPTempDir()}
		},
	}
	builtins["fopen"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			filename := eval.objectToString(params.Args[0], params.Env, params.Writer)
			mode := eval.objectToString(params.Args[1], params.Env, params.Writer)

			// Handle php:// stream wrappers
			switch strings.ToLower(filename) {
			case "php://stdout", "php://output":
				return &object.FileResource{File: os.Stdout, Name: filename}
			case "php://stderr":
				return &object.FileResource{File: os.Stderr, Name: filename}
			case "php://stdin":
				return &object.FileResource{File: os.Stdin, Name: filename}
			case "php://memory", "php://temp":
				// Create a temp file as a memory-like stream
				tmpDir := eval.getRequestTempDir()
				f, err := os.CreateTemp(tmpDir, "phpmem")
				if err != nil {
					return object.FALSE
				}
				return &object.FileResource{File: f, Name: filename}
			case "php://input":
				// Create a temp file with request body content
				tmpDir := eval.getRequestTempDir()
				f, err := os.CreateTemp(tmpDir, "phpinput")
				if err != nil {
					return object.FALSE
				}
				if eval.RawRequestBody != nil {
					f.Write(eval.RawRequestBody)
					f.Seek(0, 0)
				}
				return &object.FileResource{File: f, Name: filename}
			}

			absPath, _, safe := eval.CheckSafePath(filename)
			if !safe {
				return object.FALSE
			}
			openMode := os.O_RDONLY
			mode = strings.TrimRight(mode, "bt") // strip binary/text flags
			switch {
			case mode == "r":
				openMode = os.O_RDONLY
			case mode == "r+":
				openMode = os.O_RDWR
			case mode == "w":
				openMode = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
			case mode == "w+":
				openMode = os.O_RDWR | os.O_CREATE | os.O_TRUNC
			case mode == "a":
				openMode = os.O_WRONLY | os.O_CREATE | os.O_APPEND
			case mode == "a+":
				openMode = os.O_RDWR | os.O_CREATE | os.O_APPEND
			case mode == "c":
				openMode = os.O_WRONLY | os.O_CREATE
			case mode == "c+":
				openMode = os.O_RDWR | os.O_CREATE
			case mode == "x":
				openMode = os.O_WRONLY | os.O_CREATE | os.O_EXCL
			case mode == "x+":
				openMode = os.O_RDWR | os.O_CREATE | os.O_EXCL
			case strings.Contains(mode, "w"):
				openMode = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
			case strings.Contains(mode, "a"):
				openMode = os.O_WRONLY | os.O_CREATE | os.O_APPEND
			}
			f, err := os.OpenFile(absPath, openMode, 0644)
			if err != nil {
				return object.FALSE
			}
			return &object.FileResource{File: f, Name: filename}
		},
	}
	builtins["fclose"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			if res, ok := params.Args[0].(*object.FileResource); ok {
				err := res.File.Close()
				return nativeBoolToBooleanObject(err == nil)
			}
			if sr, ok := params.Args[0].(*object.SocketResource); ok {
				err := sr.Conn.Close()
				return nativeBoolToBooleanObject(err == nil)
			}
			return object.FALSE
		},
	}
	builtins["fread"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			length := toInt64(params.Args[1])
			if res, ok := params.Args[0].(*object.FileResource); ok {
				buf := make([]byte, length)
				n, err := res.File.Read(buf)
				if err != nil && err != io.EOF {
					return object.FALSE
				}
				return &object.String{Value: string(buf[:n])}
			}
			if sr, ok := params.Args[0].(*object.SocketResource); ok {
				buf := make([]byte, length)
				if sr.Timeout > 0 {
					sr.Conn.SetReadDeadline(time.Now().Add(sr.Timeout))
				}
				n, err := sr.Conn.Read(buf)
				if err != nil {
					if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
						sr.TimedOut = true
					}
					if err == io.EOF {
						sr.Eof = true
					}
					if n == 0 {
						return &object.String{Value: ""}
					}
				}
				return &object.String{Value: string(buf[:n])}
			}
			return object.FALSE
		},
	}
	builtins["fwrite"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			data := eval.objectToBytes(params.Args[1], params.Env, params.Writer)
			if res, ok := params.Args[0].(*object.FileResource); ok {
				n, err := res.File.Write(data)
				if err != nil {
					return object.FALSE
				}
				return &object.Integer{Value: int64(n)}
			}
			if sr, ok := params.Args[0].(*object.SocketResource); ok {
				n, err := sr.Conn.Write(data)
				if err != nil {
					return object.FALSE
				}
				return &object.Integer{Value: int64(n)}
			}
			return object.FALSE
		},
	}
	builtins["fseek"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Integer{Value: -1}
			}
			res, ok := params.Args[0].(*object.FileResource)
			if !ok {
				return &object.Integer{Value: -1}
			}
			offset := toInt64(params.Args[1])
			whence := 0
			if len(params.Args) >= 3 {
				whence = int(toInt64(params.Args[2]))
			}
			_, err := res.File.Seek(offset, whence)
			if err != nil {
				return &object.Integer{Value: -1}
			}
			return &object.Integer{Value: 0}
		},
	}
	builtins["ftell"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			res, ok := params.Args[0].(*object.FileResource)
			if !ok {
				return object.FALSE
			}
			pos, err := res.File.Seek(0, 1)
			if err != nil {
				return object.FALSE
			}
			return &object.Integer{Value: pos}
		},
	}
	builtins["feof"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			if res, ok := params.Args[0].(*object.FileResource); ok {
				curr, _ := res.File.Seek(0, 1)
				end, _ := res.File.Seek(0, 2)
				res.File.Seek(curr, 0)
				return nativeBoolToBooleanObject(curr >= end)
			}
			if sr, ok := params.Args[0].(*object.SocketResource); ok {
				return nativeBoolToBooleanObject(sr.Eof)
			}
			return object.FALSE
		},
	}
	builtins["filesize"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			filename, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(filename.Value)
			if !safe {
				return object.FALSE
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return &object.Integer{Value: info.Size()}
		},
	}
	builtins["unlink"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			filename, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(filename.Value)
			if !safe {
				return object.FALSE
			}
			err := os.Remove(absPath)
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["scandir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			dir, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(dir.Value)
			if !safe {
				return object.FALSE
			}
			entries, err := os.ReadDir(absPath)
			if err != nil {
				return object.FALSE
			}
			res := []object.Object{}
			for _, entry := range entries {
				res = append(res, &object.String{Value: entry.Name()})
			}
			return object.NewArray(res)
		},
	}
	builtins["file_get_contents"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			filename, ok := params.Args[0].(*object.String)
			if !ok {
				return object.FALSE
			}

			// Handle php://input stream wrapper — returns the raw HTTP request body
			if filename.Value == "php://input" {
				eval := params.Context.(*Evaluator)
				if eval.RawRequestBody != nil {
					return &object.String{Value: string(eval.RawRequestBody)}
				}
				return &object.String{Value: ""}
			}

			eval := params.Context.(*Evaluator)
			absPath, _, safe := eval.CheckSafePath(filename.Value)
			if !safe {
				return object.FALSE
			}
			data, err := os.ReadFile(absPath)
			if err != nil {
				return object.FALSE
			}
			return &object.String{Value: string(data)}
		},
	}
	builtins["dirname"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "dirname() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			levels := 1
			if len(params.Args) >= 2 {
				levels = int(toInt64(params.Args[1]))
			}

			// Normalize to use system separators for the logic, then maybe convert back
			dir := filepath.ToSlash(path)
			for i := 0; i < levels; i++ {
				dir = filepath.Dir(dir)
			}
			// PHP dirname returns "." for current dir, Go returns "." too.
			// But Go might return "/" for root, which matches PHP.
			return &object.String{Value: filepath.ToSlash(dir)}
		},
	}
	builtins["basename"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "basename() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			suffix := ""
			if len(params.Args) >= 2 {
				suffix = eval.objectToString(params.Args[1], params.Env, params.Writer)
			}

			base := filepath.Base(filepath.ToSlash(path))
			if suffix != "" && strings.HasSuffix(base, suffix) {
				base = base[:len(base)-len(suffix)]
			}
			return &object.String{Value: base}
		},
	}
	builtins["filemtime"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return &object.Integer{Value: info.ModTime().Unix()}
		},
	}
	builtins["is_link"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			info, err := os.Lstat(absPath)
			if err != nil {
				return object.FALSE
			}
			return nativeBoolToBooleanObject(info.Mode()&os.ModeSymlink != 0)
		},
	}
	builtins["touch"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}

			f, err := os.OpenFile(absPath, os.O_RDONLY|os.O_CREATE, 0666)
			if err != nil {
				return object.FALSE
			}
			f.Close()
			return object.TRUE
		},
	}

	builtins["getcwd"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			dir, err := os.Getwd()
			if err != nil {
				return object.FALSE
			}
			return &object.String{Value: dir}
		},
	}
	builtins["chdir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			err := os.Chdir(absPath)
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["chmod"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			mode := toInt64(params.Args[1])
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			err := os.Chmod(absPath, os.FileMode(mode))
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["filetype"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			info, err := os.Lstat(absPath)
			if err != nil {
				return object.FALSE
			}
			mode := info.Mode()
			if mode.IsDir() {
				return &object.String{Value: "dir"}
			}
			if mode&os.ModeSymlink != 0 {
				return &object.String{Value: "link"}
			}
			if mode.IsRegular() {
				return &object.String{Value: "file"}
			}
			return &object.String{Value: "unknown"}
		},
	}
	builtins["fileatime"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return &object.Integer{Value: info.ModTime().Unix()}
		},
	}
	builtins["filectime"] = builtins["fileatime"]
	builtins["fileperms"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return &object.Integer{Value: int64(info.Mode().Perm())}
		},
	}
	builtins["is_executable"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			info, err := os.Stat(absPath)
			if err != nil {
				return object.FALSE
			}
			return nativeBoolToBooleanObject(info.Mode().Perm()&0111 != 0)
		},
	}

	builtins["opendir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			entries, err := os.ReadDir(absPath)
			if err != nil {
				return object.FALSE
			}
			return &object.DirResource{Path: path, Entries: entries, Pointer: 0}
		},
	}

	builtins["readdir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			res, ok := params.Args[0].(*object.DirResource)
			if !ok {
				return object.FALSE
			}
			if res.Pointer >= len(res.Entries) {
				return object.FALSE
			}
			name := res.Entries[res.Pointer].Name()
			res.Pointer++
			return &object.String{Value: name}
		},
	}

	builtins["closedir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			_, ok := params.Args[0].(*object.DirResource)
			if !ok {
				return object.NULL
			}
			// Directory resources don't really need "closing" in this implementation
			return object.NULL
		},
	}

	builtins["rewinddir"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			res, ok := params.Args[0].(*object.DirResource)
			if !ok {
				return object.NULL
			}
			res.Pointer = 0
			return object.NULL
		},
	}

	builtins["clearstatcache"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Stub: Stat cache isn't implemented yet
			return object.NULL
		},
	}

	builtins["fgetcsv"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			res, ok := params.Args[0].(*object.FileResource)
			if !ok {
				return object.FALSE
			}

			delimiter := ","
			if len(params.Args) >= 3 {
				eval := params.Context.(*Evaluator)
				delimiter = eval.objectToString(params.Args[2], params.Env, params.Writer)
			}

			r := csv.NewReader(res.File)
			if len(delimiter) > 0 {
				r.Comma = rune(delimiter[0])
			}
			// Note: This modifies the file pointer, which is expected.
			records, err := r.Read()
			if err != nil {
				return object.FALSE
			}

			elements := make([]object.Object, len(records))
			for i, rec := range records {
				elements[i] = &object.String{Value: rec}
			}
			return object.NewArray(elements)
		},
	}

	builtins["disk_free_space"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Float{Value: 1024 * 1024 * 1024} // 1GB stub
		},
	}

	builtins["disk_total_space"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Float{Value: 2048 * 1024 * 1024} // 2GB stub
		},
	}

	builtins["diskfreespace"] = builtins["disk_free_space"]

	builtins["realpath"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			res, err := filepath.Abs(absPath)
			if err != nil {
				return object.FALSE
			}
			return &object.String{Value: res}
		},
	}

	builtins["pathinfo"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)

			flags := 15 // PATHINFO_ALL
			if len(params.Args) >= 2 {
				flags = int(toInt64(params.Args[1]))
			}

			// Compute all components
			dirname := filepath.ToSlash(filepath.Dir(path))
			basename := filepath.Base(path)
			ext := filepath.Ext(path)
			if len(ext) > 0 {
				ext = ext[1:] // strip leading dot
			}
			filename := strings.TrimSuffix(basename, filepath.Ext(basename))

			// PHP spec: if a single PATHINFO_* flag is specified, return a string.
			// Only when PATHINFO_ALL (15) or multiple flags, return a hash/array.
			switch flags {
			case 1: // PATHINFO_DIRNAME
				return &object.String{Value: dirname}
			case 2: // PATHINFO_BASENAME
				return &object.String{Value: basename}
			case 4: // PATHINFO_EXTENSION
				return &object.String{Value: ext}
			case 8: // PATHINFO_FILENAME
				return &object.String{Value: filename}
			}

			// Multiple flags or PATHINFO_ALL: return hash
			res := object.NewHash()
			if flags&1 != 0 { // PATHINFO_DIRNAME
				eval.setHashValue(res, "dirname", &object.String{Value: dirname})
			}
			if flags&2 != 0 { // PATHINFO_BASENAME
				eval.setHashValue(res, "basename", &object.String{Value: basename})
			}
			if flags&4 != 0 { // PATHINFO_EXTENSION
				eval.setHashValue(res, "extension", &object.String{Value: ext})
			}
			if flags&8 != 0 { // PATHINFO_FILENAME
				eval.setHashValue(res, "filename", &object.String{Value: filename})
			}
			return res
		},
	}

	builtins["glob"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			pattern := eval.objectToString(params.Args[0], params.Env, params.Writer)

			matches, err := filepath.Glob(pattern)
			if err != nil {
				return object.FALSE
			}

			res := make([]object.Object, len(matches))
			for i, match := range matches {
				res[i] = &object.String{Value: match}
			}
			return object.NewArray(res)
		},
	}
}
