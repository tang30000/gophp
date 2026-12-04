package evaluator

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"github.com/tang30000/gophp/pkg/config"
	"github.com/tang30000/gophp/pkg/object"
	"hash"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (e *Evaluator) parsePHPQuery(query string) *object.Hash {
	res := object.NewHash()
	parts := strings.Split(query, "&")
	for _, part := range parts {
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		keyRaw, _ := url.QueryUnescape(kv[0])
		valRaw := ""
		if len(kv) > 1 {
			valRaw, _ = url.QueryUnescape(kv[1])
		}

		e.setNestedHashValue(res, keyRaw, valRaw)
	}
	return res
}

func (e *Evaluator) setNestedHashValue(hash *object.Hash, keyRaw, valRaw string) {
	if !strings.Contains(keyRaw, "[") {
		e.setHashValue(hash, keyRaw, &object.String{Value: valRaw})
		return
	}

	// Simple nested parsing: a[b][c]
	// 1. Get base key
	bracketIdx := strings.Index(keyRaw, "[")
	baseKey := keyRaw[:bracketIdx]
	remainder := keyRaw[bracketIdx:]

	// 2. Parse brackets
	keys := []string{baseKey}
	re := regexp.MustCompile(`\[(.*?)\]`)
	matches := re.FindAllStringSubmatch(remainder, -1)
	for _, m := range matches {
		keys = append(keys, m[1])
	}

	// 3. Traverse/create structure
	var current object.Object = hash
	for i := 0; i < len(keys)-1; i++ {
		k := keys[i]
		var next object.Object

		if h, ok := current.(*object.Hash); ok {
			existing, ok := e.getHashValue(h, k)
			if ok && (existing.Type() == object.HASH_OBJ || existing.Type() == object.ARRAY_OBJ) {
				next = existing
			} else {
				next = object.NewHash()
				e.setHashValue(h, k, next)
			}
		} else if _, ok := current.(*object.Array); ok {
			// Actually PHP parse_str usually results in a Hash-like structure even for numeric keys if they are nested
			// For simplicity, we use Hash for everything nested here
			// ... (Simplified for now)
			next = object.NewHash() // This is a bit wrong for true array behavior but works for mapping
		}

		current = next
	}

	// 4. Set final value
	lastKey := keys[len(keys)-1]
	if h, ok := current.(*object.Hash); ok {
		if lastKey == "" {
			// a[] = ...
			// For Hash, we need to find max numeric key
			var maxKey int64 = -1
			for _, k := range h.Data.Keys {
				if intKey, ok := h.Data.Pairs[k].Key.(*object.Integer); ok {
					if intKey.Value > maxKey {
						maxKey = intKey.Value
					}
				}
			}
			e.setHashValue(h, strconv.FormatInt(maxKey+1, 10), &object.String{Value: valRaw})
		} else {
			e.setHashValue(h, lastKey, &object.String{Value: valRaw})
		}
	}
}

func (e *Evaluator) setHashValue(hash *object.Hash, key string, val object.Object) {
	var k object.Object
	if idx, err := strconv.ParseInt(key, 10, 64); err == nil {
		k = &object.Integer{Value: idx}
	} else {
		k = &object.String{Value: key}
	}
	hashKey := k.(object.Hashable).HashKey()
	if _, ok := hash.Data.Pairs[hashKey]; !ok {
		hash.Data.Keys = append(hash.Data.Keys, hashKey)
	}
	hash.Data.Pairs[hashKey] = object.HashPair{Key: k, Value: val}
}

func (e *Evaluator) getHashValue(hash *object.Hash, key string) (object.Object, bool) {
	var k object.Object
	if idx, err := strconv.ParseInt(key, 10, 64); err == nil {
		k = &object.Integer{Value: idx}
	} else {
		k = &object.String{Value: key}
	}
	hashKey := k.(object.Hashable).HashKey()
	pair, ok := hash.Data.Pairs[hashKey]
	if ok {
		return pair.Value, true
	}
	return nil, false
}

// objectsEqual compares two objects for equality (used by in_array and similar functions)
func objectsEqual(a, b object.Object) bool {
	switch aVal := a.(type) {
	case *object.Integer:
		if bVal, ok := b.(*object.Integer); ok {
			return aVal.Value == bVal.Value
		}
	case *object.String:
		if bVal, ok := b.(*object.String); ok {
			return aVal.Value == bVal.Value
		}
	case *object.Boolean:
		if bVal, ok := b.(*object.Boolean); ok {
			return aVal.Value == bVal.Value
		}
	case *object.Float:
		if bVal, ok := b.(*object.Float); ok {
			return aVal.Value == bVal.Value
		}
	case *object.Null:
		_, ok := b.(*object.Null)
		return ok
	}
	return false
}

// objectsLooseEqual implements PHP's == (loose comparison).
// Unlike objectsEqual (which is ===), this performs type juggling:
// (cleaned comment)
// (cleaned comment)
// (cleaned comment)
// (cleaned comment)
func objectsLooseEqual(a, b object.Object) bool {
	// (cleaned comment)
	if objectsEqual(a, b) {
		return true
	}
	// null comparisons
	if _, ok := a.(*object.Null); ok {
		switch bv := b.(type) {
		case *object.String:
			return bv.Value == ""
		case *object.Integer:
			return bv.Value == 0
		case *object.Boolean:
			return !bv.Value
		case *object.Null:
			return true
		}
	}
	if _, ok := b.(*object.Null); ok {
		return objectsLooseEqual(b, a)
	}
	// Bool comparison: convert other to bool
	if ab, ok := a.(*object.Boolean); ok {
		return ab.Value == isTruthy(b)
	}
	if bb, ok := b.(*object.Boolean); ok {
		return bb.Value == isTruthy(a)
	}
	// Numeric juggling: int vs float
	if aInt, ok := a.(*object.Integer); ok {
		if bFloat, ok2 := b.(*object.Float); ok2 {
			return float64(aInt.Value) == bFloat.Value
		}
	}
	if aFloat, ok := a.(*object.Float); ok {
		if bInt, ok2 := b.(*object.Integer); ok2 {
			return aFloat.Value == float64(bInt.Value)
		}
	}
	// String vs number: convert string to number
	if _, ok := a.(*object.String); ok {
		if _, ok2 := b.(*object.Integer); ok2 {
			return toFloat64(a) == toFloat64(b)
		}
		if _, ok2 := b.(*object.Float); ok2 {
			return toFloat64(a) == toFloat64(b)
		}
	}
	if _, ok := b.(*object.String); ok {
		if _, ok2 := a.(*object.Integer); ok2 {
			return toFloat64(a) == toFloat64(b)
		}
		if _, ok2 := a.(*object.Float); ok2 {
			return toFloat64(a) == toFloat64(b)
		}
	}
	return false
}

// expandTrimCharMask expands PHP's ".." range syntax in trim character masks.
// (cleaned comment)
func expandTrimCharMask(mask string) string {
	var result strings.Builder
	for i := 0; i < len(mask); i++ {
		if i+2 < len(mask) && mask[i+1] == '.' && i+3 < len(mask) && mask[i+2] == '.' {
			// Found "X..Y" pattern
			start := mask[i]
			end := mask[i+3]
			if start <= end {
				for c := start; c <= end; c++ {
					result.WriteByte(c)
				}
			} else {
				for c := start; c >= end; c-- {
					result.WriteByte(c)
				}
			}
			i += 3 // skip past "X..Y" (loop will i++ to next)
		} else {
			result.WriteByte(mask[i])
		}
	}
	return result.String()
}

// compareObjects compares two objects (-1: a<b, 0: a==b, 1: a>b)
func compareObjects(a, b object.Object) int {
	// Try numeric comparison first
	aNum := toFloat64(a)
	bNum := toFloat64(b)

	if aNum < bNum {
		return -1
	}
	if aNum > bNum {
		return 1
	}

	// If both are strings, use string comparison
	aStr, aIsStr := a.(*object.String)
	bStr, bIsStr := b.(*object.String)

	if aIsStr && bIsStr {
		if aStr.Value < bStr.Value {
			return -1
		}
		if aStr.Value > bStr.Value {
			return 1
		}
		return 0
	}

	// Default: equal
	return 0
}

func setHashString(hash *object.Hash, key, val string) {
	k := &object.String{Value: key}
	v := &object.String{Value: val}
	hKey := k.HashKey()
	if _, ok := hash.Data.Pairs[hKey]; !ok {
		hash.Data.Keys = append(hash.Data.Keys, hKey)
	}
	hash.Data.Pairs[hKey] = object.HashPair{Key: k, Value: v}
}

func formatObjectForPrintR(sb *strings.Builder, obj object.Object, indent int, depth int) error {
	if depth > 10 {
		return fmt.Errorf("recursion limit exceeded")
	}
	// Unwrap Reference (e.g. from foreach by-ref)
	if ref, ok := obj.(*object.Reference); ok {
		obj = ref.Value.Value
	}

	spacing := strings.Repeat("    ", indent)

	switch o := obj.(type) {
	case *object.Integer:
		sb.WriteString(fmt.Sprintf("%d", o.Value))
	case *object.Float:
		sb.WriteString(fmt.Sprintf("%g", o.Value))
	case *object.String:
		sb.WriteString(o.Value)
	case *object.Boolean:
		if o.Value {
			sb.WriteString("1")
		}
	case *object.Null:
		// Output nothing for NULL
	case *object.Array:
		sb.WriteString("Array\n")
		sb.WriteString(spacing + "(\n")
		for i, el := range o.Data.Elements {
			sb.WriteString(spacing + "    [" + fmt.Sprintf("%d", i) + "] => ")
			err := formatObjectForPrintR(sb, el, indent+1, depth+1)
			if err != nil {
				return err
			}
			sb.WriteString("\n")
		}
		sb.WriteString(spacing + ")\n")
	case *object.Hash:
		sb.WriteString("Array\n") // PHP print_r shows 'Array' for associative arrays too
		sb.WriteString(spacing + "(\n")
		for _, key := range o.Data.Keys {
			pair := o.Data.Pairs[key]
			sb.WriteString(spacing + "    [" + pair.Key.ToPHPString() + "] => ")
			err := formatObjectForPrintR(sb, pair.Value, indent+1, depth+1)
			if err != nil {
				return err
			}
			sb.WriteString("\n")
		}
		sb.WriteString(spacing + ")\n")
	default:
		sb.WriteString(o.ToPHPString())
	}

	return nil
}

