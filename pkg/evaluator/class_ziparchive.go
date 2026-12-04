package evaluator

import (
	"archive/zip"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ZipArchive constants (matching PHP)
const (
	ZIPARCHIVE_CREATE    = 1
	ZIPARCHIVE_OVERWRITE = 8
	ZIPARCHIVE_EXCL      = 2
	ZIPARCHIVE_RDONLY    = 16
	ZIPARCHIVE_CHECKCONS = 4
	ZIPARCHIVE_FL_NOCASE = 1
	ZIPARCHIVE_FL_NODIR  = 2
	ZIPARCHIVE_ER_OK     = 0
	ZIPARCHIVE_ER_NOENT  = 9
	ZIPARCHIVE_ER_OPEN   = 11
	ZIPARCHIVE_ER_NOZIP  = 19
	ZIPARCHIVE_ER_INCONS = 21
)

var (
	zipArchiveOnce  sync.Once
	zipArchiveClass *object.Class
)

// zipArchiveData holds the internal state of a ZipArchive instance
type zipArchiveData struct {
	reader   *zip.ReadCloser
	filePath string
}

// zipSetHash sets a string-keyed value in a Hash
func zipSetHash(hash *object.Hash, key string, val object.Object) {
	k := &object.String{Value: key}
	hashKey := k.HashKey()
	if _, ok := hash.Data.Pairs[hashKey]; !ok {
		hash.Data.Keys = append(hash.Data.Keys, hashKey)
	}
	hash.Data.Pairs[hashKey] = object.HashPair{Key: k, Value: val}
}

func RegisterZipArchiveClass(env *object.Environment, e *Evaluator) {
	zipArchiveOnce.Do(func() {
		zipArchiveClass = &object.Class{
			Name:             "ZipArchive",
			Methods:          make(map[string]*object.Function),
			StaticMethods:    make(map[string]*object.Function),
			Properties:       make(map[string]object.Object),
			Constants:        make(map[string]object.Object),
			MethodVisibility: make(map[string]int),
			PropVisibility:   make(map[string]int),
		}

		// Register constants
		zipArchiveClass.Constants["CREATE"] = &object.Integer{Value: ZIPARCHIVE_CREATE}
		zipArchiveClass.Constants["OVERWRITE"] = &object.Integer{Value: ZIPARCHIVE_OVERWRITE}
		zipArchiveClass.Constants["EXCL"] = &object.Integer{Value: ZIPARCHIVE_EXCL}
		zipArchiveClass.Constants["RDONLY"] = &object.Integer{Value: ZIPARCHIVE_RDONLY}
		zipArchiveClass.Constants["CHECKCONS"] = &object.Integer{Value: ZIPARCHIVE_CHECKCONS}
		zipArchiveClass.Constants["FL_NOCASE"] = &object.Integer{Value: ZIPARCHIVE_FL_NOCASE}
		zipArchiveClass.Constants["FL_NODIR"] = &object.Integer{Value: ZIPARCHIVE_FL_NODIR}
		zipArchiveClass.Constants["ER_OK"] = &object.Integer{Value: ZIPARCHIVE_ER_OK}
		zipArchiveClass.Constants["ER_NOENT"] = &object.Integer{Value: ZIPARCHIVE_ER_NOENT}
		zipArchiveClass.Constants["ER_OPEN"] = &object.Integer{Value: ZIPARCHIVE_ER_OPEN}
		zipArchiveClass.Constants["ER_NOZIP"] = &object.Integer{Value: ZIPARCHIVE_ER_NOZIP}
		zipArchiveClass.Constants["ER_INCONS"] = &object.Integer{Value: ZIPARCHIVE_ER_INCONS}

		// open($filename, $flags = 0): bool|int
		zipArchiveClass.Methods["open"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				args := params.Args
				if len(args) < 1 {
					return &object.Boolean{Value: false}
				}

				filename := e.objectToString(args[0], params.Env, params.Writer)
				filename = e.getAbsPath(filename)

				flags := int64(0)
				if len(args) > 1 {
					flags = toInt64(args[1])
				}

				if flags&ZIPARCHIVE_CREATE == 0 {
					if _, err := os.Stat(filename); os.IsNotExist(err) {
						return &object.Integer{Value: ZIPARCHIVE_ER_NOENT}
					}
				}

				reader, err := zip.OpenReader(filename)
				if err != nil {
					return &object.Integer{Value: ZIPARCHIVE_ER_OPEN}
				}

				data := &zipArchiveData{
					reader:   reader,
					filePath: filename,
				}
				this.InternalData = data

				this.Properties["numFiles"] = &object.Integer{Value: int64(len(reader.File))}
				this.Properties["numfiles"] = &object.Integer{Value: int64(len(reader.File))}
				this.Properties["filename"] = &object.String{Value: filename}
				this.Properties["status"] = &object.Integer{Value: ZIPARCHIVE_ER_OK}

				return &object.Boolean{Value: true}
			},
		}
		zipArchiveClass.MethodVisibility["open"] = object.VISIBILITY_PUBLIC

		// close(): bool
		zipArchiveClass.Methods["close"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				if data, ok := this.InternalData.(*zipArchiveData); ok && data.reader != nil {
					data.reader.Close()
					data.reader = nil
				}
				return &object.Boolean{Value: true}
			},
		}
		zipArchiveClass.MethodVisibility["close"] = object.VISIBILITY_PUBLIC

		// statIndex($index, $flags = 0): array|false
		zipArchiveClass.Methods["statindex"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				args := params.Args
				if len(args) < 1 {
					return &object.Boolean{Value: false}
				}

				data, ok := this.InternalData.(*zipArchiveData)
				if !ok || data.reader == nil {
					return &object.Boolean{Value: false}
				}

				index := int(toInt64(args[0]))
				if index < 0 || index >= len(data.reader.File) {
					return &object.Boolean{Value: false}
				}

				f := data.reader.File[index]
				info := f.FileInfo()

				result := object.NewHash()
				zipSetHash(result, "name", &object.String{Value: f.Name})
				zipSetHash(result, "index", &object.Integer{Value: int64(index)})
				zipSetHash(result, "crc", &object.Integer{Value: int64(f.CRC32)})
				size := int64(f.UncompressedSize64)
				if info.IsDir() {
					size = 0
				}
				zipSetHash(result, "size", &object.Integer{Value: size})
				zipSetHash(result, "mtime", &object.Integer{Value: f.Modified.Unix()})
				zipSetHash(result, "comp_size", &object.Integer{Value: int64(f.CompressedSize64)})
				zipSetHash(result, "comp_method", &object.Integer{Value: int64(f.Method)})
				zipSetHash(result, "encryption_method", &object.Integer{Value: 0})

				return result
			},
		}
		zipArchiveClass.MethodVisibility["statindex"] = object.VISIBILITY_PUBLIC

		// getFromIndex($index, $length = 0, $flags = 0): string|false
		zipArchiveClass.Methods["getfromindex"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				args := params.Args
				if len(args) < 1 {
					return &object.Boolean{Value: false}
				}

				data, ok := this.InternalData.(*zipArchiveData)
				if !ok || data.reader == nil {
					return &object.Boolean{Value: false}
				}

				index := int(toInt64(args[0]))
				if index < 0 || index >= len(data.reader.File) {
					return &object.Boolean{Value: false}
				}

				f := data.reader.File[index]
				rc, err := f.Open()
				if err != nil {
					return &object.Boolean{Value: false}
				}
				defer rc.Close()

				content, err := io.ReadAll(rc)
				if err != nil {
					return &object.Boolean{Value: false}
				}

				if len(args) > 1 {
					maxLen := int(toInt64(args[1]))
					if maxLen > 0 && maxLen < len(content) {
						content = content[:maxLen]
					}
				}

				return &object.String{Value: string(content)}
			},
		}
		zipArchiveClass.MethodVisibility["getfromindex"] = object.VISIBILITY_PUBLIC

		// getNameIndex($index, $flags = 0): string|false
		zipArchiveClass.Methods["getnameindex"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				args := params.Args
				if len(args) < 1 {
					return &object.Boolean{Value: false}
				}

				data, ok := this.InternalData.(*zipArchiveData)
				if !ok || data.reader == nil {
					return &object.Boolean{Value: false}
				}

				index := int(toInt64(args[0]))
				if index < 0 || index >= len(data.reader.File) {
					return &object.Boolean{Value: false}
				}

				return &object.String{Value: data.reader.File[index].Name}
			},
		}
		zipArchiveClass.MethodVisibility["getnameindex"] = object.VISIBILITY_PUBLIC

		// extractTo($pathto, $files = null): bool
		zipArchiveClass.Methods["extractto"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				args := params.Args
				if len(args) < 1 {
					return &object.Boolean{Value: false}
				}

				data, ok := this.InternalData.(*zipArchiveData)
				if !ok || data.reader == nil {
					return &object.Boolean{Value: false}
				}

				destDir := e.objectToString(args[0], params.Env, params.Writer)
				destDir = e.getAbsPath(destDir)

				// Optional: specific files to extract
				var filesToExtract map[string]bool
				if len(args) > 1 && args[1] != nil {
					switch v := args[1].(type) {
					case *object.Array:
						filesToExtract = make(map[string]bool)
						for _, elem := range v.Data.Elements {
							filesToExtract[e.objectToString(elem, params.Env, params.Writer)] = true
						}
					case *object.String:
						filesToExtract = map[string]bool{v.Value: true}
					}
				}

				for _, f := range data.reader.File {
					if filesToExtract != nil && !filesToExtract[f.Name] {
						continue
					}

					fpath := filepath.Join(destDir, f.Name)

					// Security: prevent zip slip
					if !strings.HasPrefix(filepath.Clean(fpath), filepath.Clean(destDir)+string(os.PathSeparator)) {
						continue
					}

					if f.FileInfo().IsDir() {
						os.MkdirAll(fpath, os.ModePerm)
						continue
					}

					os.MkdirAll(filepath.Dir(fpath), os.ModePerm)

					outFile, err := os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
					if err != nil {
						return &object.Boolean{Value: false}
					}

					rc, err := f.Open()
					if err != nil {
						outFile.Close()
						return &object.Boolean{Value: false}
					}

					_, err = io.Copy(outFile, rc)
					outFile.Close()
					rc.Close()
					if err != nil {
						return &object.Boolean{Value: false}
					}
				}

				return &object.Boolean{Value: true}
			},
		}
		zipArchiveClass.MethodVisibility["extractto"] = object.VISIBILITY_PUBLIC

		// getFromName($name, $length = 0, $flags = 0): string|false
		zipArchiveClass.Methods["getfromname"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				args := params.Args
				if len(args) < 1 {
					return &object.Boolean{Value: false}
				}

				data, ok := this.InternalData.(*zipArchiveData)
				if !ok || data.reader == nil {
					return &object.Boolean{Value: false}
				}

				name := e.objectToString(args[0], params.Env, params.Writer)

				for _, f := range data.reader.File {
					if f.Name == name {
						rc, err := f.Open()
						if err != nil {
							return &object.Boolean{Value: false}
						}
						defer rc.Close()

						content, err := io.ReadAll(rc)
						if err != nil {
							return &object.Boolean{Value: false}
						}
						return &object.String{Value: string(content)}
					}
				}

				return &object.Boolean{Value: false}
			},
		}
		zipArchiveClass.MethodVisibility["getfromname"] = object.VISIBILITY_PUBLIC

		// locateName($name, $flags = 0): int|false
		zipArchiveClass.Methods["locatename"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				args := params.Args
				if len(args) < 1 {
					return &object.Boolean{Value: false}
				}

				data, ok := this.InternalData.(*zipArchiveData)
				if !ok || data.reader == nil {
					return &object.Boolean{Value: false}
				}

				name := e.objectToString(args[0], params.Env, params.Writer)
				flags := int64(0)
				if len(args) > 1 {
					flags = toInt64(args[1])
				}

				for i, f := range data.reader.File {
					match := false
					if flags&ZIPARCHIVE_FL_NOCASE != 0 {
						match = strings.EqualFold(f.Name, name)
					} else {
						match = f.Name == name
					}
					if flags&ZIPARCHIVE_FL_NODIR != 0 {
						match = match && !f.FileInfo().IsDir()
					}
					if match {
						return &object.Integer{Value: int64(i)}
					}
				}

				return &object.Boolean{Value: false}
			},
		}
		zipArchiveClass.MethodVisibility["locatename"] = object.VISIBILITY_PUBLIC

		// count(): int
		zipArchiveClass.Methods["count"] = &object.Function{
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				this := params.Instance
				data, ok := this.InternalData.(*zipArchiveData)
				if !ok || data.reader == nil {
					return &object.Integer{Value: 0}
				}
				return &object.Integer{Value: int64(len(data.reader.File))}
			},
		}
		zipArchiveClass.MethodVisibility["count"] = object.VISIBILITY_PUBLIC
	})

	env.SetClass("ZipArchive", zipArchiveClass)
	// WordPress uses ZIPARCHIVE::CHECKCONS (all caps)
	env.SetClass("ZIPARCHIVE", zipArchiveClass)
}

