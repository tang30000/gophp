package evaluator

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/dlclark/regexp2"
)

// optimizeAlternationWithEmpty converts alternation-with-empty patterns like
// (X|) or (|X) to optional groups (X)? to reduce catastrophic backtracking.
// (X|) and (|X) both mean "match X or match nothing" which is equivalent to (X)?.
// The NFA engine handles (X)? much more efficiently than (X|) with lazy quantifiers.
func optimizeAlternationWithEmpty(pattern string) string {
	var buf strings.Builder
	buf.Grow(len(pattern) + 16)
	i := 0
	for i < len(pattern) {
		if pattern[i] == '\\' && i+1 < len(pattern) {
			buf.WriteByte(pattern[i])
			buf.WriteByte(pattern[i+1])
			i += 2
			continue
		}
		if pattern[i] == '[' {
			buf.WriteByte(pattern[i])
			i++
			for i < len(pattern) {
				if pattern[i] == '\\' && i+1 < len(pattern) {
					buf.WriteByte(pattern[i])
					buf.WriteByte(pattern[i+1])
					i += 2
					continue
				}
				if pattern[i] == ']' {
					buf.WriteByte(pattern[i])
					i++
					break
				}
				buf.WriteByte(pattern[i])
				i++
			}
			continue
		}
		// Detect (| pattern (alternation with empty left branch)
		// Write the '(' but skip the '|', so (|X) becomes (X)?
		if pattern[i] == '(' && i+1 < len(pattern) && pattern[i+1] == '|' {
			buf.WriteByte('(')
			i += 2 // skip both '(' and '|'
			continue
		}
		// Detect |) pattern (alternation with empty right branch)
		if pattern[i] == '|' && i+1 < len(pattern) && pattern[i+1] == ')' {
			buf.WriteByte(')')
			buf.WriteByte('?')
			i += 2
			continue
		}
		buf.WriteByte(pattern[i])
		i++
	}
	return buf.String()
}

// regexMatchWithTimeout runs regexp2 match in a goroutine with a hard 5-second timeout.
// regexp2's built-in MatchTimeout doesn't reliably interrupt tight inner loops,
// so we use context-based cancellation as a safety net.
func regexMatchWithTimeout(re *regexp2.Regexp, runes []rune, offset int, pattern string) (*regexp2.Match, error) {
	type result struct {
		m   *regexp2.Match
		err error
	}
	ch := make(chan result, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go func() {
		var m *regexp2.Match
		var err error

		// PHP \G behavior with offset: \G anchors to the start of the search position.
		// regexp2's FindRunesMatchStartingAt allows the engine to search forward from offset,
		// so \G may match at positions AFTER offset, which is wrong.
		// Fix: when \G is in the pattern and offset > 0, match against runes[offset:]
		// so \G anchors correctly to position 0 of the slice (= offset in original).
		// Then adjust m.Index by adding offset back.
		hasGAnchor := strings.Contains(pattern, `\G`)
		if hasGAnchor && offset > 0 {
			if offset > len(runes) {
				offset = len(runes)
			}
			sliced := runes[offset:]
			m, err = re.FindRunesMatch(sliced)
			// NOTE: m.Index is relative to sliced, NOT the original runes.
			// g.String() works correctly since the internal _text buffer IS sliced.
			// Do NOT adjust m.Index here - it would cause g.String() to panic
			// because _text = sliced but m.Index would be out of sliced's bounds.
		} else if offset >= 0 {
			m, err = re.FindRunesMatchStartingAt(runes, offset)
		} else {
			m, err = re.FindRunesMatch(runes)
		}
		ch <- result{m, err}
	}()

	select {
	case res := <-ch:
		return res.m, res.err
	case <-ctx.Done():
		fmt.Fprintf(os.Stderr, "[PREG_MATCH] regex timed out after 5s, pattern: %s, subject_len: %d\n", pattern, len(runes))
		return nil, fmt.Errorf("regex match timed out after 5s")
	}
}
