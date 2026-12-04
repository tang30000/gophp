package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/dlclark/regexp2"
)

// branchResetInfo stores the group structure of (?|...) branch reset groups
// for a compiled regex pattern. Each entry is the cumulative group count
// at the end of each alternative within the branch reset group.
type branchResetInfo struct {
	// altGroupCounts[i] = number of capture groups in alternative i
	altGroupCounts []int
	// groupOffset = the group number where the branch reset group starts
	groupOffset int
}

// branchResetCache stores branch reset metadata keyed by PHP pattern string
var branchResetCache sync.Map

// removeSkipFailBranches removes alternation branches from a PHP regex pattern
// that contain (*SKIP)(*F) or (*SKIP)(*FAIL) or (*F). In PCRE, these branches
// are used in preg_split to mean "match this but don't use it as a split point".
// Since regexp2 doesn't support these verbs, we remove the entire branch,
// leaving only the actual split delimiters.
// Input/output is the full PHP pattern including delimiters, e.g. ~pattern~flags.
func removeSkipFailBranches(phpPattern string) string {
	if len(phpPattern) < 2 {
		return phpPattern
	}

	delimiter := phpPattern[0]
	closingDelimiter := delimiter
	switch delimiter {
	case '(':
		closingDelimiter = ')'
	case '[':
		closingDelimiter = ']'
	case '{':
		closingDelimiter = '}'
	case '<':
		closingDelimiter = '>'
	}

	lastDelimIdx := strings.LastIndexByte(phpPattern, closingDelimiter)
	if lastDelimIdx <= 0 {
		return phpPattern
	}

	pattern := phpPattern[1:lastDelimIdx]
	flags := phpPattern[lastDelimIdx:]

	// Split pattern on top-level alternation |
	// Track parenthesis depth to only split at top level
	branches := []string{}
	depth := 0
	branchStart := 0
	inCharClass := false

	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '\\' && i+1 < len(pattern) {
			i++
			continue
		}
		if inCharClass {
			if pattern[i] == ']' {
				inCharClass = false
			}
			continue
		}
		if pattern[i] == '[' {
			inCharClass = true
			continue
		}
		if pattern[i] == '(' {
			depth++
		} else if pattern[i] == ')' {
			depth--
		} else if pattern[i] == '|' && depth == 0 {
			branches = append(branches, pattern[branchStart:i])
			branchStart = i + 1
		}
	}
	branches = append(branches, pattern[branchStart:])

	// Filter out branches that contain (*SKIP), (*F), (*FAIL)
	var kept []string
	for _, branch := range branches {
		if strings.Contains(branch, "(*SKIP)") || strings.Contains(branch, "(*FAIL)") || strings.Contains(branch, "(*F)") {
			continue
		}
		kept = append(kept, branch)
	}

	if len(kept) == 0 {
		// All branches were skip-fail, return original (shouldn't happen in practice)
		return phpPattern
	}

	newPattern := string(delimiter) + strings.Join(kept, "|") + flags
	return newPattern
}

// parseBranchResetInfo extracts branch reset group structure from a PCRE pattern.
// It finds the first (?|...) construct and counts capture groups in each alternative.
func parseBranchResetInfo(pattern string) *branchResetInfo {
	// Find (?| in the pattern
	idx := strings.Index(pattern, "(?|")
	if idx < 0 {
		return nil
	}

	// Count groups BEFORE the (?| construct
	groupOffset := 0
	for i := 0; i < idx; i++ {
		if pattern[i] == '\\' && i+1 < len(pattern) {
			i++ // skip escaped char
			continue
		}
		if pattern[i] == '(' && i+1 < len(pattern) && pattern[i+1] != '?' {
			groupOffset++
		}
	}

	// Parse alternatives within (?|...)
	// Find the matching closing paren
	depth := 1
	start := idx + 3 // skip "(?|"
	altGroupCounts := []int{}
	currentGroups := 0

	for i := start; i < len(pattern) && depth > 0; i++ {
		if pattern[i] == '\\' && i+1 < len(pattern) {
			i++ // skip escaped char
			continue
		}
		if pattern[i] == '(' {
			depth++
			// Count capture groups (not (?:), (?=), (?!), (?|), etc.)
			if i+1 < len(pattern) && pattern[i+1] != '?' {
				currentGroups++
			}
		} else if pattern[i] == ')' {
			depth--
			if depth == 0 {
				// End of (?|...) group
				altGroupCounts = append(altGroupCounts, currentGroups)
			}
		} else if pattern[i] == '|' && depth == 1 {
			// Alternative separator at the top level of the branch reset group
			altGroupCounts = append(altGroupCounts, currentGroups)
			currentGroups = 0
		}
	}

	if len(altGroupCounts) == 0 {
		return nil
	}

	return &branchResetInfo{
		altGroupCounts: altGroupCounts,
		groupOffset:    groupOffset,
	}
}

// applyBranchResetRemap remaps match groups to simulate PCRE branch reset behavior.
// In a branch reset group (?|alt1|alt2|...), all alternatives share the same group numbers.
// After converting to (?:...), groups are sequential. This function finds which alternative
// matched and remaps its groups to start from the branch reset position.
func applyBranchResetRemap(groups []regexp2.Group, info *branchResetInfo) []regexp2.Group {
	if info == nil || len(info.altGroupCounts) == 0 {
		return groups
	}

	// Find which alternative matched by looking at which groups have captures
	cumOffset := info.groupOffset
	matchedAlt := -1
	for altIdx, groupCount := range info.altGroupCounts {
		for g := 0; g < groupCount; g++ {
			gIdx := cumOffset + g + 1 // +1 because group 0 is the full match
			if gIdx < len(groups) && groups[gIdx].Captures != nil && len(groups[gIdx].Captures) > 0 && groups[gIdx].String() != "" {
				matchedAlt = altIdx
				break
			}
		}
		if matchedAlt >= 0 {
			break
		}
		cumOffset += groupCount
	}

	// If no alternative had captures, use the first one (all groups empty)
	if matchedAlt < 0 {
		matchedAlt = 0
	}

	// Calculate the group offset for the matched alternative
	matchedOffset := info.groupOffset
	for i := 0; i < matchedAlt; i++ {
		matchedOffset += info.altGroupCounts[i]
	}
	matchedCount := info.altGroupCounts[matchedAlt]

	// Build remapped groups: group 0 (full match) + groups before branch reset + matched alternative's groups
	remapped := make([]regexp2.Group, 0, 1+info.groupOffset+matchedCount)
	remapped = append(remapped, groups[0]) // group 0: full match

	// Groups before the branch reset (if any)
	for i := 1; i <= info.groupOffset && i < len(groups); i++ {
		remapped = append(remapped, groups[i])
	}

	// Matched alternative's groups
	for i := 0; i < matchedCount; i++ {
		gIdx := matchedOffset + i + 1
		if gIdx < len(groups) {
			remapped = append(remapped, groups[gIdx])
		}
	}

	return remapped
}

func init() {
	// Step 1: Safety net — prevent catastrophic regex backtracking from hanging the server.
	// regexp2 default is no timeout. 5 seconds is generous for any single match.
	regexp2.DefaultMatchTimeout = 5 * time.Second
}

