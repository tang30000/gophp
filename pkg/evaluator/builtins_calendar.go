package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"time"
)

func registerCalendarBuiltins(builtins map[string]*object.Builtin) {
	builtins["checkdate"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return object.FALSE
			}
			month := int(toInt64(params.Args[0]))
			day := int(toInt64(params.Args[1]))
			year := int(toInt64(params.Args[2]))

			if month < 1 || month > 12 {
				return object.FALSE
			}
			if year < 1 || year > 32767 {
				return object.FALSE
			}

			t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
			return nativeBoolToBooleanObject(t.Month() == time.Month(month) && t.Day() == day && t.Year() == year)
		},
	}

	builtins["cal_days_in_month"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Integer{Value: 0}
			}
			// calendar arg is ignored for now (assumed CAL_GREGORIAN)
			month := int(toInt64(params.Args[1]))
			year := int(toInt64(params.Args[2]))

			t := time.Date(year, time.Month(month+1), 0, 0, 0, 0, 0, time.UTC)
			return &object.Integer{Value: int64(t.Day())}
		},
	}

	builtins["cal_info"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			res := object.NewHash()
			// Minimal stub
			return res
		},
	}
}
