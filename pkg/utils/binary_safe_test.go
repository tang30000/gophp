package utils

import (
	"bytes"
	"testing"
)

func TestUnescapeBinaryString(t *testing.T) {
	// Simulations of Adminer's LZW compressed data chunks which often use \xHH and mixed binary
	tests := []struct {
		name     string
		input    string
		expected []byte
	}{
		{
			name:     "Hex Escape",
			input:    "\\x41\\x42",
			expected: []byte{0x41, 0x42},
		},
		{
			name:     "Octal Escape",
			input:    "\\101\\102",
			expected: []byte{0x41, 0x42},
		},
		{
			name:     "Mixed Binary and Escapes",
			input:    "A\\x00\\xFF\\101",
			expected: []byte{'A', 0x00, 0xFF, 0x41},
		},
		{
			name: "Adminer-like Sequence",
			// Represents: \n (0x0A), \x01, Literal 'A', Octal \377 (0xFF)
			input:    "\\n\\x01A\\377",
			expected: []byte{0x0A, 0x01, 'A', 0xFF},
		},
		{
			name:     "Malformed Hex fallback",
			input:    "\\xZZ",                     // Not hex, should keep literal \
			expected: []byte{'\\', 'x', 'Z', 'Z'}, // Or whatever implementation does?
			// Current implementation: if not hex, appends 'x' or '0'..
			// UnescapeBinaryString:
			// case 'x': if hex parsing fails, it falls through?
			// No, it `switch s[i+1]`. `case 'x'`.
			// It checks `i+3 < len`. `ParseUint`.
			// If fail, it does NOTHING in the case, so it hits `res = append(res, s[i])` (the backslash)
			// Then Next Loop `i++`. `s[i]` is 'x'.
			// So yes, preserves `\xZZ`.
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := UnescapeBinaryString(tt.input)
			if !bytes.Equal(got, tt.expected) {
				t.Errorf("UnescapeBinaryString(%q) = %v, want %v", tt.input, got, tt.expected)
			}
		})
	}
}