// fixHexEscapes normalizes single-digit hex escapes (\xH) to two-digit (\x0H).
// PHP allows \x8 but regexp2 requires \x08.
// (cleaned comment)
func fixHexEscapes(pattern string) string {
	var buf strings.Builder
	buf.Grow(len(pattern))
	i := 0
	for i < len(pattern) {
		if i+2 < len(pattern) && pattern[i] == '\\' && pattern[i+1] == 'x' {
			// Check if next char is a single hex digit
			ch := pattern[i+2]
			isHex := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
			if isHex {
				// Check if there's a second hex digit
				hasSecond := false
				if i+3 < len(pattern) {
					ch2 := pattern[i+3]
					hasSecond = (ch2 >= '0' && ch2 <= '9') || (ch2 >= 'a' && ch2 <= 'f') || (ch2 >= 'A' && ch2 <= 'F')
				}
				if !hasSecond {
					// Single hex digit: \xH -> \x0H
					buf.WriteString("\\x0")
					buf.WriteByte(ch)
					i += 3
					continue
				}
			}
		}
		buf.WriteByte(pattern[i])
		i++
	}
	return buf.String()
}

// runeIndexToByteIndex converts a rune index to a byte index in the original string.
// regexp2 uses rune indices, but PHP PREG_OFFSET_CAPTURE expects byte offsets.
func runeIndexToByteIndex(s string, runeIdx int) int {
	if runeIdx <= 0 {
		return runeIdx
	}
	byteIdx := 0
	for i := 0; i < runeIdx && byteIdx < len(s); i++ {
		_, size := utf8.DecodeRuneInString(s[byteIdx:])
		byteIdx += size
	}
	return byteIdx
}

