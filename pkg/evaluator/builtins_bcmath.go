package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"math/big"
)

func registerBCMathBuiltins(builtins map[string]*object.Builtin) {
	// Simple stub-like implementation using big.Float
	// PHP's bcmath uses a scale, which we'll handle simply for now

	builtins["bcadd"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			n1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			n2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			f1, _, _ := new(big.Float).Parse(n1, 10)
			f2, _, _ := new(big.Float).Parse(n2, 10)

			if f1 == nil || f2 == nil {
				return &object.String{Value: "0"}
			}

			res := new(big.Float).Add(f1, f2)
			return &object.String{Value: res.Text('f', -1)}
		},
	}

	builtins["bcsub"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			n1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			n2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			f1, _, _ := new(big.Float).Parse(n1, 10)
			f2, _, _ := new(big.Float).Parse(n2, 10)

			if f1 == nil || f2 == nil {
				return &object.String{Value: "0"}
			}

			res := new(big.Float).Sub(f1, f2)
			return &object.String{Value: res.Text('f', -1)}
		},
	}

	builtins["bcmul"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			n1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			n2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			f1, _, _ := new(big.Float).Parse(n1, 10)
			f2, _, _ := new(big.Float).Parse(n2, 10)

			if f1 == nil || f2 == nil {
				return &object.String{Value: "0"}
			}

			res := new(big.Float).Mul(f1, f2)
			return &object.String{Value: res.Text('f', -1)}
		},
	}

	builtins["bcdiv"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			n1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			n2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			f1, _, _ := new(big.Float).Parse(n1, 10)
			f2, _, _ := new(big.Float).Parse(n2, 10)

			if f1 == nil || f2 == nil {
				return &object.String{Value: "0"}
			}

			if f2.Sign() == 0 {
				return object.NULL
			}

			res := new(big.Float).Quo(f1, f2)
			return &object.String{Value: res.Text('f', -1)}
		},
	}

	builtins["bccomp"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Integer{Value: 0}
			}
			eval := params.Context.(*Evaluator)
			n1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			n2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			f1, _, _ := new(big.Float).Parse(n1, 10)
			f2, _, _ := new(big.Float).Parse(n2, 10)

			if f1 == nil || f2 == nil {
				return &object.Integer{Value: 0}
			}

			return &object.Integer{Value: int64(f1.Cmp(f2))}
		},
	}

	builtins["bcsqrt"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			n1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			f1, _, _ := new(big.Float).Parse(n1, 10)
			if f1 == nil {
				return &object.String{Value: "0"}
			}
			res := new(big.Float).Sqrt(f1)
			return &object.String{Value: res.Text('f', -1)}
		},
	}

	builtins["bcmod"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			n1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			n2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			i1, _ := new(big.Int).SetString(n1, 10)
			i2, _ := new(big.Int).SetString(n2, 10)

			if i1 == nil || i2 == nil || i2.Sign() == 0 {
				return &object.String{Value: "0"}
			}

			res := new(big.Int).Mod(i1, i2)
			return &object.String{Value: res.String()}
		},
	}

	builtins["bcpow"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			n1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			n2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			i1, _ := new(big.Int).SetString(n1, 10)
			i2, _ := new(big.Int).SetString(n2, 10)

			if i1 == nil || i2 == nil {
				return &object.String{Value: "1"}
			}

			res := new(big.Int).Exp(i1, i2, nil)
			return &object.String{Value: res.String()}
		},
	}

	builtins["bcscale"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			// Stub
			return object.TRUE
		},
	}
}
