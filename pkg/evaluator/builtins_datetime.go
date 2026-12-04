package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"time"
)

func registerDateTimeBuiltins(builtins map[string]*object.Builtin) {
	builtins["date"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "date() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			format := eval.objectToString(params.Args[0], params.Env, params.Writer)
			t := time.Now()
			if len(params.Args) >= 2 {
				timestamp := toInt64(params.Args[1])
				t = time.Unix(timestamp, 0)
			}
			return &object.String{Value: formatPHPDate(format, t)}
		},
	}
	builtins["time"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: time.Now().Unix()}
		},
	}
	builtins["strtotime"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "strtotime() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			timeStr := eval.objectToString(params.Args[0], params.Env, params.Writer)
			now := time.Now()
			if len(params.Args) >= 2 {
				timestamp := toInt64(params.Args[1])
				now = time.Unix(timestamp, 0)
			}
			t, err := parseRelativeTime(timeStr, now)
			if err != nil {
				return object.FALSE
			}
			return &object.Integer{Value: t.Unix()}
		},
	}
	builtins["microtime"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			get_as_float := false
			if len(params.Args) >= 1 {
				get_as_float = isTruthy(params.Args[0])
			}
			now := time.Now()
			if get_as_float {
				return &object.Float{Value: float64(now.UnixNano()) / 1e9}
			}
			msec := float64(now.Nanosecond()) / 1e9
			sec := now.Unix()
			return &object.String{Value: fmt.Sprintf("%.8f %d", msec, sec)}
		},
	}
	builtins["date_default_timezone_set"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			// Stub
			return object.TRUE
		},
	}
	builtins["date_default_timezone_get"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Stub
			return &object.String{Value: "UTC"}
		},
	}

	builtins["mktime"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			now := time.Now()
			hour := int(now.Hour())
			minute := int(now.Minute())
			second := int(now.Second())
			month := int(now.Month())
			day := int(now.Day())
			year := int(now.Year())

			if len(params.Args) >= 1 {
				hour = int(toInt64(params.Args[0]))
			}
			if len(params.Args) >= 2 {
				minute = int(toInt64(params.Args[1]))
			}
			if len(params.Args) >= 3 {
				second = int(toInt64(params.Args[2]))
			}
			if len(params.Args) >= 4 {
				month = int(toInt64(params.Args[3]))
			}
			if len(params.Args) >= 5 {
				day = int(toInt64(params.Args[4]))
			}
			if len(params.Args) >= 6 {
				year = int(toInt64(params.Args[5]))
			}

			t := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.Local)
			return &object.Integer{Value: t.Unix()}
		},
	}

	builtins["gmmktime"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			now := time.Now().UTC()
			hour := int(now.Hour())
			minute := int(now.Minute())
			second := int(now.Second())
			month := int(now.Month())
			day := int(now.Day())
			year := int(now.Year())

			if len(params.Args) >= 1 {
				hour = int(toInt64(params.Args[0]))
			}
			if len(params.Args) >= 2 {
				minute = int(toInt64(params.Args[1]))
			}
			if len(params.Args) >= 3 {
				second = int(toInt64(params.Args[2]))
			}
			if len(params.Args) >= 4 {
				month = int(toInt64(params.Args[3]))
			}
			if len(params.Args) >= 5 {
				day = int(toInt64(params.Args[4]))
			}
			if len(params.Args) >= 6 {
				year = int(toInt64(params.Args[5]))
			}

			t := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
			return &object.Integer{Value: t.Unix()}
		},
	}

	builtins["gmdate"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "gmdate() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			format := eval.objectToString(params.Args[0], params.Env, params.Writer)
			t := time.Now().UTC()
			if len(params.Args) >= 2 {
				timestamp := toInt64(params.Args[1])
				t = time.Unix(timestamp, 0).UTC()
			}
			return &object.String{Value: formatPHPDate(format, t)}
		},
	}

	builtins["gettimeofday"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			now := time.Now()
			sec := now.Unix()
			usec := int64(now.Nanosecond() / 1000)

			get_as_float := false
			if len(params.Args) >= 1 {
				get_as_float = isTruthy(params.Args[0])
			}

			if get_as_float {
				return &object.Float{Value: float64(sec) + float64(usec)/1000000.0}
			}

			res := object.NewHash()
			eval := params.Context.(*Evaluator)
			eval.setHashValue(res, "sec", &object.Integer{Value: sec})
			eval.setHashValue(res, "usec", &object.Integer{Value: usec})
			eval.setHashValue(res, "minuteswest", &object.Integer{Value: 0})
			eval.setHashValue(res, "dsttime", &object.Integer{Value: 0})
			return res
		},
	}
}
