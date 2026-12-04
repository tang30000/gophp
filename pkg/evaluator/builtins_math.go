package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"math"
	"math/rand"
	"strconv"
)

func registerMathBuiltins(builtins map[string]*object.Builtin) {
	builtins["pow"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "pow() expects 2 parameters"}
			}
			base := toFloat64(params.Args[0])
			exp := toFloat64(params.Args[1])
			res := math.Pow(base, exp)
			if res == math.Trunc(res) && res <= float64(math.MaxInt64) && res >= float64(math.MinInt64) {
				return &object.Integer{Value: int64(res)}
			}
			return &object.Float{Value: res}
		},
	}
	builtins["sqrt"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "sqrt() expects 1 parameter"}
			}
			val := toFloat64(params.Args[0])
			return &object.Float{Value: math.Sqrt(val)}
		},
	}
	builtins["abs"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "abs() expects 1 parameter"}
			}
			arg := params.Args[0]
			if i, ok := arg.(*object.Integer); ok {
				v := i.Value
				if v < 0 {
					v = -v
				}
				return &object.Integer{Value: v}
			}
			val := toFloat64(arg)
			return &object.Float{Value: math.Abs(val)}
		},
	}
	builtins["round"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "round() expects at least 1 parameter"}
			}
			val := toFloat64(params.Args[0])
			precision := 0
			if len(params.Args) >= 2 {
				precision = int(toInt64(params.Args[1]))
			}
			ratio := math.Pow(10, float64(precision))
			return &object.Float{Value: math.Round(val*ratio) / ratio}
		},
	}
	builtins["ceil"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "ceil() expects 1 parameter"}
			}
			val := toFloat64(params.Args[0])
			return &object.Float{Value: math.Ceil(val)}
		},
	}
	builtins["floor"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "floor() expects 1 parameter"}
			}
			val := toFloat64(params.Args[0])
			return &object.Float{Value: math.Floor(val)}
		},
	}

	// Trig functions
	builtins["pi"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Float{Value: math.Pi}
		},
	}
	builtins["sin"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "sin() expects 1 parameter"}
			}
			return &object.Float{Value: math.Sin(toFloat64(params.Args[0]))}
		},
	}
	builtins["cos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "cos() expects 1 parameter"}
			}
			return &object.Float{Value: math.Cos(toFloat64(params.Args[0]))}
		},
	}
	builtins["tan"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "tan() expects 1 parameter"}
			}
			return &object.Float{Value: math.Tan(toFloat64(params.Args[0]))}
		},
	}
	builtins["asin"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "asin() expects 1 parameter"}
			}
			return &object.Float{Value: math.Asin(toFloat64(params.Args[0]))}
		},
	}
	builtins["acos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "acos() expects 1 parameter"}
			}
			return &object.Float{Value: math.Acos(toFloat64(params.Args[0]))}
		},
	}
	builtins["atan"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "atan() expects 1 parameter"}
			}
			return &object.Float{Value: math.Atan(toFloat64(params.Args[0]))}
		},
	}
	builtins["atan2"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "atan2() expects 2 parameters"}
			}
			y := toFloat64(params.Args[0])
			x := toFloat64(params.Args[1])
			return &object.Float{Value: math.Atan2(y, x)}
		},
	}

	// Hyperbolic functions
	builtins["sinh"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "sinh() expects 1 parameter"}
			}
			return &object.Float{Value: math.Sinh(toFloat64(params.Args[0]))}
		},
	}
	builtins["cosh"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "cosh() expects 1 parameter"}
			}
			return &object.Float{Value: math.Cosh(toFloat64(params.Args[0]))}
		},
	}
	builtins["tanh"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "tanh() expects 1 parameter"}
			}
			return &object.Float{Value: math.Tanh(toFloat64(params.Args[0]))}
		},
	}
	builtins["asinh"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "asinh() expects 1 parameter"}
			}
			return &object.Float{Value: math.Asinh(toFloat64(params.Args[0]))}
		},
	}
	builtins["acosh"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "acosh() expects 1 parameter"}
			}
			return &object.Float{Value: math.Acosh(toFloat64(params.Args[0]))}
		},
	}
	builtins["atanh"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "atanh() expects 1 parameter"}
			}
			return &object.Float{Value: math.Atanh(toFloat64(params.Args[0]))}
		},
	}

	// Exponential and Logarithmic functions
	builtins["exp"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "exp() expects 1 parameter"}
			}
			return &object.Float{Value: math.Exp(toFloat64(params.Args[0]))}
		},
	}
	builtins["expm1"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "expm1() expects 1 parameter"}
			}
			return &object.Float{Value: math.Expm1(toFloat64(params.Args[0]))}
		},
	}
	builtins["log"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) == 0 {
				return &object.Error{Message: "log() expects at least 1 parameter"}
			}
			val := toFloat64(params.Args[0])
			if len(params.Args) == 1 {
				return &object.Float{Value: math.Log(val)}
			}
			base := toFloat64(params.Args[1])
			return &object.Float{Value: math.Log(val) / math.Log(base)}
		},
	}
	builtins["log10"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "log10() expects 1 parameter"}
			}
			return &object.Float{Value: math.Log10(toFloat64(params.Args[0]))}
		},
	}
	builtins["log1p"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "log1p() expects 1 parameter"}
			}
			return &object.Float{Value: math.Log1p(toFloat64(params.Args[0]))}
		},
	}

	// Misc math functions
	builtins["fmod"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "fmod() expects 2 parameters"}
			}
			x := toFloat64(params.Args[0])
			y := toFloat64(params.Args[1])
			return &object.Float{Value: math.Mod(x, y)}
		},
	}
	builtins["hypot"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "hypot() expects 2 parameters"}
			}
			x := toFloat64(params.Args[0])
			y := toFloat64(params.Args[1])
			return &object.Float{Value: math.Hypot(x, y)}
		},
	}
	builtins["is_finite"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			val := toFloat64(params.Args[0])
			return nativeBoolToBooleanObject(!math.IsInf(val, 0) && !math.IsNaN(val))
		},
	}
	builtins["is_infinite"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			val := toFloat64(params.Args[0])
			return nativeBoolToBooleanObject(math.IsInf(val, 0))
		},
	}
	builtins["is_nan"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return object.FALSE
			}
			val := toFloat64(params.Args[0])
			return nativeBoolToBooleanObject(math.IsNaN(val))
		},
	}

	// Base conversion functions
	builtins["bindec"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			val, err := strconv.ParseInt(str, 2, 64)
			if err != nil {
				return &object.Integer{Value: 0}
			}
			return &object.Integer{Value: val}
		},
	}
	builtins["decbin"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: "0"}
			}
			val := toInt64(params.Args[0])
			return &object.String{Value: strconv.FormatInt(val, 2)}
		},
	}
	builtins["dechex"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: "0"}
			}
			val := toInt64(params.Args[0])
			return &object.String{Value: strconv.FormatInt(val, 16)}
		},
	}
	builtins["hexdec"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			val, err := strconv.ParseInt(str, 16, 64)
			if err != nil {
				return &object.Integer{Value: 0}
			}
			return &object.Integer{Value: val}
		},
	}
	builtins["decoct"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: "0"}
			}
			val := toInt64(params.Args[0])
			return &object.String{Value: strconv.FormatInt(val, 8)}
		},
	}
	builtins["octdec"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Integer{Value: 0}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			val, err := strconv.ParseInt(str, 8, 64)
			if err != nil {
				return &object.Integer{Value: 0}
			}
			return &object.Integer{Value: val}
		},
	}
	builtins["base_convert"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "base_convert() expects 3 parameters"}
			}
			eval := params.Context.(*Evaluator)
			number := eval.objectToString(params.Args[0], params.Env, params.Writer)
			frombase := int(toInt64(params.Args[1]))
			tobase := int(toInt64(params.Args[2]))

			val, err := strconv.ParseInt(number, frombase, 64)
			if err != nil {
				return &object.String{Value: "0"}
			}
			return &object.String{Value: strconv.FormatInt(val, tobase)}
		},
	}

	builtins["deg2rad"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Float{Value: 0}
			}
			deg := toFloat64(params.Args[0])
			return &object.Float{Value: deg * math.Pi / 180}
		},
	}
	builtins["rad2deg"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Float{Value: 0}
			}
			rad := toFloat64(params.Args[0])
			return &object.Float{Value: rad * 180 / math.Pi}
		},
	}
	builtins["rand"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			min := int64(0)
			max := int64(math.MaxInt32)
			if len(params.Args) >= 2 {
				min = toInt64(params.Args[0])
				max = toInt64(params.Args[1])
			}
			if max < min {
				return &object.Integer{Value: 0}
			}
			val := min + rand.Int63n(max-min+1)
			return &object.Integer{Value: val}
		},
	}
	builtins["srand"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) > 0 {
				seed := toInt64(params.Args[0])
				rand.Seed(seed)
			}
			return object.NULL
		},
	}
	builtins["mt_rand"] = builtins["rand"]
	builtins["mt_srand"] = builtins["srand"]
	builtins["getrandmax"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: math.MaxInt32}
		},
	}
	builtins["mt_getrandmax"] = builtins["getrandmax"]

	builtins["min"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) == 0 {
				return object.NULL
			}
			args := params.Args
			if len(args) == 1 {
				if arr, ok := args[0].(*object.Array); ok {
					args = arr.Data.Elements
				} else if hash, ok := args[0].(*object.Hash); ok {
					args = make([]object.Object, 0, len(hash.Data.Pairs))
					for _, k := range hash.Data.Keys {
						args = append(args, hash.Data.Pairs[k].Value)
					}
				}
			}
			if len(args) == 0 {
				return object.NULL
			}
			min := args[0]
			for i := 1; i < len(args); i++ {
				if compareObjects(args[i], min) < 0 {
					min = args[i]
				}
			}
			return min
		},
	}
	builtins["max"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) == 0 {
				return object.NULL
			}
			args := params.Args
			if len(args) == 1 {
				if arr, ok := args[0].(*object.Array); ok {
					args = arr.Data.Elements
				} else if hash, ok := args[0].(*object.Hash); ok {
					args = make([]object.Object, 0, len(hash.Data.Pairs))
					for _, k := range hash.Data.Keys {
						args = append(args, hash.Data.Pairs[k].Value)
					}
				}
			}
			if len(args) == 0 {
				return object.NULL
			}
			max := args[0]
			for i := 1; i < len(args); i++ {
				if compareObjects(args[i], max) > 0 {
					max = args[i]
				}
			}
			return max
		},
	}
}