func copyFile(src, dst string) error {
	s, err := os.Open(src)
	if err != nil {
		return err
	}
	defer s.Close()

	d, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer d.Close()

	_, err = io.Copy(d, s)
	return err
}

func warning(out io.Writer, format string, a ...interface{}) {
	msg := fmt.Sprintf(format, a...)
	// PHP Warning format: Warning: message in ... (we simplify here)
	fmt.Fprintf(out, "<br /><b>Warning</b>: %s<br />\n", msg)
}

func exportObject(obj object.Object, indent string) string {
	// Unwrap Reference (e.g. from foreach by-ref)
	if ref, ok := obj.(*object.Reference); ok {
		obj = ref.Value.Value
	}
	switch o := obj.(type) {
	case *object.Null:
		return "NULL"
	case *object.Boolean:
		if o.Value {
			return "true"
		}
		return "false"
	case *object.Integer:
		return fmt.Sprintf("%d", o.Value)
	case *object.Float:
		return fmt.Sprintf("%v", o.Value)
	case *object.String:
		// Escape simple quotes and backslashes
		escaped := strings.ReplaceAll(o.Value, "\\", "\\\\")
		escaped = strings.ReplaceAll(escaped, "'", "\\'")
		return "'" + escaped + "'"
	case *object.Array:
		var out strings.Builder
		out.WriteString("array (\n")
		for i, el := range o.Data.Elements {
			out.WriteString(indent + "  " + fmt.Sprintf("%d", i) + " => " + exportObject(el, indent+"  ") + ",\n")
		}
		out.WriteString(indent + ")")
		return out.String()
	case *object.Hash:
		var out strings.Builder
		out.WriteString("array (\n")
		for _, pair := range o.Data.Pairs {
			out.WriteString(indent + "  " + exportObject(pair.Key, "") + " => " + exportObject(pair.Value, indent+"  ") + ",\n")
		}
		out.WriteString(indent + ")")
		return out.String()
	default:
		return "NULL"
	}
}

// formatPHPDate converts PHP date format to formatted string
func formatPHPDate(format string, t time.Time) string {
	var result strings.Builder

	for i := 0; i < len(format); i++ {
		switch format[i] {
		case 'Y': // 4-digit year
			result.WriteString(fmt.Sprintf("%04d", t.Year()))
		case 'y': // 2-digit year
			result.WriteString(fmt.Sprintf("%02d", t.Year()%100))
		case 'm': // Month 01-12
			result.WriteString(fmt.Sprintf("%02d", t.Month()))
		case 'n': // Month 1-12
			result.WriteString(fmt.Sprintf("%d", t.Month()))
		case 'd': // Day 01-31
			result.WriteString(fmt.Sprintf("%02d", t.Day()))
		case 'j': // Day 1-31
			result.WriteString(fmt.Sprintf("%d", t.Day()))
		case 'H': // Hour 00-23
			result.WriteString(fmt.Sprintf("%02d", t.Hour()))
		case 'h': // Hour 01-12
			h := t.Hour() % 12
			if h == 0 {
				h = 12
			}
			result.WriteString(fmt.Sprintf("%02d", h))
		case 'i': // Minutes 00-59
			result.WriteString(fmt.Sprintf("%02d", t.Minute()))
		case 's': // Seconds 00-59
			result.WriteString(fmt.Sprintf("%02d", t.Second()))
		case 'g': // Hour 1-12 (no leading zero)
			h := t.Hour() % 12
			if h == 0 {
				h = 12
			}
			result.WriteString(fmt.Sprintf("%d", h))
		case 'G': // Hour 0-23 (no leading zero)
			result.WriteString(fmt.Sprintf("%d", t.Hour()))
		case 'A': // AM/PM
			if t.Hour() < 12 {
				result.WriteString("AM")
			} else {
				result.WriteString("PM")
			}
		case 'a': // am/pm
			if t.Hour() < 12 {
				result.WriteString("am")
			} else {
				result.WriteString("pm")
			}
		case 'N': // ISO-8601 day of week (1=Monday, 7=Sunday)
			day := int(t.Weekday())
			if day == 0 {
				day = 7
			}
			result.WriteString(fmt.Sprintf("%d", day))
		case 'w': // Day of week (0=Sunday, 6=Saturday)
			result.WriteString(fmt.Sprintf("%d", int(t.Weekday())))
		case 'W': // ISO-8601 week number
			_, week := t.ISOWeek()
			result.WriteString(fmt.Sprintf("%02d", week))
		case 'z': // Day of year (0-365)
			result.WriteString(fmt.Sprintf("%d", t.YearDay()-1))
		case 'U': // Unix timestamp
			result.WriteString(fmt.Sprintf("%d", t.Unix()))
		case 'S': // English ordinal suffix (st, nd, rd, th)
			day := t.Day()
			switch {
			case day == 11 || day == 12 || day == 13:
				result.WriteString("th")
			case day%10 == 1:
				result.WriteString("st")
			case day%10 == 2:
				result.WriteString("nd")
			case day%10 == 3:
				result.WriteString("rd")
			default:
				result.WriteString("th")
			}
		case 't': // Number of days in month
			firstOfNextMonth := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			lastOfMonth := firstOfNextMonth.Add(-24 * time.Hour)
			result.WriteString(fmt.Sprintf("%d", lastOfMonth.Day()))
		case 'L': // Leap year (1 if leap, 0 otherwise)
			year := t.Year()
			if (year%4 == 0 && year%100 != 0) || year%400 == 0 {
				result.WriteString("1")
			} else {
				result.WriteString("0")
			}
		case 'e': // Timezone identifier
			result.WriteString(t.Location().String())
		case 'T': // Timezone abbreviation
			zone, _ := t.Zone()
			result.WriteString(zone)
		case 'O': // Timezone offset +0800
			_, offset := t.Zone()
			sign := "+"
			if offset < 0 {
				sign = "-"
				offset = -offset
			}
			result.WriteString(fmt.Sprintf("%s%02d%02d", sign, offset/3600, (offset%3600)/60))
		case 'P': // Timezone offset +08:00
			_, offset := t.Zone()
			sign := "+"
			if offset < 0 {
				sign = "-"
				offset = -offset
			}
			result.WriteString(fmt.Sprintf("%s%02d:%02d", sign, offset/3600, (offset%3600)/60))
		case 'c': // ISO 8601 date
			result.WriteString(t.Format("2006-01-02T15:04:05-07:00"))
		case 'r': // RFC 2822 date
			result.WriteString(t.Format("Mon, 02 Jan 2006 15:04:05 -0700"))
		case 'l': // Day name (Monday)
			result.WriteString(t.Weekday().String())
		case 'D': // Day name short (Mon)
			result.WriteString(t.Weekday().String()[:3])
		case 'F': // Month name (January)
			result.WriteString(t.Month().String())
		case 'M': // Month name short (Jan)
			result.WriteString(t.Month().String()[:3])
		case '\\': // Escape next character
			if i+1 < len(format) {
				i++
				result.WriteByte(format[i])
			}
		default:
			result.WriteByte(format[i])
		}
	}

	return result.String()
}

