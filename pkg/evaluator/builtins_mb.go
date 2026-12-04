package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

func registerMBBuiltins(builtins map[string]*object.Builtin) {
	builtins["mb_internal_encoding"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) >= 1 {
				return object.TRUE
			}
			return &object.String{Value: "UTF-8"}
		},
	}
	builtins["mb_detect_encoding"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: "UTF-8"}
		},
	}
	builtins["mb_convert_encoding"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.objectToString(params.Args[0], params.Env, params.Writer)}
		},
	}
	builtins["mb_strtolower"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))}
		},
	}
	builtins["mb_strtoupper"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: strings.ToUpper(eval.objectToString(params.Args[0], params.Env, params.Writer))}
		},
	}
	builtins["mb_convert_case"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			mode := int(toInt64(params.Args[1]))
			switch mode {
			case 0: // MB_CASE_UPPER
				return &object.String{Value: strings.ToUpper(s)}
			case 1: // MB_CASE_LOWER
				return &object.String{Value: strings.ToLower(s)}
			case 2: // MB_CASE_TITLE
				runes := []rune(s)
				newWord := true
				for i, r := range runes {
					if unicode.IsSpace(r) || unicode.IsPunct(r) {
						newWord = true
					} else if newWord {
						runes[i] = unicode.ToUpper(r)
						newWord = false
					} else {
						runes[i] = unicode.ToLower(r)
					}
				}
				return &object.String{Value: string(runes)}
			}
			return &object.String{Value: s}
		},
	}
	builtins["mb_strpos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			offset := 0
			if len(params.Args) >= 3 {
				offset = int(toInt64(params.Args[2]))
			}
			runes := []rune(haystack)
			if offset < 0 {
				offset = len(runes) + offset
			}
			if offset < 0 || offset > len(runes) {
				return object.FALSE
			}
			idx := strings.Index(string(runes[offset:]), needle)
			if idx == -1 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(utf8.RuneCountInString(string(runes[:offset])) + utf8.RuneCountInString(string(runes[offset:])[:idx]))}
		},
	}
	builtins["mb_stripos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			haystack := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			needle := strings.ToLower(eval.objectToString(params.Args[1], params.Env, params.Writer))
			idx := strings.Index(haystack, needle)
			if idx == -1 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(utf8.RuneCountInString(haystack[:idx]))}
		},
	}
	builtins["mb_strrpos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			idx := strings.LastIndex(haystack, needle)
			if idx == -1 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(utf8.RuneCountInString(haystack[:idx]))}
		},
	}
	builtins["mb_strripos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			haystack := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			needle := strings.ToLower(eval.objectToString(params.Args[1], params.Env, params.Writer))
			idx := strings.LastIndex(haystack, needle)
			if idx == -1 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(utf8.RuneCountInString(haystack[:idx]))}
		},
	}
	builtins["mb_strstr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			before := false
			if len(params.Args) >= 3 {
				before = isTruthy(params.Args[2])
			}
			idx := strings.Index(haystack, needle)
			if idx == -1 {
				return object.FALSE
			}
			if before {
				return &object.String{Value: haystack[:idx]}
			}
			return &object.String{Value: haystack[idx:]}
		},
	}
	builtins["mb_stristr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			idx := strings.Index(strings.ToLower(haystack), strings.ToLower(needle))
			if idx == -1 {
				return object.FALSE
			}
			return &object.String{Value: haystack[idx:]}
		},
	}
	builtins["mb_strrchr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			if len(needle) > 1 {
				needle = needle[:1]
			}
			idx := strings.LastIndex(haystack, needle)
			if idx == -1 {
				return object.FALSE
			}
			return &object.String{Value: haystack[idx:]}
		},
	}
	builtins["mb_strrichr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			idx := strings.LastIndex(strings.ToLower(haystack), strings.ToLower(needle))
			if idx == -1 {
				return object.FALSE
			}
			return &object.String{Value: haystack[idx:]}
		},
	}
	builtins["mb_substr_count"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Integer{Value: 0}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			return &object.Integer{Value: int64(strings.Count(haystack, needle))}
		},
	}
	builtins["mb_strcut"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			start := int(toInt64(params.Args[1]))
			if start < 0 {
				start = 0
			}
			if start >= len(s) {
				return &object.String{Value: ""}
			}
			end := len(s)
			if len(params.Args) >= 3 {
				l := int(toInt64(params.Args[2]))
				if l >= 0 && start+l < end {
					end = start + l
				}
			}
			return &object.String{Value: s[start:end]}
		},
	}
	builtins["mb_strimwidth"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			start := int(toInt64(params.Args[1]))
			width := int(toInt64(params.Args[2]))
			marker := ""
			if len(params.Args) >= 4 {
				marker = eval.objectToString(params.Args[3], params.Env, params.Writer)
			}
			runes := []rune(s)
			if start >= len(runes) {
				return &object.String{Value: ""}
			}
			if start+width >= len(runes) {
				return &object.String{Value: string(runes[start:])}
			}
			return &object.String{Value: string(runes[start:start+width-len([]rune(marker))]) + marker}
		},
	}
	builtins["mb_strwidth"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return &object.Integer{Value: int64(utf8.RuneCountInString(s))}
		},
	}
	builtins["mb_split"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			pattern := eval.objectToString(params.Args[0], params.Env, params.Writer)
			s := eval.objectToString(params.Args[1], params.Env, params.Writer)
			re, err := regexp.Compile(pattern)
			var parts []string
			if err != nil {
				// Fall back to plain string split if pattern is not a valid regex
				parts = strings.Split(s, pattern)
			} else {
				parts = re.Split(s, -1)
			}
			res := make([]object.Object, len(parts))
			for i, p := range parts {
				res[i] = &object.String{Value: p}
			}
			return object.NewArray(res)
		},
	}
	builtins["mb_list_encodings"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray([]object.Object{
				&object.String{Value: "UTF-8"},
				&object.String{Value: "ASCII"},
				&object.String{Value: "ISO-8859-1"},
			})
		},
	}
	builtins["mb_language"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: "neutral"} },
	}
	builtins["mb_encoding_aliases"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.NewArray(nil) },
	}
	builtins["mb_check_encoding"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["mb_convert_kana"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.objectToString(params.Args[0], params.Env, params.Writer)}
		},
	}
	builtins["mb_convert_variables"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: "UTF-8"} },
	}
	builtins["mb_decode_mimeheader"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.objectToString(params.Args[0], params.Env, params.Writer)}
		},
	}
	builtins["mb_decode_numericentity"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.objectToString(params.Args[0], params.Env, params.Writer)}
		},
	}
	builtins["mb_detect_order"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return object.NewArray([]object.Object{&object.String{Value: "UTF-8"}})
		},
	}
	builtins["mb_encode_mimeheader"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.objectToString(params.Args[0], params.Env, params.Writer)}
		},
	}
	builtins["mb_encode_numericentity"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.objectToString(params.Args[0], params.Env, params.Writer)}
		},
	}
	builtins["mb_get_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.NewHash() },
	}
	builtins["mb_http_input"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["mb_http_output"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: "UTF-8"} },
	}
	builtins["mb_output_handler"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			eval := params.Context.(*Evaluator)
			return &object.String{Value: eval.objectToString(params.Args[0], params.Env, params.Writer)}
		},
	}
	builtins["mb_parse_str"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	builtins["mb_preferred_mime_name"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: "UTF-8"} },
	}
	builtins["mb_regex_encoding"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: "UTF-8"} },
	}
	builtins["mb_regex_set_options"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return &object.String{Value: ""} },
	}
	builtins["mb_send_mail"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
	}
	builtins["mb_substitute_character"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object { return object.TRUE },
	}
	// mb_ereg* stubs
	stubs := []string{
		"mb_ereg", "mb_ereg_match", "mb_ereg_replace", "mb_ereg_replace_callback",
		"mb_ereg_search", "mb_ereg_search_getpos", "mb_ereg_search_getregs",
		"mb_ereg_search_init", "mb_ereg_search_pos", "mb_ereg_search_regs",
		"mb_ereg_search_setpos", "mb_eregi", "mb_eregi_replace",
		"mbereg", "mbereg_match", "mbereg_replace", "mbereg_search",
		"mbereg_search_getpos", "mbereg_search_getregs", "mbereg_search_init",
		"mbereg_search_pos", "mbereg_search_regs", "mbereg_search_setpos",
		"mberegi", "mberegi_replace", "mbregex_encoding", "mbsplit",
	}
	for _, name := range stubs {
		builtins[name] = &object.Builtin{
			Fn: func(params object.BuiltinParams) object.Object { return object.FALSE },
		}
	}
}
