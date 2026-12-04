package evaluator

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/object"
	"html"
	"io"
	"math"
	"math/big"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

func registerRemainingBuiltins(builtins map[string]*object.Builtin) {
	// String functions
	builtins["html_entity_decode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		return &object.String{Value: html.UnescapeString(e.objectToString(p.Args[0], p.Env, p.Writer))}
	}}
	builtins["htmlspecialchars_decode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		s := e.objectToString(p.Args[0], p.Env, p.Writer)
		flags := int64(2) // ENT_COMPAT default
		if len(p.Args) >= 2 {
			flags = toInt64(p.Args[1])
		}
		// Always decode &amp; &lt; &gt;
		s = strings.ReplaceAll(s, "&amp;", "&")
		s = strings.ReplaceAll(s, "&lt;", "<")
		s = strings.ReplaceAll(s, "&gt;", ">")
		// ENT_COMPAT (2) or ENT_QUOTES (3): decode &quot;
		if flags&2 != 0 {
			s = strings.ReplaceAll(s, "&quot;", "\"")
		}
		// ENT_QUOTES (1 bit set): decode &#039;
		if flags&1 != 0 {
			s = strings.ReplaceAll(s, "&#039;", "'")
		}
		return &object.String{Value: s}
	}}
	builtins["quoted_printable_decode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		s := e.objectToString(p.Args[0], p.Env, p.Writer)
		// Decode =XX sequences and soft line breaks (=\r\n)
		var sb strings.Builder
		for i := 0; i < len(s); i++ {
			if s[i] == '=' && i+2 < len(s) {
				if s[i+1] == '\r' && i+2 < len(s) && s[i+2] == '\n' {
					i += 2 // soft line break
					continue
				}
				if s[i+1] == '\n' {
					i += 1 // soft line break
					continue
				}
				h1 := hexVal(s[i+1])
				h2 := hexVal(s[i+2])
				if h1 >= 0 && h2 >= 0 {
					sb.WriteByte(byte(h1<<4 | h2))
					i += 2
					continue
				}
			}
			sb.WriteByte(s[i])
		}
		return &object.String{Value: sb.String()}
	}}
	builtins["quoted_printable_encode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		s := e.objectToString(p.Args[0], p.Env, p.Writer)
		var sb strings.Builder
		lineLen := 0
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				sb.WriteString("\r\n")
				lineLen = 0
				i++
				continue
			}
			if c == '\n' {
				sb.WriteString("\r\n")
				lineLen = 0
				continue
			}
			var encoded string
			if (c >= 33 && c <= 126 && c != '=') || c == '\t' || c == ' ' {
				encoded = string(c)
			} else {
				encoded = fmt.Sprintf("=%02X", c)
			}
			if lineLen+len(encoded) > 75 {
				sb.WriteString("=\r\n")
				lineLen = 0
			}
			sb.WriteString(encoded)
			lineLen += len(encoded)
		}
		return &object.String{Value: sb.String()}
	}}
	builtins["str_rot13"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		s := e.objectToString(p.Args[0], p.Env, p.Writer)
		r := make([]byte, len(s))
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c >= 'a' && c <= 'z' {
				r[i] = (c-'a'+13)%26 + 'a'
			} else if c >= 'A' && c <= 'Z' {
				r[i] = (c-'A'+13)%26 + 'A'
			} else {
				r[i] = c
			}
		}
		return &object.String{Value: string(r)}
	}}
	builtins["strcoll"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return &object.Integer{Value: 0}
		}
		e := p.Context.(*Evaluator)
		return &object.Integer{Value: int64(strings.Compare(e.objectToString(p.Args[0], p.Env, p.Writer), e.objectToString(p.Args[1], p.Env, p.Writer)))}
	}}
	builtins["strnatcmp"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return &object.Integer{Value: 0}
		}
		e := p.Context.(*Evaluator)
		a := e.objectToString(p.Args[0], p.Env, p.Writer)
		b := e.objectToString(p.Args[1], p.Env, p.Writer)
		return &object.Integer{Value: int64(naturalCompare(a, b, false))}
	}}
	builtins["strnatcasecmp"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return &object.Integer{Value: 0}
		}
		e := p.Context.(*Evaluator)
		a := e.objectToString(p.Args[0], p.Env, p.Writer)
		b := e.objectToString(p.Args[1], p.Env, p.Writer)
		return &object.Integer{Value: int64(naturalCompare(a, b, true))}
	}}
	builtins["metaphone"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		word := e.objectToString(p.Args[0], p.Env, p.Writer)
		maxPhonemes := 0
		if len(p.Args) >= 2 {
			maxPhonemes = int(toInt64(p.Args[1]))
		}
		return &object.String{Value: phpMetaphone(word, maxPhonemes)}
	}}
	builtins["rawurlencode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		return &object.String{Value: url.PathEscape(e.objectToString(p.Args[0], p.Env, p.Writer))}
	}}
	builtins["rawurldecode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		s, _ := url.PathUnescape(e.objectToString(p.Args[0], p.Env, p.Writer))
		return &object.String{Value: s}
	}}
	builtins["convert_uuencode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: ""} }}
	builtins["convert_uudecode"] = builtins["convert_uuencode"]
	builtins["convert_cyr_string"] = builtins["convert_uuencode"]
	builtins["hebrev"] = builtins["convert_uuencode"]
	builtins["hebrevc"] = builtins["convert_uuencode"]
	builtins["utf8_encode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		return &object.String{Value: e.objectToString(p.Args[0], p.Env, p.Writer)}
	}}
	builtins["utf8_decode"] = builtins["utf8_encode"]
	builtins["iconv"] = builtins["utf8_encode"]
	builtins["iconv_strlen"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.Integer{Value: 0}
		}
		e := p.Context.(*Evaluator)
		return &object.Integer{Value: int64(len([]rune(e.objectToString(p.Args[0], p.Env, p.Writer))))}
	}}
	iStubsNoop := []string{"iconv_get_encoding", "iconv_mime_decode", "iconv_mime_decode_headers", "iconv_mime_encode", "iconv_set_encoding"}
	for _, n := range iStubsNoop {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
	builtins["iconv_strpos"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		haystack := []rune(e.objectToString(p.Args[0], p.Env, p.Writer))
		needle := []rune(e.objectToString(p.Args[1], p.Env, p.Writer))
		offset := 0
		if len(p.Args) >= 3 {
			offset = int(toInt64(p.Args[2]))
		}
		if offset < 0 || offset >= len(haystack) {
			return object.FALSE
		}
		for i := offset; i <= len(haystack)-len(needle); i++ {
			match := true
			for j := 0; j < len(needle); j++ {
				if haystack[i+j] != needle[j] {
					match = false
					break
				}
			}
			if match {
				return &object.Integer{Value: int64(i)}
			}
		}
		return object.FALSE
	}}
	builtins["iconv_strrpos"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		haystack := []rune(e.objectToString(p.Args[0], p.Env, p.Writer))
		needle := []rune(e.objectToString(p.Args[1], p.Env, p.Writer))
		for i := len(haystack) - len(needle); i >= 0; i-- {
			match := true
			for j := 0; j < len(needle); j++ {
				if haystack[i+j] != needle[j] {
					match = false
					break
				}
			}
			if match {
				return &object.Integer{Value: int64(i)}
			}
		}
		return object.FALSE
	}}
	builtins["iconv_substr"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		runes := []rune(e.objectToString(p.Args[0], p.Env, p.Writer))
		offset := int(toInt64(p.Args[1]))
		if offset < 0 {
			offset = len(runes) + offset
		}
		if offset < 0 {
			offset = 0
		}
		if offset >= len(runes) {
			return &object.String{Value: ""}
		}
		end := len(runes)
		if len(p.Args) >= 3 {
			l := int(toInt64(p.Args[2]))
			if l >= 0 {
				end = offset + l
				if end > len(runes) {
					end = len(runes)
				}
			} else {
				end = len(runes) + l
				if end < offset {
					return &object.String{Value: ""}
				}
			}
		}
		return &object.String{Value: string(runes[offset:end])}
	}}
	builtins["sscanf"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["vfprintf"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["get_html_translation_table"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewHash() }}

	// Array functions
	builtins["shuffle"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		if arr, ok := p.Args[0].(*object.Array); ok {
			n := len(arr.Data.Elements)
			for i := n - 1; i > 0; i-- {
				jBig, _ := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
				j := int(jBig.Int64())
				arr.Data.Elements[i], arr.Data.Elements[j] = arr.Data.Elements[j], arr.Data.Elements[i]
			}
			return object.TRUE
		}
		return object.FALSE
	}}
	builtins["natcasesort"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		if arr, ok := p.Args[0].(*object.Array); ok {
			sort.Slice(arr.Data.Elements, func(i, j int) bool {
				a := arr.Data.Elements[i].ToPHPString()
				b := arr.Data.Elements[j].ToPHPString()
				return naturalCompare(a, b, true) < 0
			})
			return object.TRUE
		}
		return object.FALSE
	}}
	builtins["natsort"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		if arr, ok := p.Args[0].(*object.Array); ok {
			sort.Slice(arr.Data.Elements, func(i, j int) bool {
				a := arr.Data.Elements[i].ToPHPString()
				b := arr.Data.Elements[j].ToPHPString()
				return naturalCompare(a, b, false) < 0
			})
			return object.TRUE
		}
		return object.FALSE
	}}
	builtins["usort"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		arr, ok := p.Args[0].(*object.Array)
		if !ok {
			return object.FALSE
		}
		callback := p.Args[1]
		eval := p.Context.(*Evaluator)
		sort.Slice(arr.Data.Elements, func(i, j int) bool {
			result := eval.applyFunction(nil, callback, []object.Object{arr.Data.Elements[i], arr.Data.Elements[j]}, p.Env, p.Writer)
			return toInt64(result) < 0
		})
		return object.TRUE
	}}
	builtins["uasort"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		arr, ok := p.Args[0].(*object.Array)
		if !ok {
			return object.FALSE
		}
		callback := p.Args[1]
		eval := p.Context.(*Evaluator)
		sort.Slice(arr.Data.Elements, func(i, j int) bool {
			result := eval.applyFunction(nil, callback, []object.Object{arr.Data.Elements[i], arr.Data.Elements[j]}, p.Env, p.Writer)
			return toInt64(result) < 0
		})
		return object.TRUE
	}}
	builtins["uksort"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		h, ok := p.Args[0].(*object.Hash)
		if !ok {
			return object.FALSE
		}
		callback := p.Args[1]
		eval := p.Context.(*Evaluator)
		// Sort the keys slice
		sort.Slice(h.Data.Keys, func(i, j int) bool {
			keyI := h.Data.Pairs[h.Data.Keys[i]].Key
			keyJ := h.Data.Pairs[h.Data.Keys[j]].Key
			result := eval.applyFunction(nil, callback, []object.Object{keyI, keyJ}, p.Env, p.Writer)
			return toInt64(result) < 0
		})
		return object.TRUE
	}}
	builtins["sizeof"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if b, ok := builtins["count"]; ok {
			return b.Fn(p)
		}
		return &object.Integer{Value: 0}
	}}
	builtins["pos"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if b, ok := builtins["current"]; ok {
			return b.Fn(p)
		}
		return object.FALSE
	}}
	builtins["key_exists"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if b, ok := builtins["array_key_exists"]; ok {
			return b.Fn(p)
		}
		return object.FALSE
	}}
	builtins["range"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.NewArray(nil)
		}
		// Check for character range: both args are single-character strings
		s0, isStr0 := p.Args[0].(*object.String)
		s1, isStr1 := p.Args[1].(*object.String)
		if isStr0 && isStr1 && len(s0.Value) == 1 && len(s1.Value) == 1 {
			low := int(s0.Value[0])
			high := int(s1.Value[0])
			step := 1
			if len(p.Args) >= 3 {
				step = int(toInt64(p.Args[2]))
			}
			if step == 0 {
				step = 1
			}
			var res []object.Object
			if low <= high {
				for i := low; i <= high; i += step {
					res = append(res, &object.String{Value: string([]byte{byte(i)})})
				}
			} else {
				if step > 0 {
					step = -step
				}
				for i := low; i >= high; i += step {
					res = append(res, &object.String{Value: string([]byte{byte(i)})})
				}
			}
			return object.NewArray(res)
		}
		low := toInt64(p.Args[0])
		high := toInt64(p.Args[1])
		step := int64(1)
		if len(p.Args) >= 3 {
			step = toInt64(p.Args[2])
		}
		if step == 0 {
			step = 1
		}
		var res []object.Object
		if low <= high {
			for i := low; i <= high; i += step {
				res = append(res, &object.Integer{Value: i})
			}
		} else {
			if step > 0 {
				step = -step
			}
			for i := low; i >= high; i += step {
				res = append(res, &object.Integer{Value: i})
			}
		}
		return object.NewArray(res)
	}}
	// (cleaned comment)
	builtins["array_udiff"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 3 {
			return object.NewArray(nil)
		}
		eval := p.Context.(*Evaluator)
		callback := p.Args[len(p.Args)-1]
		arr1 := p.Args[0]
		var elements1 []object.Object
		if a, ok := arr1.(*object.Array); ok {
			elements1 = a.Data.Elements
		} else {
			return object.NewArray(nil)
		}
		// Collect all elements from other arrays
		var otherElements []object.Object
		for i := 1; i < len(p.Args)-1; i++ {
			if a, ok := p.Args[i].(*object.Array); ok {
				otherElements = append(otherElements, a.Data.Elements...)
			}
		}
		var result []object.Object
		for _, el := range elements1 {
			found := false
			for _, other := range otherElements {
				res := eval.applyFunction(nil, callback, []object.Object{el, other}, p.Env, p.Writer)
				if toInt64(res) == 0 {
					found = true
					break
				}
			}
			if !found {
				result = append(result, el)
			}
		}
		return object.NewArray(result)
	}}
	// (cleaned comment)
	builtins["array_uintersect"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 3 {
			return object.NewArray(nil)
		}
		eval := p.Context.(*Evaluator)
		callback := p.Args[len(p.Args)-1]
		arr1 := p.Args[0]
		var elements1 []object.Object
		if a, ok := arr1.(*object.Array); ok {
			elements1 = a.Data.Elements
		} else {
			return object.NewArray(nil)
		}
		var otherElements []object.Object
		for i := 1; i < len(p.Args)-1; i++ {
			if a, ok := p.Args[i].(*object.Array); ok {
				otherElements = append(otherElements, a.Data.Elements...)
			}
		}
		var result []object.Object
		for _, el := range elements1 {
			found := false
			for _, other := range otherElements {
				res := eval.applyFunction(nil, callback, []object.Object{el, other}, p.Env, p.Writer)
				if toInt64(res) == 0 {
					found = true
					break
				}
			}
			if found {
				result = append(result, el)
			}
		}
		return object.NewArray(result)
	}}
	// (cleaned comment)
	builtins["array_multisort"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		if arr, ok := p.Args[0].(*object.Array); ok {
			sort.Slice(arr.Data.Elements, func(i, j int) bool {
				return compareObjects(arr.Data.Elements[i], arr.Data.Elements[j]) < 0
			})
			return object.TRUE
		}
		return object.FALSE
	}}
	// Remaining advanced array stubs (dual-callback, rarely used)
	aStubs := []string{"array_diff_uassoc", "array_diff_ukey", "array_intersect_uassoc", "array_intersect_ukey", "array_udiff_assoc", "array_udiff_uassoc", "array_uintersect_assoc", "array_uintersect_uassoc"}
	for _, n := range aStubs {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	}

	// Math
	builtins["intdiv"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return &object.Integer{Value: 0}
		}
		a := toInt64(p.Args[0])
		b := toInt64(p.Args[1])
		if b == 0 {
			return &object.Error{Message: "Division by zero"}
		}
		return &object.Integer{Value: a / b}
	}}
	builtins["lcg_value"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Float{Value: 0.5} }}
	builtins["random_int"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		min := int64(0)
		max := int64(math.MaxInt32)
		if len(p.Args) >= 2 {
			min = toInt64(p.Args[0])
			max = toInt64(p.Args[1])
		}
		if max <= min {
			return &object.Integer{Value: min}
		}
		n, _ := rand.Int(rand.Reader, big.NewInt(max-min+1))
		return &object.Integer{Value: min + n.Int64()}
	}}
	builtins["random_bytes"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		l := int(toInt64(p.Args[0]))
		buf := make([]byte, l)
		rand.Read(buf)
		return &object.String{Value: string(buf)}
	}}
	builtins["bcpowmod"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: "0"} }}

	// System/info
	builtins["memory_get_usage"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return &object.Integer{Value: int64(m.Alloc)}
	}}
	builtins["memory_get_peak_usage"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return &object.Integer{Value: int64(m.TotalAlloc)}
	}}
	builtins["php_uname"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return &object.String{Value: runtime.GOOS + " " + runtime.GOARCH}
	}}
	builtins["php_sapi_name"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: "cli"} }}
	builtins["zend_version"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: "3.0.0"} }}
	builtins["phpinfo"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		env := p.Env
		eval := p.Context.(*Evaluator)

		// Helper to get string value from an object
		objToStr := func(obj object.Object) string {
			switch v := obj.(type) {
			case *object.String:
				return v.Value
			case *object.Integer:
				return fmt.Sprintf("%d", v.Value)
			case *object.Float:
				return fmt.Sprintf("%g", v.Value)
			case *object.Boolean:
				if v.Value {
					return "1"
				}
				return ""
			case *object.Null:
				return ""
			default:
				return obj.Inspect()
			}
		}

		// Collect $_SERVER variables
		type kv struct{ Key, Val string }
		var serverEntries []kv
		if serverObj, ok := env.Get("$_SERVER"); ok {
			if sv, ok := serverObj.(*object.Hash); ok && sv.Data != nil {
				for _, hk := range sv.Data.Keys {
					pair, ok := sv.Data.Pairs[hk]
					if ok {
						serverEntries = append(serverEntries, kv{objToStr(pair.Key), objToStr(pair.Value)})
					}
				}
			}
		}

		// Get system info
		hostname, _ := os.Hostname()
		osInfo := runtime.GOOS + " " + runtime.GOARCH

		// Build HTML into a buffer (NOT directly to writer)
		// so that ob_start/ob_get_clean can capture the output
		var sb strings.Builder

		sb.WriteString(`<!DOCTYPE html>
<html><head><title>GoPHP - phpinfo()</title>
<style>
body{font-family:sans-serif;margin:0;padding:20px;background:#fff}
h1{text-align:center;color:#fff;background:#4F5B93;padding:15px;margin:0 0 10px}
h2{background:#4F5B93;color:#fff;padding:5px 10px;font-size:16px;margin:15px 0 5px}
table{border-collapse:collapse;width:100%;margin-bottom:10px}
td,th{border:1px solid #ccc;padding:4px 8px;text-align:left;font-size:13px}
tr:nth-child(even){background:#f5f5f5}
td.l{background:#D0D0E8;font-weight:bold;width:30%}
</style></head><body>
<h1>GoPHP - PHP Interpreter written in Go</h1>
`)
		// System info table
		sb.WriteString("<table>\n")
		sysRows := [][2]string{
			{"PHP Version", "7.4.0-gophp"},
			{"System", osInfo},
			{"Server API", "GoPHP Built-in Server"},
			{"Hostname", hostname},
		}
		// Add Document Root from $_SERVER
		docRoot := ""
		for _, entry := range serverEntries {
			if entry.Key == "DOCUMENT_ROOT" {
				docRoot = entry.Val
				break
			}
		}
		sysRows = append(sysRows, [2]string{"Document Root", docRoot})
		for _, row := range sysRows {
			val := row[1]
			if val == "" {
				val = "(not set)"
			}
			sb.WriteString("<tr><td class=\"l\">" + html.EscapeString(row[0]) + "</td><td>" + html.EscapeString(val) + "</td></tr>\n")
		}
		sb.WriteString("</table>\n")

		// $_SERVER
		sb.WriteString("<h2>PHP Variables ($_SERVER)</h2>\n<table>\n<tr><th>Variable</th><th>Value</th></tr>\n")
		for _, entry := range serverEntries {
			sb.WriteString("<tr><td class=\"l\">" + html.EscapeString(entry.Key) + "</td><td>" + html.EscapeString(entry.Val) + "</td></tr>\n")
		}
		sb.WriteString("</table>\n")

		// Configuration
		sb.WriteString("<h2>Configuration (php.ini)</h2>\n<table>\n<tr><th>Directive</th><th>Value</th></tr>\n")
		cfgKeys := []string{
			"display_errors", "error_reporting", "max_execution_time",
			"memory_limit", "post_max_size", "upload_max_filesize",
			"session.name", "session.save_path", "session.gc_maxlifetime",
			"date.timezone", "default_charset",
		}
		for _, k := range cfgKeys {
			val := config.Get().GetValue(k)
			if val == "" {
				val = "(not set)"
			}
			sb.WriteString("<tr><td class=\"l\">" + html.EscapeString(k) + "</td><td>" + html.EscapeString(val) + "</td></tr>\n")
		}
		sb.WriteString("</table>\n")

		// Extensions
		sb.WriteString("<h2>Loaded Extensions</h2>\n<table>\n")
		exts := loadedExtensions
		for _, ext := range exts {
			sb.WriteString("<tr><td>" + ext + "</td></tr>\n")
		}
		sb.WriteString("</table>\n</body></html>")

		// Output through evaluator's Echo which respects ob_start/ob_get_clean
		eval.Echo(p.Writer, env, &object.String{Value: sb.String()})

		return object.TRUE
	}}
	builtins["phpcredits"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}

	builtins["php_ini_loaded_file"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["php_ini_scanned_files"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["php_strip_whitespace"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: ""} }}
	builtins["getenv"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		k := e.objectToString(p.Args[0], p.Env, p.Writer)
		v := os.Getenv(k)
		if v == "" {
			return object.FALSE
		}
		return &object.String{Value: v}
	}}
	builtins["putenv"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		s := e.objectToString(p.Args[0], p.Env, p.Writer)
		parts := strings.SplitN(s, "=", 2)
		if len(parts) == 2 {
			os.Setenv(parts[0], parts[1])
		}
		return object.TRUE
	}}
	builtins["getmypid"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: int64(os.Getpid())} }}
	builtins["getmyuid"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: int64(os.Getuid())} }}
	builtins["getmygid"] = builtins["getmyuid"]
	builtins["getmyinode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["getlastmod"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: time.Now().Unix()} }}
	builtins["get_current_user"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: "root"} }}
	builtins["get_cfg_var"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["get_include_path"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: "."} }}
	builtins["set_include_path"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: "."} }}
	builtins["restore_include_path"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NULL }}
	builtins["set_time_limit"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["ignore_user_abort"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["connection_aborted"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["connection_status"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["setlocale"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.String{Value: "C"} }}
	builtins["localeconv"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewHash() }}
	builtins["ini_alter"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if b, ok := builtins["ini_set"]; ok {
			return b.Fn(p)
		}
		return object.FALSE
	}}
	builtins["ini_get_all"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["assert_options"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["get_magic_quotes_gpc"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["get_magic_quotes_runtime"] = builtins["get_magic_quotes_gpc"]
	builtins["trigger_error"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["user_error"] = builtins["trigger_error"]
	builtins["set_error_handler"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		// Store the handler in a per-request manner (no-op for now; handler is accepted but not called)
		return object.NULL
	}}
	builtins["set_exception_handler"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return object.NULL
	}}
	builtins["restore_error_handler"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return object.TRUE
	}}
	builtins["restore_exception_handler"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return object.TRUE
	}}
	builtins["debug_zval_dump"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NULL }}
	builtins["gc_collect_cycles"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["gc_disable"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NULL }}
	builtins["gc_enable"] = builtins["gc_disable"]
	builtins["gc_enabled"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["gc_mem_caches"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["http_response_code"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		// Simple implementation: return 200 or the code set
		return &object.Integer{Value: 200}
	}}
	builtins["header_remove"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NULL }}
	builtins["header_register_callback"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["headers_sent"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["headers_list"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["setrawcookie"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["register_tick_function"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["unregister_tick_function"] = builtins["register_tick_function"]
	builtins["highlight_file"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["highlight_string"] = builtins["highlight_file"]
	builtins["show_source"] = builtins["highlight_file"]
	builtins["get_browser"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["get_meta_tags"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["getopt"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}

	// Reflection/OOP
	builtins["get_called_class"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if p.Instance != nil && p.Instance.Class != nil {
			return &object.String{Value: p.Instance.Class.Name}
		}
		return object.FALSE
	}}
	builtins["get_class_methods"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.NewArray(nil)
		}
		eval := p.Context.(*Evaluator)
		var class *object.Class
		switch obj := p.Args[0].(type) {
		case *object.Instance:
			class = obj.Class
		case *object.String:
			lookup := obj.Value
			if lookup != "" && lookup[0] != '\\' {
				lookup = "\\" + lookup
			}
			c, _ := eval.resolveClass(lookup, p.Env, nil, p.Writer)
			class = c
		case *object.Class:
			class = obj
		}
		if class == nil {
			return object.NewArray(nil)
		}
		// Collect all method names from class hierarchy (child methods first)
		seen := make(map[string]bool)
		var names []object.Object
		for curr := class; curr != nil; curr = curr.Parent {
			for lowerName := range curr.Methods {
				if !seen[lowerName] {
					seen[lowerName] = true
					// Use original name if available, otherwise use lowercase
					origName := lowerName
					if curr.MethodOrigNames != nil {
						if orig, ok := curr.MethodOrigNames[lowerName]; ok {
							origName = orig
						}
					}
					names = append(names, &object.String{Value: origName})
				}
			}
			for lowerName := range curr.StaticMethods {
				if !seen[lowerName] {
					seen[lowerName] = true
					origName := lowerName
					if curr.MethodOrigNames != nil {
						if orig, ok := curr.MethodOrigNames[lowerName]; ok {
							origName = orig
						}
					}
					names = append(names, &object.String{Value: origName})
				}
			}
		}
		return object.NewArray(names)
	}}
	builtins["get_class_vars"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.NewArray(nil)
		}
		eval := p.Context.(*Evaluator)
		var class *object.Class
		switch obj := p.Args[0].(type) {
		case *object.String:
			lookup := obj.Value
			if lookup != "" && lookup[0] != '\\' {
				lookup = "\\" + lookup
			}
			class, _ = eval.resolveClass(lookup, p.Env, nil, p.Writer)
		case *object.Class:
			class = obj
		}
		if class == nil {
			return object.NewArray(nil)
		}
		res := object.NewHash()
		for name, val := range class.Properties {
			eval.setHashValue(res, name, val)
		}
		return res
	}}
	builtins["get_object_vars"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.NewArray(nil)
		}
		inst, ok := p.Args[0].(*object.Instance)
		if !ok {
			return object.NewArray(nil)
		}
		e := p.Context.(*Evaluator)
		res := object.NewHash()
		for k, v := range inst.Properties {
			e.setHashValue(res, k, v)
		}
		return res
	}}
	builtins["get_declared_classes"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return object.NewArray(nil)
	}}
	builtins["get_declared_interfaces"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return object.NewArray(nil)
	}}
	builtins["get_declared_traits"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return object.NewArray(nil)
	}}
	builtins["get_resources"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["get_extension_funcs"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["spl_classes"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewHash() }}
	builtins["spl_object_hash"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		return &object.String{Value: fmt.Sprintf("%p", p.Args[0])}
	}}
	builtins["is_iterable"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		switch p.Args[0].(type) {
		case *object.Array, *object.Hash:
			return object.TRUE
		}
		return object.FALSE
	}}
	builtins["is_uploaded_file"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		eval := p.Context.(*Evaluator)
		path := eval.objectToString(p.Args[0], p.Env, p.Writer)
		return nativeBoolToBooleanObject(eval.IsUploadedFile(path))
	}}
	builtins["move_uploaded_file"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		eval := p.Context.(*Evaluator)
		from := eval.objectToString(p.Args[0], p.Env, p.Writer)
		to := eval.objectToString(p.Args[1], p.Env, p.Writer)
		// (cleaned comment)
		if !eval.IsUploadedFile(from) {
			return object.FALSE
		}
		// (cleaned comment)
		absTo, _, safe := eval.CheckSafePath(to)
		if !safe {
			return object.FALSE
		}
		absFrom, _ := filepath.Abs(from)
		// (cleaned comment)
		err := os.Rename(absFrom, absTo)
		if err != nil {
			// (cleaned comment)
			err = copyFile(absFrom, absTo)
			if err != nil {
				return object.FALSE
			}
			os.Remove(absFrom)
		}
		// (cleaned comment)
		eval.RemoveTempFile(from)
		return object.TRUE
	}}
	builtins["is_soap_fault"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["use_soap_error_handler"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["forward_static_call"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["forward_static_call_array"] = builtins["forward_static_call"]
	builtins["iterator_apply"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["iterator_count"] = builtins["iterator_apply"]
	builtins["iterator_to_array"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.NewArray(nil)
		}

		preserveKeys := true
		if len(p.Args) >= 2 {
			preserveKeys = isTruthy(p.Args[1])
		}

		switch iter := p.Args[0].(type) {
		case *object.Generator:
			if preserveKeys {
				result := object.NewHash()
				eval := p.Context.(*Evaluator)
				for iter.Valid() {
					keyStr := eval.objectToString(iter.CurrentKey, p.Env, p.Writer)
					eval.setHashValue(result, keyStr, iter.Current)
					iter.Next()
				}
				return result
			}
			var elements []object.Object
			for iter.Valid() {
				elements = append(elements, iter.Current)
				iter.Next()
			}
			return object.NewArray(elements)
		case *object.Array:
			return iter
		case *object.Hash:
			return iter
		default:
			return object.NewArray(nil)
		}
	}}

	// File
	builtins["file"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		path := e.objectToString(p.Args[0], p.Env, p.Writer)
		abs, _, safe := e.CheckSafePath(path)
		if !safe {
			return object.FALSE
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return object.FALSE
		}
		lines := strings.Split(string(data), "\n")
		res := make([]object.Object, len(lines))
		for i, l := range lines {
			res[i] = &object.String{Value: l}
		}
		return object.NewArray(res)
	}}
	builtins["fgets"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		fr, ok := p.Args[0].(*object.FileResource)
		if !ok {
			return object.FALSE
		}
		buf := make([]byte, 1024)
		if len(p.Args) >= 2 {
			buf = make([]byte, toInt64(p.Args[1]))
		}
		n, err := fr.File.Read(buf)
		if err != nil {
			return object.FALSE
		}
		s := string(buf[:n])
		idx := strings.IndexByte(s, '\n')
		if idx >= 0 {
			s = s[:idx+1]
		}
		return &object.String{Value: s}
	}}
	builtins["fgetc"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		fr, ok := p.Args[0].(*object.FileResource)
		if !ok {
			return object.FALSE
		}
		buf := make([]byte, 1)
		_, err := fr.File.Read(buf)
		if err != nil {
			return object.FALSE
		}
		return &object.String{Value: string(buf)}
	}}
	builtins["fputs"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if b, ok := builtins["fwrite"]; ok {
			return b.Fn(p)
		}
		return object.FALSE
	}}
	builtins["fflush"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		fr, ok := p.Args[0].(*object.FileResource)
		if !ok {
			return object.FALSE
		}
		fr.File.Sync()
		return object.TRUE
	}}
	builtins["flock"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["ftruncate"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		fr, ok := p.Args[0].(*object.FileResource)
		if !ok {
			return object.FALSE
		}
		fr.File.Truncate(toInt64(p.Args[1]))
		return object.TRUE
	}}
	builtins["fstat"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		fr, ok := p.Args[0].(*object.FileResource)
		if !ok {
			return object.FALSE
		}
		info, err := fr.File.Stat()
		if err != nil {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		return buildStatHash(e, info)
	}}
	builtins["fpassthru"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		fr, ok := p.Args[0].(*object.FileResource)
		if !ok {
			return object.FALSE
		}
		n, _ := io.Copy(p.Writer, fr.File)
		return &object.Integer{Value: int64(n)}
	}}
	builtins["fputcsv"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		fr, ok := p.Args[0].(*object.FileResource)
		if !ok {
			return object.FALSE
		}
		eval := p.Context.(*Evaluator)
		sep := ","
		enclosure := "\""
		if len(p.Args) >= 3 {
			sep = eval.objectToString(p.Args[2], p.Env, p.Writer)
		}
		if len(p.Args) >= 4 {
			enclosure = eval.objectToString(p.Args[3], p.Env, p.Writer)
		}
		var fields []string
		switch arr := p.Args[1].(type) {
		case *object.Array:
			for _, el := range arr.Data.Elements {
				s := eval.objectToString(el, p.Env, p.Writer)
				if strings.ContainsAny(s, sep+enclosure+"\n\r") {
					s = enclosure + strings.ReplaceAll(s, enclosure, enclosure+enclosure) + enclosure
				}
				fields = append(fields, s)
			}
		case *object.Hash:
			for _, k := range arr.Data.Keys {
				pair := arr.Data.Pairs[k]
				s := eval.objectToString(pair.Value, p.Env, p.Writer)
				if strings.ContainsAny(s, sep+enclosure+"\n\r") {
					s = enclosure + strings.ReplaceAll(s, enclosure, enclosure+enclosure) + enclosure
				}
				fields = append(fields, s)
			}
		}
		line := strings.Join(fields, sep) + "\n"
		n, _ := fr.File.WriteString(line)
		return &object.Integer{Value: int64(n)}
	}}
	builtins["fscanf"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["fgetss"] = builtins["fgets"]
	builtins["readfile"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		path := e.objectToString(p.Args[0], p.Env, p.Writer)
		abs, _, safe := e.CheckSafePath(path)
		if !safe {
			return object.FALSE
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return object.FALSE
		}
		io.WriteString(p.Writer, string(data))
		return &object.Integer{Value: int64(len(data))}
	}}
	builtins["rewind"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		fr, ok := p.Args[0].(*object.FileResource)
		if !ok {
			return object.FALSE
		}
		fr.File.Seek(0, 0)
		return object.TRUE
	}}
	builtins["tmpfile"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		eval := p.Context.(*Evaluator)
		// (cleaned comment)
		tmpDir := eval.getRequestTempDir()
		f, err := os.CreateTemp(tmpDir, "php")
		if err != nil {
			return object.FALSE
		}
		return &object.FileResource{File: f, Name: f.Name()}
	}}
	builtins["stat"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		path := e.objectToString(p.Args[0], p.Env, p.Writer)
		abs, _, safe := e.CheckSafePath(path)
		if !safe {
			return object.FALSE
		}
		info, err := os.Stat(abs)
		if err != nil {
			return object.FALSE
		}
		return buildStatHash(e, info)
	}}
	builtins["lstat"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		path := e.objectToString(p.Args[0], p.Env, p.Writer)
		abs, _, safe := e.CheckSafePath(path)
		if !safe {
			return object.FALSE
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return object.FALSE
		}
		return buildStatHash(e, info)
	}}
	builtins["fnmatch"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		pattern := e.objectToString(p.Args[0], p.Env, p.Writer)
		str := e.objectToString(p.Args[1], p.Env, p.Writer)
		matched, _ := filepath.Match(pattern, str)
		return nativeBoolToBooleanObject(matched)
	}}
	builtins["set_file_buffer"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["link"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		target := e.objectToString(p.Args[0], p.Env, p.Writer)
		linkName := e.objectToString(p.Args[1], p.Env, p.Writer)
		err := os.Link(target, linkName)
		return nativeBoolToBooleanObject(err == nil)
	}}
	builtins["symlink"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		target := e.objectToString(p.Args[0], p.Env, p.Writer)
		linkName := e.objectToString(p.Args[1], p.Env, p.Writer)
		err := os.Symlink(target, linkName)
		return nativeBoolToBooleanObject(err == nil)
	}}
	builtins["readlink"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		path := e.objectToString(p.Args[0], p.Env, p.Writer)
		target, err := os.Readlink(path)
		if err != nil {
			return object.FALSE
		}
		return &object.String{Value: target}
	}}
	builtins["linkinfo"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.Integer{Value: -1}
		}
		e := p.Context.(*Evaluator)
		path := e.objectToString(p.Args[0], p.Env, p.Writer)
		info, err := os.Lstat(path)
		if err != nil {
			return &object.Integer{Value: -1}
		}
		return &object.Integer{Value: info.Size()}
	}}
	builtins["chgrp"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["chown"] = builtins["chgrp"]
	builtins["umask"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0o22} }}
	builtins["ftok"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: -1} }}
	builtins["filegroup"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["fileinode"] = builtins["filegroup"]
	builtins["fileowner"] = builtins["filegroup"]
	builtins["realpath_cache_get"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["realpath_cache_size"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	builtins["dir"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		eval := p.Context.(*Evaluator)
		dirPath := eval.objectToString(p.Args[0], p.Env, p.Writer)
		absPath, _, safe := eval.CheckSafePath(dirPath)
		if !safe {
			return object.FALSE
		}
		entries, err := os.ReadDir(absPath)
		if err != nil {
			return object.FALSE
		}
		// Build DirResource with entry list
		dirEntries := make([]os.DirEntry, 0, len(entries)+2)
		dirEntries = append(dirEntries, entries...)
		dr := &object.DirResource{
			Path:    absPath,
			Entries: dirEntries,
			Pointer: -2, // -2 = ".", -1 = "..", 0+ = real entries
		}
		// Create a Directory-like instance with read(), close(), rewind() methods
		dirClass := &object.Class{
			Name:             "Directory",
			Methods:          make(map[string]*object.Function),
			StaticMethods:    make(map[string]*object.Function),
			Properties:       make(map[string]object.Object),
			Constants:        make(map[string]object.Object),
			MethodVisibility: make(map[string]int),
			PropVisibility:   make(map[string]int),
		}
		inst := &object.Instance{
			Class:        dirClass,
			Properties:   make(map[string]object.Object),
			InternalData: dr,
		}
		inst.Properties["path"] = &object.String{Value: absPath}
		inst.Properties["handle"] = object.NULL

		dirClass.Methods["read"] = &object.Function{
			OwnerClass: dirClass,
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				d, ok := params.Instance.InternalData.(*object.DirResource)
				if !ok || d == nil {
					return object.FALSE
				}
				if d.Pointer == -2 {
					d.Pointer = -1
					return &object.String{Value: "."}
				}
				if d.Pointer == -1 {
					d.Pointer = 0
					return &object.String{Value: ".."}
				}
				if d.Pointer >= len(d.Entries) {
					return object.FALSE
				}
				name := d.Entries[d.Pointer].Name()
				d.Pointer++
				return &object.String{Value: name}
			},
		}
		dirClass.MethodVisibility["read"] = object.VISIBILITY_PUBLIC

		dirClass.Methods["rewind"] = &object.Function{
			OwnerClass: dirClass,
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				d, ok := params.Instance.InternalData.(*object.DirResource)
				if !ok || d == nil {
					return object.NULL
				}
				d.Pointer = -2
				return object.NULL
			},
		}
		dirClass.MethodVisibility["rewind"] = object.VISIBILITY_PUBLIC

		dirClass.Methods["close"] = &object.Function{
			OwnerClass: dirClass,
			BuiltinFn: func(params object.BuiltinParams) object.Object {
				return object.NULL
			},
		}
		dirClass.MethodVisibility["close"] = object.VISIBILITY_PUBLIC

		return inst
	}}
	builtins["parse_ini_file"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		eval := p.Context.(*Evaluator)
		path := eval.objectToString(p.Args[0], p.Env, p.Writer)
		abs, _, safe := eval.CheckSafePath(path)
		if !safe {
			return object.FALSE
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return object.FALSE
		}
		processSections := false
		if len(p.Args) >= 2 {
			processSections = isTruthy(p.Args[1])
		}
		return parseINI(eval, p.Env, string(data), processSections)
	}}
	builtins["parse_ini_string"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		eval := p.Context.(*Evaluator)
		s := eval.objectToString(p.Args[0], p.Env, p.Writer)
		processSections := false
		if len(p.Args) >= 2 {
			processSections = isTruthy(p.Args[1])
		}
		return parseINI(eval, p.Env, s, processSections)
	}}

	// Date/time
	builtins["getdate"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		e := p.Context.(*Evaluator)
		t := time.Now()
		if len(p.Args) >= 1 {
			t = time.Unix(toInt64(p.Args[0]), 0)
		}
		res := object.NewHash()
		e.setHashValue(res, "seconds", &object.Integer{Value: int64(t.Second())})
		e.setHashValue(res, "minutes", &object.Integer{Value: int64(t.Minute())})
		e.setHashValue(res, "hours", &object.Integer{Value: int64(t.Hour())})
		e.setHashValue(res, "mday", &object.Integer{Value: int64(t.Day())})
		e.setHashValue(res, "wday", &object.Integer{Value: int64(t.Weekday())})
		e.setHashValue(res, "mon", &object.Integer{Value: int64(t.Month())})
		e.setHashValue(res, "year", &object.Integer{Value: int64(t.Year())})
		e.setHashValue(res, "yday", &object.Integer{Value: int64(t.YearDay() - 1)})
		e.setHashValue(res, "0", &object.Integer{Value: t.Unix()})
		return res
	}}
	builtins["localtime"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		t := time.Now()
		if len(p.Args) >= 1 {
			t = time.Unix(toInt64(p.Args[0]), 0)
		}
		return object.NewArray([]object.Object{
			&object.Integer{Value: int64(t.Second())}, &object.Integer{Value: int64(t.Minute())},
			&object.Integer{Value: int64(t.Hour())}, &object.Integer{Value: int64(t.Day())},
			&object.Integer{Value: int64(t.Month() - 1)}, &object.Integer{Value: int64(t.Year() - 1900)},
			&object.Integer{Value: int64(t.Weekday())}, &object.Integer{Value: int64(t.YearDay() - 1)},
			&object.Integer{Value: 0},
		})
	}}
	builtins["idate"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.Integer{Value: 0}
		}
		e := p.Context.(*Evaluator)
		format := e.objectToString(p.Args[0], p.Env, p.Writer)
		t := time.Now()
		if len(p.Args) >= 2 {
			t = time.Unix(toInt64(p.Args[1]), 0)
		}
		if len(format) == 0 {
			return &object.Integer{Value: 0}
		}
		var val int
		switch format[0] {
		case 'B': // Swatch Internet time
			val = (t.Hour()*3600 + t.Minute()*60 + t.Second()) * 1000 / 86400
		case 'd':
			val = t.Day()
		case 'h':
			val = t.Hour() % 12
			if val == 0 {
				val = 12
			}
		case 'H':
			val = t.Hour()
		case 'i':
			val = t.Minute()
		case 'I':
			if t.Location() != time.UTC {
				val = 1
			}
		case 'L':
			y := t.Year()
			if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
				val = 1
			}
		case 'm':
			val = int(t.Month())
		case 's':
			val = t.Second()
		case 't':
			val = time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
		case 'U':
			val = int(t.Unix())
		case 'w':
			val = int(t.Weekday())
		case 'W':
			_, val = t.ISOWeek()
		case 'y':
			val = t.Year() % 100
		case 'Y':
			val = t.Year()
		case 'z':
			val = t.YearDay() - 1
		case 'Z':
			_, val = t.Zone()
		}
		return &object.Integer{Value: int64(val)}
	}}
	builtins["strftime"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		format := e.objectToString(p.Args[0], p.Env, p.Writer)
		t := time.Now()
		if len(p.Args) >= 2 {
			ts := toInt64(p.Args[1])
			if ts > 0 {
				t = time.Unix(ts, 0)
			}
		}
		// Convert PHP strftime format to output
		var sb strings.Builder
		for i := 0; i < len(format); i++ {
			if format[i] != '%' {
				sb.WriteByte(format[i])
				continue
			}
			i++
			if i >= len(format) {
				break
			}
			switch format[i] {
			case 'Y': // Four-digit year
				sb.WriteString(fmt.Sprintf("%04d", t.Year()))
			case 'y': // Two-digit year
				sb.WriteString(fmt.Sprintf("%02d", t.Year()%100))
			case 'm': // Month 01-12
				sb.WriteString(fmt.Sprintf("%02d", t.Month()))
			case 'B': // Full month name
				sb.WriteString(t.Month().String())
			case 'b', 'h': // Abbreviated month name
				sb.WriteString(t.Month().String()[:3])
			case 'd': // Day 01-31
				sb.WriteString(fmt.Sprintf("%02d", t.Day()))
			case 'e': // Day with space padding
				sb.WriteString(fmt.Sprintf("%2d", t.Day()))
			case 'j': // Day of year 001-366
				sb.WriteString(fmt.Sprintf("%03d", t.YearDay()))
			case 'H': // Hour 00-23
				sb.WriteString(fmt.Sprintf("%02d", t.Hour()))
			case 'k': // Hour with space padding
				sb.WriteString(fmt.Sprintf("%2d", t.Hour()))
			case 'I': // Hour 01-12
				h := t.Hour() % 12
				if h == 0 {
					h = 12
				}
				sb.WriteString(fmt.Sprintf("%02d", h))
			case 'l': // Hour 1-12 space-padded
				h := t.Hour() % 12
				if h == 0 {
					h = 12
				}
				sb.WriteString(fmt.Sprintf("%2d", h))
			case 'M': // Minute 00-59
				sb.WriteString(fmt.Sprintf("%02d", t.Minute()))
			case 'S': // Second 00-59
				sb.WriteString(fmt.Sprintf("%02d", t.Second()))
			case 'p': // AM/PM
				if t.Hour() < 12 {
					sb.WriteString("AM")
				} else {
					sb.WriteString("PM")
				}
			case 'P': // am/pm
				if t.Hour() < 12 {
					sb.WriteString("am")
				} else {
					sb.WriteString("pm")
				}
			case 'A': // Full weekday name
				sb.WriteString(t.Weekday().String())
			case 'a': // Abbreviated weekday name
				sb.WriteString(t.Weekday().String()[:3])
			case 'u': // Day of week (1=Monday, 7=Sunday)
				d := int(t.Weekday())
				if d == 0 {
					d = 7
				}
				sb.WriteString(fmt.Sprintf("%d", d))
			case 'w': // Day of week (0=Sunday, 6=Saturday)
				sb.WriteString(fmt.Sprintf("%d", t.Weekday()))
			case 'Z': // Timezone name
				name, _ := t.Zone()
				sb.WriteString(name)
			case 'z': // Timezone offset
				_, offset := t.Zone()
				sb.WriteString(fmt.Sprintf("%+05d", offset/36))
			case 's': // Unix timestamp
				sb.WriteString(fmt.Sprintf("%d", t.Unix()))
			case 'n': // Newline
				sb.WriteByte('\n')
			case 't': // Tab
				sb.WriteByte('\t')
			case '%': // Literal %
				sb.WriteByte('%')
			case 'c': // Date and time
				sb.WriteString(t.Format("Mon Jan 2 15:04:05 2006"))
			case 'x': // Date representation
				sb.WriteString(fmt.Sprintf("%02d/%02d/%02d", t.Month(), t.Day(), t.Year()%100))
			case 'X': // Time representation
				sb.WriteString(fmt.Sprintf("%02d:%02d:%02d", t.Hour(), t.Minute(), t.Second()))
			case 'D': // Same as %m/%d/%y
				sb.WriteString(fmt.Sprintf("%02d/%02d/%02d", t.Month(), t.Day(), t.Year()%100))
			case 'F': // Same as %Y-%m-%d
				sb.WriteString(fmt.Sprintf("%04d-%02d-%02d", t.Year(), t.Month(), t.Day()))
			case 'T', 'R': // Time
				sb.WriteString(fmt.Sprintf("%02d:%02d:%02d", t.Hour(), t.Minute(), t.Second()))
			case 'G': // ISO 8601 year with century
				sb.WriteString(fmt.Sprintf("%04d", t.Year()))
			case 'W': // ISO 8601 week number
				_, wk := t.ISOWeek()
				sb.WriteString(fmt.Sprintf("%02d", wk))
			case 'V': // ISO 8601 week number
				_, wk := t.ISOWeek()
				sb.WriteString(fmt.Sprintf("%02d", wk))
			case 'C': // Century
				sb.WriteString(fmt.Sprintf("%02d", t.Year()/100))
			default:
				sb.WriteByte('%')
				sb.WriteByte(format[i])
			}
		}
		return &object.String{Value: sb.String()}
	}}
	builtins["gmstrftime"] = builtins["strftime"]
	builtins["time_nanosleep"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["time_sleep_until"] = builtins["time_nanosleep"]
	// Date/time functions - core implementations
	builtins["date_create"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		t := time.Now()
		if len(p.Args) >= 1 {
			e := p.Context.(*Evaluator)
			dateStr := e.objectToString(p.Args[0], p.Env, p.Writer)
			if dateStr != "" && dateStr != "now" {
				// Try common PHP date formats
				formats := []string{
					"2006-01-02 15:04:05",
					"2006-01-02T15:04:05",
					"2006-01-02",
					"01/02/2006",
					"Jan 2, 2006",
					"January 2, 2006",
					time.RFC3339,
					time.RFC1123,
				}
				parsed := false
				for _, f := range formats {
					if pt, err := time.Parse(f, dateStr); err == nil {
						t = pt
						parsed = true
						break
					}
				}
				if !parsed {
					return object.FALSE
				}
			}
		}
		return &object.Integer{Value: t.Unix()}
	}}
	builtins["date_create_immutable"] = builtins["date_create"]
	builtins["date_create_from_format"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		phpFmt := e.objectToString(p.Args[0], p.Env, p.Writer)
		dateStr := e.objectToString(p.Args[1], p.Env, p.Writer)
		// Convert PHP format to Go format
		goFmt := phpDateFormatToGo(phpFmt)
		t, err := time.Parse(goFmt, dateStr)
		if err != nil {
			return object.FALSE
		}
		return &object.Integer{Value: t.Unix()}
	}}
	builtins["date_create_immutable_from_format"] = builtins["date_create_from_format"]
	builtins["date_format"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		ts := toInt64(p.Args[0])
		t := time.Unix(ts, 0)
		e := p.Context.(*Evaluator)
		phpFmt := e.objectToString(p.Args[1], p.Env, p.Writer)
		goFmt := phpDateFormatToGo(phpFmt)
		return &object.String{Value: t.Format(goFmt)}
	}}
	builtins["date_timestamp_get"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		return &object.Integer{Value: toInt64(p.Args[0])}
	}}
	builtins["date_timestamp_set"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		return &object.Integer{Value: toInt64(p.Args[1])}
	}}
	builtins["date_diff"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		t1 := toInt64(p.Args[0])
		t2 := toInt64(p.Args[1])
		diff := t2 - t1
		if diff < 0 {
			diff = -diff
		}
		// Return as integer seconds (simplified)
		return &object.Integer{Value: diff}
	}}
	builtins["date_add"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		ts := toInt64(p.Args[0])
		interval := toInt64(p.Args[1])
		return &object.Integer{Value: ts + interval}
	}}
	builtins["date_sub"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		ts := toInt64(p.Args[0])
		interval := toInt64(p.Args[1])
		return &object.Integer{Value: ts - interval}
	}}
	builtins["date_modify"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		ts := toInt64(p.Args[0])
		e := p.Context.(*Evaluator)
		mod := e.objectToString(p.Args[1], p.Env, p.Writer)
		t := time.Unix(ts, 0)
		// Simple modifier parsing
		mod = strings.TrimSpace(strings.ToLower(mod))
		if strings.Contains(mod, "day") {
			n := extractNumber(mod)
			t = t.AddDate(0, 0, n)
		} else if strings.Contains(mod, "month") {
			n := extractNumber(mod)
			t = t.AddDate(0, n, 0)
		} else if strings.Contains(mod, "year") {
			n := extractNumber(mod)
			t = t.AddDate(n, 0, 0)
		} else if strings.Contains(mod, "hour") {
			n := extractNumber(mod)
			t = t.Add(time.Duration(n) * time.Hour)
		} else if strings.Contains(mod, "minute") || strings.Contains(mod, "min") {
			n := extractNumber(mod)
			t = t.Add(time.Duration(n) * time.Minute)
		} else if strings.Contains(mod, "second") || strings.Contains(mod, "sec") {
			n := extractNumber(mod)
			t = t.Add(time.Duration(n) * time.Second)
		} else if strings.Contains(mod, "week") {
			n := extractNumber(mod)
			t = t.AddDate(0, 0, n*7)
		}
		return &object.Integer{Value: t.Unix()}
	}}
	builtins["date_date_set"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 4 {
			return object.FALSE
		}
		y := int(toInt64(p.Args[1]))
		m := time.Month(toInt64(p.Args[2]))
		d := int(toInt64(p.Args[3]))
		t := time.Date(y, m, d, 0, 0, 0, 0, time.Local)
		return &object.Integer{Value: t.Unix()}
	}}
	builtins["date_time_set"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 3 {
			return object.FALSE
		}
		ts := toInt64(p.Args[0])
		t := time.Unix(ts, 0)
		h := int(toInt64(p.Args[1]))
		mi := int(toInt64(p.Args[2]))
		s := 0
		if len(p.Args) >= 4 {
			s = int(toInt64(p.Args[3]))
		}
		t = time.Date(t.Year(), t.Month(), t.Day(), h, mi, s, 0, t.Location())
		return &object.Integer{Value: t.Unix()}
	}}
	builtins["date_offset_get"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.Integer{Value: 0}
		}
		ts := toInt64(p.Args[0])
		t := time.Unix(ts, 0)
		_, offset := t.Zone()
		return &object.Integer{Value: int64(offset)}
	}}
	builtins["date_parse"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		dateStr := e.objectToString(p.Args[0], p.Env, p.Writer)
		formats := []string{"2006-01-02 15:04:05", "2006-01-02", time.RFC3339}
		for _, f := range formats {
			if t, err := time.Parse(f, dateStr); err == nil {
				res := object.NewHash()
				e.setHashValue(res, "year", &object.Integer{Value: int64(t.Year())})
				e.setHashValue(res, "month", &object.Integer{Value: int64(t.Month())})
				e.setHashValue(res, "day", &object.Integer{Value: int64(t.Day())})
				e.setHashValue(res, "hour", &object.Integer{Value: int64(t.Hour())})
				e.setHashValue(res, "minute", &object.Integer{Value: int64(t.Minute())})
				e.setHashValue(res, "second", &object.Integer{Value: int64(t.Second())})
				e.setHashValue(res, "warning_count", &object.Integer{Value: 0})
				e.setHashValue(res, "error_count", &object.Integer{Value: 0})
				return res
			}
		}
		return object.FALSE
	}}
	builtins["date_parse_from_format"] = builtins["date_parse"]
	builtins["date_interval_create_from_date_string"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		s := e.objectToString(p.Args[0], p.Env, p.Writer)
		// Parse simple interval string like "1 day", "2 hours"
		n := extractNumber(s)
		seconds := int64(0)
		sl := strings.ToLower(s)
		if strings.Contains(sl, "year") {
			seconds = int64(n) * 365 * 86400
		} else if strings.Contains(sl, "month") {
			seconds = int64(n) * 30 * 86400
		} else if strings.Contains(sl, "week") {
			seconds = int64(n) * 7 * 86400
		} else if strings.Contains(sl, "day") {
			seconds = int64(n) * 86400
		} else if strings.Contains(sl, "hour") {
			seconds = int64(n) * 3600
		} else if strings.Contains(sl, "min") {
			seconds = int64(n) * 60
		} else if strings.Contains(sl, "sec") {
			seconds = int64(n)
		}
		return &object.Integer{Value: seconds}
	}}
	builtins["date_interval_format"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return &object.String{Value: ""}
		}
		return &object.String{Value: fmt.Sprintf("%d", toInt64(p.Args[0]))}
	}}
	// Remaining date stubs (very rarely used)
	dtStubsRemain := []string{"date_get_last_errors", "date_isodate_set", "date_sun_info", "date_sunrise", "date_sunset", "date_timezone_get", "date_timezone_set"}
	for _, n := range dtStubsRemain {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
	// Timezone functions
	builtins["timezone_open"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		name := e.objectToString(p.Args[0], p.Env, p.Writer)
		_, err := time.LoadLocation(name)
		if err != nil {
			return object.FALSE
		}
		return &object.String{Value: name}
	}}
	builtins["timezone_name_get"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		return &object.String{Value: e.objectToString(p.Args[0], p.Env, p.Writer)}
	}}
	builtins["timezone_offset_get"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return &object.Integer{Value: 0}
		}
		e := p.Context.(*Evaluator)
		tzName := e.objectToString(p.Args[0], p.Env, p.Writer)
		loc, err := time.LoadLocation(tzName)
		if err != nil {
			return &object.Integer{Value: 0}
		}
		ts := toInt64(p.Args[1])
		t := time.Unix(ts, 0).In(loc)
		_, offset := t.Zone()
		return &object.Integer{Value: int64(offset)}
	}}
	builtins["timezone_identifiers_list"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		// Return common identifiers
		ids := []string{"UTC", "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles",
			"Europe/London", "Europe/Paris", "Europe/Berlin", "Asia/Tokyo", "Asia/Shanghai",
			"Asia/Kolkata", "Australia/Sydney", "Pacific/Auckland"}
		res := make([]object.Object, len(ids))
		for i, id := range ids {
			res[i] = &object.String{Value: id}
		}
		return object.NewArray(res)
	}}
	builtins["timezone_abbreviations_list"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return object.NewHash()
	}}
	builtins["timezone_name_from_abbr"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		abbr := strings.ToUpper(e.objectToString(p.Args[0], p.Env, p.Writer))
		m := map[string]string{"EST": "America/New_York", "CST": "America/Chicago", "MST": "America/Denver",
			"PST": "America/Los_Angeles", "GMT": "Europe/London", "CET": "Europe/Paris",
			"JST": "Asia/Tokyo", "CST_CHINA": "Asia/Shanghai", "IST": "Asia/Kolkata", "UTC": "UTC"}
		if tz, ok := m[abbr]; ok {
			return &object.String{Value: tz}
		}
		return object.FALSE
	}}
	builtins["timezone_version_get"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		return &object.String{Value: "2024.1"}
	}}
	tzStubsRemain := []string{"timezone_location_get", "timezone_transitions_get"}
	for _, n := range tzStubsRemain {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
	calStubs := []string{"cal_from_jd", "cal_to_jd", "easter_date", "easter_days", "frenchtojd", "gregoriantojd", "jddayofweek", "jdmonthname", "jdtofrench", "jdtogregorian", "jdtojewish", "jdtojulian", "jdtounix", "jewishtojd", "juliantojd", "unixtojd"}
	for _, n := range calStubs {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}
	}

	// Process
	builtins["exec"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		eval := p.Context.(*Evaluator)
		cmdStr := eval.objectToString(p.Args[0], p.Env, p.Writer)
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", cmdStr)
		} else {
			cmd = exec.Command("sh", "-c", cmdStr)
		}
		out, _ := cmd.CombinedOutput()
		lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
		if len(p.Args) >= 2 {
			if arr, ok := p.Args[1].(*object.Array); ok {
				for _, l := range lines {
					arr.Data.Elements = append(arr.Data.Elements, &object.String{Value: strings.TrimRight(l, "\r")})
				}
			}
		}
		if len(p.Args) >= 3 {
			if cmd.ProcessState != nil {
				// Set return_var
			}
		}
		lastLine := ""
		if len(lines) > 0 {
			lastLine = strings.TrimRight(lines[len(lines)-1], "\r")
		}
		return &object.String{Value: lastLine}
	}}
	builtins["shell_exec"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.NULL
		}
		eval := p.Context.(*Evaluator)
		cmdStr := eval.objectToString(p.Args[0], p.Env, p.Writer)
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", cmdStr)
		} else {
			cmd = exec.Command("sh", "-c", cmdStr)
		}
		out, _ := cmd.CombinedOutput()
		return &object.String{Value: string(out)}
	}}
	builtins["system"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		eval := p.Context.(*Evaluator)
		cmdStr := eval.objectToString(p.Args[0], p.Env, p.Writer)
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", cmdStr)
		} else {
			cmd = exec.Command("sh", "-c", cmdStr)
		}
		out, _ := cmd.CombinedOutput()
		io.WriteString(p.Writer, string(out))
		lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
		lastLine := ""
		if len(lines) > 0 {
			lastLine = strings.TrimRight(lines[len(lines)-1], "\r")
		}
		return &object.String{Value: lastLine}
	}}
	builtins["passthru"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.NULL
		}
		eval := p.Context.(*Evaluator)
		cmdStr := eval.objectToString(p.Args[0], p.Env, p.Writer)
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", cmdStr)
		} else {
			cmd = exec.Command("sh", "-c", cmdStr)
		}
		out, _ := cmd.CombinedOutput()
		io.WriteString(p.Writer, string(out))
		return object.NULL
	}}
	builtins["popen"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["pclose"] = builtins["popen"]
	builtins["proc_open"] = builtins["popen"]
	builtins["proc_close"] = builtins["popen"]
	builtins["proc_get_status"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["proc_terminate"] = builtins["popen"]

	// Network
	builtins["gethostname"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		h, _ := os.Hostname()
		return &object.String{Value: h}
	}}
	builtins["gethostbyaddr"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		return &object.String{Value: e.objectToString(p.Args[0], p.Env, p.Writer)}
	}}
	builtins["gethostbynamel"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		host := e.objectToString(p.Args[0], p.Env, p.Writer)
		addrs, err := net.LookupHost(host)
		if err != nil {
			return object.FALSE
		}
		res := make([]object.Object, len(addrs))
		for i, a := range addrs {
			res[i] = &object.String{Value: a}
		}
		return object.NewArray(res)
	}}
	builtins["checkdnsrr"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		host := e.objectToString(p.Args[0], p.Env, p.Writer)
		_, err := net.LookupHost(host)
		return nativeBoolToBooleanObject(err == nil)
	}}
	builtins["dns_check_record"] = builtins["checkdnsrr"]
	builtins["dns_get_mx"] = builtins["checkdnsrr"]
	builtins["dns_get_record"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["getmxrr"] = builtins["checkdnsrr"]
	builtins["inet_ntop"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		data := e.objectToString(p.Args[0], p.Env, p.Writer)
		ip := net.IP([]byte(data))
		if ip == nil {
			return object.FALSE
		}
		return &object.String{Value: ip.String()}
	}}
	builtins["inet_pton"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		ipStr := e.objectToString(p.Args[0], p.Env, p.Writer)
		ip := net.ParseIP(ipStr)
		if ip == nil {
			return object.FALSE
		}
		if ip4 := ip.To4(); ip4 != nil {
			return &object.String{Value: string(ip4)}
		}
		return &object.String{Value: string(ip.To16())}
	}}
	builtins["getprotobyname"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		name := strings.ToLower(e.objectToString(p.Args[0], p.Env, p.Writer))
		protos := map[string]int{"tcp": 6, "udp": 17, "icmp": 1, "ip": 0}
		if n, ok := protos[name]; ok {
			return &object.Integer{Value: int64(n)}
		}
		return object.FALSE
	}}
	builtins["getprotobynumber"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		num := int(toInt64(p.Args[0]))
		protos := map[int]string{0: "ip", 1: "icmp", 6: "tcp", 17: "udp"}
		if name, ok := protos[num]; ok {
			return &object.String{Value: name}
		}
		return object.FALSE
	}}
	builtins["getservbyname"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		service := e.objectToString(p.Args[0], p.Env, p.Writer)
		services := map[string]int{"http": 80, "https": 443, "ftp": 21, "ssh": 22, "smtp": 25, "mysql": 3306, "dns": 53}
		if port, ok := services[service]; ok {
			return &object.Integer{Value: int64(port)}
		}
		return object.FALSE
	}}
	builtins["getservbyport"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 2 {
			return object.FALSE
		}
		port := int(toInt64(p.Args[0]))
		services := map[int]string{80: "http", 443: "https", 21: "ftp", 22: "ssh", 25: "smtp", 3306: "mysql", 53: "dns"}
		if name, ok := services[port]; ok {
			return &object.String{Value: name}
		}
		return object.FALSE
	}}

	builtins["getallheaders"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if b, ok := builtins["apache_request_headers"]; ok {
			return b.Fn(p)
		}
		return object.NewArray(nil)
	}}
	builtins["getrusage"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewHash() }}

	// Apache stubs
	apacheStubs := []string{"apache_get_modules", "apache_get_version", "apache_getenv", "apache_lookup_uri", "apache_note", "apache_request_headers", "apache_response_headers", "apache_setenv"}
	for _, n := range apacheStubs {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
	builtins["virtual"] = builtins["apache_get_modules"]

	// Syslog
	builtins["openlog"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.TRUE }}
	builtins["syslog"] = builtins["openlog"]
	builtins["closelog"] = builtins["openlog"]

	// Misc stubs
	// @verified DO NOT MODIFY - Full pack() implementation required for Adminer XXTEA encryption.
	// Supports: H/h (hex), V/v (16/32-bit LE), N/n (16/32-bit BE), C/c (char), a/A/Z (string), x (NUL), P/J (64-bit).
	// Without this, Adminer login fails with "Invalid credentials" because password encrypt/decrypt breaks.
	builtins["pack"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return &object.String{Value: ""}
		}
		e := p.Context.(*Evaluator)
		formatStr := e.objectToString(p.Args[0], p.Env, p.Writer)
		argIdx := 1
		getArg := func() object.Object {
			if argIdx < len(p.Args) {
				a := p.Args[argIdx]
				argIdx++
				return a
			}
			return &object.Integer{Value: 0}
		}
		var buf []byte
		i := 0
		for i < len(formatStr) {
			code := formatStr[i]
			i++
			// Parse repeat count
			countStr := ""
			for i < len(formatStr) && ((formatStr[i] >= '0' && formatStr[i] <= '9') || formatStr[i] == '*') {
				countStr += string(formatStr[i])
				i++
			}
			count := 1
			isStar := false
			if countStr == "*" {
				isStar = true
			} else if countStr != "" {
				count, _ = strconv.Atoi(countStr)
			}
			switch code {
			case 'H': // Hex string, high nibble first
				arg := e.objectToString(getArg(), p.Env, p.Writer)
				hexStr := arg
				if !isStar && count > 0 {
					if count < len(hexStr) {
						hexStr = hexStr[:count]
					}
				}
				if len(hexStr)%2 != 0 {
					hexStr += "0"
				}
				decoded, err := hex.DecodeString(hexStr)
				if err == nil {
					buf = append(buf, decoded...)
				}
			case 'h': // Hex string, low nibble first
				arg := e.objectToString(getArg(), p.Env, p.Writer)
				hexStr := arg
				if !isStar && count > 0 {
					if count < len(hexStr) {
						hexStr = hexStr[:count]
					}
				}
				// Swap nibbles
				swapped := make([]byte, len(hexStr))
				for j := 0; j+1 < len(hexStr); j += 2 {
					swapped[j] = hexStr[j+1]
					swapped[j+1] = hexStr[j]
				}
				if len(hexStr)%2 != 0 {
					swapped = append(swapped, '0')
				}
				decoded, err := hex.DecodeString(string(swapped))
				if err == nil {
					buf = append(buf, decoded...)
				}
			case 'V': // Unsigned long (32-bit, little endian)
				for j := 0; j < count; j++ {
					val := uint32(toInt64(getArg()))
					buf = append(buf, byte(val), byte(val>>8), byte(val>>16), byte(val>>24))
				}
			case 'v': // Unsigned short (16-bit, little endian)
				for j := 0; j < count; j++ {
					val := uint16(toInt64(getArg()))
					buf = append(buf, byte(val), byte(val>>8))
				}
			case 'N': // Unsigned long (32-bit, big endian)
				for j := 0; j < count; j++ {
					val := uint32(toInt64(getArg()))
					buf = append(buf, byte(val>>24), byte(val>>16), byte(val>>8), byte(val))
				}
			case 'n': // Unsigned short (16-bit, big endian)
				for j := 0; j < count; j++ {
					val := uint16(toInt64(getArg()))
					buf = append(buf, byte(val>>8), byte(val))
				}
			case 'C': // Unsigned char
				for j := 0; j < count; j++ {
					val := byte(toInt64(getArg()))
					buf = append(buf, val)
				}
			case 'c': // Signed char
				for j := 0; j < count; j++ {
					val := int8(toInt64(getArg()))
					buf = append(buf, byte(val))
				}
			case 'a': // NUL-padded string
				arg := e.objectToString(getArg(), p.Env, p.Writer)
				data := []byte(arg)
				if isStar {
					buf = append(buf, data...)
				} else {
					if len(data) >= count {
						buf = append(buf, data[:count]...)
					} else {
						buf = append(buf, data...)
						buf = append(buf, make([]byte, count-len(data))...)
					}
				}
			case 'A': // Space-padded string
				arg := e.objectToString(getArg(), p.Env, p.Writer)
				data := []byte(arg)
				if isStar {
					buf = append(buf, data...)
				} else {
					if len(data) >= count {
						buf = append(buf, data[:count]...)
					} else {
						buf = append(buf, data...)
						padding := make([]byte, count-len(data))
						for k := range padding {
							padding[k] = ' '
						}
						buf = append(buf, padding...)
					}
				}
			case 'x': // NUL byte
				for j := 0; j < count; j++ {
					buf = append(buf, 0)
				}
			case 'Z': // NUL-padded string (same as 'a' but with trailing NUL)
				arg := e.objectToString(getArg(), p.Env, p.Writer)
				data := []byte(arg)
				if isStar {
					buf = append(buf, data...)
					buf = append(buf, 0)
				} else {
					if len(data) >= count {
						buf = append(buf, data[:count-1]...)
						buf = append(buf, 0)
					} else {
						buf = append(buf, data...)
						buf = append(buf, make([]byte, count-len(data))...)
					}
				}
			case 'P': // Unsigned long long (64-bit, little endian)
				for j := 0; j < count; j++ {
					val := uint64(toInt64(getArg()))
					for k := 0; k < 8; k++ {
						buf = append(buf, byte(val>>(uint(k)*8)))
					}
				}
			case 'J': // Unsigned long long (64-bit, big endian)
				for j := 0; j < count; j++ {
					val := uint64(toInt64(getArg()))
					for k := 7; k >= 0; k-- {
						buf = append(buf, byte(val>>(uint(k)*8)))
					}
				}
			}
		}
		return &object.String{Value: string(buf)}
	}} // END pack() - @verified DO NOT MODIFY
	// token_get_all and token_name are registered in builtins_token.go
	builtins["readline"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	rlStubs := []string{"readline_add_history", "readline_clear_history", "readline_completion_function", "readline_info", "readline_read_history", "readline_write_history"}
	for _, n := range rlStubs {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
	builtins["gd_info"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewHash() }}
	builtins["readgzfile"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	// (cleaned comment)
	builtins["gzencode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		data := e.objectToString(p.Args[0], p.Env, p.Writer)
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		w.Write([]byte(data))
		w.Close()
		return &object.String{Value: buf.String()}
	}}
	// (cleaned comment)
	builtins["gzdecode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		data := e.objectToString(p.Args[0], p.Env, p.Writer)
		r, err := gzip.NewReader(bytes.NewReader([]byte(data)))
		if err != nil {
			return object.FALSE
		}
		defer r.Close()
		result, err := io.ReadAll(r)
		if err != nil {
			return object.FALSE
		}
		return &object.String{Value: string(result)}
	}}
	// (cleaned comment)
	builtins["zlib_encode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		data := e.objectToString(p.Args[0], p.Env, p.Writer)
		var buf bytes.Buffer
		w, err := flate.NewWriter(&buf, flate.DefaultCompression)
		if err != nil {
			return object.FALSE
		}
		w.Write([]byte(data))
		w.Close()
		return &object.String{Value: buf.String()}
	}}
	// (cleaned comment)
	builtins["zlib_decode"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object {
		if len(p.Args) < 1 {
			return object.FALSE
		}
		e := p.Context.(*Evaluator)
		data := e.objectToString(p.Args[0], p.Env, p.Writer)
		r := flate.NewReader(bytes.NewReader([]byte(data)))
		defer r.Close()
		result, err := io.ReadAll(r)
		if err != nil {
			return object.FALSE
		}
		return &object.String{Value: string(result)}
	}}
	builtins["zlib_get_coding_type"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	// File-handle gz functions remain as stubs (require gz resource type)
	gzFileStubs := []string{"gzclose", "gzeof", "gzfile", "gzgetc", "gzgets", "gzgetss", "gzopen", "gzpassthru", "gzputs", "gzread", "gzrewind", "gzseek", "gztell", "gzwrite", "deflate_add", "deflate_init", "inflate_add", "inflate_init"}
	for _, n := range gzFileStubs {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
	builtins["pdo_drivers"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	// (cleaned comment)
	builtins["filter_has_var"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["filter_input_array"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["filter_list"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.NewArray(nil) }}
	builtins["filter_var_array"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	builtins["mhash"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	mhashStubs := []string{"mhash_count", "mhash_get_block_size", "mhash_get_hash_name", "mhash_keygen_s2k"}
	for _, n := range mhashStubs {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
	builtins["ezmlm_hash"] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return &object.Integer{Value: 0} }}

	// Sapi windows stubs
	swStubs := []string{"sapi_windows_cp_conv", "sapi_windows_cp_get", "sapi_windows_cp_is_utf8", "sapi_windows_cp_set"}
	for _, n := range swStubs {
		builtins[n] = &object.Builtin{Fn: func(p object.BuiltinParams) object.Object { return object.FALSE }}
	}
	_ = strconv.Atoi
	_ = hex.EncodeToString
}