// RegisterStandardConstants registers basic PHP constants like E_ERROR, etc.
func RegisterStandardConstants(env *object.Environment) {
	// Error constants
	env.DefineConstant("E_ERROR", &object.Integer{Value: 1})
	env.DefineConstant("E_WARNING", &object.Integer{Value: 2})
	env.DefineConstant("E_PARSE", &object.Integer{Value: 4})
	env.DefineConstant("E_NOTICE", &object.Integer{Value: 8})
	env.DefineConstant("E_CORE_ERROR", &object.Integer{Value: 16})
	env.DefineConstant("E_CORE_WARNING", &object.Integer{Value: 32})
	env.DefineConstant("E_COMPILE_ERROR", &object.Integer{Value: 64})
	env.DefineConstant("E_COMPILE_WARNING", &object.Integer{Value: 128})
	env.DefineConstant("E_USER_ERROR", &object.Integer{Value: 256})
	env.DefineConstant("E_USER_WARNING", &object.Integer{Value: 512})
	env.DefineConstant("E_USER_NOTICE", &object.Integer{Value: 1024})
	env.DefineConstant("E_STRICT", &object.Integer{Value: 2048})
	env.DefineConstant("E_RECOVERABLE_ERROR", &object.Integer{Value: 4096})
	env.DefineConstant("E_DEPRECATED", &object.Integer{Value: 8192})
	env.DefineConstant("E_USER_DEPRECATED", &object.Integer{Value: 16384})
	env.DefineConstant("E_ALL", &object.Integer{Value: 32767})

	// Version constants
	env.DefineConstant("PHP_VERSION", &object.String{Value: config.PHPVersion})
	env.DefineConstant("PHP_VERSION_ID", &object.Integer{Value: 70433}) // For 7.4.33
	env.DefineConstant("PHP_OS", &object.String{Value: "Linux"})        // Fake for compatibility
	env.DefineConstant("PHP_EOL", &object.String{Value: "\n"})
	env.DefineConstant("PHP_SAPI", &object.String{Value: "cgi-fcgi"}) // Or "cli" depending on context, but cgi-fcgi is common for web

	// File constants
	env.DefineConstant("FILE_USE_INCLUDE_PATH", &object.Integer{Value: 1})
	env.DefineConstant("FILE_APPEND", &object.Integer{Value: 8})
	env.DefineConstant("LOCK_EX", &object.Integer{Value: 2})
	env.DefineConstant("LOCK_SH", &object.Integer{Value: 1})
	env.DefineConstant("LOCK_UN", &object.Integer{Value: 3})
	env.DefineConstant("LOCK_NB", &object.Integer{Value: 4})
	env.DefineConstant("DIRECTORY_SEPARATOR", &object.String{Value: string(os.PathSeparator)})
	env.DefineConstant("PATH_SEPARATOR", &object.String{Value: string(os.PathListSeparator)})

	// Standard I/O file handle constants (PHP resources)
	env.DefineConstant("STDIN", &object.FileResource{File: os.Stdin, Name: "php://stdin"})
	env.DefineConstant("STDOUT", &object.FileResource{File: os.Stdout, Name: "php://stdout"})
	env.DefineConstant("STDERR", &object.FileResource{File: os.Stderr, Name: "php://stderr"})

	// String constants
	env.DefineConstant("STR_PAD_LEFT", &object.Integer{Value: 0})
	env.DefineConstant("STR_PAD_RIGHT", &object.Integer{Value: 1})
	env.DefineConstant("STR_PAD_BOTH", &object.Integer{Value: 2})

	// Pathinfo constants
	env.DefineConstant("PATHINFO_DIRNAME", &object.Integer{Value: 1})
	env.DefineConstant("PATHINFO_BASENAME", &object.Integer{Value: 2})
	env.DefineConstant("PATHINFO_EXTENSION", &object.Integer{Value: 4})
	env.DefineConstant("PATHINFO_FILENAME", &object.Integer{Value: 8})

	// MySQLi constants
	env.DefineConstant("MYSQLI_USE_RESULT", &object.Integer{Value: 0})
	env.DefineConstant("MYSQLI_STORE_RESULT", &object.Integer{Value: 1})
	env.DefineConstant("MYSQLI_ASSOC", &object.Integer{Value: 1})
	env.DefineConstant("MYSQLI_NUM", &object.Integer{Value: 2})
	env.DefineConstant("MYSQLI_BOTH", &object.Integer{Value: 3})

	// Filter input constants (for filter_input, filter_var, etc.)
	env.DefineConstant("INPUT_GET", &object.Integer{Value: 0})
	env.DefineConstant("INPUT_POST", &object.Integer{Value: 1})
	env.DefineConstant("INPUT_COOKIE", &object.Integer{Value: 2})
	env.DefineConstant("INPUT_ENV", &object.Integer{Value: 4})
	env.DefineConstant("INPUT_SERVER", &object.Integer{Value: 5})
	env.DefineConstant("INPUT_SESSION", &object.Integer{Value: 6})
	env.DefineConstant("INPUT_REQUEST", &object.Integer{Value: 99})

	// OpenSSL constants
	env.DefineConstant("OPENSSL_RAW_DATA", &object.Integer{Value: 1})
	env.DefineConstant("OPENSSL_ZERO_PADDING", &object.Integer{Value: 2})
	env.DefineConstant("OPENSSL_DONT_ZERO_PAD_KEY", &object.Integer{Value: 4})

	// MySQLi report constants
	env.DefineConstant("MYSQLI_REPORT_OFF", &object.Integer{Value: 0})
	env.DefineConstant("MYSQLI_REPORT_ERROR", &object.Integer{Value: 1})
	env.DefineConstant("MYSQLI_REPORT_STRICT", &object.Integer{Value: 2})
	env.DefineConstant("MYSQLI_REPORT_ALL", &object.Integer{Value: 255})

	// HTML entity constants (PHP 7)
	env.DefineConstant("ENT_COMPAT", &object.Integer{Value: 2})
	env.DefineConstant("ENT_QUOTES", &object.Integer{Value: 3})
	env.DefineConstant("ENT_NOQUOTES", &object.Integer{Value: 0})
	env.DefineConstant("ENT_HTML401", &object.Integer{Value: 0})
	env.DefineConstant("ENT_XML1", &object.Integer{Value: 16})
	env.DefineConstant("ENT_XHTML", &object.Integer{Value: 32})
	env.DefineConstant("ENT_HTML5", &object.Integer{Value: 48})
	env.DefineConstant("ENT_SUBSTITUTE", &object.Integer{Value: 8})
	env.DefineConstant("ENT_DISALLOWED", &object.Integer{Value: 128})
	env.DefineConstant("HTML_SPECIALCHARS", &object.Integer{Value: 0})
	env.DefineConstant("HTML_ENTITIES", &object.Integer{Value: 1})

	// Sort constants (PHP 7)
	env.DefineConstant("SORT_REGULAR", &object.Integer{Value: 0})
	env.DefineConstant("SORT_NUMERIC", &object.Integer{Value: 1})
	env.DefineConstant("SORT_STRING", &object.Integer{Value: 2})
	env.DefineConstant("SORT_LOCALE_STRING", &object.Integer{Value: 5})
	env.DefineConstant("SORT_NATURAL", &object.Integer{Value: 6})
	env.DefineConstant("SORT_FLAG_CASE", &object.Integer{Value: 8})
	env.DefineConstant("SORT_ASC", &object.Integer{Value: 4})
	env.DefineConstant("SORT_DESC", &object.Integer{Value: 3})

	// JSON constants (PHP 7)
	env.DefineConstant("JSON_HEX_TAG", &object.Integer{Value: 1})
	env.DefineConstant("JSON_HEX_AMP", &object.Integer{Value: 2})
	env.DefineConstant("JSON_HEX_APOS", &object.Integer{Value: 4})
	env.DefineConstant("JSON_HEX_QUOT", &object.Integer{Value: 8})
	env.DefineConstant("JSON_FORCE_OBJECT", &object.Integer{Value: 16})
	env.DefineConstant("JSON_NUMERIC_CHECK", &object.Integer{Value: 32})
	env.DefineConstant("JSON_UNESCAPED_SLASHES", &object.Integer{Value: 64})
	env.DefineConstant("JSON_PRETTY_PRINT", &object.Integer{Value: 128})
	env.DefineConstant("JSON_UNESCAPED_UNICODE", &object.Integer{Value: 256})
	env.DefineConstant("JSON_PARTIAL_OUTPUT_ON_ERROR", &object.Integer{Value: 512})
	env.DefineConstant("JSON_BIGINT_AS_STRING", &object.Integer{Value: 2})
	env.DefineConstant("JSON_THROW_ON_ERROR", &object.Integer{Value: 4194304}) // PHP 7.3+
	env.DefineConstant("JSON_ERROR_NONE", &object.Integer{Value: 0})

	// Password hashing constants (PHP 7)
	env.DefineConstant("PASSWORD_DEFAULT", &object.Integer{Value: 1})
	env.DefineConstant("PASSWORD_BCRYPT", &object.Integer{Value: 1})
	env.DefineConstant("PASSWORD_BCRYPT_DEFAULT_COST", &object.Integer{Value: 10})

	// PHP integer limits (PHP 7)
	env.DefineConstant("PHP_INT_MAX", &object.Integer{Value: 9223372036854775807})
	env.DefineConstant("PHP_INT_MIN", &object.Integer{Value: -9223372036854775808})
	env.DefineConstant("PHP_INT_SIZE", &object.Integer{Value: 8})
	env.DefineConstant("PHP_FLOAT_MAX", &object.Float{Value: 1.7976931348623158e+308})
	env.DefineConstant("PHP_FLOAT_MIN", &object.Float{Value: 2.2250738585072014e-308})
	env.DefineConstant("PHP_FLOAT_EPSILON", &object.Float{Value: 2.2204460492503131e-16})
	env.DefineConstant("PHP_FLOAT_DIG", &object.Integer{Value: 15})
	env.DefineConstant("PHP_MAXPATHLEN", &object.Integer{Value: 4096})
	env.DefineConstant("PHP_MAJOR_VERSION", &object.Integer{Value: 7})
	env.DefineConstant("PHP_MINOR_VERSION", &object.Integer{Value: 4})
	env.DefineConstant("PHP_RELEASE_VERSION", &object.Integer{Value: 33})
	env.DefineConstant("PHP_EXTRA_VERSION", &object.String{Value: ""})
	env.DefineConstant("PHP_PREFIX", &object.String{Value: "/usr/local"})
	env.DefineConstant("PHP_BINDIR", &object.String{Value: "/usr/local/bin"})
	env.DefineConstant("PHP_LIBDIR", &object.String{Value: "/usr/local/lib"})
	env.DefineConstant("PHP_DATADIR", &object.String{Value: "/usr/local/share"})
	env.DefineConstant("PHP_EXTENSION_DIR", &object.String{Value: ""})
	env.DefineConstant("PHP_WINDOWS_EVENT_CTRL_C", &object.Integer{Value: 0})
	env.DefineConstant("PHP_WINDOWS_EVENT_CTRL_BREAK", &object.Integer{Value: 1})
	env.DefineConstant("PHP_OS_FAMILY", &object.String{Value: "Linux"})

	// Regex constants (PREG_*)
	env.DefineConstant("PREG_PATTERN_ORDER", &object.Integer{Value: 1})
	env.DefineConstant("PREG_SET_ORDER", &object.Integer{Value: 2})
	env.DefineConstant("PREG_OFFSET_CAPTURE", &object.Integer{Value: 256})
	env.DefineConstant("PREG_UNMATCHED_AS_NULL", &object.Integer{Value: 512})
	env.DefineConstant("PREG_SPLIT_NO_EMPTY", &object.Integer{Value: 1})
	env.DefineConstant("PREG_SPLIT_DELIM_CAPTURE", &object.Integer{Value: 2})
	env.DefineConstant("PREG_SPLIT_OFFSET_CAPTURE", &object.Integer{Value: 256})
	env.DefineConstant("PREG_NO_ERROR", &object.Integer{Value: 0})
	env.DefineConstant("PREG_JIT_STACKLIMIT_ERROR", &object.Integer{Value: 6})
	env.DefineConstant("PCRE_VERSION", &object.String{Value: "8.45 2021-06-15"})
	env.DefineConstant("PREG_BACKTRACK_LIMIT_ERROR", &object.Integer{Value: 2})
	env.DefineConstant("PREG_RECURSION_LIMIT_ERROR", &object.Integer{Value: 3})
	env.DefineConstant("PREG_BAD_UTF8_ERROR", &object.Integer{Value: 4})
	env.DefineConstant("PREG_BAD_UTF8_OFFSET_ERROR", &object.Integer{Value: 5})
	env.DefineConstant("PREG_INTERNAL_ERROR", &object.Integer{Value: 1})

	// Array filter constants (PHP 7)
	env.DefineConstant("ARRAY_FILTER_USE_BOTH", &object.Integer{Value: 1})
	env.DefineConstant("ARRAY_FILTER_USE_KEY", &object.Integer{Value: 2})

	// MB case constants
	env.DefineConstant("MB_CASE_UPPER", &object.Integer{Value: 0})
	env.DefineConstant("MB_CASE_LOWER", &object.Integer{Value: 1})
	env.DefineConstant("MB_CASE_TITLE", &object.Integer{Value: 2})

	// Case constants for array_change_key_case
	env.DefineConstant("CASE_LOWER", &object.Integer{Value: 0})
	env.DefineConstant("CASE_UPPER", &object.Integer{Value: 1})

	// Seek constants
	env.DefineConstant("SEEK_SET", &object.Integer{Value: 0})
	env.DefineConstant("SEEK_CUR", &object.Integer{Value: 1})
	env.DefineConstant("SEEK_END", &object.Integer{Value: 2})

	// Misc constants
	env.DefineConstant("LOG_EMERG", &object.Integer{Value: 0})
	env.DefineConstant("LOG_ALERT", &object.Integer{Value: 1})
	env.DefineConstant("LOG_CRIT", &object.Integer{Value: 2})
	env.DefineConstant("LOG_ERR", &object.Integer{Value: 3})
	env.DefineConstant("LOG_WARNING", &object.Integer{Value: 4})
	env.DefineConstant("LOG_NOTICE", &object.Integer{Value: 5})
	env.DefineConstant("LOG_INFO", &object.Integer{Value: 6})
	env.DefineConstant("LOG_DEBUG", &object.Integer{Value: 7})

	env.DefineConstant("CRYPT_BLOWFISH", &object.Integer{Value: 1})
	env.DefineConstant("CRYPT_MD5", &object.Integer{Value: 1})
	env.DefineConstant("CRYPT_SHA256", &object.Integer{Value: 1})
	env.DefineConstant("CRYPT_SHA512", &object.Integer{Value: 1})

	env.DefineConstant("EXTR_OVERWRITE", &object.Integer{Value: 0})
	env.DefineConstant("EXTR_SKIP", &object.Integer{Value: 1})
	env.DefineConstant("EXTR_PREFIX_SAME", &object.Integer{Value: 2})
	env.DefineConstant("EXTR_PREFIX_ALL", &object.Integer{Value: 3})

	env.DefineConstant("COUNT_NORMAL", &object.Integer{Value: 0})
	env.DefineConstant("COUNT_RECURSIVE", &object.Integer{Value: 1})

	env.DefineConstant("CHAR_MAX", &object.Integer{Value: 127})
	env.DefineConstant("LC_ALL", &object.Integer{Value: 6})
	env.DefineConstant("LC_CTYPE", &object.Integer{Value: 0})
	env.DefineConstant("LC_NUMERIC", &object.Integer{Value: 1})
	env.DefineConstant("LC_TIME", &object.Integer{Value: 2})
	env.DefineConstant("LC_COLLATE", &object.Integer{Value: 3})
	env.DefineConstant("LC_MONETARY", &object.Integer{Value: 4})
	env.DefineConstant("LC_MESSAGES", &object.Integer{Value: 5})

	// FNM/GLOB constants
	env.DefineConstant("FNM_NOESCAPE", &object.Integer{Value: 2})
	env.DefineConstant("FNM_PATHNAME", &object.Integer{Value: 1})
	env.DefineConstant("FNM_PERIOD", &object.Integer{Value: 4})
	env.DefineConstant("FNM_CASEFOLD", &object.Integer{Value: 16})
	env.DefineConstant("GLOB_BRACE", &object.Integer{Value: 1024})
	env.DefineConstant("GLOB_MARK", &object.Integer{Value: 1})
	env.DefineConstant("GLOB_NOSORT", &object.Integer{Value: 4})
	env.DefineConstant("GLOB_NOCHECK", &object.Integer{Value: 16})
	env.DefineConstant("GLOB_NOESCAPE", &object.Integer{Value: 64})
	env.DefineConstant("GLOB_ONLYDIR", &object.Integer{Value: 1073741824})

	// INI constants
	env.DefineConstant("PHP_INI_USER", &object.Integer{Value: 1})
	env.DefineConstant("PHP_INI_PERDIR", &object.Integer{Value: 2})
	env.DefineConstant("PHP_INI_SYSTEM", &object.Integer{Value: 4})
	env.DefineConstant("PHP_INI_ALL", &object.Integer{Value: 7})

	// TRUE/FALSE/NULL are typically handled by the parser, but define them as constants too
	env.DefineConstant("PHP_URL_SCHEME", &object.Integer{Value: 0})
	env.DefineConstant("PHP_URL_HOST", &object.Integer{Value: 1})
	env.DefineConstant("PHP_URL_PORT", &object.Integer{Value: 2})
	env.DefineConstant("PHP_URL_USER", &object.Integer{Value: 3})
	env.DefineConstant("PHP_URL_PASS", &object.Integer{Value: 4})
	env.DefineConstant("PHP_URL_PATH", &object.Integer{Value: 5})
	env.DefineConstant("PHP_URL_QUERY", &object.Integer{Value: 6})
	env.DefineConstant("PHP_URL_FRAGMENT", &object.Integer{Value: 7})

	// FILTER constants
	env.DefineConstant("FILTER_DEFAULT", &object.Integer{Value: 516})
	env.DefineConstant("FILTER_VALIDATE_INT", &object.Integer{Value: 257})
	env.DefineConstant("FILTER_VALIDATE_EMAIL", &object.Integer{Value: 274})
	env.DefineConstant("FILTER_VALIDATE_URL", &object.Integer{Value: 273})
	env.DefineConstant("FILTER_VALIDATE_IP", &object.Integer{Value: 275})
	env.DefineConstant("FILTER_VALIDATE_FLOAT", &object.Integer{Value: 259})
	env.DefineConstant("FILTER_VALIDATE_BOOLEAN", &object.Integer{Value: 258})
	env.DefineConstant("FILTER_SANITIZE_STRING", &object.Integer{Value: 513})
	env.DefineConstant("FILTER_SANITIZE_EMAIL", &object.Integer{Value: 517})
	env.DefineConstant("FILTER_SANITIZE_URL", &object.Integer{Value: 518})
	env.DefineConstant("FILTER_SANITIZE_NUMBER_INT", &object.Integer{Value: 519})
	env.DefineConstant("FILTER_SANITIZE_NUMBER_FLOAT", &object.Integer{Value: 520})
	env.DefineConstant("FILTER_SANITIZE_SPECIAL_CHARS", &object.Integer{Value: 515})
	env.DefineConstant("FILTER_SANITIZE_FULL_SPECIAL_CHARS", &object.Integer{Value: 522})
	env.DefineConstant("FILTER_SANITIZE_ENCODED", &object.Integer{Value: 514})
	env.DefineConstant("FILTER_CALLBACK", &object.Integer{Value: 1024})
	env.DefineConstant("FILTER_FLAG_NONE", &object.Integer{Value: 0})
	env.DefineConstant("FILTER_FLAG_STRIP_LOW", &object.Integer{Value: 4})
	env.DefineConstant("FILTER_FLAG_STRIP_HIGH", &object.Integer{Value: 8})
	env.DefineConstant("FILTER_FLAG_ALLOW_FRACTION", &object.Integer{Value: 4096})
	env.DefineConstant("FILTER_FLAG_ALLOW_THOUSAND", &object.Integer{Value: 8192})
	env.DefineConstant("FILTER_FLAG_ALLOW_SCIENTIFIC", &object.Integer{Value: 16384})
	env.DefineConstant("FILTER_FLAG_NO_ENCODE_QUOTES", &object.Integer{Value: 128})
	env.DefineConstant("FILTER_FLAG_ENCODE_LOW", &object.Integer{Value: 16})
	env.DefineConstant("FILTER_FLAG_ENCODE_HIGH", &object.Integer{Value: 32})
	env.DefineConstant("FILTER_FLAG_ENCODE_AMP", &object.Integer{Value: 64})

	// CURL constants
	env.DefineConstant("CURLOPT_URL", &object.Integer{Value: 10002})
	env.DefineConstant("CURLOPT_POST", &object.Integer{Value: 47})
	env.DefineConstant("CURLOPT_POSTFIELDS", &object.Integer{Value: 10015})
	env.DefineConstant("CURLOPT_CUSTOMREQUEST", &object.Integer{Value: 10036})
	env.DefineConstant("CURLOPT_RETURNTRANSFER", &object.Integer{Value: 19913})
	env.DefineConstant("CURLOPT_FOLLOWLOCATION", &object.Integer{Value: 52})
	env.DefineConstant("CURLOPT_TIMEOUT", &object.Integer{Value: 13})
	env.DefineConstant("CURLOPT_CONNECTTIMEOUT", &object.Integer{Value: 78})
	env.DefineConstant("CURLOPT_USERAGENT", &object.Integer{Value: 10018})
	env.DefineConstant("CURLOPT_HTTPHEADER", &object.Integer{Value: 10023})
	env.DefineConstant("CURLOPT_SSL_VERIFYPEER", &object.Integer{Value: 64})
	env.DefineConstant("CURLOPT_SSL_VERIFYHOST", &object.Integer{Value: 81})
	env.DefineConstant("CURLOPT_HEADER", &object.Integer{Value: 42})
	env.DefineConstant("CURLOPT_NOBODY", &object.Integer{Value: 44})
	env.DefineConstant("CURLOPT_ENCODING", &object.Integer{Value: 10102})
	env.DefineConstant("CURLOPT_MAXREDIRS", &object.Integer{Value: 68})
	env.DefineConstant("CURLOPT_HTTPGET", &object.Integer{Value: 80})
	env.DefineConstant("CURLOPT_SSLVERSION", &object.Integer{Value: 32})
	env.DefineConstant("CURLOPT_CAINFO", &object.Integer{Value: 10065})
	env.DefineConstant("CURLOPT_HEADERFUNCTION", &object.Integer{Value: 20079})
	env.DefineConstant("CURLOPT_WRITEFUNCTION", &object.Integer{Value: 20011})
	env.DefineConstant("CURLOPT_VERBOSE", &object.Integer{Value: 41})
	env.DefineConstant("CURLOPT_HTTP_VERSION", &object.Integer{Value: 84})
	env.DefineConstant("CURLINFO_HTTP_CODE", &object.Integer{Value: 0x200002})
	env.DefineConstant("CURLINFO_RESPONSE_CODE", &object.Integer{Value: 0x200002})
	env.DefineConstant("CURLINFO_EFFECTIVE_URL", &object.Integer{Value: 0x100001})
	env.DefineConstant("CURL_HTTP_VERSION_1_0", &object.Integer{Value: 1})
	env.DefineConstant("CURL_HTTP_VERSION_1_1", &object.Integer{Value: 2})
	env.DefineConstant("CURL_HTTP_VERSION_2_0", &object.Integer{Value: 3})
	env.DefineConstant("CURLE_OK", &object.Integer{Value: 0})
	env.DefineConstant("CURLOPT_REFERER", &object.Integer{Value: 10016})
	env.DefineConstant("CURLOPT_COOKIE", &object.Integer{Value: 10022})
	env.DefineConstant("CURLOPT_COOKIEFILE", &object.Integer{Value: 10031})
	env.DefineConstant("CURLOPT_COOKIEJAR", &object.Integer{Value: 10082})
	env.DefineConstant("CURLOPT_SAFE_UPLOAD", &object.Integer{Value: 119})
	env.DefineConstant("CURLOPT_PROTOCOLS", &object.Integer{Value: 181})
	env.DefineConstant("CURLOPT_REDIR_PROTOCOLS", &object.Integer{Value: 182})
	env.DefineConstant("CURLPROTO_HTTPS", &object.Integer{Value: 2})
	env.DefineConstant("CURLPROTO_HTTP", &object.Integer{Value: 1})
	env.DefineConstant("CURLPROTO_FTP", &object.Integer{Value: 4})
	env.DefineConstant("CURLPROTO_FTPS", &object.Integer{Value: 8})
	env.DefineConstant("CURL_VERSION_SSL", &object.Integer{Value: 4})
	env.DefineConstant("CURL_VERSION_LIBZ", &object.Integer{Value: 8})
	env.DefineConstant("CURL_VERSION_IPV6", &object.Integer{Value: 1})
	env.DefineConstant("CURLOPT_TIMEOUT_MS", &object.Integer{Value: 155})
	env.DefineConstant("CURLOPT_CONNECTTIMEOUT_MS", &object.Integer{Value: 156})
	env.DefineConstant("CURLOPT_BUFFERSIZE", &object.Integer{Value: 98})
	env.DefineConstant("CURLOPT_CAPATH", &object.Integer{Value: 10097})
	env.DefineConstant("CURLM_CALL_MULTI_PERFORM", &object.Integer{Value: -1})
	env.DefineConstant("CURLM_OK", &object.Integer{Value: 0})

	// FILEINFO constants
	env.DefineConstant("FILEINFO_MIME_TYPE", &object.Integer{Value: 16})
	env.DefineConstant("FILEINFO_MIME_ENCODING", &object.Integer{Value: 1024})
	env.DefineConstant("FILEINFO_MIME", &object.Integer{Value: 1040})
	env.DefineConstant("FILEINFO_NONE", &object.Integer{Value: 0})

	// GD image type constants
	env.DefineConstant("IMG_GIF", &object.Integer{Value: 1})
	env.DefineConstant("IMG_JPG", &object.Integer{Value: 2})
	env.DefineConstant("IMG_JPEG", &object.Integer{Value: 2})
	env.DefineConstant("IMG_PNG", &object.Integer{Value: 4})
	env.DefineConstant("IMG_WBMP", &object.Integer{Value: 8})
	env.DefineConstant("IMG_XPM", &object.Integer{Value: 16})
	env.DefineConstant("IMG_WEBP", &object.Integer{Value: 32})
	env.DefineConstant("IMG_BMP", &object.Integer{Value: 64})
	env.DefineConstant("IMAGETYPE_GIF", &object.Integer{Value: 1})
	env.DefineConstant("IMAGETYPE_JPEG", &object.Integer{Value: 2})
	env.DefineConstant("IMAGETYPE_PNG", &object.Integer{Value: 3})
	env.DefineConstant("IMAGETYPE_BMP", &object.Integer{Value: 6})
	env.DefineConstant("IMAGETYPE_WEBP", &object.Integer{Value: 18})
	env.DefineConstant("IMAGETYPE_ICO", &object.Integer{Value: 17})
	// Stream constants
	env.DefineConstant("STREAM_CLIENT_CONNECT", &object.Integer{Value: 4})
	env.DefineConstant("STREAM_CLIENT_ASYNC_CONNECT", &object.Integer{Value: 2})
	env.DefineConstant("STREAM_CLIENT_PERSISTENT", &object.Integer{Value: 1})
	env.DefineConstant("STREAM_CRYPTO_METHOD_TLS_CLIENT", &object.Integer{Value: 57})
	env.DefineConstant("OPENSSL_TLSEXT_SERVER_NAME", &object.Integer{Value: 1})

	// Token constants (T_*) for token_get_all() / Blade compilation
	env.DefineConstant("T_INLINE_HTML", &object.Integer{Value: phpT_INLINE_HTML})
	env.DefineConstant("T_OPEN_TAG", &object.Integer{Value: phpT_OPEN_TAG})
	env.DefineConstant("T_OPEN_TAG_WITH_ECHO", &object.Integer{Value: phpT_OPEN_TAG_WITH_ECHO})
	env.DefineConstant("T_CLOSE_TAG", &object.Integer{Value: phpT_CLOSE_TAG})
	env.DefineConstant("T_ECHO", &object.Integer{Value: phpT_ECHO})
	env.DefineConstant("T_VARIABLE", &object.Integer{Value: phpT_VARIABLE})
	env.DefineConstant("T_STRING", &object.Integer{Value: phpT_STRING})
	env.DefineConstant("T_LNUMBER", &object.Integer{Value: phpT_LNUMBER})
	env.DefineConstant("T_DNUMBER", &object.Integer{Value: phpT_DNUMBER})
	env.DefineConstant("T_CONSTANT_ENCAPSED_STRING", &object.Integer{Value: phpT_CONSTANT_STRING})
	env.DefineConstant("T_ENCAPSED_AND_WHITESPACE", &object.Integer{Value: phpT_ENCAPSED_STRING})
	env.DefineConstant("T_WHITESPACE", &object.Integer{Value: phpT_WHITESPACE})
	env.DefineConstant("T_COMMENT", &object.Integer{Value: phpT_COMMENT})
	env.DefineConstant("T_DOC_COMMENT", &object.Integer{Value: phpT_DOC_COMMENT})
	env.DefineConstant("T_IF", &object.Integer{Value: phpT_IF})
	env.DefineConstant("T_ELSE", &object.Integer{Value: phpT_ELSE})
	env.DefineConstant("T_ELSEIF", &object.Integer{Value: phpT_ELSEIF})
	env.DefineConstant("T_WHILE", &object.Integer{Value: phpT_WHILE})
	env.DefineConstant("T_FOR", &object.Integer{Value: phpT_FOR})
	env.DefineConstant("T_FOREACH", &object.Integer{Value: phpT_FOREACH})
	env.DefineConstant("T_FUNCTION", &object.Integer{Value: phpT_FUNCTION})
	env.DefineConstant("T_RETURN", &object.Integer{Value: phpT_RETURN})
	env.DefineConstant("T_CLASS", &object.Integer{Value: phpT_CLASS})
	env.DefineConstant("T_NEW", &object.Integer{Value: phpT_NEW})
	env.DefineConstant("T_ISSET", &object.Integer{Value: phpT_ISSET})
	env.DefineConstant("T_UNSET", &object.Integer{Value: phpT_UNSET})
	env.DefineConstant("T_EMPTY", &object.Integer{Value: phpT_EMPTY})
	env.DefineConstant("T_LIST", &object.Integer{Value: phpT_LIST})
	env.DefineConstant("T_ARRAY", &object.Integer{Value: phpT_ARRAY})
	env.DefineConstant("T_AS", &object.Integer{Value: phpT_AS})
	env.DefineConstant("T_SWITCH", &object.Integer{Value: phpT_SWITCH})
	env.DefineConstant("T_CASE", &object.Integer{Value: phpT_CASE})
	env.DefineConstant("T_DEFAULT", &object.Integer{Value: phpT_DEFAULT})
	env.DefineConstant("T_BREAK", &object.Integer{Value: phpT_BREAK})
	env.DefineConstant("T_CONTINUE", &object.Integer{Value: phpT_CONTINUE})
	env.DefineConstant("T_NS_SEPARATOR", &object.Integer{Value: phpT_NS_SEPARATOR})
	env.DefineConstant("T_DOUBLE_ARROW", &object.Integer{Value: phpT_DOUBLE_ARROW})
	env.DefineConstant("T_OBJECT_OPERATOR", &object.Integer{Value: phpT_OBJECT_OPERATOR})
	env.DefineConstant("T_PAAMAYIM_NEKUDOTAYIM", &object.Integer{Value: phpT_DOUBLE_COLON})
	env.DefineConstant("T_DOUBLE_COLON", &object.Integer{Value: phpT_DOUBLE_COLON})
	env.DefineConstant("T_CURLY_OPEN", &object.Integer{Value: phpT_CURLY_OPEN})
	env.DefineConstant("T_STRING_VARNAME", &object.Integer{Value: phpT_STRING_VARNAME})
	env.DefineConstant("T_DOLLAR_OPEN_CURLY_BRACES", &object.Integer{Value: phpT_DOLLAR_OPEN_CURLY})
	env.DefineConstant("T_STATIC", &object.Integer{Value: phpT_STATIC})
	env.DefineConstant("T_ABSTRACT", &object.Integer{Value: phpT_ABSTRACT})
	env.DefineConstant("T_FINAL", &object.Integer{Value: phpT_FINAL})
	env.DefineConstant("T_PRIVATE", &object.Integer{Value: phpT_PRIVATE})
	env.DefineConstant("T_PROTECTED", &object.Integer{Value: phpT_PROTECTED})
	env.DefineConstant("T_PUBLIC", &object.Integer{Value: phpT_PUBLIC})
	env.DefineConstant("T_INTERFACE", &object.Integer{Value: phpT_INTERFACE})
	env.DefineConstant("T_EXTENDS", &object.Integer{Value: phpT_EXTENDS})
	env.DefineConstant("T_IMPLEMENTS", &object.Integer{Value: phpT_IMPLEMENTS})
	env.DefineConstant("T_NAMESPACE", &object.Integer{Value: phpT_NAMESPACE})
	env.DefineConstant("T_USE", &object.Integer{Value: phpT_USE})
	env.DefineConstant("T_CONST", &object.Integer{Value: phpT_CONST})
	env.DefineConstant("T_TRY", &object.Integer{Value: phpT_TRY})
	env.DefineConstant("T_CATCH", &object.Integer{Value: phpT_CATCH})
	env.DefineConstant("T_THROW", &object.Integer{Value: phpT_THROW})
	env.DefineConstant("T_DO", &object.Integer{Value: phpT_DO})
	env.DefineConstant("T_INSTANCEOF", &object.Integer{Value: phpT_INSTANCEOF})
	env.DefineConstant("T_YIELD", &object.Integer{Value: phpT_YIELD})
	env.DefineConstant("T_TRAIT", &object.Integer{Value: phpT_TRAIT})
	env.DefineConstant("T_FN", &object.Integer{Value: phpT_FN})
	env.DefineConstant("T_MATCH", &object.Integer{Value: phpT_MATCH})
	env.DefineConstant("T_ENUM", &object.Integer{Value: phpT_ENUM})
	env.DefineConstant("T_NAMED_ARGUMENT", &object.Integer{Value: phpT_NAMED_ARG})
	env.DefineConstant("T_BOOLEAN_AND", &object.Integer{Value: phpT_BOOLEAN_AND})
	env.DefineConstant("T_BOOLEAN_OR", &object.Integer{Value: phpT_BOOLEAN_OR})
	env.DefineConstant("T_IS_EQUAL", &object.Integer{Value: phpT_IS_EQUAL})
	env.DefineConstant("T_IS_NOT_EQUAL", &object.Integer{Value: phpT_IS_NOT_EQUAL})
	env.DefineConstant("T_IS_IDENTICAL", &object.Integer{Value: phpT_IS_IDENTICAL})
	env.DefineConstant("T_IS_NOT_IDENTICAL", &object.Integer{Value: phpT_IS_NOT_IDENTICAL})
	env.DefineConstant("T_IS_SMALLER_OR_EQUAL", &object.Integer{Value: phpT_IS_SMALLER_OR_EQUAL})
	env.DefineConstant("T_IS_GREATER_OR_EQUAL", &object.Integer{Value: phpT_IS_GREATER_OR_EQUAL})
	env.DefineConstant("T_PLUS_EQUAL", &object.Integer{Value: phpT_PLUS_EQUAL})
	env.DefineConstant("T_MINUS_EQUAL", &object.Integer{Value: phpT_MINUS_EQUAL})
	env.DefineConstant("T_MUL_EQUAL", &object.Integer{Value: phpT_MUL_EQUAL})
	env.DefineConstant("T_DIV_EQUAL", &object.Integer{Value: phpT_DIV_EQUAL})
	env.DefineConstant("T_CONCAT_EQUAL", &object.Integer{Value: phpT_CONCAT_EQUAL})
	env.DefineConstant("T_AND_EQUAL", &object.Integer{Value: phpT_AND_EQUAL})
	env.DefineConstant("T_OR_EQUAL", &object.Integer{Value: phpT_OR_EQUAL})
	env.DefineConstant("T_XOR_EQUAL", &object.Integer{Value: phpT_XOR_EQUAL})
	env.DefineConstant("T_ELLIPSIS", &object.Integer{Value: phpT_ELLIPSIS})
	env.DefineConstant("T_COALESCE", &object.Integer{Value: phpT_COALESCE})
	env.DefineConstant("T_SPACESHIP", &object.Integer{Value: phpT_SPACESHIP})
	env.DefineConstant("T_POW", &object.Integer{Value: phpT_POW})
	env.DefineConstant("T_SEMICOLON", &object.Integer{Value: phpT_SEMICOLON})
	env.DefineConstant("T_NULL", &object.Integer{Value: phpT_NULL})
	env.DefineConstant("T_TRUE", &object.Integer{Value: phpT_TRUE})
	env.DefineConstant("T_FALSE", &object.Integer{Value: phpT_FALSE})
}