// @verified
func registerPCREBuiltins(builtins map[string]*object.Builtin) {
	builtins["preg_match"] = &object.Builtin{
		ReferenceArgs: []bool{false, false, true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "preg_match() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			pattern := eval.objectToString(params.Args[0], params.Env, params.Writer)
			subject := eval.objectToString(params.Args[1], params.Env, params.Writer)

			//fmt.Printf("[PREG_MATCH] pattern: %s, subject_len: %d\n", pattern, len(subject))

			re, err := compilePHPRegex(pattern)
			if err != nil {
				return object.FALSE
			}

			// Parse flags (4th arg) and offset (5th arg)
			flags := 0
			offset := 0
			if len(params.Args) >= 4 {
				flags = int(toInt64(params.Args[3]))
			}
			if len(params.Args) >= 5 {
				offset = int(toInt64(params.Args[4]))
			}
			offsetCapture := (flags & 256) != 0 // PREG_OFFSET_CAPTURE = 256

			runes := bytesToRunes(subject)

			// Convert byte offset to rune offset for regexp2
			// PHP's offset is in bytes, but regexp2 uses rune indices.
			runeOffset := 0
			if offset > 0 {
				subjectBytes := []byte(subject)
				if offset <= len(subjectBytes) {
					runeOffset = len(bytesToRunes(string(subjectBytes[:offset])))
				} else {
					runeOffset = len(runes)
				}
			}

			// Use goroutine-based hard timeout for regex match
			var m *regexp2.Match
			if runeOffset > 0 {
				m, err = regexMatchWithTimeout(re, runes, runeOffset, pattern)
			} else {
				m, err = regexMatchWithTimeout(re, runes, -1, pattern)
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "[PREG_MATCH] regex error: %v, pattern: %s\n", err, pattern)
				return object.FALSE
			}

			if m == nil {
				return &object.Integer{Value: 0}
			}

			// Enforce /A (anchored) modifier: match must start at offset position
			isAnchored := false
			if len(pattern) >= 2 {
				delim := pattern[0]
				closing := delim
				switch delim {
				case '(':
					closing = ')'
				case '[':
					closing = ']'
				case '{':
					closing = '}'
				case '<':
					closing = '>'
				}
				lastDelimIdx := strings.LastIndexByte(pattern, closing)
				if lastDelimIdx > 0 {
					flagsStr := pattern[lastDelimIdx+1:]
					isAnchored = strings.Contains(flagsStr, "A")
				}
			}
			if isAnchored {
				expectedStart := 0
				if runeOffset > 0 {
					expectedStart = runeOffset
				}
				if m.Group.Index != expectedStart {
					return &object.Integer{Value: 0}
				}
			}

			if len(params.Args) >= 3 {
				if ref, ok := params.Args[2].(*object.Reference); ok {
					if m.GroupCount() > 0 {
						groups := m.Groups()

						// Apply branch reset group remapping if this pattern used (?|...)
						if brInfo, ok := branchResetCache.Load(pattern); ok {
							groups = applyBranchResetRemap(groups, brInfo.(*branchResetInfo))
						}
						// Check if any groups have names
						hasNamedGroups := false
						for i := 0; i < len(groups); i++ {
							if groups[i].Name != "" {
								hasNamedGroups = true
								break
							}
						}

						if hasNamedGroups {
							// Build PHP-compatible group ordering.
							// regexp2 numbers unnamed groups first, then named groups.
							// PHP numbers ALL groups left-to-right by opening parenthesis position.
							// We need to reorder to match PHP behavior.
							phpOrder := buildPHPGroupMapping(re, groups)

							res := object.NewHash()
							for phpIdx, r2Idx := range phpOrder {
								if r2Idx < 0 || r2Idx >= len(groups) {
									continue
								}
								g := groups[r2Idx]
								matchStr := ""
								matchOffset := -1
								if g.Captures != nil && len(g.Captures) > 0 {
									matchStr = g.String()
									matchOffset = runeIndexToByteIndex(subject, g.Capture.Index)
								}

								var val object.Object
								if offsetCapture {
									val = object.NewArray([]object.Object{
										&object.String{Value: matchStr},
										&object.Integer{Value: int64(matchOffset)},
									})
								} else {
									val = &object.String{Value: matchStr}
								}

								// Add numeric key (PHP group index)
								numKey := &object.Integer{Value: int64(phpIdx)}
								res.Data.Pairs[numKey.HashKey()] = object.HashPair{Key: numKey, Value: val}
								res.Data.Keys = append(res.Data.Keys, numKey.HashKey())

								// Add named key if this is a named group
								if g.Name != "" && !isNumericGroupName(g.Name) {
									strKey := &object.String{Value: g.Name}
									res.Data.Pairs[strKey.HashKey()] = object.HashPair{Key: strKey, Value: val}
									res.Data.Keys = append(res.Data.Keys, strKey.HashKey())
								}
							}
							ref.Value.Value = res
						} else {
							// No named groups: use plain array
							elements := make([]object.Object, 0)
							for i := 0; i < len(groups); i++ {
								g := groups[i]
								matchStr := ""
								matchOffset := -1
								if g.Captures != nil && len(g.Captures) > 0 {
									matchStr = g.String()
									matchOffset = runeIndexToByteIndex(subject, g.Capture.Index)
								}

								if offsetCapture {
									pair := object.NewArray([]object.Object{
										&object.String{Value: matchStr},
										&object.Integer{Value: int64(matchOffset)},
									})
									elements = append(elements, pair)
								} else {
									elements = append(elements, &object.String{Value: matchStr})
								}
							}
							// PHP trims trailing empty/unmatched capture groups from matches.
							// This is essential for (?|...) branch reset groups (converted to (?:...)):
							// only the matched alternative's groups have values, trailing empty ones are trimmed.
							if !offsetCapture {
								for len(elements) > 1 {
									if s, ok := elements[len(elements)-1].(*object.String); ok && s.Value == "" {
										elements = elements[:len(elements)-1]
									} else {
										break
									}
								}
							}
							ref.Value.Value = object.NewArray(elements)
						}
					}
				}
			}

			return &object.Integer{Value: 1}
		},
	}

	builtins["preg_match_all"] = &object.Builtin{
		ReferenceArgs: []bool{false, false, true},
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "preg_match_all() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			pattern := eval.objectToString(params.Args[0], params.Env, params.Writer)
			subject := eval.objectToString(params.Args[1], params.Env, params.Writer)

			// Parse flags (4th arg): PREG_SET_ORDER=2, PREG_OFFSET_CAPTURE=256
			flags := int64(0)
			if len(params.Args) >= 4 {
				flags = toInt64(params.Args[3])
			}
			isSetOrder := (flags & 2) != 0
			isOffsetCapture := (flags & 256) != 0

			// Parse offset (5th arg)
			offset := 0
			if len(params.Args) >= 5 {
				offset = int(toInt64(params.Args[4]))
			}
			if offset < 0 {
				offset = 0
			}

			// Detect /A (anchored) flag from raw pattern
			isAnchored := false
			if len(pattern) >= 2 {
				delim := pattern[0]
				closing := delim
				switch delim {
				case '(':
					closing = ')'
				case '[':
					closing = ']'
				case '{':
					closing = '}'
				case '<':
					closing = '>'
				}
				lastDelimIdx := strings.LastIndexByte(pattern, closing)
				if lastDelimIdx > 0 {
					flagsStr := pattern[lastDelimIdx+1:]
					isAnchored = strings.Contains(flagsStr, "A")
				}
			}

			re, err := compilePHPRegex(pattern)
			if err != nil {
				return object.FALSE
			}

			// Convert byte offset to rune offset for regexp2
			subjectBytes := []byte(subject)
			runeOffset := 0
			if offset > 0 && offset <= len(subjectBytes) {
				runeOffset = len(bytesToRunes(string(subjectBytes[:offset])))
			}

			runes := bytesToRunes(subject)

			// Find first match at the given offset
			m, err := regexMatchWithTimeout(re, runes, runeOffset, pattern)
			if err != nil {
				return object.FALSE
			}

			// For /A, the first match must start at the offset position
			if isAnchored && m != nil {
				matchStartRune := m.Group.Index
				if matchStartRune != runeOffset {
					m = nil // No match at anchor position
				}
			}

			matchesCount := 0
			// Track named groups: index -> name
			groupNames := make(map[int]string)

			type matchEntry struct {
				groups   []string
				offsets  []int // byte offsets for each group
				captured []bool
			}
			var allMatches []matchEntry

			for m != nil {
				matchesCount++
				groups := m.Groups()
				entry := matchEntry{
					groups:   make([]string, len(groups)),
					offsets:  make([]int, len(groups)),
					captured: make([]bool, len(groups)),
				}
				for i, g := range groups {
					if g.Captures != nil && len(g.Captures) > 0 {
						entry.groups[i] = g.String()
						entry.captured[i] = true
						// Convert rune index to byte offset
						runeIdx := g.Captures[len(g.Captures)-1].Index
						entry.offsets[i] = runeIndexToByteOffset(runes, runeIdx)
					} else {
						entry.groups[i] = ""
						entry.offsets[i] = -1
						entry.captured[i] = false
					}
					if g.Name != "" {
						groupNames[i] = g.Name
					}
				}
				allMatches = append(allMatches, entry)

				prevMatchEndRune := m.Group.Index + m.Group.Length
				m, _ = re.FindNextMatch(m)

				// For /A, enforce contiguous matching
				if isAnchored && m != nil {
					matchStartRune := m.Group.Index
					if matchStartRune != prevMatchEndRune {
						m = nil // Stop: gap between matches
					}
				}
			}

			if len(params.Args) >= 3 {
				if ref, ok := params.Args[2].(*object.Reference); ok {
					numGroups := 0
					for _, entry := range allMatches {
						if len(entry.groups) > numGroups {
							numGroups = len(entry.groups)
						}
					}

					if isSetOrder {
						// PREG_SET_ORDER: result[matchIdx] = [group0, group1, ...]
						resultArr := object.NewArray(nil)
						for _, entry := range allMatches {
							var matchArr object.Object
							if len(groupNames) > 0 {
								// Use Hash for named groups
								// PHP omits trailing unmatched groups
								lastCapturedH := 0
								for i := 0; i < len(entry.groups); i++ {
									if entry.captured[i] {
										lastCapturedH = i + 1
									}
								}
								h := object.NewHash()
								for i := 0; i < lastCapturedH; i++ {
									var val object.Object
									if isOffsetCapture {
										val = makeOffsetCaptureEntry(entry.groups[i], entry.offsets[i], entry.captured[i])
									} else {
										val = &object.String{Value: entry.groups[i]}
									}
									numKey := &object.Integer{Value: int64(i)}
									h.Data.Pairs[numKey.HashKey()] = object.HashPair{Key: numKey, Value: val}
									h.Data.Keys = append(h.Data.Keys, numKey.HashKey())
									if name, ok := groupNames[i]; ok {
										strKey := &object.String{Value: name}
										h.Data.Pairs[strKey.HashKey()] = object.HashPair{Key: strKey, Value: val}
										h.Data.Keys = append(h.Data.Keys, strKey.HashKey())
									}
								}
								matchArr = h
							} else {
								// Use Array for numeric-only groups
								// PHP omits trailing unmatched groups in PREG_SET_ORDER entries.
								// Critical for FastRoute: isset($set[2]) must be FALSE for unmatched optional groups.
								lastCaptured := 0
								for i := 0; i < len(entry.groups); i++ {
									if entry.captured[i] {
										lastCaptured = i + 1
									}
								}
								elems := make([]object.Object, lastCaptured)
								for i := 0; i < lastCaptured; i++ {
									if isOffsetCapture {
										elems[i] = makeOffsetCaptureEntry(entry.groups[i], entry.offsets[i], entry.captured[i])
									} else {
										elems[i] = &object.String{Value: entry.groups[i]}
									}
								}
								matchArr = object.NewArray(elems)
							}
							resultArr.Data.Elements = append(resultArr.Data.Elements, matchArr)
						}
						ref.Value.Value = resultArr
					} else {
						// Default PREG_PATTERN_ORDER: result[groupIdx] = [match0, match1, ...]
						if len(groupNames) > 0 && matchesCount > 0 {
							res := object.NewHash()
							for i := 0; i < numGroups; i++ {
								subElems := make([]object.Object, matchesCount)
								for j, entry := range allMatches {
									if i < len(entry.groups) {
										if isOffsetCapture {
											subElems[j] = makeOffsetCaptureEntry(entry.groups[i], entry.offsets[i], entry.captured[i])
										} else {
											subElems[j] = &object.String{Value: entry.groups[i]}
										}
									} else {
										if isOffsetCapture {
											subElems[j] = makeOffsetCaptureEntry("", -1, false)
										} else {
											subElems[j] = &object.String{Value: ""}
										}
									}
								}
								subArr := object.NewArray(subElems)
								numKey := &object.Integer{Value: int64(i)}
								res.Data.Pairs[numKey.HashKey()] = object.HashPair{Key: numKey, Value: subArr}
								res.Data.Keys = append(res.Data.Keys, numKey.HashKey())
								if name, ok := groupNames[i]; ok {
									strKey := &object.String{Value: name}
									res.Data.Pairs[strKey.HashKey()] = object.HashPair{Key: strKey, Value: subArr}
									res.Data.Keys = append(res.Data.Keys, strKey.HashKey())
								}
							}
							ref.Value.Value = res
						} else {
							resultArr := object.NewArray(nil)
							if matchesCount > 0 {
								resultArr.Data.Elements = make([]object.Object, numGroups)
								for i := 0; i < numGroups; i++ {
									subElems := make([]object.Object, matchesCount)
									for j, entry := range allMatches {
										if i < len(entry.groups) {
											if isOffsetCapture {
												subElems[j] = makeOffsetCaptureEntry(entry.groups[i], entry.offsets[i], entry.captured[i])
											} else {
												subElems[j] = &object.String{Value: entry.groups[i]}
											}
										} else {
											if isOffsetCapture {
												subElems[j] = makeOffsetCaptureEntry("", -1, false)
											} else {
												subElems[j] = &object.String{Value: ""}
											}
										}
									}
									resultArr.Data.Elements[i] = object.NewArray(subElems)
								}
							} else {
								resultArr.Data.Elements = append(resultArr.Data.Elements, object.NewArray(nil))
							}
							ref.Value.Value = resultArr
						}
					}
				}
			}

			return &object.Integer{Value: int64(matchesCount)}
		},
	}

	builtins["preg_replace"] = &object.Builtin{
		ReferenceArgs: []bool{false, false, false, false, true}, // 5th arg is &$count
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "preg_replace() expects at least 3 parameters"}
			}
			return pcreReplace(params, false)
		},
	}

	builtins["preg_filter"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "preg_filter() expects at least 3 parameters"}
			}
			return pcreReplace(params, true)
		},
	}

	builtins["preg_replace_callback"] = &object.Builtin{
		ReferenceArgs: []bool{false, false, false, false, true}, // 5th arg is &$count
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 3 {
				return &object.Error{Message: "preg_replace_callback() expects at least 3 parameters"}
			}
			return pcreReplaceCallback(params, false)
		},
	}

	builtins["preg_replace_callback_array"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "preg_replace_callback_array() expects at least 2 parameters"}
			}
			patternsAndCallbacks := params.Args[0]
			subject := params.Args[1]
			currentSubject := subject

			hash, ok := patternsAndCallbacks.(*object.Hash)
			if !ok {
				return object.NULL
			}

			eval := params.Context.(*Evaluator)

			for _, keyObj := range hash.Data.Keys {
				pair := hash.Data.Pairs[keyObj]
				pattern := pair.Key.ToPHPString()
				callback := pair.Value

				res, _ := pcreReplaceCallbackCore(eval, pattern, callback, currentSubject, params.Env, params.Writer, -1, nil)
				currentSubject = res
			}

			return currentSubject
		},
	}

	builtins["preg_split"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "preg_split() expects at least 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			pattern := eval.objectToString(params.Args[0], params.Env, params.Writer)
			subject := eval.objectToString(params.Args[1], params.Env, params.Writer)

			limit := -1
			if len(params.Args) >= 3 {
				limit = int(toInt64(params.Args[2]))
			}

			flags := 0
			if len(params.Args) >= 4 {
				flags = int(toInt64(params.Args[3]))
			}
			noEmpty := (flags & 1) != 0         // PREG_SPLIT_NO_EMPTY = 1
			delimCapture := (flags & 2) != 0    // PREG_SPLIT_DELIM_CAPTURE = 2
			offsetCapture := (flags & 256) != 0 // PREG_SPLIT_OFFSET_CAPTURE = 256

			// Handle (*SKIP)(*F) / (*SKIP)(*FAIL) in preg_split patterns.
			// In PCRE, X(*SKIP)(*F)|Y means "if X matches at this position, skip it; split on Y".
			// regexp2 doesn't support these verbs, so we remove the skip-fail branch entirely,
			// keeping only the actual split delimiters.
			if strings.Contains(pattern, "(*SKIP)") || strings.Contains(pattern, "(*FAIL)") || strings.Contains(pattern, "(*F)") {
				pattern = removeSkipFailBranches(pattern)
			}

			re, err := compilePHPRegex(pattern)
			if err != nil {
				return object.FALSE
			}

			runes := bytesToRunes(subject)

			// Helper to create a result element, optionally with offset capture
			makePart := func(s string, byteOffset int) object.Object {
				if offsetCapture {
					return object.NewArray([]object.Object{
						&object.String{Value: s},
						&object.Integer{Value: int64(byteOffset)},
					})
				}
				return &object.String{Value: s}
			}

			var parts []object.Object
			lastIdx := 0

			m, _ := regexMatchWithTimeout(re, runes, -1, pattern)
			count := 0

			for m != nil {
				if limit > 0 && count >= limit-1 {
					break
				}

				g := m.GroupByNumber(0)
				start := g.Index
				end := start + g.Length

				segment := string(runes[lastIdx:start])
				if !noEmpty || segment != "" {
					// Byte offset of this segment is the byte position of rune lastIdx
					byteOff := runeIndexToByteIndex(subject, lastIdx)
					parts = append(parts, makePart(segment, byteOff))
				}

				// PREG_SPLIT_DELIM_CAPTURE: include captured subpatterns in the result
				if delimCapture {
					groups := m.Groups()
					for i := 1; i < len(groups); i++ {
						capStr := ""
						capByteOff := -1
						if groups[i].Captures != nil && len(groups[i].Captures) > 0 {
							capStr = groups[i].String()
							capByteOff = runeIndexToByteIndex(subject, groups[i].Capture.Index)
						}
						if !noEmpty || capStr != "" {
							if capByteOff < 0 {
								capByteOff = runeIndexToByteIndex(subject, start)
							}
							parts = append(parts, makePart(capStr, capByteOff))
						}
					}
				}

				lastIdx = end
				count++
				m, _ = re.FindNextMatch(m)
			}
			trailing := string(runes[lastIdx:])
			if !noEmpty || trailing != "" {
				byteOff := runeIndexToByteIndex(subject, lastIdx)
				parts = append(parts, makePart(trailing, byteOff))
			}

			return object.NewArray(parts)
		},
	}

	builtins["preg_quote"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.Error{Message: "preg_quote() expects at least 1 parameter"}
			}
			eval := params.Context.(*Evaluator)
			str := eval.objectToString(params.Args[0], params.Env, params.Writer)
			delimiter := ""
			if len(params.Args) >= 2 {
				delimiter = eval.objectToString(params.Args[1], params.Env, params.Writer)
			}

			special := `.\+*?[^]$(){}=!<>|:-`
			var buf strings.Builder
			for _, char := range str {
				c := string(char)
				if strings.ContainsAny(c, special) || strings.ContainsAny(c, delimiter) {
					buf.WriteRune('\\')
				}
				buf.WriteRune(char)
			}
			return &object.String{Value: buf.String()}
		},
	}

	builtins["preg_grep"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return &object.Error{Message: "preg_grep() expects 2 parameters"}
			}
			eval := params.Context.(*Evaluator)
			pattern := eval.objectToString(params.Args[0], params.Env, params.Writer)
			inputArr, ok := params.Args[1].(*object.Array)
			if !ok {
				return object.NULL
			}

			flags := 0
			if len(params.Args) >= 3 {
				flags = int(toInt64(params.Args[2]))
			}
			invert := (flags & 1) != 0

			re, err := compilePHPRegex(pattern)
			if err != nil {
				return object.FALSE
			}

			res := object.NewArray(nil)
			newElements := []object.Object{}

			for _, el := range inputArr.Data.Elements {
				strVal := eval.objectToString(el, params.Env, params.Writer)
				isMatch, _ := re.MatchString(strVal)
				if (isMatch && !invert) || (!isMatch && invert) {
					newElements = append(newElements, el)
				}
			}

			res.Data.Elements = newElements
			return res
		},
	}

	builtins["preg_last_error"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 0}
		},
	}

	// PHP 8.0+: preg_last_error_msg returns string version of last PREG error
	builtins["preg_last_error_msg"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.String{Value: "No error"}
		},
	}
}

