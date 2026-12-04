package utils

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// @PROTECTED: BINARY_SAFE_LOGIC
// rigorous binary handling logic. DO NOT MODIFY without explicit authorization.

// encodeRuneToBytes writes a rune as UTF-8 into buf and returns the number of bytes written
func encodeRuneToBytes(buf []byte, r rune) int {
	return utf8.EncodeRune(buf, r)
}

// IsHexDigit checks if a byte is a valid hex digit (0-9, a-f, A-F)
func IsHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// ParseHexByte parses a hex string (1 or 2 chars) into a byte.
// Returns the byte and true if successful, false otherwise.
func ParseHexByte(s string) (byte, bool) {
	if len(s) == 0 || len(s) > 2 {
		return 0, false
	}
	val, err := strconv.ParseUint(s, 16, 8)
	if err != nil {
		return 0, false
	}
	return byte(val), true
}

// IsOctalDigit checks if a byte is a valid octal digit (0-7)
func IsOctalDigit(c byte) bool {
	return c >= '0' && c <= '7'
}

// ParseOctalByte parses an octal string (1 to 3 chars) into a byte.
// Returns the byte and true if successful, false otherwise.
func ParseOctalByte(s string) (byte, bool) {
	if len(s) == 0 || len(s) > 3 {
		return 0, false
	}
	val, err := strconv.ParseUint(s, 8, 16)
	if err != nil {
		return 0, false
	}
	return byte(val), true
}

// IsLetterByte checks if a byte is a valid variable name character.
// Strictly restricted to ASCII for binary safety.
// Exported for use in Evaluator callback if needed.
func IsLetterByte(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

// InterpolateString handles variable interpolation and escape sequences in double-quoted strings.
// It treats input strict as []byte to preserve binary data (e.g. \x00, \xFF).
// varParser is a callback to parse and retrieve variable values starting at 'index'.
// It returns the resolved string value, the number of bytes consumed (length of variable expression), and true if found.
// If valid variable syntax is found but variable is undefined, varParser may return empty string and true (if PHP behavior) or false to preserve literal.
func InterpolateString(input string, varParser func([]byte, int) (string, int, bool)) string {
	var result strings.Builder
	data := []byte(input) // Treat as raw bytes

	for i := 0; i < len(data); {
		ch := data[i]

		if ch == '\\' {
			if i+1 >= len(data) { // Trailing backslash
				result.WriteByte('\\')
				i++
				continue
			}
			next := data[i+1]
			switch next {
			case 'n':
				result.WriteByte('\n')
				i += 2
			case 'r':
				result.WriteByte('\r')
				i += 2
			case 't':
				result.WriteByte('\t')
				i += 2
			case 'v':
				result.WriteByte('\v')
				i += 2
			case 'f':
				result.WriteByte('\f')
				i += 2
			case 'e':
				result.WriteByte(0x1B) // ESC
				i += 2
			case '$':
				result.WriteByte('$')
				i += 2
			case '{':
				result.WriteByte('{')
				i += 2
			case '\\':
				result.WriteByte('\\')
				i += 2
			case '"':
				result.WriteByte('"')
				i += 2
			case 'x', 'X':
				// Hex escape: \xNN
				j := i + 2
				for j < len(data) && j < i+4 && IsHexDigit(data[j]) {
					j++
				}
				if j > i+2 {
					hexStr := string(data[i+2 : j])
					if val, ok := ParseHexByte(hexStr); ok {
						result.WriteByte(val)
						i = j
					} else { // Should not happen given IsHexDigit check
						result.WriteByte('\\')
						result.WriteByte(next)
						i += 2
					}
				} else { // No hex digits
					result.WriteByte('\\')
					result.WriteByte(next)
					i += 2
				}
			case 'u':
				// PHP 7+ Unicode escape: \u{XXXX}
				if i+2 < len(data) && data[i+2] == '{' {
					j := i + 3
					for j < len(data) && IsHexDigit(data[j]) {
						j++
					}
					if j > i+3 && j < len(data) && data[j] == '}' {
						hexStr := string(data[i+3 : j])
						codePoint, err := strconv.ParseInt(hexStr, 16, 32)
						if err == nil && codePoint >= 0 && codePoint <= 0x10FFFF {
							// Write as UTF-8
							var buf [4]byte
							n := encodeRuneToBytes(buf[:], rune(codePoint))
							result.Write(buf[:n])
							i = j + 1 // skip past '}'
						} else {
							result.WriteByte('\\')
							result.WriteByte(next)
							i += 2
						}
					} else {
						result.WriteByte('\\')
						result.WriteByte(next)
						i += 2
					}
				} else {
					result.WriteByte('\\')
					result.WriteByte(next)
					i += 2
				}
			default:
				// Octal escape: \0 - \777
				if IsOctalDigit(next) {
					j := i + 1
					for j < len(data) && j < i+4 && IsOctalDigit(data[j]) {
						j++
					}
					octalStr := string(data[i+1 : j])
					if val, ok := ParseOctalByte(octalStr); ok {
						result.WriteByte(val)
						i = j
					} else {
						result.WriteByte('\\')
						result.WriteByte(next)
						i += 2
					}
				} else { // Not an escape sequence
					result.WriteByte('\\')
					result.WriteByte(next)
					i += 2
				}
			}
		} else if ch == '$' {
			// Variable interpolation via callback
			val, consumed, found := varParser(data, i)
			if found {
				result.WriteString(val)
				i += consumed
			} else {
				result.WriteByte('$')
				i++
			}
		} else if ch == '{' {
			// Check for {$var} via callback
			val, consumed, found := varParser(data, i)
			if found {
				result.WriteString(val)
				i += consumed
			} else {
				result.WriteByte('{')
				i++
			}
		} else {
			result.WriteByte(ch)
			i++
		}
	}
	return result.String()
}

// UnescapeBinaryString handles hex (\xHH) and octal (\OOO) sequences correctly.
func UnescapeBinaryString(s string) []byte {
	res := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'x': // Hexadecimal: \xHH
				if i+3 < len(s) {
					hex := s[i+2 : i+4]
					if val, err := strconv.ParseUint(hex, 16, 8); err == nil {
						res = append(res, byte(val))
						i += 3
						continue
					}
				}
			case '0', '1', '2', '3', '4', '5', '6', '7': // Octal: \OOO
				// The user's snippet uses 'end < i+5' (allows 3 digits max: i+2, i+3, i+4).
				// i+1 is digit. i+2 is start of loop.
				end := i + 2
				for end < i+5 && end < len(s) && s[end] >= '0' && s[end] <= '7' {
					end++
				}
				octal := s[i+1 : end]
				if val, err := strconv.ParseUint(octal, 8, 8); err == nil {
					res = append(res, byte(val))
					i = end - 1
					continue
				}
			case 'n':
				res = append(res, '\n')
				i++
				continue
			case 'r':
				res = append(res, '\r')
				i++
				continue
			case 't':
				res = append(res, '\t')
				i++
				continue
			case '\\':
				res = append(res, '\\')
				i++
				continue
			case '"':
				res = append(res, '"')
				i++
				continue
			case '$': // Also escape $?
				res = append(res, '$')
				i++
				continue
			}
		}
		res = append(res, s[i])
	}
	return res
}