func parseRelativeTime(s string, now time.Time) (time.Time, error) {
	originalStr := strings.TrimSpace(s)
	s = strings.ToLower(originalStr)
	if s == "now" {
		return now, nil
	}
	if s == "today" {
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), nil
	}
	if s == "yesterday" {
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -1), nil
	}
	if s == "tomorrow" {
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, 1), nil
	}

	// Simple +/- support (e.g., "+1 day", "-2 weeks", "3600 second")
	// Also handle without +/- prefix for plain numbers
	parts := strings.Fields(s)
	if len(parts) >= 2 {
		val, err := strconv.Atoi(parts[0])
		if err == nil {
			unit := parts[1]
			if strings.HasSuffix(unit, "s") {
				unit = unit[:len(unit)-1]
			}
			switch unit {
			case "day":
				return now.AddDate(0, 0, val), nil
			case "week":
				return now.AddDate(0, 0, val*7), nil
			case "month":
				return now.AddDate(0, val, 0), nil
			case "year":
				return now.AddDate(val, 0, 0), nil
			case "hour":
				return now.Add(time.Duration(val) * time.Hour), nil
			case "minute":
				return now.Add(time.Duration(val) * time.Minute), nil
			case "second":
				return now.Add(time.Duration(val) * time.Second), nil
			case "microsecond":
				return now.Add(time.Duration(val) * time.Microsecond), nil
			}
		}
	}

	// Handle "first day of", "last day of" modifiers
	if strings.HasPrefix(s, "first day of") || strings.HasPrefix(s, "last day of") {
		isFirst := strings.HasPrefix(s, "first day of")
		rest := strings.TrimSpace(s[len("first day of"):])
		if !isFirst {
			rest = strings.TrimSpace(s[len("last day of"):])
		}

		// Get the target month reference
		target := now
		switch {
		case rest == "this month" || rest == "":
			// stay as is
		case rest == "previous month" || rest == "last month":
			target = target.AddDate(0, -1, 0)
		case rest == "next month":
			target = target.AddDate(0, 1, 0)
		default:
			// Try parsing the rest as a relative time
			if t, err := parseRelativeTime(rest, now); err == nil {
				target = t
			}
		}

		if isFirst {
			return time.Date(target.Year(), target.Month(), 1, target.Hour(), target.Minute(), target.Second(), target.Nanosecond(), target.Location()), nil
		}
		// Last day of month
		firstOfNext := time.Date(target.Year(), target.Month()+1, 1, target.Hour(), target.Minute(), target.Second(), target.Nanosecond(), target.Location())
		return firstOfNext.AddDate(0, 0, -1), nil
	}
	// Try parsing common absolute date/time formats
	// Note: use the original (non-lowered) string for parsing since formats are case-sensitive
	// originalStr is preserved from the start of the function
	dateFormats := []string{
		"2006-01-02 15:04:05",             // YYYY-MM-DD HH:MM:SS
		"2006-01-02T15:04:05-07:00",       // ISO 8601
		"2006-01-02T15:04:05Z07:00",       // ISO 8601 with Z
		"2006-01-02T15:04:05",             // ISO 8601 without tz
		"2006-01-02",                      // YYYY-MM-DD
		"02/01/2006",                      // DD/MM/YYYY
		"01/02/2006",                      // MM/DD/YYYY
		"2 Jan 2006",                      // D Mon YYYY
		"02 Jan 2006",                     // DD Mon YYYY
		"2 January 2006",                  // D Month YYYY
		"Mon, 02 Jan 2006 15:04:05 -0700", // RFC 2822
	}
	for _, format := range dateFormats {
		if t, err := time.ParseInLocation(format, originalStr, now.Location()); err == nil {
			return t, nil
		}
	}

	return now, fmt.Errorf("unsupported format")
}