// ---------------- Helpers ----------------

// convertPHPReplacementBackrefs converts PHP-style backreference syntax
// in preg_replace replacement strings to Go regexp2 $N syntax.
//
// PHP supports these backreference formats:
// (cleaned comment)
// (cleaned comment)
// (cleaned comment)
// (cleaned comment)
// (cleaned comment)
//
// This properly handles:
//   - '\\1' in single-quoted PHP string = literal \1 = backref
//   - "\\1" in double-quoted PHP string = literal \1 = backref
//   - '\\\\' in PHP = literal \\ = escaped backslash
func convertPHPReplacementBackrefs(rep string) string {
	var buf strings.Builder
	buf.Grow(len(rep))
	i := 0
	for i < len(rep) {
		if rep[i] == '\\' && i+1 < len(rep) {
			next := rep[i+1]
			if next >= '0' && next <= '9' {
				// (cleaned comment)
				buf.WriteByte('$')
				buf.WriteByte(next)
				i += 2
				continue
			}
			if next == '\\' {
				// (cleaned comment)
				// (cleaned comment)
				if i+2 < len(rep) && rep[i+2] >= '0' && rep[i+2] <= '9' {
					buf.WriteByte('$')
					buf.WriteByte(rep[i+2])
					i += 3
					continue
				}
				// (cleaned comment)
				buf.WriteByte('\\')
				i += 2
				continue
			}
		}
		buf.WriteByte(rep[i])
		i++
	}
	return buf.String()
}

