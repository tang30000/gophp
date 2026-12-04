package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	sharedNormalizerClass *object.Class
	intlClassesOnce       sync.Once
)

func registerIntlBuiltins(builtins map[string]*object.Builtin) {
	// intl_is_failure — Check whether the given error code indicates failure
	builtins["intl_is_failure"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 1 {
				return object.FALSE
			}
			code := toInt64(p.Args[0])
			if code > 0 {
				return object.TRUE
			}
			return object.FALSE
		},
	}

	// intl_get_error_code — Get the last error code
	builtins["intl_get_error_code"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			return &object.Integer{Value: 0}
		},
	}

	// intl_get_error_message — Get description of the last error
	builtins["intl_get_error_message"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			return &object.String{Value: "U_ZERO_ERROR"}
		},
	}

	// intl_error_name — Get symbolic name for a given error code
	builtins["intl_error_name"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			return &object.String{Value: "U_ZERO_ERROR"}
		},
	}

	// grapheme_strlen — Get string length in grapheme units
	builtins["grapheme_strlen"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 1 {
				return object.NULL
			}
			s := p.Args[0].ToPHPString()
			clusters := splitGraphemes(s)
			return &object.Integer{Value: int64(len(clusters))}
		},
	}

	// grapheme_substr — Return part of a string (grapheme-based)
	builtins["grapheme_substr"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 2 {
				return object.FALSE
			}
			s := p.Args[0].ToPHPString()
			start := int(toInt64(p.Args[1]))

			clusters := splitGraphemes(s)
			total := len(clusters)

			if start < 0 {
				start = total + start
				if start < 0 {
					start = 0
				}
			}
			if start >= total {
				return object.FALSE
			}

			length := total - start
			if len(p.Args) > 2 && p.Args[2] != object.NULL {
				length = int(toInt64(p.Args[2]))
				if length < 0 {
					length = total - start + length
					if length < 0 {
						return object.FALSE
					}
				}
			}

			end := start + length
			if end > total {
				end = total
			}

			var result strings.Builder
			for i := start; i < end; i++ {
				result.WriteString(clusters[i])
			}
			return &object.String{Value: result.String()}
		},
	}

	// grapheme_strpos — Find position of first occurrence
	builtins["grapheme_strpos"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 2 {
				return object.FALSE
			}
			haystack := p.Args[0].ToPHPString()
			needle := p.Args[1].ToPHPString()
			offset := 0
			if len(p.Args) > 2 {
				offset = int(toInt64(p.Args[2]))
			}

			clusters := splitGraphemes(haystack)
			needleClusters := splitGraphemes(needle)

			if len(needleClusters) == 0 {
				return object.FALSE
			}

			for i := offset; i <= len(clusters)-len(needleClusters); i++ {
				match := true
				for j := 0; j < len(needleClusters); j++ {
					if clusters[i+j] != needleClusters[j] {
						match = false
						break
					}
				}
				if match {
					return &object.Integer{Value: int64(i)}
				}
			}
			return object.FALSE
		},
	}

	// grapheme_strrpos — Find position of last occurrence
	builtins["grapheme_strrpos"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 2 {
				return object.FALSE
			}
			haystack := p.Args[0].ToPHPString()
			needle := p.Args[1].ToPHPString()

			clusters := splitGraphemes(haystack)
			needleClusters := splitGraphemes(needle)

			if len(needleClusters) == 0 {
				return object.FALSE
			}

			for i := len(clusters) - len(needleClusters); i >= 0; i-- {
				match := true
				for j := 0; j < len(needleClusters); j++ {
					if clusters[i+j] != needleClusters[j] {
						match = false
						break
					}
				}
				if match {
					return &object.Integer{Value: int64(i)}
				}
			}
			return object.FALSE
		},
	}

	// grapheme_extract — Extract a sequence of grapheme clusters
	builtins["grapheme_extract"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 2 {
				return object.FALSE
			}
			s := p.Args[0].ToPHPString()
			size := int(toInt64(p.Args[1]))
			clusters := splitGraphemes(s)
			if size > len(clusters) {
				size = len(clusters)
			}
			var result strings.Builder
			for i := 0; i < size; i++ {
				result.WriteString(clusters[i])
			}
			return &object.String{Value: result.String()}
		},
	}

	// normalizer_normalize — Procedural alias for Normalizer::normalize
	builtins["normalizer_normalize"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 1 {
				return object.FALSE
			}
			input := p.Args[0].ToPHPString()
			formVal := int64(16) // Default NFC
			if len(p.Args) > 1 && p.Args[1] != object.NULL {
				formVal = toInt64(p.Args[1])
			}

			var result string
			switch formVal {
			case 4: // NFD
				result = norm.NFD.String(input)
			case 8: // NFKD
				result = norm.NFKD.String(input)
			case 16: // NFC
				result = norm.NFC.String(input)
			case 32: // NFKC
				result = norm.NFKC.String(input)
			case 1: // NONE
				result = input
			default:
				result = norm.NFC.String(input)
			}
			return &object.String{Value: result}
		},
	}

	// normalizer_is_normalized — Procedural alias for Normalizer::isNormalized
	builtins["normalizer_is_normalized"] = &object.Builtin{
		Fn: func(p object.BuiltinParams) object.Object {
			if len(p.Args) < 1 {
				return object.FALSE
			}
			input := p.Args[0].ToPHPString()
			formVal := int64(16) // Default NFC
			if len(p.Args) > 1 && p.Args[1] != object.NULL {
				formVal = toInt64(p.Args[1])
			}

			var isNorm bool
			switch formVal {
			case 4:
				isNorm = norm.NFD.IsNormalString(input)
			case 8:
				isNorm = norm.NFKD.IsNormalString(input)
			case 16:
				isNorm = norm.NFC.IsNormalString(input)
			case 32:
				isNorm = norm.NFKC.IsNormalString(input)
			case 1:
				isNorm = true
			default:
				isNorm = norm.NFC.IsNormalString(input)
			}
			if isNorm {
				return object.TRUE
			}
			return object.FALSE
		},
	}
}