func phpSerialize(obj object.Object) string {
	// Unwrap Reference (e.g. from foreach by-ref)
	if ref, ok := obj.(*object.Reference); ok {
		obj = ref.Value.Value
	}
	switch val := obj.(type) {
	case *object.Null:
		return "N;"
	case *object.Boolean:
		if val.Value {
			return "b:1;"
		}
		return "b:0;"
	case *object.Integer:
		return fmt.Sprintf("i:%d;", val.Value)
	case *object.Float:
		return fmt.Sprintf("d:%v;", val.Value)
	case *object.String:
		return fmt.Sprintf("s:%d:\"%s\";", len(val.Value), val.Value)
	case *object.Array:
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("a:%d:{", len(val.Data.Elements)))
		for i, el := range val.Data.Elements {
			sb.WriteString(fmt.Sprintf("i:%d;", i))
			sb.WriteString(phpSerialize(el))
		}
		sb.WriteString("}")
		return sb.String()
	case *object.Hash:
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("a:%d:{", len(val.Data.Pairs)))
		for _, key := range val.Data.Keys {
			pair := val.Data.Pairs[key]
			sb.WriteString(phpSerialize(pair.Key))
			sb.WriteString(phpSerialize(pair.Value))
		}
		sb.WriteString("}")
		return sb.String()
	case *object.Instance:
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("O:%d:\"%s\":%d:{", len(val.Class.Name), val.Class.Name, len(val.Properties)))
		for k, v := range val.Properties {
			sb.WriteString(phpSerialize(&object.String{Value: k}))
			sb.WriteString(phpSerialize(v))
		}
		sb.WriteString("}")
		return sb.String()
	default:
		return "N;"
	}
}

