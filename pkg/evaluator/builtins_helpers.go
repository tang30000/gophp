package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
	"os"
	"strings"
)

// buildStatHash builds a PHP stat()-compatible hash from a file info.
// Returns both numeric-indexed and string-keyed entries like PHP's stat().
func buildStatHash(e *Evaluator, info os.FileInfo) *object.Hash {
	res := object.NewHash()
	size := info.Size()
	modTime := info.ModTime().Unix()

	mode := int64(0)
	if info.IsDir() {
		mode = 0o40755
	} else {
		mode = 0o100644
	}

	// Numeric indices (PHP stat() returns both numeric and named keys)
	e.setHashValue(res, "0", &object.Integer{Value: 0})        // dev
	e.setHashValue(res, "1", &object.Integer{Value: 0})        // ino
	e.setHashValue(res, "2", &object.Integer{Value: mode})     // mode
	e.setHashValue(res, "3", &object.Integer{Value: 1})        // nlink
	e.setHashValue(res, "4", &object.Integer{Value: 0})        // uid
	e.setHashValue(res, "5", &object.Integer{Value: 0})        // gid
	e.setHashValue(res, "6", &object.Integer{Value: -1})       // rdev
	e.setHashValue(res, "7", &object.Integer{Value: size})     // size
	e.setHashValue(res, "8", &object.Integer{Value: modTime})  // atime
	e.setHashValue(res, "9", &object.Integer{Value: modTime})  // mtime
	e.setHashValue(res, "10", &object.Integer{Value: modTime}) // ctime
	e.setHashValue(res, "11", &object.Integer{Value: -1})      // blksize
	e.setHashValue(res, "12", &object.Integer{Value: -1})      // blocks

	// Named keys
	e.setHashValue(res, "dev", &object.Integer{Value: 0})
	e.setHashValue(res, "ino", &object.Integer{Value: 0})
	e.setHashValue(res, "mode", &object.Integer{Value: mode})
	e.setHashValue(res, "nlink", &object.Integer{Value: 1})
	e.setHashValue(res, "uid", &object.Integer{Value: 0})
	e.setHashValue(res, "gid", &object.Integer{Value: 0})
	e.setHashValue(res, "rdev", &object.Integer{Value: -1})
	e.setHashValue(res, "size", &object.Integer{Value: size})
	e.setHashValue(res, "atime", &object.Integer{Value: modTime})
	e.setHashValue(res, "mtime", &object.Integer{Value: modTime})
	e.setHashValue(res, "ctime", &object.Integer{Value: modTime})
	e.setHashValue(res, "blksize", &object.Integer{Value: -1})
	e.setHashValue(res, "blocks", &object.Integer{Value: -1})

	return res
}

// parseINI parses an INI-format string and returns a PHP hash/array.
// processSections=true groups keys by [section] headers.
func parseINI(eval *Evaluator, env *object.Environment, content string, processSections bool) object.Object {
	result := object.NewHash()
	var currentSection *object.Hash
	if processSections {
		currentSection = nil
	}

	lines := strings.Split(content, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		// Skip empty lines and comments
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		// Section header
		if line[0] == '[' {
			end := strings.IndexByte(line, ']')
			if end > 0 {
				sectionName := strings.TrimSpace(line[1:end])
				if processSections {
					currentSection = object.NewHash()
					eval.setHashValue(result, sectionName, currentSection)
				}
			}
			continue
		}
		// Key=value pair
		eqPos := strings.IndexByte(line, '=')
		if eqPos < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eqPos])
		value := strings.TrimSpace(line[eqPos+1:])
		// Remove surrounding quotes
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		// Convert special values
		var phpVal object.Object
		switch strings.ToLower(value) {
		case "true", "on", "yes":
			phpVal = &object.String{Value: "1"}
		case "false", "off", "no", "none", "":
			phpVal = &object.String{Value: ""}
		case "null":
			phpVal = &object.String{Value: ""}
		default:
			phpVal = &object.String{Value: value}
		}

		if processSections && currentSection != nil {
			eval.setHashValue(currentSection, key, phpVal)
		} else {
			eval.setHashValue(result, key, phpVal)
		}
	}

	return result
}