// RegisterIntlClasses registers the Normalizer class
func RegisterIntlClasses(env *object.Environment) {
	intlClassesOnce.Do(func() {
		sharedNormalizerClass = &object.Class{
			Name:             "Normalizer",
			Methods:          make(map[string]*object.Function),
			MethodVisibility: make(map[string]int),
			Properties:       make(map[string]object.Object),
			PropVisibility:   make(map[string]int),
			StaticProperties: make(map[string]object.Object),
			StaticMethods:    make(map[string]*object.Function),
			Constants:        make(map[string]object.Object),
		}

		// Constants
		sharedNormalizerClass.Constants["FORM_D"] = &object.Integer{Value: 4}
		sharedNormalizerClass.Constants["FORM_KD"] = &object.Integer{Value: 8}
		sharedNormalizerClass.Constants["FORM_C"] = &object.Integer{Value: 16}
		sharedNormalizerClass.Constants["FORM_KC"] = &object.Integer{Value: 32}
		sharedNormalizerClass.Constants["NFD"] = &object.Integer{Value: 4}
		sharedNormalizerClass.Constants["NFKD"] = &object.Integer{Value: 8}
		sharedNormalizerClass.Constants["NFC"] = &object.Integer{Value: 16}
		sharedNormalizerClass.Constants["NFKC"] = &object.Integer{Value: 32}
		sharedNormalizerClass.Constants["NONE"] = &object.Integer{Value: 1}

		// Normalizer::normalize static method
		normalizeFn := &object.Function{
			BuiltinFn: func(p object.BuiltinParams) object.Object {
				if len(p.Args) < 1 {
					return object.FALSE
				}
				input := p.Args[0].ToPHPString()
				form := int64(16) // Default NFC
				if len(p.Args) > 1 && p.Args[1] != object.NULL {
					form = toInt64(p.Args[1])
				}

				var result string
				switch form {
				case 4: // NFD
					result = norm.NFD.String(input)
				case 8: // NFKD
					result = norm.NFKD.String(input)
				case 16: // NFC
					result = norm.NFC.String(input)
				case 32: // NFKC
					result = norm.NFKC.String(input)
				case 1: // NONE
					result = input
				default:
					result = norm.NFC.String(input)
				}
				return &object.String{Value: result}
			},
		}
		sharedNormalizerClass.StaticMethods["normalize"] = normalizeFn
		sharedNormalizerClass.Methods["normalize"] = normalizeFn

		// Normalizer::isNormalized static method
		isNormalizedFn := &object.Function{
			BuiltinFn: func(p object.BuiltinParams) object.Object {
				if len(p.Args) < 1 {
					return object.FALSE
				}
				input := p.Args[0].ToPHPString()
				form := int64(16) // Default NFC
				if len(p.Args) > 1 && p.Args[1] != object.NULL {
					form = toInt64(p.Args[1])
				}

				var isNorm bool
				switch form {
				case 4:
					isNorm = norm.NFD.IsNormalString(input)
				case 8:
					isNorm = norm.NFKD.IsNormalString(input)
				case 16:
					isNorm = norm.NFC.IsNormalString(input)
				case 32:
					isNorm = norm.NFKC.IsNormalString(input)
				case 1:
					isNorm = true
				default:
					isNorm = norm.NFC.IsNormalString(input)
				}
				if isNorm {
					return object.TRUE
				}
				return object.FALSE
			},
		}
		sharedNormalizerClass.StaticMethods["isnormalized"] = isNormalizedFn
		sharedNormalizerClass.Methods["isnormalized"] = isNormalizedFn
	})

	env.SetClass("Normalizer", sharedNormalizerClass)
}

// splitGraphemes splits a string into grapheme clusters (simplified)
func splitGraphemes(s string) []string {
	var clusters []string
	for len(s) > 0 {
		cluster, size := firstGraphemeCluster(s)
		if size == 0 {
			break
		}
		clusters = append(clusters, cluster)
		s = s[size:]
	}
	return clusters
}

// firstGraphemeCluster returns the first grapheme cluster and its byte length
func firstGraphemeCluster(s string) (string, int) {
	if len(s) == 0 {
		return "", 0
	}
	runes := []rune(s)
	size := len(string(runes[0:1]))
	i := 1
	for i < len(runes) {
		if unicode.In(runes[i], unicode.Mn, unicode.Mc, unicode.Me) {
			size += len(string(runes[i : i+1]))
			i++
		} else {
			break
		}
	}
	return s[:size], size
}
