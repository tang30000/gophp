package evaluator

import (
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/utils"
	"hash/crc32"
	"io"
	"math/rand"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// @verified
func registerStringBuiltins(builtins map[string]*object.Builtin) {
	// @verified DO NOT MODIFY - Used by Adminer XXTEA encryption (binary-safe length)
	builtins["strlen"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "strlen() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return &object.Integer{Value: int64(len(str))}
		},
	}
	builtins["strpos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "strpos() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)

			offset := 0
			if len(params.Args) >= 3 {
				offset = int(toInt64(params.Args[2]))
			}
			if offset < 0 {
				offset = len(haystack) + offset
			}
			if offset < 0 || offset > len(haystack) {
				return object.FALSE
			}

			idx := strings.Index(haystack[offset:], needle)
			if idx == -1 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(idx + offset)}
		},
	}
	// @verified DO NOT MODIFY - Used by Adminer XXTEA encryption (binary-safe substring)
	builtins["substr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "substr() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			start := int(toInt64(params.Args[1]))
			length := len(str)

			if len(params.Args) >= 3 {
				length = int(toInt64(params.Args[2]))
			}

			if start < 0 {
				start = len(str) + start
				if start < 0 {
					start = 0
				}
			}
			if start > len(str) {
				return object.FALSE
			}

			var end int
			if length < 0 {
				end = len(str) + length
				if end < start {
					return &object.String{Value: ""}
				}
			} else {
				end = start + length
				if end > len(str) {
					end = len(str)
				}
			}

			if end < start {
				return &object.String{Value: ""}
			}

			return &object.String{Value: str[start:end]}
		},
	}
	builtins["trim"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "trim() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			charMask := " \t\n\r\x00\x0B"
			if len(params.Args) >= 2 {
				charMask = expandTrimCharMask(eval.objectToString(params.Args[1], params.Env, params.Writer))
			}
			return &object.String{Value: strings.Trim(str, charMask)}
		},
	}
	builtins["substr_replace"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "substr_replace() expects at least 3 parameters"}
			}
			eval := params.Context.(*Evaluator)
			stringVal := eval.objectToString(params.Args[0], params.Env, params.Writer)
			replaceVal := eval.objectToString(params.Args[1], params.Env, params.Writer)
			offset := int(toInt64(params.Args[2]))
			length := len(stringVal)
			if len(params.Args) >= 4 {
				if l, ok := params.Args[3].(*object.Integer); ok {
					length = int(l.Value)
				}
			}

			if offset < 0 {
				offset = len(stringVal) + offset
				if offset < 0 {
					offset = 0
				}
			}
			if offset > len(stringVal) {
				offset = len(stringVal)
			}

			actualLength := length
			if length < 0 {
				actualLength = (len(stringVal) + length) - offset
				if actualLength < 0 {
					actualLength = 0
				}
			}
			if offset+actualLength > len(stringVal) {
				actualLength = len(stringVal) - offset
			}

			result := stringVal[:offset] + replaceVal + stringVal[offset+actualLength:]
			return &object.String{Value: result}
		},
	}
	builtins["mb_strlen"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "mb_strlen() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			// Check encoding argument: '8bit' means raw byte length
			if len(params.Args) >= 2 {
				enc := strings.ToLower(eval.objectToString(params.Args[1], params.Env, params.Writer))
				if enc == "8bit" {
					return &object.Integer{Value: int64(len(str))}
				}
			}
			return &object.Integer{Value: int64(len([]rune(str)))}
		},
	}
	builtins["mb_substr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "mb_substr() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			runes := []rune(str)
			start := int(toInt64(params.Args[1]))
			length := len(runes)
			if len(params.Args) >= 3 && params.Args[2] != object.NULL {
				length = int(toInt64(params.Args[2]))
			}

			if start < 0 {
				start = len(runes) + start
				if start < 0 {
					start = 0
				}
			}
			if start > len(runes) {
				return &object.String{Value: ""}
			}

			end := start + length
			if length < 0 {
				end = len(runes) + length
			}
			if end < start {
				end = start
			}
			if end > len(runes) {
				end = len(runes)
			}

			return &object.String{Value: string(runes[start:end])}
		},
	}
	builtins["addslashes"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "addslashes() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			var sb strings.Builder
			for i := 0; i < len(str); i++ {
				c := str[i]
				switch c {
				case '\'', '"', '\\', 0:
					sb.WriteByte('\\')
					if c == 0 {
						sb.WriteByte('0')
					} else {
						sb.WriteByte(c)
					}
				default:
					sb.WriteByte(c)
				}
			}
			return &object.String{Value: sb.String()}
		},
	}
	builtins["stripslashes"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "stripslashes() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			var sb strings.Builder
			for i := 0; i < len(str); i++ {
				if str[i] == '\\' && i+1 < len(str) {
					i++
					if str[i] == '0' {
						sb.WriteByte(0)
					} else {
						sb.WriteByte(str[i])
					}
				} else {
					sb.WriteByte(str[i])
				}
			}
			return &object.String{Value: sb.String()}
		},
	}
	builtins["htmlspecialchars"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "htmlspecialchars() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			// PHP flags: ENT_COMPAT=2(default), ENT_QUOTES=3, ENT_NOQUOTES=0
			flags := int64(2) // ENT_COMPAT default
			if len(params.Args) >= 2 {
				flags = toInt64(params.Args[1])
			}
			// arg[2] = encoding (ignored, we always use UTF-8)
			// arg[3] = double_encode (default true)
			doubleEncode := true
			if len(params.Args) >= 4 {
				if b, ok := params.Args[3].(*object.Boolean); ok {
					doubleEncode = b.Value
				} else {
					doubleEncode = isTruthy(params.Args[3])
				}
			}

			// When double_encode is false, existing valid HTML entities should
			// NOT be re-encoded. Instead of pre-decoding and re-encoding, we
			// check each '&' to see if it starts a valid entity.
			// This matches PHP's native htmlspecialchars($s, flags, charset, false).

			var sb strings.Builder
			sb.Grow(len(str))
			for i := 0; i < len(str); i++ {
				c := str[i]
				switch c {
				case '&':
					if !doubleEncode {
						// Check if this '&' starts a valid HTML entity
						if entityLen := htmlEntityLength(str[i:]); entityLen > 0 {
							// It's a valid entity, copy it as-is
							sb.WriteString(str[i : i+entityLen])
							i += entityLen - 1
							continue
						}
					}
					sb.WriteString("&amp;")
				case '<':
					sb.WriteString("&lt;")
				case '>':
					sb.WriteString("&gt;")
				case '"':
					if flags&2 != 0 { // ENT_COMPAT or ENT_QUOTES
						sb.WriteString("&quot;")
					} else {
						sb.WriteByte(c)
					}
				case '\'':
					if flags&1 != 0 { // ENT_QUOTES
						sb.WriteString("&#039;")
					} else {
						sb.WriteByte(c)
					}
				default:
					sb.WriteByte(c)
				}
			}
			return &object.String{Value: sb.String()}
		},
	}

	builtins["htmlentities"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "htmlentities() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			flags := int64(2)
			if len(params.Args) >= 2 {
				flags = toInt64(params.Args[1])
			}
			var sb strings.Builder
			sb.Grow(len(str))
			for _, r := range str {
				switch {
				case r == '&':
					sb.WriteString("&amp;")
				case r == '<':
					sb.WriteString("&lt;")
				case r == '>':
					sb.WriteString("&gt;")
				case r == '"' && flags&2 != 0:
					sb.WriteString("&quot;")
				case r == '\'' && flags&1 != 0:
					sb.WriteString("&#039;")
				case r > 127:
					sb.WriteString(fmt.Sprintf("&#%d;", r))
				default:
					sb.WriteRune(r)
				}
			}
			return &object.String{Value: sb.String()}
		},
	}
	builtins["sprintf"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "sprintf() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			format := eval.objectToString(params.Args[0], params.Env, params.Writer)
			var args []interface{}
			for i := 1; i < len(params.Args); i++ {
				// For Instance objects, use objectToString which calls __toString magic method.
				// objectToRaw returns *orderedMap which Go's fmt.Sprintf cannot format with %s.
				if _, ok := params.Args[i].(*object.Instance); ok {
					args = append(args, eval.objectToString(params.Args[i], params.Env, params.Writer))
				} else {
					args = append(args, objectToRaw(params.Args[i]))
				}
			}
			// Pre-process PHP-specific format specifiers
			// Handle %b (binary) which Go doesn't support
			result := phpSprintf(format, args)
			return &object.String{Value: result}
		},
	}
	builtins["printf"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "printf() expects at least 1 parameter"}
			}
			res := builtins["sprintf"].Fn(params)
			if isError(res) {
				return res
			}
			str := res.(*object.String).Value
			io.WriteString(params.Writer, str)
			return &object.Integer{Value: int64(len(str))}
		},
	}
	// @PROTECTED: BINARY_SAFE_COMPRESSION - All gz* functions use objectToBytes for input
	// and RawBytes for compressed output. DO NOT use objectToString or string(out).
	builtins["gzinflate"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "gzinflate() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			data := eval.objectToBytes(params.Args[0], params.Env, params.Writer)
			out, err := utils.InflateDecompress(data)
			if err != nil {
				return object.FALSE
			}
			return &object.String{Value: string(out)}
		},
	}
	builtins["gzuncompress"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "gzuncompress() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			data := eval.objectToBytes(params.Args[0], params.Env, params.Writer)
			out, err := utils.ZlibDecompress(data)
			if err != nil {
				return object.FALSE
			}
			return &object.String{Value: string(out)}
		},
	}
	builtins["gzcompress"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "gzcompress() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			data := eval.objectToBytes(params.Args[0], params.Env, params.Writer)
			out, err := utils.ZlibCompress(data)
			if err != nil {
				return object.FALSE
			}
			return &object.String{RawBytes: out}
		},
	}
	builtins["gzdeflate"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "gzdeflate() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			data := eval.objectToBytes(params.Args[0], params.Env, params.Writer)
			out, err := utils.DeflateCompress(data)
			if err != nil {
				return object.FALSE
			}
			return &object.String{RawBytes: out}
		},
	}
	builtins["explode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "explode() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			delimiter := eval.objectToString(params.Args[0], params.Env, params.Writer)
			str := eval.objectToString(params.Args[1], params.Env, params.Writer)
			if delimiter == "" {
				return &object.Error{Message: "explode(): Empty delimiter"}
			}
			limit := 0 // 0 means no limit
			if len(params.Args) >= 3 {
				limit = int(toInt64(params.Args[2]))
			}
			var parts []string
			if limit > 0 {
				// Positive: at most limit elements
				parts = strings.SplitN(str, delimiter, limit)
			} else if limit < 0 {
				// Negative: split all, then remove last |limit| elements
				parts = strings.Split(str, delimiter)
				end := len(parts) + limit
				if end < 0 {
					end = 0
				}
				parts = parts[:end]
			} else {
				// Zero: treat as 1 in PHP
				parts = strings.Split(str, delimiter)
			}
			elements := make([]object.Object, len(parts))
			for i, part := range parts {
				elements[i] = &object.String{Value: part}
			}
			return object.NewArray(elements)
		},
	}
	builtins["implode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "implode() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			var glue string

			extractPieces := func(obj object.Object) ([]string, bool) {
				var result []string
				switch o := obj.(type) {
				case *object.Array:
					for _, elem := range o.Data.Elements {
						result = append(result, eval.objectToString(elem, params.Env, params.Writer))
					}
					return result, true
				case *object.Hash:
					for _, key := range o.Data.Keys {
						pair := o.Data.Pairs[key]
						result = append(result, eval.objectToString(pair.Value, params.Env, params.Writer))
					}
					return result, true
				}
				return nil, false
			}

			if len(params.Args) == 1 {
				if p, ok := extractPieces(params.Args[0]); ok {
					return &object.String{Value: strings.Join(p, "")}
				}
				return object.NULL
			}

			arg0 := params.Args[0]
			arg1 := params.Args[1]

			if pieces0, ok := extractPieces(arg0); ok {
				glue = eval.objectToString(arg1, params.Env, params.Writer)
				return &object.String{Value: strings.Join(pieces0, glue)}
			}

			if pieces1, ok := extractPieces(arg1); ok {
				glue = eval.objectToString(arg0, params.Env, params.Writer)
				return &object.String{Value: strings.Join(pieces1, glue)}
			}

			return object.NULL
		},
	}
	builtins["join"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if b, ok := builtins["implode"]; ok {
				return b.Fn(params)
			}
			return object.NULL
		},
	}
	builtins["strtolower"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "strtolower() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			bytes := []byte(str)
			for i := 0; i < len(bytes); i++ {
				if bytes[i] >= 'A' && bytes[i] <= 'Z' {
					bytes[i] += 'a' - 'A'
				}
			}
			return &object.String{Value: string(bytes)}
		},
	}
	builtins["strtoupper"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "strtoupper() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			bytes := []byte(str)
			for i := 0; i < len(bytes); i++ {
				if bytes[i] >= 'a' && bytes[i] <= 'z' {
					bytes[i] -= 'a' - 'A'
				}
			}
			return &object.String{Value: string(bytes)}
		},
	}
	builtins["str_replace"] = &object.Builtin{
		ReferenceArgs: []bool{false, false, false, true}, // 4th arg is &$count
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "str_replace() expects at least 3 parameters"}
			}
			eval := params.Context.(*Evaluator)

			// (cleaned comment)
			var searches []string
			switch s := params.Args[0].(type) {
			case *object.Array:
				searches = make([]string, 0, len(s.Data.Elements))
				for _, el := range s.Data.Elements {
					searches = append(searches, eval.objectToString(el, params.Env, params.Writer))
				}
			case *object.Hash:
				searches = make([]string, 0, len(s.Data.Keys))
				for _, k := range s.Data.Keys {
					searches = append(searches, eval.objectToString(s.Data.Pairs[k].Value, params.Env, params.Writer))
				}
			default:
				searches = []string{eval.objectToString(params.Args[0], params.Env, params.Writer)}
			}

			// (cleaned comment)
			var replaces []string
			replaceIsString := false
			switch r := params.Args[1].(type) {
			case *object.Array:
				replaces = make([]string, 0, len(r.Data.Elements))
				for _, el := range r.Data.Elements {
					replaces = append(replaces, eval.objectToString(el, params.Env, params.Writer))
				}
			case *object.Hash:
				replaces = make([]string, 0, len(r.Data.Keys))
				for _, k := range r.Data.Keys {
					replaces = append(replaces, eval.objectToString(r.Data.Pairs[k].Value, params.Env, params.Writer))
				}
			default:
				replaces = []string{eval.objectToString(params.Args[1], params.Env, params.Writer)}
				replaceIsString = true
			}

			// PHP spec: if search is array and replace is string,
			// all search items use the same replacement string.
			// If replace is a shorter array, excess search items use "".
			if len(replaces) < len(searches) {
				pad := ""
				if replaceIsString && len(replaces) > 0 {
					pad = replaces[0]
				}
				for len(replaces) < len(searches) {
					replaces = append(replaces, pad)
				}
			}

			totalCount := 0
			doReplace := func(subject string) string {
				for i, search := range searches {
					if search == "" {
						continue
					}
					rep := ""
					if i < len(replaces) {
						rep = replaces[i]
					}
					// Count replacements
					n := strings.Count(subject, search)
					totalCount += n
					if n > 0 {
						subject = strings.ReplaceAll(subject, search, rep)
					}
				}
				return subject
			}

			var result object.Object
			// (cleaned comment)
			switch subj := params.Args[2].(type) {
			case *object.Array:
				elements := make([]object.Object, len(subj.Data.Elements))
				for i, el := range subj.Data.Elements {
					s := eval.objectToString(el, params.Env, params.Writer)
					elements[i] = &object.String{Value: doReplace(s)}
				}
				result = object.NewArray(elements)
			case *object.Hash:
				res := object.NewHash()
				for _, k := range subj.Data.Keys {
					pair := subj.Data.Pairs[k]
					s := eval.objectToString(pair.Value, params.Env, params.Writer)
					keyStr := eval.objectToString(pair.Key, params.Env, params.Writer)
					eval.setHashValue(res, keyStr, &object.String{Value: doReplace(s)})
				}
				result = res
			default:
				subject := eval.objectToString(params.Args[2], params.Env, params.Writer)
				result = &object.String{Value: doReplace(subject)}
			}

			// Set the 4th parameter (count) if provided as reference
			if len(params.Args) >= 4 {
				if ref, ok := params.Args[3].(*object.Reference); ok {
					ref.Value.Value = &object.Integer{Value: int64(totalCount)}
				}
			}

			return result
		},
	}
	builtins["ucfirst"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "ucfirst() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			bytes := []byte(str)
			if len(bytes) > 0 && bytes[0] >= 'a' && bytes[0] <= 'z' {
				bytes[0] -= 'a' - 'A'
			}
			return &object.String{Value: string(bytes)}
		},
	}
	builtins["ucwords"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "ucwords() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			bytes := []byte(str)
			upperNext := true
			for i := 0; i < len(bytes); i++ {
				b := bytes[i]
				if b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v' {
					upperNext = true
				} else if upperNext {
					if b >= 'a' && b <= 'z' {
						bytes[i] -= 'a' - 'A'
					}
					upperNext = false
				}
			}
			return &object.String{Value: string(bytes)}
		},
	}
	builtins["ltrim"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "ltrim() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			charMask := " \t\n\r\x00\x0B"
			if len(params.Args) >= 2 {
				charMask = expandTrimCharMask(eval.objectToString(params.Args[1], params.Env, params.Writer))
			}
			return &object.String{Value: strings.TrimLeft(str, charMask)}
		},
	}
	builtins["rtrim"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "rtrim() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			charMask := " \t\n\r\x00\x0B"
			if len(params.Args) >= 2 {
				charMask = expandTrimCharMask(eval.objectToString(params.Args[1], params.Env, params.Writer))
			}
			return &object.String{Value: strings.TrimRight(str, charMask)}
		},
	}

	builtins["strip_tags"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "strip_tags() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)

			// Parse allowed tags
			allowed := make(map[string]bool)
			if len(params.Args) >= 2 {
				allowedStr := eval.objectToString(params.Args[1], params.Env, params.Writer)
				// Parse "<a><b><i>" format
				re2 := regexp.MustCompile(`<([a-zA-Z][a-zA-Z0-9]*)`)
				for _, m := range re2.FindAllStringSubmatch(allowedStr, -1) {
					allowed[strings.ToLower(m[1])] = true
				}
			}

			if len(allowed) == 0 {
				re := regexp.MustCompile("<[^>]*>")
				return &object.String{Value: re.ReplaceAllString(str, "")}
			}

			// Strip tags except allowed ones
			re := regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)(\s[^>]*)?>`)
			result := re.ReplaceAllStringFunc(str, func(tag string) string {
				matches := re.FindStringSubmatch(tag)
				if matches != nil && allowed[strings.ToLower(matches[2])] {
					return tag
				}
				return ""
			})
			return &object.String{Value: result}
		},
	}
	builtins["strncmp"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "strncmp() expects 3 parameters"}
			}
			eval := params.Context.(*Evaluator)
			s1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			s2 := eval.objectToString(params.Args[1], params.Env, params.Writer)
			n := int(toInt64(params.Args[2]))
			if n <= 0 {
				return &object.Integer{Value: 0}
			}
			if len(s1) > n {
				s1 = s1[:n]
			}
			if len(s2) > n {
				s2 = s2[:n]
			}
			return &object.Integer{Value: phpStringCompare(s1, s2)}
		},
	}
	builtins["stripos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "stripos() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			needle := strings.ToLower(eval.objectToString(params.Args[1], params.Env, params.Writer))
			offset := 0
			if len(params.Args) >= 3 {
				offset = int(toInt64(params.Args[2]))
			}
			if offset < 0 {
				offset = len(haystack) + offset
			}
			if offset < 0 || offset > len(haystack) {
				return object.FALSE
			}
			idx := strings.Index(haystack[offset:], needle)
			if idx == -1 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(idx + offset)}
		},
	}
	builtins["strrpos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "strrpos() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			offset := 0
			if len(params.Args) >= 3 {
				offset = int(toInt64(params.Args[2]))
			}
			var idx int
			if offset >= 0 {
				if offset > len(haystack) {
					return object.FALSE
				}
				idx = strings.LastIndex(haystack[offset:], needle)
				if idx != -1 {
					idx += offset
				}
			} else {
				end := len(haystack) + offset
				if end < 0 {
					return object.FALSE
				}
				idx = strings.LastIndex(haystack[:end], needle)
			}
			if idx == -1 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(idx)}
		},
	}
	builtins["strripos"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "strripos() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			needle := strings.ToLower(eval.objectToString(params.Args[1], params.Env, params.Writer))
			offset := 0
			if len(params.Args) >= 3 {
				offset = int(toInt64(params.Args[2]))
			}
			var idx int
			if offset >= 0 {
				if offset > len(haystack) {
					return object.FALSE
				}
				idx = strings.LastIndex(haystack[offset:], needle)
				if idx != -1 {
					idx += offset
				}
			} else {
				end := len(haystack) + offset
				if end < 0 {
					return object.FALSE
				}
				idx = strings.LastIndex(haystack[:end], needle)
			}
			if idx == -1 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(idx)}
		},
	}
	builtins["strstr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "strstr() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			beforeNeedle := false
			if len(params.Args) >= 3 {
				beforeNeedle = isTruthy(params.Args[2])
			}
			idx := strings.Index(haystack, needle)
			if idx == -1 {
				return object.FALSE
			}
			if beforeNeedle {
				return &object.String{Value: haystack[:idx]}
			}
			return &object.String{Value: haystack[idx:]}
		},
	}
	builtins["stristr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "stristr() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			beforeNeedle := false
			if len(params.Args) >= 3 {
				beforeNeedle = isTruthy(params.Args[2])
			}
			idx := strings.Index(strings.ToLower(haystack), strings.ToLower(needle))
			if idx == -1 {
				return object.FALSE
			}
			if beforeNeedle {
				return &object.String{Value: haystack[:idx]}
			}
			return &object.String{Value: haystack[idx:]}
		},
	}
	builtins["strrchr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "strrchr() expects at least 2 parameters"}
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
	// @verified DO NOT MODIFY - Used by Adminer XXTEA encryption (binary NUL padding)
	builtins["str_pad"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "str_pad() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			input := eval.objectToString(params.Args[0], params.Env, params.Writer)
			padLength := int(toInt64(params.Args[1]))
			padString := " "
			if len(params.Args) >= 3 {
				padString = eval.objectToString(params.Args[2], params.Env, params.Writer)
			}
			padType := 1 // STR_PAD_RIGHT
			if len(params.Args) >= 4 {
				padType = int(toInt64(params.Args[3]))
			}
			if padLength <= len(input) {
				return &object.String{Value: input}
			}
			diff := padLength - len(input)
			padding := ""
			if len(padString) > 0 {
				for len(padding) < diff {
					padding += padString
				}
				padding = padding[:diff]
			} else {
				return &object.String{Value: input}
			}
			switch padType {
			case 0: // STR_PAD_LEFT
				return &object.String{Value: padding + input}
			case 1: // STR_PAD_RIGHT
				return &object.String{Value: input + padding}
			case 2: // STR_PAD_BOTH
				leftLen := diff / 2
				rightLen := diff - leftLen
				leftPad := padding[:leftLen]
				rightPad := padding[:rightLen]
				return &object.String{Value: leftPad + input + rightPad}
			default:
				return &object.String{Value: input + padding}
			}
		},
	}
	// @verified DO NOT MODIFY - Used by Adminer XXTEA encryption (binary data decoding, paired with pack())
	builtins["unpack"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "unpack() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			formatStr := eval.objectToString(params.Args[0], params.Env, params.Writer)
			dataStr := eval.objectToString(params.Args[1], params.Env, params.Writer)
			offset := int64(0)
			if len(params.Args) >= 3 {
				offset = toInt64(params.Args[2])
			}
			if offset < 0 || offset > int64(len(dataStr)) {
				return object.FALSE
			}
			data := []byte(dataStr[offset:])
			result := object.NewHash()
			dataPos := 0
			numericKey := 1
			parts := strings.Split(formatStr, "/")
			for _, part := range parts {
				if part == "" {
					continue
				}
				code := part[0]
				rest := part[1:]
				countStr := ""
				name := ""
				i := 0
				for i < len(rest) && ((rest[i] >= '0' && rest[i] <= '9') || rest[i] == '*') {
					countStr += string([]byte{rest[i]})
					i++
				}
				name = rest[i:]
				count := 1
				isStar := false
				if countStr == "*" {
					isStar = true
				} else if countStr != "" {
					count, _ = strconv.Atoi(countStr)
				}
				setResult := func(key object.Object, val object.Object) {
					hKey := key.(object.Hashable).HashKey()
					if _, ok := result.Data.Pairs[hKey]; !ok {
						result.Data.Keys = append(result.Data.Keys, hKey)
					}
					result.Data.Pairs[hKey] = object.HashPair{Key: key, Value: val}
				}
				switch code {
				case 'C': // unsigned char
					if isStar {
						count = len(data) - dataPos
					}
					for j := 0; j < count; j++ {
						if dataPos < len(data) {
							currName := name
							if count > 1 || isStar {
								currName = fmt.Sprintf("%s%d", name, j+1)
							}
							val := &object.Integer{Value: int64(data[dataPos])}
							if currName != "" {
								setResult(&object.String{Value: currName}, val)
							} else {
								setResult(&object.Integer{Value: int64(numericKey)}, val)
								numericKey++
							}
							dataPos++
						}
					}
				case 'v': // short (little endian)
					if isStar {
						count = (len(data) - dataPos) / 2
					}
					for j := 0; j < count; j++ {
						if dataPos+2 <= len(data) {
							currName := name
							if count > 1 || isStar {
								currName = fmt.Sprintf("%s%d", name, j+1)
							}
							val := binary.LittleEndian.Uint16(data[dataPos : dataPos+2])
							obj := &object.Integer{Value: int64(val)}
							if currName != "" {
								setResult(&object.String{Value: currName}, obj)
							} else {
								setResult(&object.Integer{Value: int64(numericKey)}, obj)
								numericKey++
							}
							dataPos += 2
						}
					}
				case 'V': // long (little endian)
					if isStar {
						count = (len(data) - dataPos) / 4
					}
					for j := 0; j < count; j++ {
						if dataPos+4 <= len(data) {
							currName := name
							if count > 1 || isStar {
								currName = fmt.Sprintf("%s%d", name, j+1)
							}
							val := binary.LittleEndian.Uint32(data[dataPos : dataPos+4])
							obj := &object.Integer{Value: int64(val)}
							if currName != "" {
								setResult(&object.String{Value: currName}, obj)
							} else {
								setResult(&object.Integer{Value: int64(numericKey)}, obj)
								numericKey++
							}
							dataPos += 4
						}
					}
				case 'N': // long (big endian)
					if isStar {
						count = (len(data) - dataPos) / 4
					}
					for j := 0; j < count; j++ {
						if dataPos+4 <= len(data) {
							currName := name
							if count > 1 || isStar {
								currName = fmt.Sprintf("%s%d", name, j+1)
							}
							val := binary.BigEndian.Uint32(data[dataPos : dataPos+4])
							obj := &object.Integer{Value: int64(val)}
							if currName != "" {
								setResult(&object.String{Value: currName}, obj)
							} else {
								setResult(&object.Integer{Value: int64(numericKey)}, obj)
								numericKey++
							}
							dataPos += 4
						}
					}
				case 'a', 'A': // string
					len_ := count
					if isStar {
						len_ = len(data) - dataPos
					}
					if dataPos+len_ <= len(data) {
						str := string(data[dataPos : dataPos+len_])
						if code == 'A' {
							str = strings.TrimSpace(str)
						}
						if name != "" {
							setResult(&object.String{Value: name}, &object.String{Value: str})
						} else {
							setResult(&object.Integer{Value: int64(numericKey)}, &object.String{Value: str})
							numericKey++
						}
						dataPos += len_
					}
				}
			}
			return result
		},
	}

	// Additional search/comparison
	builtins["strcmp"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "strcmp() expects 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			s1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			s2 := eval.objectToString(params.Args[1], params.Env, params.Writer)
			return &object.Integer{Value: phpStringCompare(s1, s2)}
		},
	}
	builtins["strcasecmp"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "strcasecmp() expects 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			s1 := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			s2 := strings.ToLower(eval.objectToString(params.Args[1], params.Env, params.Writer))
			return &object.Integer{Value: phpStringCompare(s1, s2)}
		},
	}
	builtins["strncasecmp"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 3 {
				return &object.Error{Message: "strncasecmp() expects 3 parameters"}
			}
			eval := params.Context.(*Evaluator)
			s1 := strings.ToLower(eval.objectToString(params.Args[0], params.Env, params.Writer))
			s2 := strings.ToLower(eval.objectToString(params.Args[1], params.Env, params.Writer))
			n := int(toInt64(params.Args[2]))
			if n <= 0 {
				return &object.Integer{Value: 0}
			}
			if len(s1) > n {
				s1 = s1[:n]
			}
			if len(s2) > n {
				s2 = s2[:n]
			}
			return &object.Integer{Value: phpStringCompare(s1, s2)}
		},
	}

	// Character functions
	// @verified DO NOT MODIFY - chr/ord used by Adminer XXTEA encryption (byte-level operations)
	builtins["chr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "chr() expects 1 parameter"}
			}
			ascii := byte(toInt64(params.Args[0]) % 256)
			return &object.String{Value: string([]byte{ascii})}
		},
	}
	// @verified DO NOT MODIFY - Used by Adminer XXTEA encryption (byte value extraction)
	builtins["ord"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "ord() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if len(str) == 0 {
				return &object.Integer{Value: 0}
			}
			return &object.Integer{Value: int64(str[0])}
		},
	}

	// Transformations
	builtins["strrev"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "strrev() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			bytes := []byte(str)
			for i, j := 0, len(bytes)-1; i < j; i, j = i+1, j-1 {
				bytes[i], bytes[j] = bytes[j], bytes[i]
			}
			return &object.String{Value: string(bytes)}
		},
	}
	builtins["lcfirst"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "lcfirst() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			bytes := []byte(str)
			if len(bytes) > 0 && bytes[0] >= 'A' && bytes[0] <= 'Z' {
				bytes[0] += 'a' - 'A'
			}
			return &object.String{Value: string(bytes)}
		},
	}
	builtins["strtr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "strtr() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			subject := eval.objectToString(params.Args[0], params.Env, params.Writer)

			if len(params.Args) == 2 {
				replacements := make(map[string]string)
				if hash, ok := params.Args[1].(*object.Hash); ok {
					for _, key := range hash.Data.Keys {
						pair := hash.Data.Pairs[key]
						k := eval.objectToString(pair.Key, params.Env, params.Writer)
						v := eval.objectToString(pair.Value, params.Env, params.Writer)
						replacements[k] = v
					}
				} else if arr, ok := params.Args[1].(*object.Array); ok {
					// PHP strtr also accepts indexed arrays - integer keys become string keys
					if arr.Data != nil {
						for i, el := range arr.Data.Elements {
							k := fmt.Sprintf("%d", i)
							v := eval.objectToString(el, params.Env, params.Writer)
							replacements[k] = v
						}
					}
				} else {
					// PHP behavior: Warning and return FALSE
					return object.FALSE
				}
				// Sort by length longest first to avoid shorter matches interfering
				var keys []string
				for k := range replacements {
					keys = append(keys, k)
				}
				sort.Slice(keys, func(i, j int) bool {
					return len(keys[i]) > len(keys[j])
				})

				// PHP strtr: scan position by position, try longest key first
				var sb strings.Builder
				for i := 0; i < len(subject); {
					matched := false
					for _, k := range keys {
						if i+len(k) <= len(subject) && subject[i:i+len(k)] == k {
							sb.WriteString(replacements[k])
							i += len(k)
							matched = true
							break
						}
					}
					if !matched {
						sb.WriteByte(subject[i])
						i++
					}
				}
				return &object.String{Value: sb.String()}
			}

			from := eval.objectToString(params.Args[1], params.Env, params.Writer)
			to := eval.objectToString(params.Args[2], params.Env, params.Writer)

			mapping := make(map[byte]byte)
			limit := len(from)
			if len(to) < limit {
				limit = len(to)
			}
			for i := 0; i < limit; i++ {
				mapping[from[i]] = to[i]
			}

			var result strings.Builder
			for i := 0; i < len(subject); i++ {
				b := subject[i]
				if val, ok := mapping[b]; ok {
					result.WriteByte(val)
				} else {
					result.WriteByte(b)
				}
			}
			return &object.String{Value: result.String()}
		},
	}

	// Utility
	builtins["bin2hex"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "bin2hex() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return &object.String{Value: fmt.Sprintf("%x", str)}
		},
	}
	builtins["hex2bin"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "hex2bin() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			decoded, err := hex.DecodeString(str)
			if err != nil {
				return object.FALSE
			}
			return &object.String{Value: string(decoded)}
		},
	}
	builtins["strpbrk"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "strpbrk() expects 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			charList := eval.objectToString(params.Args[1], params.Env, params.Writer)

			idx := strings.IndexAny(haystack, charList)
			if idx == -1 {
				return object.FALSE
			}
			return &object.String{Value: haystack[idx:]}
		},
	}
	builtins["substr_count"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "substr_count() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)

			offset := 0
			if len(params.Args) >= 3 {
				offset = int(toInt64(params.Args[2]))
			}
			length := len(haystack) - offset
			if len(params.Args) >= 4 {
				length = int(toInt64(params.Args[3]))
			}

			if offset < 0 || offset > len(haystack) || offset+length > len(haystack) {
				return object.FALSE
			}

			return &object.Integer{Value: int64(strings.Count(haystack[offset:offset+length], needle))}
		},
	}
	builtins["str_ireplace"] = &object.Builtin{
		ReferenceArgs: []bool{false, false, false, true}, // 4th arg is &$count
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "str_ireplace() expects at least 3 parameters"}
			}
			eval := params.Context.(*Evaluator)
			search := eval.objectToString(params.Args[0], params.Env, params.Writer)
			replace := eval.objectToString(params.Args[1], params.Env, params.Writer)
			subject := eval.objectToString(params.Args[2], params.Env, params.Writer)

			re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(search))
			// Count matches
			matches := re.FindAllStringIndex(subject, -1)
			totalCount := len(matches)
			result := re.ReplaceAllString(subject, replace)

			// Set the 4th parameter (count) if provided as reference
			if len(params.Args) >= 4 {
				if ref, ok := params.Args[3].(*object.Reference); ok {
					ref.Value.Value = &object.Integer{Value: int64(totalCount)}
				}
			}

			return &object.String{Value: result}
		},
	}
	builtins["strchr"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if b, ok := builtins["strstr"]; ok {
				return b.Fn(params)
			}
			return object.NULL
		},
	}
	builtins["chop"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if b, ok := builtins["rtrim"]; ok {
				return b.Fn(params)
			}
			return object.NULL
		},
	}
	builtins["str_shuffle"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "str_shuffle() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			runes := []rune(str)
			rand.Shuffle(len(runes), func(i, j int) {
				runes[i], runes[j] = runes[j], runes[i]
			})
			return &object.String{Value: string(runes)}
		},
	}
	builtins["wordwrap"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "wordwrap() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			width := 75
			if len(params.Args) >= 2 {
				width = int(toInt64(params.Args[1]))
			}
			breakStr := "\n"
			if len(params.Args) >= 3 {
				breakStr = eval.objectToString(params.Args[2], params.Env, params.Writer)
			}
			cut := false
			if len(params.Args) >= 4 {
				cut = isTruthy(params.Args[3])
			}

			if width <= 0 && cut {
				width = 1
			}

			// Simple implementation
			words := strings.Fields(str)
			if len(words) == 0 {
				return &object.String{Value: ""}
			}

			var result strings.Builder
			currentLineLength := 0
			for i, word := range words {
				if cut && len(word) > width {
					// Hard cut (simplified)
					for len(word) > width {
						if currentLineLength > 0 {
							result.WriteString(breakStr)
						}
						result.WriteString(word[:width])
						word = word[width:]
						currentLineLength = 0
					}
				}

				if currentLineLength+len(word) > width && currentLineLength > 0 {
					result.WriteString(breakStr)
					currentLineLength = 0
				}

				if currentLineLength > 0 {
					result.WriteString(" ")
					currentLineLength++
				}
				result.WriteString(word)
				currentLineLength += len(word)

				if i < len(words)-1 && currentLineLength >= width {
					// handled above
				}
			}
			return &object.String{Value: result.String()}
		},
	}
	builtins["str_word_count"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "str_word_count() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			format := 0
			if len(params.Args) >= 2 {
				format = int(toInt64(params.Args[1]))
			}

			words := strings.Fields(str)
			if format == 0 {
				return &object.Integer{Value: int64(len(words))}
			}

			elements := make([]object.Object, len(words))
			for i, word := range words {
				elements[i] = &object.String{Value: word}
			}
			return object.NewArray(elements)
		},
	}
	builtins["str_split"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "str_split() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			splitLen := 1
			if len(params.Args) >= 2 {
				splitLen = int(toInt64(params.Args[1]))
			}
			if splitLen < 1 {
				return object.FALSE
			}

			var elements []object.Object
			for i := 0; i < len(str); i += splitLen {
				end := i + splitLen
				if end > len(str) {
					end = len(str)
				}
				elements = append(elements, &object.String{Value: str[i:end]})
			}
			return object.NewArray(elements)
		},
	}
	builtins["quotemeta"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "quotemeta() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			var sb strings.Builder
			for _, r := range str {
				switch r {
				case '.', '\\', '+', '*', '?', '[', '^', ']', '(', '$', ')':
					sb.WriteRune('\\')
					sb.WriteRune(r)
				default:
					sb.WriteRune(r)
				}
			}
			return &object.String{Value: sb.String()}
		},
	}
	builtins["strspn"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "strspn() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			subject := eval.objectToString(params.Args[0], params.Env, params.Writer)
			mask := eval.objectToString(params.Args[1], params.Env, params.Writer)

			start := 0
			if len(params.Args) >= 3 {
				start = int(toInt64(params.Args[2]))
			}
			if start < 0 {
				start = len(subject) + start
			}
			if start < 0 {
				start = 0
			}
			if start > len(subject) {
				return &object.Integer{Value: 0}
			}

			count := 0
			for i := start; i < len(subject); i++ {
				if strings.ContainsAny(subject[i:i+1], mask) {
					count++
				} else {
					break
				}
			}
			return &object.Integer{Value: int64(count)}
		},
	}
	builtins["strcspn"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "strcspn() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			subject := eval.objectToString(params.Args[0], params.Env, params.Writer)
			mask := eval.objectToString(params.Args[1], params.Env, params.Writer)

			start := 0
			if len(params.Args) >= 3 {
				start = int(toInt64(params.Args[2]))
			}
			if start < 0 {
				start = len(subject) + start
			}
			if start < 0 {
				start = 0
			}
			if start > len(subject) {
				return &object.Integer{Value: 0}
			}

			idx := strings.IndexAny(subject[start:], mask)
			if idx == -1 {
				return &object.Integer{Value: int64(len(subject) - start)}
			}
			return &object.Integer{Value: int64(idx)}
		},
	}
	builtins["addcslashes"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "addcslashes() expects 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			charlist := eval.objectToString(params.Args[1], params.Env, params.Writer)

			var sb strings.Builder
			for i := 0; i < len(str); i++ {
				c := str[i]
				if strings.Contains(charlist, string(c)) {
					sb.WriteByte('\\')
					sb.WriteByte(c)
				} else {
					sb.WriteByte(c)
				}
			}
			return &object.String{Value: sb.String()}
		},
	}
	builtins["stripcslashes"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "stripcslashes() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			var sb strings.Builder
			for i := 0; i < len(str); i++ {
				if str[i] == '\\' && i+1 < len(str) {
					i++
					switch str[i] {
					case 'n':
						sb.WriteByte('\n')
					case 'r':
						sb.WriteByte('\r')
					case 't':
						sb.WriteByte('\t')
					case 'v':
						sb.WriteByte('\v')
					case 'f':
						sb.WriteByte('\f')
					case '0':
						sb.WriteByte(0)
					default:
						sb.WriteByte(str[i])
					}
				} else {
					sb.WriteByte(str[i])
				}
			}
			return &object.String{Value: sb.String()}
		},
	}
	builtins["fprintf"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "fprintf() expects at least 2 parameters"}
			}
			res, ok := params.Args[0].(*object.Resource)
			if !ok {
				return &object.Error{Message: "fprintf() first argument must be a resource"}
			}
			fileRes, ok := res.Data.(*object.FileResource)
			if !ok {
				return &object.Error{Message: "fprintf() resource must be a file"}
			}

			eval := params.Context.(*Evaluator)
			format := eval.objectToString(params.Args[1], params.Env, params.Writer)
			var args []interface{}
			for i := 2; i < len(params.Args); i++ {
				args = append(args, objectToRaw(params.Args[i]))
			}
			str := phpSprintf(format, args)
			n, _ := io.WriteString(fileRes.File, str)
			return &object.Integer{Value: int64(n)}
		},
	}
	builtins["str_repeat"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "str_repeat() expects 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			input := eval.objectToString(params.Args[0], params.Env, params.Writer)
			multiplier := int(toInt64(params.Args[1]))
			if multiplier < 0 {
				return &object.Error{Message: "str_repeat(): Second argument has to be greater than or equal to 0"}
			}
			return &object.String{Value: strings.Repeat(input, multiplier)}
		},
	}

	builtins["vprintf"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "vprintf() expects 2 parameters"}
			}
			formatObj := params.Args[0]
			argsArray, ok := params.Args[1].(*object.Array)
			if !ok {
				return &object.Integer{Value: 0}
			}

			newArgs := []object.Object{formatObj}
			newArgs = append(newArgs, argsArray.Data.Elements...)

			newParams := params
			newParams.Args = newArgs
			return builtins["printf"].Fn(newParams)
		},
	}
	builtins["vsprintf"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "vsprintf() expects 2 parameters"}
			}
			formatObj := params.Args[0]
			argsArray, ok := params.Args[1].(*object.Array)
			if !ok {
				return &object.String{Value: ""}
			}

			newArgs := []object.Object{formatObj}
			newArgs = append(newArgs, argsArray.Data.Elements...)

			newParams := params
			newParams.Args = newArgs
			return builtins["sprintf"].Fn(newParams)
		},
	}
	builtins["strtok"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			eval := params.Context.(*Evaluator)
			var charList string

			if len(params.Args) == 2 {
				eval.StrtokState = eval.objectToString(params.Args[0], params.Env, params.Writer)
				charList = eval.objectToString(params.Args[1], params.Env, params.Writer)
			} else if len(params.Args) == 1 {
				charList = eval.objectToString(params.Args[0], params.Env, params.Writer)
			} else {
				return &object.Error{Message: "strtok() expects 1 or 2 parameters"}
			}

			if eval.StrtokState == "" {
				return object.FALSE
			}

			// Skip leading delimiters
			idx := strings.IndexFunc(eval.StrtokState, func(r rune) bool {
				return !strings.ContainsRune(charList, r)
			})
			if idx == -1 {
				eval.StrtokState = ""
				return object.FALSE
			}
			eval.StrtokState = eval.StrtokState[idx:]

			// Find next delimiter
			nextIdx := strings.IndexAny(eval.StrtokState, charList)
			var token string
			if nextIdx == -1 {
				token = eval.StrtokState
				eval.StrtokState = ""
			} else {
				token = eval.StrtokState[:nextIdx]
				eval.StrtokState = eval.StrtokState[nextIdx:]
			}

			return &object.String{Value: token}
		},
	}
	builtins["levenshtein"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "levenshtein() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			s1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			s2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			n, m := len(s1), len(s2)
			if n > 255 || m > 255 {
				return &object.Integer{Value: -1}
			}

			d := make([][]int, n+1)
			for i := range d {
				d[i] = make([]int, m+1)
				d[i][0] = i
			}
			for j := 0; j <= m; j++ {
				d[0][j] = j
			}

			minInt := func(a, b int) int {
				if a < b {
					return a
				}
				return b
			}

			for i := 1; i <= n; i++ {
				for j := 1; j <= m; j++ {
					cost := 1
					if s1[i-1] == s2[j-1] {
						cost = 0
					}
					d[i][j] = minInt(d[i-1][j]+1, minInt(d[i][j-1]+1, d[i-1][j-1]+cost))
				}
			}
			return &object.Integer{Value: int64(d[n][m])}
		},
	}
	builtins["similar_text"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "similar_text() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			s1 := eval.objectToString(params.Args[0], params.Env, params.Writer)
			s2 := eval.objectToString(params.Args[1], params.Env, params.Writer)

			// PHP's similar_text uses longest common substring recursively
			var similarText func(string, string) int
			similarText = func(a, b string) int {
				if len(a) == 0 || len(b) == 0 {
					return 0
				}
				longest := 0
				posA, posB := 0, 0
				for i := 0; i < len(a); i++ {
					for j := 0; j < len(b); j++ {
						l := 0
						for i+l < len(a) && j+l < len(b) && a[i+l] == b[j+l] {
							l++
						}
						if l > longest {
							longest = l
							posA = i
							posB = j
						}
					}
				}
				if longest == 0 {
					return 0
				}
				sum := longest
				if posA > 0 && posB > 0 {
					sum += similarText(a[:posA], b[:posB])
				}
				if posA+longest < len(a) && posB+longest < len(b) {
					sum += similarText(a[posA+longest:], b[posB+longest:])
				}
				return sum
			}

			count := similarText(s1, s2)

			if len(params.Args) >= 3 {
				total := len(s1) + len(s2)
				percent := 0.0
				if total > 0 {
					percent = float64(count*200) / float64(total)
				}
				if ref, ok := params.Args[2].(*object.Reference); ok {
					ref.Value.Value = &object.Float{Value: percent}
				}
			}

			return &object.Integer{Value: int64(count)}
		},
	}
	builtins["soundex"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 1 {
				return &object.Error{Message: "soundex() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := strings.ToUpper(eval.objectToString(params.Args[0], params.Env, params.Writer))
			if len(str) == 0 {
				return &object.String{Value: ""}
			}

			res := string([]byte{str[0]})
			mapping := map[rune]rune{
				'B': '1', 'F': '1', 'P': '1', 'V': '1',
				'C': '2', 'G': '2', 'J': '2', 'K': '2', 'Q': '2', 'S': '2', 'X': '2', 'Z': '2',
				'D': '3', 'T': '3',
				'L': '4',
				'M': '5', 'N': '5',
				'R': '6',
			}

			last := rune(0)
			for _, r := range str[1:] {
				if m, ok := mapping[r]; ok {
					if m != last {
						res += string(m)
						last = m
					}
				} else {
					last = 0
				}
				if len(res) == 4 {
					break
				}
			}
			for len(res) < 4 {
				res += "0"
			}
			return &object.String{Value: res}
		},
	}
	builtins["substr_compare"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "substr_compare() expects at least 3 parameters"}
			}
			eval := params.Context.(*Evaluator)
			main := eval.objectToString(params.Args[0], params.Env, params.Writer)
			str := eval.objectToString(params.Args[1], params.Env, params.Writer)
			offset := int(toInt64(params.Args[2]))

			if offset < 0 {
				offset = len(main) + offset
			}
			if offset < 0 || offset >= len(main) {
				return object.FALSE
			}

			length := len(main) - offset
			if len(params.Args) >= 4 {
				length = int(toInt64(params.Args[3]))
			}

			caseInsensitive := false
			if len(params.Args) >= 5 {
				caseInsensitive = isTruthy(params.Args[4])
			}

			sub := main[offset:]
			if len(sub) > length {
				sub = sub[:length]
			}

			s1, s2 := sub, str
			if len(s2) > length {
				s2 = s2[:length]
			}

			if caseInsensitive {
				s1 = strings.ToLower(s1)
				s2 = strings.ToLower(s2)
			}

			if s1 < s2 {
				return &object.Integer{Value: -1}
			} else if s1 > s2 {
				return &object.Integer{Value: 1}
			}
			return &object.Integer{Value: 0}
		},
	}

	builtins["nl2br"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "nl2br() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			isXhtml := true
			if len(params.Args) >= 2 {
				isXhtml = isTruthy(params.Args[1])
			}
			br := "<br />"
			if !isXhtml {
				br = "<br>"
			}
			var sb strings.Builder
			for i := 0; i < len(str); i++ {
				c := str[i]
				if c == '\r' && i+1 < len(str) && str[i+1] == '\n' {
					sb.WriteString(br + "\r\n")
					i++ // skip \n
				} else if c == '\n' && i+1 < len(str) && str[i+1] == '\r' {
					sb.WriteString(br + "\n\r")
					i++ // skip \r
				} else if c == '\n' {
					sb.WriteString(br + "\n")
				} else if c == '\r' {
					sb.WriteString(br + "\r")
				} else {
					sb.WriteByte(c)
				}
			}
			return &object.String{Value: sb.String()}
		},
	}

	builtins["number_format"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "number_format() expects at least 1 parameter"}
			}
			num := toFloat64(params.Args[0])
			decimals := 0
			if len(params.Args) >= 2 {
				decimals = int(toInt64(params.Args[1]))
			}
			decPoint := "."
			if len(params.Args) >= 3 {
				eval := params.Context.(*Evaluator)
				decPoint = eval.objectToString(params.Args[2], params.Env, params.Writer)
			}
			thousandsSep := ","
			if len(params.Args) >= 4 {
				eval := params.Context.(*Evaluator)
				thousandsSep = eval.objectToString(params.Args[3], params.Env, params.Writer)
			}

			s := fmt.Sprintf("%.*f", decimals, num)
			if thousandsSep != "" {
				parts := strings.Split(s, ".")
				intPart := parts[0]
				var fracPart string
				if len(parts) > 1 {
					fracPart = decPoint + parts[1]
				}

				var res []string
				start := len(intPart)
				if strings.HasPrefix(intPart, "-") {
					for start > 4 {
						res = append([]string{intPart[start-3 : start]}, res...)
						start -= 3
					}
					res = append([]string{intPart[:start]}, res...)
				} else {
					for start > 3 {
						res = append([]string{intPart[start-3 : start]}, res...)
						start -= 3
					}
					res = append([]string{intPart[:start]}, res...)
				}
				s = strings.Join(res, thousandsSep) + fracPart
			} else if decPoint != "." {
				s = strings.Replace(s, ".", decPoint, 1)
			}
			return &object.String{Value: s}
		},
	}

	// @verified DO NOT MODIFY - Used by Adminer XXTEA encryption (key derivation via pack("H*", md5($key)))
	builtins["md5"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "md5() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			raw := false
			if len(params.Args) >= 2 {
				raw = isTruthy(params.Args[1])
			}
			h := md5.Sum([]byte(str))
			if raw {
				return &object.String{Value: string(h[:])}
			}
			return &object.String{Value: fmt.Sprintf("%x", h)}
		},
	}
	builtins["sha1"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "sha1() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			raw := false
			if len(params.Args) >= 2 {
				raw = isTruthy(params.Args[1])
			}
			h := sha1.Sum([]byte(str))
			if raw {
				return &object.String{Value: string(h[:])}
			}
			return &object.String{Value: fmt.Sprintf("%x", h)}
		},
	}

	builtins["base64_encode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "base64_encode() expects 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			return &object.String{Value: base64.StdEncoding.EncodeToString([]byte(s))}
		},
	}

	builtins["base64_decode"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "base64_decode() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			strict := false
			if len(params.Args) >= 2 {
				strict = isTruthy(params.Args[1])
			}

			if strict {
				res, err := base64.StdEncoding.DecodeString(s)
				if err != nil {
					return object.FALSE
				}
				return &object.String{Value: string(res)}
			}

			// Non-strict mode (PHP default):
			// 1. Strip whitespace characters
			// 2. Split into segments at '=' boundaries (each '=' terminates a 4-char block)
			// 3. Decode each segment independently and concatenate

			// Step 1: strip whitespace
			var stripped strings.Builder
			stripped.Grow(len(s))
			for i := 0; i < len(s); i++ {
				ch := s[i]
				if ch != ' ' && ch != '\t' && ch != '\n' && ch != '\r' {
					stripped.WriteByte(ch)
				}
			}
			clean := stripped.String()

			// Step 2: Process in 4-char blocks, handling = as padding
			var result []byte
			buf := make([]byte, 0, 4)
			for i := 0; i < len(clean); i++ {
				ch := clean[i]
				if ch == '=' {
					// '=' is padding, fill rest of current block with '='
					for len(buf) > 0 && len(buf) < 4 {
						buf = append(buf, '=')
					}
					if len(buf) == 4 {
						decoded, err := base64.StdEncoding.DecodeString(string(buf))
						if err == nil {
							result = append(result, decoded...)
						}
						buf = buf[:0]
					}
				} else if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '+' || ch == '/' {
					buf = append(buf, ch)
					if len(buf) == 4 {
						decoded, err := base64.StdEncoding.DecodeString(string(buf))
						if err == nil {
							result = append(result, decoded...)
						}
						buf = buf[:0]
					}
				}
				// other invalid chars are silently ignored
			}
			// Handle remaining chars in buffer
			if len(buf) > 0 {
				for len(buf) < 4 {
					buf = append(buf, '=')
				}
				decoded, err := base64.StdEncoding.DecodeString(string(buf))
				if err == nil {
					result = append(result, decoded...)
				}
			}

			return &object.String{Value: string(result)}
		},
	}

	builtins["chunk_split"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			body := eval.objectToString(params.Args[0], params.Env, params.Writer)
			chunklen := 76
			if len(params.Args) >= 2 {
				chunklen = int(toInt64(params.Args[1]))
			}
			end := "\r\n"
			if len(params.Args) >= 3 {
				end = eval.objectToString(params.Args[2], params.Env, params.Writer)
			}

			if chunklen <= 0 {
				return object.FALSE
			}

			var res strings.Builder
			for i := 0; i < len(body); i += chunklen {
				next := i + chunklen
				if next > len(body) {
					next = len(body)
				}
				res.WriteString(body[i:next])
				res.WriteString(end)
			}
			return &object.String{Value: res.String()}
		},
	}

	builtins["crc32"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			res := crc32.ChecksumIEEE([]byte(str))
			return &object.Integer{Value: int64(res)}
		},
	}

	builtins["count_chars"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NULL
			}
			eval := params.Context.(*Evaluator)
			s := eval.objectToString(params.Args[0], params.Env, params.Writer)
			mode := 0
			if len(params.Args) >= 2 {
				mode = int(toInt64(params.Args[1]))
			}

			counts := make(map[byte]int)
			for i := 0; i < len(s); i++ {
				counts[s[i]]++
			}

			switch mode {
			case 0:
				res := object.NewHash()
				for i := 0; i < 256; i++ {
					eval.setHashValue(res, strconv.Itoa(i), &object.Integer{Value: int64(counts[byte(i)])})
				}
				return res
			case 1:
				res := object.NewHash()
				for i := 0; i < 256; i++ {
					if c, ok := counts[byte(i)]; ok && c > 0 {
						eval.setHashValue(res, strconv.Itoa(i), &object.Integer{Value: int64(c)})
					}
				}
				return res
			case 2:
				res := object.NewHash()
				for i := 0; i < 256; i++ {
					if c, ok := counts[byte(i)]; !ok || c == 0 {
						eval.setHashValue(res, strconv.Itoa(i), &object.Integer{Value: 0})
					}
				}
				return res
			case 3:
				var b strings.Builder
				for i := 0; i < 256; i++ {
					if c, ok := counts[byte(i)]; ok && c > 0 {
						b.WriteByte(byte(i))
					}
				}
				return &object.String{Value: b.String()}
			case 4:
				var b strings.Builder
				for i := 0; i < 256; i++ {
					if c, ok := counts[byte(i)]; !ok || c == 0 {
						b.WriteByte(byte(i))
					}
				}
				return &object.String{Value: b.String()}
			}
			return object.NULL
		},
	}

	builtins["str_getcsv"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NewArray(nil)
			}
			eval := params.Context.(*Evaluator)
			input := eval.objectToString(params.Args[0], params.Env, params.Writer)
			delimiter := ","
			if len(params.Args) >= 2 {
				delimiter = eval.objectToString(params.Args[1], params.Env, params.Writer)
			}
			enclosure := "\""
			if len(params.Args) >= 3 {
				enclosure = eval.objectToString(params.Args[2], params.Env, params.Writer)
			}
			_ = enclosure

			r := csv.NewReader(strings.NewReader(input))
			if len(delimiter) > 0 {
				r.Comma = rune(delimiter[0])
			}
			if len(enclosure) > 0 {
				// Go's csv reader doesn't support multiple enclosure characters easily,
				// but we'll try to use the first one.
			}

			records, err := r.Read()
			if err != nil && err != io.EOF {
				return object.NewArray(nil)
			}

			res := make([]object.Object, len(records))
			for i, rec := range records {
				res[i] = &object.String{Value: rec}
			}
			return object.NewArray(res)
		},
	}

	// PHP 8.0 string functions
	builtins["str_contains"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "str_contains() expects exactly 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			if needle == "" {
				return object.TRUE // PHP 8.0: empty needle returns true
			}
			if strings.Contains(haystack, needle) {
				return object.TRUE
			}
			return object.FALSE
		},
	}
	builtins["str_starts_with"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "str_starts_with() expects exactly 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			if strings.HasPrefix(haystack, needle) {
				return object.TRUE
			}
			return object.FALSE
		},
	}
	builtins["str_ends_with"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) != 2 {
				return &object.Error{Message: "str_ends_with() expects exactly 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			haystack := eval.objectToString(params.Args[0], params.Env, params.Writer)
			needle := eval.objectToString(params.Args[1], params.Env, params.Writer)
			if strings.HasSuffix(haystack, needle) {
				return object.TRUE
			}
			return object.FALSE
		},
	}
}

// htmlEntityLength checks if the string starting at s[0]=='&' is a valid HTML
// entity. Returns the total length of the entity (including & and ;) or 0 if
// it is not a valid entity.
// Recognized forms:
//   - &#digits;   (decimal numeric entity, e.g. &#064;)
//   - &#xhex;     (hex numeric entity, e.g. &#x40;)
//   - &name;      (named entity, e.g. &amp;, &lt;, &quot;, etc.)
func htmlEntityLength(s string) int {
	if len(s) < 3 || s[0] != '&' {
		return 0
	}

	if s[1] == '#' {
		// Numeric entity: &#digits; or &#xhex;
		i := 2
		if i < len(s) && (s[i] == 'x' || s[i] == 'X') {
			// Hex: &#xhh;
			i++
			start := i
			for i < len(s) && ((s[i] >= '0' && s[i] <= '9') || (s[i] >= 'a' && s[i] <= 'f') || (s[i] >= 'A' && s[i] <= 'F')) {
				i++
			}
			if i > start && i < len(s) && s[i] == ';' {
				return i + 1
			}
		} else {
			// Decimal: &#nnn;
			start := i
			for i < len(s) && s[i] >= '0' && s[i] <= '9' {
				i++
			}
			if i > start && i < len(s) && s[i] == ';' {
				return i + 1
			}
		}
		return 0
	}

	// Named entity: &name;
	i := 1
	for i < len(s) && ((s[i] >= 'a' && s[i] <= 'z') || (s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= '0' && s[i] <= '9')) {
		i++
	}
	if i > 1 && i < len(s) && s[i] == ';' {
		return i + 1
	}
	return 0
}