// @verified
func pcreReplace(params object.BuiltinParams, isFilter bool) object.Object {
	eval := params.Context.(*Evaluator)

	patternArg := params.Args[0]
	replacementArg := params.Args[1]
	subjectArg := params.Args[2]

	limit := -1
	if len(params.Args) >= 4 {
		limit = int(toInt64(params.Args[3]))
	}

	isSubjectArray := false
	var subjects []object.Object

	if arr, ok := subjectArg.(*object.Array); ok {
		isSubjectArray = true
		subjects = arr.Data.Elements
	} else {
		subjects = []object.Object{subjectArg}
	}

	var patterns []string
	if arr, ok := patternArg.(*object.Array); ok {
		for _, el := range arr.Data.Elements {
			patterns = append(patterns, eval.objectToString(el, params.Env, params.Writer))
		}
	} else {
		patterns = []string{eval.objectToString(patternArg, params.Env, params.Writer)}
	}

	var replacements []string
	if arr, ok := replacementArg.(*object.Array); ok {
		for _, el := range arr.Data.Elements {
			replacements = append(replacements, eval.objectToString(el, params.Env, params.Writer))
		}
	} else {
		replacements = []string{eval.objectToString(replacementArg, params.Env, params.Writer)}
	}

	results := make([]object.Object, 0, len(subjects))
	totalCount := 0

	for _, subjObj := range subjects {
		subjStr := eval.objectToString(subjObj, params.Env, params.Writer)
		matchedAtLeastOnce := false

		for i, pat := range patterns {
			re, err := compilePHPRegex(pat)
			if err != nil {
				continue
			}

			rep := replacements[0]
			if i < len(replacements) {
				rep = replacements[i]
			} else if len(replacements) > 0 {
				rep = ""
			}
			rep = convertPHPReplacementBackrefs(rep)

			// Count matches before replacing
			m, _ := re.FindStringMatch(subjStr)
			for m != nil {
				totalCount++
				m, _ = re.FindNextMatch(m)
			}

			newStr, _ := re.Replace(subjStr, rep, -1, limit)

			if newStr != subjStr {
				matchedAtLeastOnce = true
			}
			subjStr = newStr
		}

		if isFilter {
			if matchedAtLeastOnce {
				results = append(results, &object.String{Value: subjStr})
			}
		} else {
			results = append(results, &object.String{Value: subjStr})
		}
	}

	// Set the 5th parameter (count) if provided as reference
	if len(params.Args) >= 5 {
		if ref, ok := params.Args[4].(*object.Reference); ok {
			ref.Value.Value = &object.Integer{Value: int64(totalCount)}
		}
	}

	if isSubjectArray {
		return object.NewArray(results)
	}

	if isFilter && len(results) == 0 {
		return object.NULL
	}
	if len(results) > 0 {
		return results[0]
	}
	return object.NULL
}

// @verified
func pcreReplaceCallback(params object.BuiltinParams, isFilter bool) object.Object {
	eval := params.Context.(*Evaluator)
	patternArg := params.Args[0]
	callbackArg := params.Args[1]
	subjectArg := params.Args[2]

	limit := -1
	if len(params.Args) >= 4 {
		limit = int(toInt64(params.Args[3]))
	}

	isSubjectArray := false
	var subjects []object.Object
	if arr, ok := subjectArg.(*object.Array); ok {
		isSubjectArray = true
		subjects = arr.Data.Elements
	} else {
		subjects = []object.Object{subjectArg}
	}

	var patterns []string
	if arr, ok := patternArg.(*object.Array); ok {
		for _, el := range arr.Data.Elements {
			patterns = append(patterns, eval.objectToString(el, params.Env, params.Writer))
		}
	} else {
		patterns = []string{eval.objectToString(patternArg, params.Env, params.Writer)}
	}

	results := make([]object.Object, 0, len(subjects))
	totalCount := 0

	for _, subjObj := range subjects {
		res, cnt := pcreReplaceCallbackCore(eval, patterns[0], callbackArg, subjObj, params.Env, params.Writer, limit, patterns)
		totalCount += cnt
		results = append(results, res)
	}

	// Set the 5th parameter (count) if provided as reference
	if len(params.Args) >= 5 {
		if ref, ok := params.Args[4].(*object.Reference); ok {
			ref.Value.Value = &object.Integer{Value: int64(totalCount)}
		}
	}

	if isSubjectArray {
		return object.NewArray(results)
	}
	return results[0]
}

