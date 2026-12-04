package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/object"
	"strconv"
	"strings"
	"time"
)

func registerSystemBuiltins(builtins map[string]*object.Builtin) {
	builtins["exit"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			var status object.Object = object.NULL
			if len(params.Args) > 0 {
				status = params.Args[0]
			}
			return &object.Exit{Value: status}
		},
	}
	builtins["die"] = builtins["exit"]

	builtins["phpversion"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) > 0 {
				// Optional extension name
				eval := params.Context.(*Evaluator)
				ext := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
				if ext == "standard" || ext == "core" || ext == "mysqli" || ext == "pdo" {
					return &object.String{Value: config.PHPVersion}
				}
				return object.FALSE
			}
			return &object.String{Value: config.PHPVersion}
		},
	}

	builtins["version_compare"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: fmt.Sprintf("version_compare() expects at least 2 parameters, %d given", len(params.Args))}
			}

			eval := params.Context.(*Evaluator)
			v1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			v2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			compare := func(version1, version2 string) int {
				prep := func(v string) []string {
					v = strings.ToLower(v)
					for _, sep := range []string{"-", "+", "_"} {
						v = strings.ReplaceAll(v, sep, ".")
					}
					var parts []string
					var current strings.Builder
					for i := 0; i < len(v); i++ {
						ch := v[i]
						if ch == '.' {
							if current.Len() > 0 {
								parts = append(parts, current.String())
								current.Reset()
							}
							continue
						}
						if current.Len() > 0 {
							last := v[i-1]
							isDigit := ch >= '0' && ch <= '9'
							lastWasDigit := last >= '0' && last <= '9'
							if isDigit != lastWasDigit {
								parts = append(parts, current.String())
								current.Reset()
							}
						}
						current.WriteByte(ch)
					}
					if current.Len() > 0 {
						parts = append(parts, current.String())
					}
					return parts
				}

				p1 := prep(version1)
				p2 := prep(version2)

				rank := map[string]int{
					"dev":   -1,
					"alpha": 1,
					"a":     1,
					"beta":  2,
					"b":     2,
					"rc":    3,
					"#":     4,
					"pl":    5,
					"p":     5,
				}

				compareParts := func(s1, s2 string) int {
					if s1 == s2 {
						return 0
					}
					n1, err1 := strconv.Atoi(s1)
					n2, err2 := strconv.Atoi(s2)
					if err1 == nil && err2 == nil {
						if n1 < n2 {
							return -1
						}
						if n1 > n2 {
							return 1
						}
						return 0
					}
					if err1 == nil {
						return 1
					}
					if err2 == nil {
						return -1
					}
					r1, ok1 := rank[s1]
					r2, ok2 := rank[s2]
					if !ok1 {
						r1 = 0
					}
					if !ok2 {
						r2 = 0
					}
					if r1 < r2 {
						return -1
					}
					if r1 > r2 {
						return 1
					}
					return 0
				}

				maxLen := len(p1)
				if len(p2) > maxLen {
					maxLen = len(p2)
				}
				for i := 0; i < maxLen; i++ {
					s1, s2 := "", ""
					if i < len(p1) {
						s1 = p1[i]
					}
					if i < len(p2) {
						s2 = p2[i]
					}
					res := compareParts(s1, s2)
					if res != 0 {
						if s1 == "" && s2 == "0" {
							continue
						}
						if s1 == "0" && s2 == "" {
							continue
						}
						return res
					}
				}
				return 0
			}

			res := compare(v1, v2)

			if len(params.Args) >= 3 {
				op := eval.objectToString(params.Args[2], params.Env, params.Writer)
				switch op {
				case "<", "lt":
					return nativeBoolToBooleanObject(res < 0)
				case "<=", "le":
					return nativeBoolToBooleanObject(res <= 0)
				case ">", "gt":
					return nativeBoolToBooleanObject(res > 0)
				case ">=", "ge":
					return nativeBoolToBooleanObject(res >= 0)
				case "==", "=", "eq":
					return nativeBoolToBooleanObject(res == 0)
				case "!=", "<>", "ne":
					return nativeBoolToBooleanObject(res != 0)
				default:
					return object.NULL
				}
			}
			return &object.Integer{Value: int64(res)}
		},
	}

	builtins["assert"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			if !isTruthy(params.Args[0]) {
				// In real PHP this throws an AssertionError or issues a warning
				return &object.Error{Message: "Assertion failed"}
			}
			return object.TRUE
		},
	}

	builtins["extension_loaded"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			ext := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			for _, l := range loadedExtensions {
				if strings.EqualFold(l, ext) {
					return object.TRUE
				}
			}
			return object.FALSE
		},
	}

	builtins["error_reporting"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Stub: Return E_ALL (32767)
			return &object.Integer{Value: 32767}
		},
	}

	builtins["error_log"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			msg := eval.objectToString(params.Args[0], params.Env, params.Writer)
			fmt.Fprintln(config.GetErrorWriter(), msg)
			return object.TRUE
		},
	}

	builtins["sleep"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			seconds := toInt64(params.Args[0])
			time.Sleep(time.Duration(seconds) * time.Second)
			return &object.Integer{Value: 0}
		},
	}
	builtins["usleep"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			microseconds := toInt64(params.Args[0])
			time.Sleep(time.Duration(microseconds) * time.Microsecond)
			return object.NULL
		},
	}
	builtins["error_get_last"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NULL
		},
	}

	builtins["error_clear_last"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NULL
		},
	}
	builtins["escapeshellarg"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: "''"}
			}
			eval := params.Context.(*Evaluator)
			arg := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return &object.String{Value: "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"}
		},
	}

	builtins["escapeshellcmd"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			eval := params.Context.(*Evaluator)
			cmd := eval.objectToString(params.Args[0], params.Env, params.Writer)
			meta := "#&;`|*?~<>^()[]{}$\\, \x0A"
			var res strings.Builder
			for _, r := range cmd {
				if strings.ContainsRune(meta, r) {
					res.WriteRune('\\')
				}
				res.WriteRune(r)
			}
			return &object.String{Value: res.String()}
		},
	}
}
