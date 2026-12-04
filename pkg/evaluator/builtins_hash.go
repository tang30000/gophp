package evaluator

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"github.com/tang30000/gophp/pkg/object"
	"hash"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

func registerHashBuiltins(builtins map[string]*object.Builtin) {
	builtins["hash"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			algo := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			data := eval.objectToString(params.Args[1], params.Env, params.Writer)
			raw := false
			if len(params.Args) >= 3 {
				raw = isTruthy(params.Args[2])
			}
			var h hash.Hash
			h = getHashFunc(algo)()
			h.Write([]byte(data))
			sum := h.Sum(nil)
			if raw {
				return &object.String{Value: string(sum), RawBytes: sum}
			}
			return &object.String{Value: hex.EncodeToString(sum)}
		},
	}
	builtins["hash_hmac"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			algo := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			data := eval.objectToString(params.Args[1], params.Env, params.Writer)
			key := eval.objectToString(params.Args[2], params.Env, params.Writer)
			raw := false
			if len(params.Args) >= 4 {
				raw = isTruthy(params.Args[3])
			}
			hf := getHashFunc(algo)
			mac := hmac.New(hf, []byte(key))
			mac.Write([]byte(data))
			sum := mac.Sum(nil)
			if raw {
				return &object.String{Value: string(sum), RawBytes: sum}
			}
			return &object.String{Value: hex.EncodeToString(sum)}
		},
	}
	builtins["hash_equals"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			a := eval.objectToString(params.Args[0], params.Env, params.Writer)
			b := eval.objectToString(params.Args[1], params.Env, params.Writer)
			return nativeBoolToBooleanObject(hmac.Equal([]byte(a), []byte(b)))
		},
	}
	builtins["hash_algos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			algos := []string{"md5", "sha1", "sha256", "sha384", "sha512", "crc32"}
			res := make([]object.Object, len(algos))
			for i, a := range algos {
				res[i] = &object.String{Value: a}
			}
			return object.NewArray(res)
		},
	}
	builtins["hash_file"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			algo := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			path := eval.objectToString(params.Args[1], params.Env, params.Writer)
			raw := false
			if len(params.Args) >= 3 {
				raw = isTruthy(params.Args[2])
			}
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			f, err := os.Open(absPath)
			if err != nil {
				return object.FALSE
			}
			defer f.Close()
			var h hash.Hash
			h = getHashFunc(algo)()
			io.Copy(h, f)
			sum := h.Sum(nil)
			if raw {
				return &object.String{Value: string(sum), RawBytes: sum}
			}
			return &object.String{Value: hex.EncodeToString(sum)}
		},
	}
	builtins["hash_hmac_file"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["hash_pbkdf2"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: ""} },
	}
	builtins["hash_hkdf"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: ""} },
	}
	builtins["hash_init"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["hash_update"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["hash_update_file"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["hash_update_stream"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.Integer{Value: 0} },
	}
	builtins["hash_final"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: ""} },
	}
	builtins["hash_copy"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["md5_file"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			raw := false
			if len(params.Args) >= 2 {
				raw = isTruthy(params.Args[1])
			}
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			data, err := os.ReadFile(absPath)
			if err != nil {
				return object.FALSE
			}
			sum := md5.Sum(data)
			if raw {
				return &object.String{Value: string(sum[:]), RawBytes: sum[:]}
			}
			return &object.String{Value: hex.EncodeToString(sum[:])}
		},
	}
	builtins["sha1_file"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			path := eval.objectToString(params.Args[0], params.Env, params.Writer)
			raw := false
			if len(params.Args) >= 2 {
				raw = isTruthy(params.Args[1])
			}
			absPath, _, safe := eval.CheckSafePath(path)
			if !safe {
				return object.FALSE
			}
			data, err := os.ReadFile(absPath)
			if err != nil {
				return object.FALSE
			}
			sum := sha1.Sum(data)
			if raw {
				return &object.String{Value: string(sum[:]), RawBytes: sum[:]}
			}
			return &object.String{Value: hex.EncodeToString(sum[:])}
		},
	}
	builtins["password_hash"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			pw := eval.objectToString(params.Args[0], params.Env, params.Writer)
			hashed, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
			if err != nil {
				return object.FALSE
			}
			return &object.String{Value: string(hashed)}
		},
	}
	builtins["password_verify"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			pw := eval.objectToString(params.Args[0], params.Env, params.Writer)
			hash_ := eval.objectToString(params.Args[1], params.Env, params.Writer)
			err := bcrypt.CompareHashAndPassword([]byte(hash_), []byte(pw))
			return nativeBoolToBooleanObject(err == nil)
		},
	}
	builtins["password_needs_rehash"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["password_get_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			res := object.NewHash()
			eval.setHashValue(res, "algo", &object.Integer{Value: 1})
			eval.setHashValue(res, "algoName", &object.String{Value: "bcrypt"})
			eval.setHashValue(res, "options", object.NewHash())
			return res
		},
	}
	builtins["crypt"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			pw := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if len(params.Args) >= 2 {
				salt := eval.objectToString(params.Args[1], params.Env, params.Writer)
				if strings.HasPrefix(salt, "$2y$") || strings.HasPrefix(salt, "$2a$") {
					hashed, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
					if err != nil {
						return object.FALSE
					}
					return &object.String{Value: string(hashed)}
				}
			}
			// Fallback: MD5-based
			sum := md5.Sum([]byte(pw))
			return &object.String{Value: hex.EncodeToString(sum[:])}
		},
	}
}