// @verified
func pcreReplaceCallbackCore(eval *Evaluator, primaryPattern string, callback object.Object, subjectObj object.Object, env *object.Environment, writer io.Writer, limit int, allPatterns []string) (object.Object, int) {
	currentSubject := eval.objectToString(subjectObj, env, writer)
	totalCount := 0

	patterns := allPatterns
	if patterns == nil {
		patterns = []string{primaryPattern}
	}

	for _, pat := range patterns {
		re, err := compilePHPRegex(pat)
		if err != nil {
			continue
		}

		runes := bytesToRunes(currentSubject)
		m, _ := regexMatchWithTimeout(re, runes, -1, pat)

		var sb strings.Builder
		lastIdx := 0
		count := 0

		for m != nil {
			if limit != -1 && count >= limit {
				break
			}

			g0 := m.GroupByNumber(0)
			start := g0.Index
			end := start + g0.Length

			sb.WriteString(string(runes[lastIdx:start]))

			args := make([]object.Object, 0)
			matchArr := object.NewArray(nil)
			groups := m.Groups()
			for _, g := range groups {
				val := ""
				if g.Captures != nil && len(g.Captures) > 0 {
					val = g.String()
				}
				matchArr.Data.Elements = append(matchArr.Data.Elements, &object.String{Value: val})
			}
			args = append(args, matchArr)

			retObj := eval.applyFunction(nil, callback, args, env, writer)

			replaceStr := ""
			if !isError(retObj) {
				replaceStr = eval.objectToString(retObj, env, writer)
			}

			sb.WriteString(replaceStr)

			lastIdx = end
			count++
			totalCount++
			m, _ = re.FindNextMatch(m)
		}
		sb.WriteString(string(runes[lastIdx:]))
		currentSubject = sb.String()
	}

	return &object.String{Value: currentSubject}, totalCount
}

// @verified
func compilePHPRegex(phpPattern string) (*regexp2.Regexp, error) {
	if len(phpPattern) < 2 {
		return nil, fmt.Errorf("invalid regex pattern")
	}

	// Check cache first — regexp2.Compile is very expensive
	if cached, ok := regexCache.Load(phpPattern); ok {
		return cached.(*regexp2.Regexp), nil
	}

	delimiter := phpPattern[0]

	// PHP allows paired bracket-style delimiters: ( ) [ ] { } < >
	// In that case, the closing delimiter is the matching bracket, not the same char.
	closingDelimiter := delimiter
	switch delimiter {
	case '(':
		closingDelimiter = ')'
	case '[':
		closingDelimiter = ']'
	case '{':
		closingDelimiter = '}'
	case '<':
		closingDelimiter = '>'
	}

	// Find the closing delimiter. For paired delimiters we find the LAST occurrence
	// of the closing char. For identical delimiters (e.g. /.../) we find the last
	// occurrence of the same char.
	lastDelimIdx := strings.LastIndexByte(phpPattern, closingDelimiter)
	if lastDelimIdx <= 0 {
		return regexp2.Compile(phpPattern, 0)
	}

	pattern := phpPattern[1:lastDelimIdx]
	flagsStr := phpPattern[lastDelimIdx+1:]

	// Fix single-digit hex escapes: \x8 -> \x08 (PHP is lenient, Go is strict)
	pattern = fixHexEscapes(pattern)

	// Strip PCRE control verbs that appear at the start of the pattern.
	// These are PCRE-specific instructions like (*UTF8), (*UCP), (*CRLF), etc.
	// regexp2 handles Unicode natively, so we just remove these verbs.
	for {
		if !strings.HasPrefix(pattern, "(*") {
			break
		}
		end := strings.Index(pattern, ")")
		if end < 0 {
			break
		}
		pattern = pattern[end+1:]
	}

	// Strip PCRE backtracking control verbs used anywhere in the pattern:
	// (*SKIP), (*FAIL), (*F), (*SKIP)(*F), (*SKIP)(*FAIL)
	// These are optimization hints for the PCRE engine, not supported by regexp2.
	// FastRoute uses (*SKIP)(*F) in preg_split to skip over matched placeholders.
	pattern = strings.ReplaceAll(pattern, "(*SKIP)", "")
	pattern = strings.ReplaceAll(pattern, "(*FAIL)", "")
	pattern = strings.ReplaceAll(pattern, "(*F)", "")

	// Handle PCRE recursive subpatterns: (?-1), (?-2), (?1), (?2), etc.
	// These match nested structures like balanced braces {}.
	// regexp2 doesn't support recursion, so expand to a depth-limited equivalent.
	// (?-1) in the context of FastRoute's VARIABLE_REGEX matches nested braces:
	// [^{}]*(?:\{(?-1)\}[^{}]*)* → matches content with up to N levels of nested {}
	// We expand (?-1) to match nested braces up to 3 levels deep.
	if strings.Contains(pattern, "(?-1)") || strings.Contains(pattern, "(?1)") {
		// Replace (?-1) or (?1) with a non-recursive approximation for nested braces
		// Level 0: [^{}]*
		// Level 1: [^{}]*(?:\{[^{}]*\}[^{}]*)*
		// Level 2: [^{}]*(?:\{[^{}]*(?:\{[^{}]*\}[^{}]*)*\}[^{}]*)*
		nestedBraces := "[^{}]*(?:\\{[^{}]*(?:\\{[^{}]*\\}[^{}]*)*\\}[^{}]*)*"
		pattern = strings.ReplaceAll(pattern, "(?-1)", nestedBraces)
		pattern = strings.ReplaceAll(pattern, "(?1)", nestedBraces)
	}

	// Convert possessive quantifiers (*+, ++, ?+) to atomic groups (?>...)
	// regexp2 doesn't support possessive quantifier syntax but does support atomic groups
	pattern = convertPossessiveQuantifiers(pattern)

	// Convert PHP-specific named group syntax to regexp2 syntax:
	// (?P<name>...) -> (?<name>...)   (PHP named capture)
	// (?P=name)     -> \k<name>       (PHP named backreference)
	pattern = convertPHPNamedGroups(pattern)

	// Handle /J (PCRE_DUPNAMES) — rename duplicate named groups for regexp2 compatibility
	if strings.Contains(flagsStr, "J") {
		pattern = renameDuplicateNamedGroups(pattern)
	}

	// Optimize alternation-with-empty: (X|) or (|X) → (X)? to reduce catastrophic backtracking
	pattern = optimizeAlternationWithEmpty(pattern)

	// Convert PCRE branch reset groups (?|...) to standard non-capturing groups (?:...)
	// regexp2 doesn't support branch reset syntax. FastRoute uses (?|...) for route matching.
	if strings.Contains(pattern, "(?|") {
		info := parseBranchResetInfo(pattern)
		if info != nil {
			branchResetCache.Store(phpPattern, info)
		}
		pattern = strings.ReplaceAll(pattern, "(?|", "(?:")
	}

	var options regexp2.RegexOptions = 0

	if strings.Contains(flagsStr, "i") {
		options |= regexp2.IgnoreCase
	}
	if strings.Contains(flagsStr, "x") {
		options |= regexp2.IgnorePatternWhitespace
	}
	if strings.Contains(flagsStr, "m") {
		options |= regexp2.Multiline
	}
	if strings.Contains(flagsStr, "s") {
		options |= regexp2.Singleline
	}
	if strings.Contains(flagsStr, "u") {
		// PHP's /u flag: treat pattern and subject as UTF-8, enable Unicode properties
		// regexp2 supports Unicode by default in .NET mode
	}
	if strings.Contains(flagsStr, "U") {
		// PHP /U: ungreedy — swaps the meaning of greedy and lazy quantifiers
		// In regexp2, we can prepend (?U) inline flag (not directly supported),
		// so we swap * <-> *?, + <-> +?, {n,m} <-> {n,m}? in the pattern
		pattern = swapGreedyLazy(pattern)
	}
	if strings.Contains(flagsStr, "D") {
		// PHP /D: PCRE_DOLLAR_ENDONLY - $ matches only at very end, not before \n
		// regexp2 default is same behavior in non-multiline mode, so no action needed
	}
	// PHP /A (PCRE_ANCHORED) is handled at runtime in preg_match/preg_match_all
	// by checking match start position, not at compile time

	re, err := regexp2.Compile(pattern, options)
	if err != nil {
		return nil, err
	}
	re.MatchTimeout = 5 * time.Second

	// Store in cache for future calls
	regexCache.Store(phpPattern, re)
	return re, nil
}