type phpUnserializer struct {
	data string
	pos  int
}

func (u *phpUnserializer) unserialize(eval *Evaluator, env *object.Environment) object.Object {
	if u.pos >= len(u.data) {
		return object.NULL
	}
	typ := u.data[u.pos]
	u.pos++
	if u.pos < len(u.data) && u.data[u.pos] == ':' {
		u.pos++
	}

	switch typ {
	case 'N':
		if u.pos < len(u.data) && u.data[u.pos] == ';' {
			u.pos++
		}
		return object.NULL
	case 'b':
		val := u.readUntil(';')
		return nativeBoolToBooleanObject(val == "1")
	case 'i':
		val := u.readUntil(';')
		iv, _ := strconv.ParseInt(val, 10, 64)
		return &object.Integer{Value: iv}
	case 'd':
		val := u.readUntil(';')
		fv, _ := strconv.ParseFloat(val, 64)
		return &object.Float{Value: fv}
	case 's':
		lenStr := u.readUntil(':')
		l, _ := strconv.Atoi(lenStr)
		u.pos++ // skip "
		if u.pos+l > len(u.data) {
			return object.NULL
		}
		str := u.data[u.pos : u.pos+l]
		u.pos += l
		if u.pos+1 < len(u.data) && u.data[u.pos] == '"' && u.data[u.pos+1] == ';' {
			u.pos += 2
		} else if u.pos < len(u.data) && u.data[u.pos] == '"' {
			u.pos++
		}
		return &object.String{Value: str}
	case 'a':
		lenStr := u.readUntil(':')
		l, _ := strconv.Atoi(lenStr)
		u.pos++ // skip {
		hash := object.NewHash()
		for i := 0; i < l; i++ {
			k := u.unserialize(eval, env)
			v := u.unserialize(eval, env)
			if hk, ok := k.(object.Hashable); ok {
				hash.Data.Pairs[hk.HashKey()] = object.HashPair{Key: k, Value: v}
				hash.Data.Keys = append(hash.Data.Keys, hk.HashKey())
			}
		}
		if u.pos < len(u.data) && u.data[u.pos] == '}' {
			u.pos++
		}
		return hash
	case 'O':
		lenStr := u.readUntil(':')
		nameLen, _ := strconv.Atoi(lenStr)
		u.pos++ // skip "
		if u.pos+nameLen > len(u.data) {
			return object.NULL
		}
		className := u.data[u.pos : u.pos+nameLen]
		u.pos += nameLen
		u.pos += 2 // skip ":

		// Find mysqli class
		// mysqliClass := mysqli.NewMySQLiClass() // This line was commented out as it seems to be part of an incomplete thought.

		propLenStr := u.readUntil(':')
		propLen, _ := strconv.Atoi(propLenStr)
		u.pos++ // skip {

		lookupCls := string(className)
		if lookupCls != "" && lookupCls[0] != '\\' {
			lookupCls = "\\" + lookupCls
		}
		classObj, _ := eval.resolveClass(lookupCls, env, nil, os.Stdout)
		var inst *object.Instance
		if classObj != nil {
			inst = &object.Instance{
				Class:      classObj,
				Properties: make(map[string]object.Object),
				RefCount:   1,
			}
		}

		for i := 0; i < propLen; i++ {
			k := u.unserialize(eval, env)
			v := u.unserialize(eval, env)
			if inst != nil {
				if ks, ok := k.(*object.String); ok {
					inst.Properties[ks.Value] = v
				}
			}
		}
		if u.pos < len(u.data) && u.data[u.pos] == '}' {
			u.pos++
		}
		if inst != nil {
			return inst
		}
		return object.NULL
	default:
		return object.NULL
	}
}

