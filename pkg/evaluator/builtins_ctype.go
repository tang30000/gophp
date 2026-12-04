package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"unicode"
)

func registerCTypeBuiltins(builtins map[string]*object.Builtin) {
	builtins["ctype_alnum"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_alpha"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsLetter(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_cntrl"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsControl(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_digit"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsDigit(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_graph"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsPrint(r) || unicode.IsSpace(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_lower"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsLower(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_print"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsPrint(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_punct"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsPunct(r) && !unicode.IsSymbol(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_space"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsSpace(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_upper"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !unicode.IsUpper(r) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
	builtins["ctype_xdigit"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if str == "" {
				return object.FALSE
			}
			for _, r := range str {
				if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
					return object.FALSE
				}
			}
			return object.TRUE
		},
	}
}