// swapGreedyLazy implements PHP's /U (ungreedy) modifier by swapping
// greedy quantifiers with their lazy counterparts and vice versa.
func swapGreedyLazy(pattern string) string {
	var buf strings.Builder
	buf.Grow(len(pattern) + 16)
	i := 0
	for i < len(pattern) {
		// Skip escape sequences
		if pattern[i] == '\\' && i+1 < len(pattern) {
			buf.WriteByte(pattern[i])
			buf.WriteByte(pattern[i+1])
			i += 2
			continue
		}
		// Skip character classes [...]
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
		// Check for quantifiers: *, +, ?
		if pattern[i] == '*' || pattern[i] == '+' || pattern[i] == '?' {
			buf.WriteByte(pattern[i])
			i++
			if i < len(pattern) && pattern[i] == '?' {
				// Was lazy — make greedy by removing the ?
				i++ // skip the ?
			} else {
				// Was greedy — make lazy by adding ?
				buf.WriteByte('?')
			}
			continue
		}
		// Check for {n,m} quantifier
		if pattern[i] == '}' {
			buf.WriteByte(pattern[i])
			i++
			if i < len(pattern) && pattern[i] == '?' {
				i++ // Was lazy — make greedy
			} else {
				// Was greedy — make lazy
				buf.WriteByte('?')
			}
			continue
		}
		buf.WriteByte(pattern[i])
		i++
	}
	return buf.String()
}

// runeIndexToByteOffset converts a rune index to the corresponding byte offset
// in the original string for PREG_OFFSET_CAPTURE support.
func runeIndexToByteOffset(runes []rune, runeIdx int) int {
	byteOffset := 0
	for i := 0; i < runeIdx && i < len(runes); i++ {
		byteOffset += utf8RuneLen(runes[i])
	}
	return byteOffset
}

// utf8RuneLen returns the byte length of a rune
func utf8RuneLen(r rune) int {
	switch {
	case r < 0x80:
		return 1
	case r < 0x800:
		return 2
	case r < 0x10000:
		return 3
	default:
		return 4
	}
}

// makeOffsetCaptureEntry creates a [value, offset] array for PREG_OFFSET_CAPTURE
func makeOffsetCaptureEntry(value string, byteOffset int, captured bool) *object.Array {
	off := int64(byteOffset)
	if !captured {
		off = -1
	}
	return object.NewArray([]object.Object{
		&object.String{Value: value},
		&object.Integer{Value: off},
	})
}