func (u *phpUnserializer) readUntil(char byte) string {
	start := u.pos
	for u.pos < len(u.data) && u.data[u.pos] != char {
		u.pos++
	}
	res := u.data[start:u.pos]
	u.pos++ // skip char
	return res
}
func dumpObject(w io.Writer, obj object.Object, indent int) {
	// Unwrap Reference (e.g. from foreach by-ref) before type switch
	if ref, ok := obj.(*object.Reference); ok {
		obj = ref.Value.Value
	}
	indentStr := strings.Repeat("  ", indent)
	switch o := obj.(type) {
	case *object.Integer:
		fmt.Fprintf(w, "%sint(%d)\n", indentStr, o.Value)
	case *object.Float:
		fmt.Fprintf(w, "%sfloat(%g)\n", indentStr, o.Value)
	case *object.String:
		fmt.Fprintf(w, "%sstring(%d) \"%s\"\n", indentStr, len(o.Value), o.Value)
	case *object.Boolean:
		fmt.Fprintf(w, "%sbool(%t)\n", indentStr, o.Value)
	case *object.Null:
		fmt.Fprintf(w, "%sNULL\n", indentStr)
	case *object.Array:
		fmt.Fprintf(w, "%sarray(%d) {\n", indentStr, len(o.Data.Elements))
		for i, el := range o.Data.Elements {
			fmt.Fprintf(w, "%s  [%d]=>\n", indentStr, i)
			dumpObject(w, el, indent+1)
		}
		fmt.Fprintf(w, "%s}\n", indentStr)
	case *object.Hash:
		fmt.Fprintf(w, "%sarray(%d) {\n", indentStr, len(o.Data.Pairs))
		for _, key := range o.Data.Keys {
			pair := o.Data.Pairs[key]
			fmt.Fprintf(w, "%s  [\"%s\"]=>\n", indentStr, pair.Key.ToPHPString())
			dumpObject(w, pair.Value, indent+1)
		}
		fmt.Fprintf(w, "%s}\n", indentStr)
	case *object.Instance:
		fmt.Fprintf(w, "%sobject(%s)#%d (%d) {\n", indentStr, o.Class.Name, 0, len(o.Properties))
		for name, val := range o.Properties {
			fmt.Fprintf(w, "%s  [\"%s\"]=>\n", indentStr, name)
			dumpObject(w, val, indent+1)
		}
		fmt.Fprintf(w, "%s}\n", indentStr)
	default:
		fmt.Fprintf(w, "%s%s\n", indentStr, o.Inspect())
	}
}

// hexVal returns the numeric value of a hex digit, or -1 if not a hex digit.
func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// naturalCompare implements PHP's natural order string comparison.
// "img2" < "img10" (numeric substrings compared as numbers).
func naturalCompare(a, b string, caseInsensitive bool) int {
	if caseInsensitive {
		a = strings.ToLower(a)
		b = strings.ToLower(b)
	}
	ai, bi := 0, 0
	for ai < len(a) && bi < len(b) {
		ca, cb := a[ai], b[bi]
		// Both digits: compare numerically
		if ca >= '0' && ca <= '9' && cb >= '0' && cb <= '9' {
			// Skip leading zeros
			for ai < len(a) && a[ai] == '0' {
				ai++
			}
			for bi < len(b) && b[bi] == '0' {
				bi++
			}
			// Find end of digit sequences
			na, nb := ai, bi
			for na < len(a) && a[na] >= '0' && a[na] <= '9' {
				na++
			}
			for nb < len(b) && b[nb] >= '0' && b[nb] <= '9' {
				nb++
			}
			lenA, lenB := na-ai, nb-bi
			if lenA != lenB {
				if lenA < lenB {
					return -1
				}
				return 1
			}
			// Same length, compare digit by digit
			for k := 0; k < lenA; k++ {
				if a[ai+k] < b[bi+k] {
					return -1
				}
				if a[ai+k] > b[bi+k] {
					return 1
				}
			}
			ai = na
			bi = nb
			continue
		}
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
		ai++
		bi++
	}
	if ai < len(a) {
		return 1
	}
	if bi < len(b) {
		return -1
	}
	return 0
}

// phpSprintf handles PHP-specific format specifiers that Go doesn't support.
// It processes %b (binary), %1$s (argument swapping), and delegates the rest to fmt.Sprintf.
func phpSprintf(format string, args []interface{}) string {
	var result strings.Builder
	argIdx := 0

	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			result.WriteByte(format[i])
			continue
		}

		if i+1 >= len(format) {
			result.WriteByte('%')
			continue
		}

		// Check for %%
		if format[i+1] == '%' {
			result.WriteByte('%')
			i++
			continue
		}

		// Parse the format specifier
		specStart := i
		i++ // skip '%'

		// Check for argument swapping: %N$ (e.g., %1$s)
		swapIdx := -1
		if i < len(format) && format[i] >= '1' && format[i] <= '9' {
			numStart := i
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				i++
			}
			if i < len(format) && format[i] == '$' {
				n, _ := strconv.Atoi(format[numStart:i])
				swapIdx = n - 1 // 1-based to 0-based
				i++             // skip '$'
			} else {
				i = numStart // reset, not an argument swap
			}
		}

		// Skip flags: +, -, space, 0, '#', '
		for i < len(format) && (format[i] == '+' || format[i] == '-' || format[i] == ' ' || format[i] == '0' || format[i] == '#' || format[i] == '\'') {
			if format[i] == '\'' && i+1 < len(format) {
				i++ // skip padding char after '
			}
			i++
		}

		// Skip width
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			i++
		}

		// Skip precision
		if i < len(format) && format[i] == '.' {
			i++
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				i++
			}
		}

		if i >= len(format) {
			result.WriteString(format[specStart:])
			break
		}

		specType := format[i]
		fullSpec := format[specStart : i+1]

		// Determine which arg to use
		useIdx := argIdx
		if swapIdx >= 0 {
			useIdx = swapIdx
		} else {
			argIdx++
		}

		if useIdx >= len(args) {
			result.WriteString(fullSpec)
			continue
		}

		arg := args[useIdx]

		switch specType {
		case 'b': // Binary - PHP specific
			var val int64
			switch v := arg.(type) {
			case int64:
				val = v
			case float64:
				val = int64(v)
			case string:
				val, _ = strconv.ParseInt(v, 10, 64)
			}
			result.WriteString(strconv.FormatInt(val, 2))
		case 'f', 'F', 'e', 'E', 'g', 'G': // Float formats - ensure arg is float64
			var fval float64
			switch v := arg.(type) {
			case float64:
				fval = v
			case int64:
				fval = float64(v)
			case string:
				fval, _ = strconv.ParseFloat(v, 64)
			}
			goSpec := fullSpec
			if swapIdx >= 0 {
				goSpec = "%" + fullSpec[strings.Index(fullSpec, "$")+1:]
			}
			result.WriteString(fmt.Sprintf(goSpec, fval))
		default:
			// Remove argument swapping from the spec for Go's fmt.Sprintf
			goSpec := fullSpec
			if swapIdx >= 0 {
				// Rebuild without N$
				goSpec = "%" + fullSpec[strings.Index(fullSpec, "$")+1:]
			}
			// PHP type coercion for format specifiers.
			// Go's fmt produces unexpected output for mismatched types
			// (e.g. fmt.Sprintf("%s", int64(0)) => "%!s(int64=0)").
			// PHP auto-converts between types for all format specifiers.
			switch v := arg.(type) {
			case bool:
				if specType == 's' {
					if v {
						arg = "1"
					} else {
						arg = ""
					}
				} else {
					if v {
						arg = int64(1)
					} else {
						arg = int64(0)
					}
				}
			case nil:
				if specType == 's' {
					arg = ""
				} else {
					arg = int64(0)
				}
			case int64:
				if specType == 's' {
					arg = strconv.FormatInt(v, 10)
				}
			case float64:
				if specType == 's' {
					arg = strconv.FormatFloat(v, 'f', -1, 64)
				} else if specType == 'd' || specType == 'x' || specType == 'X' || specType == 'o' || specType == 'u' {
					arg = int64(v)
				}
			case string:
				if specType == 'd' || specType == 'x' || specType == 'X' || specType == 'o' || specType == 'u' {
					// PHP coerces strings to int for integer format specifiers
					parsed, _ := strconv.ParseInt(v, 10, 64)
					arg = parsed
				}
				// For %s, string is already the correct type — no conversion needed
			}
			result.WriteString(fmt.Sprintf(goSpec, arg))
		}
	}

	return result.String()
}