// renameDuplicateNamedGroups renames duplicate named capture groups for /J (PCRE_DUPNAMES).
// regexp2 does not support multiple groups with the same name. This function renames
// the 2nd+ occurrence of each name to name__2, name__3, etc.
// The caller (preg_match result assembly) must map these back to the original names.
func renameDuplicateNamedGroups(pattern string) string {
	nameCount := make(map[string]int) // tracks how many times each name has appeared
	var buf strings.Builder
	buf.Grow(len(pattern) + 32)
	i := 0
	for i < len(pattern) {
		// Skip escaped characters
		if pattern[i] == '\\' && i+1 < len(pattern) {
			buf.WriteByte(pattern[i])
			buf.WriteByte(pattern[i+1])
			i += 2
			continue
		}
		// Skip character classes [...]
		if pattern[i] == '[' {
			buf.WriteByte(pattern[i])
			i++
			if i < len(pattern) && pattern[i] == '^' {
				buf.WriteByte(pattern[i])
				i++
			}
			if i < len(pattern) && pattern[i] == ']' {
				buf.WriteByte(pattern[i])
				i++
			}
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
		// Detect named group: (?<name>...) — at this point (?P<name> has already been converted
		if i+3 < len(pattern) && pattern[i] == '(' && pattern[i+1] == '?' && pattern[i+2] == '<' &&
			pattern[i+3] != '=' && pattern[i+3] != '!' {
			// Extract the group name
			nameStart := i + 3
			nameEnd := nameStart
			for nameEnd < len(pattern) && pattern[nameEnd] != '>' {
				nameEnd++
			}
			if nameEnd < len(pattern) {
				name := pattern[nameStart:nameEnd]
				nameCount[name]++
				if nameCount[name] > 1 {
					// Rename: file -> file__2, file__3, etc.
					newName := fmt.Sprintf("%s__%d", name, nameCount[name])
					buf.WriteString("(?<")
					buf.WriteString(newName)
					buf.WriteByte('>')
				} else {
					// First occurrence: keep original
					buf.WriteString(pattern[i : nameEnd+1])
				}
				i = nameEnd + 1
				continue
			}
		}
		buf.WriteByte(pattern[i])
		i++
	}
	return buf.String()
}

// convertPossessiveQuantifiers converts possessive quantifiers (*+, ++, ?+)
// to atomic groups (?>...) since regexp2 doesn't support possessive quantifier syntax.
// For example: [^\-]*+ becomes (?>[^\-]*) and -(?!->)  stays as is.
func convertPossessiveQuantifiers(pattern string) string {
	var buf strings.Builder
	buf.Grow(len(pattern) + 16)
	i := 0
	n := len(pattern)

	for i < n {
		// Skip escaped characters
		if pattern[i] == '\\' && i+1 < n {
			buf.WriteByte(pattern[i])
			buf.WriteByte(pattern[i+1])
			i += 2
			continue
		}

		// Check for possessive quantifier: need to find X*+ or X++ or X?+ or X{n,m}+
		// where X is the preceding atom (character, character class, group, or escape sequence)
		if i+1 < n && (pattern[i] == '*' || pattern[i] == '+' || pattern[i] == '?') && pattern[i+1] == '+' {
			// Found a possessive quantifier like *+ or ++ or ?+
			// We need to wrap the preceding atom + greedy quantifier in an atomic group
			// Find where the atom starts in buf
			atomStart := findAtomStartInBuf(buf.String())

			// Rebuild: take everything before atom, then (?>atom + greedy_quantifier)
			content := buf.String()
			before := content[:atomStart]
			atom := content[atomStart:]

			buf.Reset()
			buf.WriteString(before)
			buf.WriteString("(?>")
			buf.WriteString(atom)
			buf.WriteByte(pattern[i]) // the quantifier *, +, or ?
			buf.WriteString(")")
			i += 2 // skip the quantifier and the +
			continue
		}

		// Check for possessive {n,m}+ quantifier
		if pattern[i] == '{' {
			// Find closing }
			j := i + 1
			for j < n && pattern[j] != '}' {
				j++
			}
			if j < n && j+1 < n && pattern[j+1] == '+' {
				// Found {n,m}+ possessive quantifier
				atomStart := findAtomStartInBuf(buf.String())
				content := buf.String()
				before := content[:atomStart]
				atom := content[atomStart:]

				buf.Reset()
				buf.WriteString(before)
				buf.WriteString("(?>")
				buf.WriteString(atom)
				buf.WriteString(pattern[i : j+1]) // {n,m}
				buf.WriteString(")")
				i = j + 2 // skip past }+
				continue
			}
		}

		buf.WriteByte(pattern[i])
		i++
	}

	return buf.String()
}

// findAtomStartInBuf finds the start index of the last atom in a string buffer.
// An atom is: a character class [...], a group (...), an escape \X, or a single char.
func findAtomStartInBuf(s string) int {
	if len(s) == 0 {
		return 0
	}
	last := len(s) - 1

	// If last char is ']', find matching '['
	if s[last] == ']' {
		depth := 0
		for j := last; j >= 0; j-- {
			if s[j] == ']' && (j == last || (j > 0 && s[j-1] != '\\')) {
				depth++
			} else if s[j] == '[' && (j == 0 || s[j-1] != '\\') {
				depth--
				if depth == 0 {
					return j
				}
			}
		}
		return 0
	}

	// If last char is ')', find matching '('
	if s[last] == ')' {
		depth := 0
		for j := last; j >= 0; j-- {
			if s[j] == ')' && (j == 0 || s[j-1] != '\\') {
				depth++
			} else if s[j] == '(' && (j == 0 || s[j-1] != '\\') {
				depth--
				if depth == 0 {
					return j
				}
			}
		}
		return 0
	}

	// If preceded by an escape sequence
	if last >= 1 && s[last-1] == '\\' {
		return last - 1
	}

	// Single character
	return last
}

// convertPHPNamedGroups converts PHP-specific named group syntax to standard syntax.
// (cleaned comment)
// (cleaned comment)
func convertPHPNamedGroups(pattern string) string {
	// Fast path: no (?P in pattern
	if !strings.Contains(pattern, "(?P") {
		return pattern
	}

	var buf strings.Builder
	buf.Grow(len(pattern))
	i := 0
	for i < len(pattern) {
		// Skip escaped characters
		if pattern[i] == '\\' && i+1 < len(pattern) {
			buf.WriteByte(pattern[i])
			buf.WriteByte(pattern[i+1])
			i += 2
			continue
		}
		// Check for (?P
		if i+3 < len(pattern) && pattern[i] == '(' && pattern[i+1] == '?' && pattern[i+2] == 'P' {
			if pattern[i+3] == '<' {
				// (cleaned comment)
				buf.WriteString("(?<")
				i += 4 // skip "(?P<"
				continue
			}
			if pattern[i+3] == '=' {
				// (cleaned comment)
				i += 4 // skip "(?P="
				// Read the name until ')'
				nameStart := i
				for i < len(pattern) && pattern[i] != ')' {
					i++
				}
				name := pattern[nameStart:i]
				buf.WriteString(`\k<` + name + `>`)
				if i < len(pattern) {
					i++ // skip ')'
				}
				continue
			}
		}
		buf.WriteByte(pattern[i])
		i++
	}
	return buf.String()
}

// bytesToRunes converts a string to runes using proper UTF-8 decoding.
// This ensures multi-byte characters (Chinese, emoji, etc.) are handled correctly.
func bytesToRunes(s string) []rune {
	return []rune(s)
}

// toInt64 and isError are defined in evaluator.go

// isNumericGroupName checks if a group name is just a numeric string
// (regexp2 uses numeric strings like "0", "1", etc. for unnamed groups)
func isNumericGroupName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// buildPHPGroupMapping returns a slice where phpOrder[phpIdx] = regexp2Idx.
// PHP numbers all capturing groups left-to-right (1,2,3,...), whereas
// regexp2 numbers unnamed groups first then named groups.
//
// This function parses the compiled regex's pattern to determine the order of
// capturing groups as they appear left-to-right, then maps each to its
// corresponding regexp2 group index.
func buildPHPGroupMapping(re *regexp2.Regexp, groups []regexp2.Group) []int {
	groupNames := re.GetGroupNames()

	// Count unnamed groups (those with numeric names, excluding "0")
	numUnnamed := 0
	numNamed := 0
	var namedOrder []string // named group names in their regexp2 order
	for _, name := range groupNames {
		if name == "0" {
			continue
		}
		if isNumericGroupName(name) {
			numUnnamed++
		} else {
			numNamed++
			namedOrder = append(namedOrder, name)
		}
	}

	// If no named groups, just use identity mapping
	if numNamed == 0 {
		result := make([]int, len(groups))
		for i := range result {
			result[i] = i
		}
		return result
	}

	// Parse the pattern string to find the left-to-right order of all
	// capturing group opens. We walk the pattern and for each unescaped '('
	// that starts a capturing group, we record whether it's named or unnamed.
	// Non-capturing groups (?:...), lookaheads (?=...), etc. are skipped.
	//
	// In regexp2, the pattern has had (?P< converted to (?< already.
	// So named groups look like (?<name>...) and unnamed ones are just (...).
	patternStr := re.String()

	type groupInfo struct {
		isNamed bool
		name    string
	}
	var patternOrder []groupInfo

	unnamedCounter := 0
	namedCounter := 0
	i := 0
	for i < len(patternStr) {
		// Skip escaped characters
		if patternStr[i] == '\\' && i+1 < len(patternStr) {
			i += 2
			continue
		}
		// Skip character classes [...]
		if patternStr[i] == '[' {
			i++
			if i < len(patternStr) && patternStr[i] == '^' {
				i++
			}
			if i < len(patternStr) && patternStr[i] == ']' {
				i++ // literal ] at start of class
			}
			for i < len(patternStr) {
				if patternStr[i] == '\\' && i+1 < len(patternStr) {
					i += 2
					continue
				}
				if patternStr[i] == ']' {
					i++
					break
				}
				i++
			}
			continue
		}
		if patternStr[i] == '(' {
			if i+1 < len(patternStr) && patternStr[i+1] == '?' {
				// Check what follows (?
				if i+2 < len(patternStr) && patternStr[i+2] == '<' && i+3 < len(patternStr) && patternStr[i+3] != '=' && patternStr[i+3] != '!' {
					// Named group (?<name>...) - this is a capturing group
					nameStart := i + 3
					nameEnd := nameStart
					for nameEnd < len(patternStr) && patternStr[nameEnd] != '>' {
						nameEnd++
					}
					name := patternStr[nameStart:nameEnd]
					patternOrder = append(patternOrder, groupInfo{isNamed: true, name: name})
					namedCounter++
					i = nameEnd + 1
					continue
				}
				// (?:...) (?=...) (?!...) (?<=...) (?<!...) (?>...) etc. - non-capturing
				i += 2
				continue
			}
			// Plain (...) - unnamed capturing group
			patternOrder = append(patternOrder, groupInfo{isNamed: false})
			unnamedCounter++
			i++
			continue
		}
		i++
	}

	// Now build the mapping.
	// patternOrder gives us the PHP left-to-right order of groups (PHP 1-based).
	// We need to map each to a regexp2 group index:
	//   - Unnamed groups are regexp2 indices 1, 2, ..., numUnnamed (in pattern order)
	//   - Named groups are regexp2 indices numUnnamed+1, numUnnamed+2, ... (in pattern order)
	// Since both unnamed and named groups are ordered by their pattern position within
	// their respective types, we can use counters.

	phpOrder := make([]int, 0, len(groups))
	phpOrder = append(phpOrder, 0) // PHP group 0 = full match = regexp2 group 0

	unnamedIdx := 1            // regexp2 index for next unnamed group
	namedIdx := numUnnamed + 1 // regexp2 index for next named group

	for _, gi := range patternOrder {
		if gi.isNamed {
			phpOrder = append(phpOrder, namedIdx)
			namedIdx++
		} else {
			phpOrder = append(phpOrder, unnamedIdx)
			unnamedIdx++
		}
	}

	return phpOrder
}