// phpStringCompare compares two strings and returns -1, 0, or 1.
func phpStringCompare(s1, s2 string) int64 {
	if s1 < s2 {
		return -1
	}
	if s1 > s2 {
		return 1
	}
	return 0
}

// getHashFunc returns a hash.Hash constructor function for the given algorithm name.
// Supported: md5, sha1, sha256, sha384, sha512. Defaults to md5 for unknown algos.
func getHashFunc(algo string) func() hash.Hash {
	switch algo {
	case "md5":
		return md5.New
	case "sha1":
		return sha1.New
	case "sha256":
		return sha256.New
	case "sha384":
		return sha512.New384
	case "sha512":
		return sha512.New
	default:
		return md5.New
	}
}

// phpMetaphone implements the Metaphone phonetic algorithm as used in PHP.
// It converts a word into its phonetic representation.
func phpMetaphone(word string, maxPhonemes int) string {
	if len(word) == 0 {
		return ""
	}

	// Convert to uppercase for processing
	word = strings.ToUpper(word)

	// Strip non-alpha characters
	var clean strings.Builder
	for _, c := range word {
		if c >= 'A' && c <= 'Z' {
			clean.WriteRune(c)
		}
	}
	word = clean.String()
	if len(word) == 0 {
		return ""
	}

	// Handle special initial letter combinations
	switch {
	case strings.HasPrefix(word, "AE"), strings.HasPrefix(word, "GN"),
		strings.HasPrefix(word, "KN"), strings.HasPrefix(word, "PN"),
		strings.HasPrefix(word, "WR"):
		word = word[1:]
	}

	if len(word) == 0 {
		return ""
	}

	isVowel := func(c byte) bool {
		return c == 'A' || c == 'E' || c == 'I' || c == 'O' || c == 'U'
	}

	var result strings.Builder
	lastChar := byte(0)

	for i := 0; i < len(word); i++ {
		if maxPhonemes > 0 && result.Len() >= maxPhonemes {
			break
		}

		c := word[i]

		// Skip duplicate adjacent letters except C
		if c == lastChar && c != 'C' {
			continue
		}

		switch c {
		case 'A', 'E', 'I', 'O', 'U':
			// Vowels only at beginning
			if i == 0 {
				result.WriteByte(c)
			}
		case 'B':
			// B is silent if after M at end of word
			if !(i == len(word)-1 && i > 0 && word[i-1] == 'M') {
				result.WriteByte('B')
			}
		case 'C':
			if i+1 < len(word) && word[i+1] == 'I' || (i+1 < len(word) && word[i+1] == 'E') || (i+1 < len(word) && word[i+1] == 'Y') {
				if i+2 < len(word) && word[i+1] == 'I' && word[i+2] == 'A' {
					result.WriteString("X")
				} else {
					result.WriteByte('S')
				}
			} else {
				result.WriteByte('K')
			}
		case 'D':
			if i+1 < len(word) && word[i+1] == 'G' &&
				i+2 < len(word) && (word[i+2] == 'I' || word[i+2] == 'E' || word[i+2] == 'Y') {
				result.WriteByte('J')
			} else {
				result.WriteByte('T')
			}
		case 'F':
			result.WriteByte('F')
		case 'G':
			silent := false
			if i+1 < len(word) && word[i+1] == 'H' && i+2 < len(word) && !isVowel(word[i+2]) {
				silent = true
			}
			if i > 0 && (i+1 == len(word) || (i+1 < len(word) && word[i+1] == 'N')) {
				silent = true
			}
			if !silent {
				if i+1 < len(word) && (word[i+1] == 'I' || word[i+1] == 'E' || word[i+1] == 'Y') {
					result.WriteByte('J')
				} else {
					result.WriteByte('K')
				}
			}
		case 'H':
			if i+1 < len(word) && isVowel(word[i+1]) {
				if i == 0 || !isVowel(word[i-1]) {
					result.WriteByte('H')
				}
			}
		case 'J':
			result.WriteByte('J')
		case 'K':
			if i == 0 || (i > 0 && word[i-1] != 'C') {
				result.WriteByte('K')
			}
		case 'L':
			result.WriteByte('L')
		case 'M':
			result.WriteByte('M')
		case 'N':
			result.WriteByte('N')
		case 'P':
			if i+1 < len(word) && word[i+1] == 'H' {
				result.WriteByte('F')
				i++ // skip H
			} else {
				result.WriteByte('P')
			}
		case 'Q':
			result.WriteByte('K')
		case 'R':
			result.WriteByte('R')
		case 'S':
			if i+1 < len(word) && word[i+1] == 'H' {
				result.WriteByte('X')
				i++ // skip H
			} else if i+2 < len(word) && word[i+1] == 'I' && (word[i+2] == 'O' || word[i+2] == 'A') {
				result.WriteByte('X')
			} else {
				result.WriteByte('S')
			}
		case 'T':
			if i+1 < len(word) && word[i+1] == 'H' {
				result.WriteByte('0') // θ sound
				i++
			} else if i+2 < len(word) && word[i+1] == 'I' && (word[i+2] == 'O' || word[i+2] == 'A') {
				result.WriteByte('X')
			} else {
				result.WriteByte('T')
			}
		case 'V':
			result.WriteByte('F')
		case 'W', 'Y':
			if i+1 < len(word) && isVowel(word[i+1]) {
				result.WriteByte(c)
			}
		case 'X':
			result.WriteString("KS")
		case 'Z':
			result.WriteByte('S')
		}

		lastChar = c
	}

	return result.String()
}

// phpDateFormatToGo converts a PHP date format string to a Go time.Format layout.
func phpDateFormatToGo(phpFmt string) string {
	// Map of PHP format chars to Go layout chars
	replacements := map[byte]string{
		'Y': "2006",                            // 4-digit year
		'y': "06",                              // 2-digit year
		'm': "01",                              // month 01-12
		'n': "1",                               // month 1-12
		'd': "02",                              // day 01-31
		'j': "2",                               // day 1-31
		'H': "15",                              // hour 00-23
		'h': "03",                              // hour 01-12
		'g': "3",                               // hour 1-12
		'i': "04",                              // minute 00-59
		's': "05",                              // second 00-59
		'A': "PM",                              // AM/PM
		'a': "pm",                              // am/pm
		'F': "January",                         // full month name
		'M': "Jan",                             // abbreviated month name
		'l': "Monday",                          // full weekday name
		'D': "Mon",                             // abbreviated weekday name
		'G': "15",                              // hour 0-23 (same as H in Go)
		'T': "MST",                             // timezone abbreviation
		'O': "-0700",                           // timezone offset +0700
		'P': "-07:00",                          // timezone offset +07:00
		'U': "",                                // Unix timestamp (special)
		'N': "",                                // ISO-8601 day of week (1=Monday)
		'w': "",                                // Day of week (0=Sunday)
		'S': "",                                // English ordinal suffix
		'W': "",                                // ISO-8601 week number
		'z': "",                                // Day of the year
		't': "",                                // Number of days in month
		'L': "",                                // Leap year
		'e': "MST",                             // Timezone identifier
		'c': "2006-01-02T15:04:05-07:00",       // ISO 8601
		'r': "Mon, 02 Jan 2006 15:04:05 -0700", // RFC 2822
	}

	var result strings.Builder
	for i := 0; i < len(phpFmt); i++ {
		c := phpFmt[i]
		if c == '\\' && i+1 < len(phpFmt) {
			// (cleaned comment)
			i++
			result.WriteByte(phpFmt[i])
		} else if goStr, ok := replacements[c]; ok {
			result.WriteString(goStr)
		} else {
			result.WriteByte(c)
		}
	}
	return result.String()
}

// extractNumber parses a signed integer from a string like "+3 days", "-1 month", "2 weeks".
func extractNumber(s string) int {
	re := regexp.MustCompile(`([+-]?\d+)`)
	m := re.FindString(s)
	if m == "" {
		if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "last") {
			return -1
		}
		return 1
	}
	n, _ := strconv.Atoi(m)
	return n
}
