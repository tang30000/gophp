package evaluator

import (
	"github.com/tang30000/gophp/pkg/lexer"
	"github.com/tang30000/gophp/pkg/object"
	"github.com/tang30000/gophp/pkg/token"
	"strings"
)

// countNewlines counts the number of newline characters in a string
func countNewlines(s string) int {
	return strings.Count(s, "\n")
}

// PHP token ID constants (PHP 8.x values)
const (
	phpT_INLINE_HTML         = 311
	phpT_OPEN_TAG            = 388
	phpT_OPEN_TAG_WITH_ECHO  = 389
	phpT_CLOSE_TAG           = 385
	phpT_ECHO                = 324
	phpT_VARIABLE            = 309
	phpT_STRING              = 312
	phpT_LNUMBER             = 308
	phpT_DNUMBER             = 310
	phpT_CONSTANT_STRING     = 313
	phpT_ENCAPSED_STRING     = 314
	phpT_WHITESPACE          = 379
	phpT_COMMENT             = 380
	phpT_DOC_COMMENT         = 381
	phpT_IF                  = 330
	phpT_ELSE                = 326
	phpT_ELSEIF              = 327
	phpT_WHILE               = 346
	phpT_FOR                 = 328
	phpT_FOREACH             = 329
	phpT_FUNCTION            = 334
	phpT_RETURN              = 348
	phpT_CLASS               = 361
	phpT_NEW                 = 340
	phpT_ISSET               = 336
	phpT_UNSET               = 344
	phpT_EMPTY               = 325
	phpT_LIST                = 338
	phpT_ARRAY               = 360
	phpT_AS                  = 357
	phpT_SWITCH              = 342
	phpT_CASE                = 358
	phpT_DEFAULT             = 359
	phpT_BREAK               = 349
	phpT_CONTINUE            = 350
	phpT_NS_SEPARATOR        = 390
	phpT_DOUBLE_ARROW        = 382
	phpT_OBJECT_OPERATOR     = 383
	phpT_DOUBLE_COLON        = 384
	phpT_CURLY_OPEN          = 386
	phpT_STRING_VARNAME      = 316
	phpT_DOLLAR_OPEN_CURLY   = 315
	phpT_SEMICOLON           = 396
	phpT_NULL                = 397
	phpT_TRUE                = 398
	phpT_FALSE               = 399
	phpT_AND_EQUAL           = 272
	phpT_OR_EQUAL            = 273
	phpT_XOR_EQUAL           = 274
	phpT_CONCAT_EQUAL        = 275
	phpT_BOOLEAN_AND         = 279
	phpT_BOOLEAN_OR          = 278
	phpT_IS_EQUAL            = 283
	phpT_IS_NOT_EQUAL        = 284
	phpT_IS_IDENTICAL        = 285
	phpT_IS_NOT_IDENTICAL    = 286
	phpT_IS_SMALLER_OR_EQUAL = 288
	phpT_IS_GREATER_OR_EQUAL = 289
	phpT_PLUS_EQUAL          = 270
	phpT_MINUS_EQUAL         = 271
	phpT_MUL_EQUAL           = 276
	phpT_DIV_EQUAL           = 277
	phpT_STATIC              = 365
	phpT_ABSTRACT            = 366
	phpT_FINAL               = 367
	phpT_PRIVATE             = 368
	phpT_PROTECTED           = 369
	phpT_PUBLIC              = 370
	phpT_INTERFACE           = 362
	phpT_EXTENDS             = 363
	phpT_IMPLEMENTS          = 364
	phpT_NAMESPACE           = 387
	phpT_USE                 = 341
	phpT_CONST               = 343
	phpT_TRY                 = 345
	phpT_CATCH               = 347
	phpT_THROW               = 351
	phpT_DO                  = 352
	phpT_INSTANCEOF          = 353
	phpT_YIELD               = 354
	phpT_POW                 = 395
	phpT_SPACESHIP           = 394
	phpT_COALESCE            = 393
	phpT_ELLIPSIS            = 392
	phpT_TRAIT               = 371
	phpT_MATCH               = 391
	phpT_ENUM                = 372
	phpT_FN                  = 373
	phpT_NAMED_ARG           = 400
)

// tokenNameMap maps PHP token IDs to their names
var tokenNameMap = map[int]string{
	phpT_INLINE_HTML:        "T_INLINE_HTML",
	phpT_OPEN_TAG:           "T_OPEN_TAG",
	phpT_OPEN_TAG_WITH_ECHO: "T_OPEN_TAG_WITH_ECHO",
	phpT_CLOSE_TAG:          "T_CLOSE_TAG",
	phpT_ECHO:               "T_ECHO",
	phpT_VARIABLE:           "T_VARIABLE",
	phpT_STRING:             "T_STRING",
	phpT_LNUMBER:            "T_LNUMBER",
	phpT_DNUMBER:            "T_DNUMBER",
	phpT_CONSTANT_STRING:    "T_CONSTANT_ENCAPSED_STRING",
	phpT_ENCAPSED_STRING:    "T_ENCAPSED_AND_WHITESPACE",
	phpT_WHITESPACE:         "T_WHITESPACE",
	phpT_COMMENT:            "T_COMMENT",
	phpT_DOC_COMMENT:        "T_DOC_COMMENT",
	phpT_IF:                 "T_IF",
	phpT_ELSE:               "T_ELSE",
	phpT_ELSEIF:             "T_ELSEIF",
	phpT_WHILE:              "T_WHILE",
	phpT_FOR:                "T_FOR",
	phpT_FOREACH:            "T_FOREACH",
	phpT_FUNCTION:           "T_FUNCTION",
	phpT_RETURN:             "T_RETURN",
	phpT_CLASS:              "T_CLASS",
	phpT_NEW:                "T_NEW",
	phpT_ISSET:              "T_ISSET",
	phpT_UNSET:              "T_UNSET",
	phpT_EMPTY:              "T_EMPTY",
	phpT_LIST:               "T_LIST",
	phpT_ARRAY:              "T_ARRAY",
	phpT_AS:                 "T_AS",
	phpT_SWITCH:             "T_SWITCH",
	phpT_CASE:               "T_CASE",
	phpT_DEFAULT:            "T_DEFAULT",
	phpT_BREAK:              "T_BREAK",
	phpT_CONTINUE:           "T_CONTINUE",
	phpT_NS_SEPARATOR:       "T_NS_SEPARATOR",
	phpT_DOUBLE_ARROW:       "T_DOUBLE_ARROW",
	phpT_OBJECT_OPERATOR:    "T_OBJECT_OPERATOR",
	phpT_DOUBLE_COLON:       "T_PAAMAYIM_NEKUDOTAYIM",
	phpT_STATIC:             "T_STATIC",
	phpT_ABSTRACT:           "T_ABSTRACT",
	phpT_FINAL:              "T_FINAL",
	phpT_PRIVATE:            "T_PRIVATE",
	phpT_PROTECTED:          "T_PROTECTED",
	phpT_PUBLIC:             "T_PUBLIC",
	phpT_INTERFACE:          "T_INTERFACE",
	phpT_EXTENDS:            "T_EXTENDS",
	phpT_IMPLEMENTS:         "T_IMPLEMENTS",
	phpT_NAMESPACE:          "T_NAMESPACE",
	phpT_USE:                "T_USE",
	phpT_CONST:              "T_CONST",
	phpT_TRY:                "T_TRY",
	phpT_CATCH:              "T_CATCH",
	phpT_THROW:              "T_THROW",
	phpT_DO:                 "T_DO",
	phpT_INSTANCEOF:         "T_INSTANCEOF",
	phpT_YIELD:              "T_YIELD",
	phpT_TRAIT:              "T_TRAIT",
	phpT_FN:                 "T_FN",
	phpT_MATCH:              "T_MATCH",
	phpT_ENUM:               "T_ENUM",
	phpT_BOOLEAN_AND:        "T_BOOLEAN_AND",
	phpT_BOOLEAN_OR:         "T_BOOLEAN_OR",
	phpT_IS_EQUAL:           "T_IS_EQUAL",
	phpT_IS_NOT_EQUAL:       "T_IS_NOT_EQUAL",
	phpT_IS_IDENTICAL:       "T_IS_IDENTICAL",
	phpT_IS_NOT_IDENTICAL:   "T_IS_NOT_IDENTICAL",
}

// mapGoPHPTokenToPhpID maps GoPHP's internal token types to PHP token IDs
func mapGoPHPTokenToPhpID(t token.TokenType) int {
	switch t {
	case token.T_INLINE_HTML:
		return phpT_INLINE_HTML
	case token.T_VARIABLE:
		return phpT_VARIABLE
	case token.IDENT:
		return phpT_STRING
	case token.INT:
		return phpT_LNUMBER
	case token.FLOAT:
		return phpT_DNUMBER
	case token.STRING, token.STRING_SINGLE:
		return phpT_CONSTANT_STRING
	case token.T_ECHO:
		return phpT_ECHO
	case token.T_IF:
		return phpT_IF
	case token.T_ELSE:
		return phpT_ELSE
	case token.T_ELSEIF:
		return phpT_ELSEIF
	case token.T_WHILE:
		return phpT_WHILE
	case token.T_FOR:
		return phpT_FOR
	case token.T_FOREACH:
		return phpT_FOREACH
	case token.T_FUNCTION:
		return phpT_FUNCTION
	case token.T_RETURN:
		return phpT_RETURN
	case token.T_CLASS:
		return phpT_CLASS
	case token.T_NEW:
		return phpT_NEW
	case token.T_STATIC:
		return phpT_STATIC
	case token.T_ABSTRACT:
		return phpT_ABSTRACT
	case token.T_FINAL:
		return phpT_FINAL
	case token.T_PRIVATE:
		return phpT_PRIVATE
	case token.T_PROTECTED:
		return phpT_PROTECTED
	case token.T_PUBLIC:
		return phpT_PUBLIC
	case token.T_INTERFACE:
		return phpT_INTERFACE
	case token.T_EXTENDS:
		return phpT_EXTENDS
	case token.T_IMPLEMENTS:
		return phpT_IMPLEMENTS
	case token.T_NAMESPACE:
		return phpT_NAMESPACE
	case token.T_USE:
		return phpT_USE
	case token.T_AS:
		return phpT_AS
	case token.T_CONST:
		return phpT_CONST
	case token.T_TRY:
		return phpT_TRY
	case token.T_CATCH:
		return phpT_CATCH
	case token.T_THROW:
		return phpT_THROW
	case token.T_DO:
		return phpT_DO
	case token.T_INSTANCEOF:
		return phpT_INSTANCEOF
	case token.T_SWITCH:
		return phpT_SWITCH
	case token.T_CASE:
		return phpT_CASE
	case token.T_DEFAULT:
		return phpT_DEFAULT
	case token.T_BREAK:
		return phpT_BREAK
	case token.T_CONTINUE:
		return phpT_CONTINUE
	case token.T_ISSET:
		return phpT_ISSET
	case token.T_UNSET:
		return phpT_UNSET
	case token.T_EMPTY:
		return phpT_EMPTY
	case token.T_LIST:
		return phpT_LIST
	case token.T_ARRAY:
		return phpT_ARRAY
	case token.T_TRAIT:
		return phpT_TRAIT
	case token.T_FN:
		return phpT_FN
	case token.T_MATCH:
		return phpT_MATCH
	case token.T_YIELD:
		return phpT_YIELD
	case token.T_NS_SEPARATOR:
		return phpT_NS_SEPARATOR
	case token.DOUBLE_ARROW:
		return phpT_DOUBLE_ARROW
	case token.T_OBJECT_OPERATOR:
		return phpT_OBJECT_OPERATOR
	case token.T_PAAMAYIM_NEKUDOTAYIM:
		return phpT_DOUBLE_COLON
	case token.AND:
		return phpT_BOOLEAN_AND
	case token.OR:
		return phpT_BOOLEAN_OR
	case token.EQ:
		return phpT_IS_EQUAL
	case token.NOT_EQ:
		return phpT_IS_NOT_EQUAL
	case token.EQ_STRICT:
		return phpT_IS_IDENTICAL
	case token.NOT_EQ_STRICT:
		return phpT_IS_NOT_IDENTICAL
	case token.LTE:
		return phpT_IS_SMALLER_OR_EQUAL
	case token.GTE:
		return phpT_IS_GREATER_OR_EQUAL
	case token.PLUS_ASSIGN:
		return phpT_PLUS_EQUAL
	case token.MINUS_ASSIGN:
		return phpT_MINUS_EQUAL
	case token.ASTERISK_ASSIGN:
		return phpT_MUL_EQUAL
	case token.SLASH_ASSIGN:
		return phpT_DIV_EQUAL
	case token.DOT_ASSIGN:
		return phpT_CONCAT_EQUAL
	case token.AMPERSAND_ASSIGN:
		return phpT_AND_EQUAL
	case token.OR_ASSIGN:
		return phpT_OR_EQUAL
	case token.XOR_ASSIGN:
		return phpT_XOR_EQUAL
	case token.T_ELLIPSIS:
		return phpT_ELLIPSIS
	case token.COALESCE:
		return phpT_COALESCE
	case token.SPACESHIP:
		return phpT_SPACESHIP
	case token.POW:
		return phpT_POW
	default:
		return phpT_STRING
	}
}

// singleCharTokens are tokens that should be returned as plain strings, not arrays
var singleCharTokens = map[string]bool{
	"{": true, "}": true, "(": true, ")": true, "[": true, "]": true,
	";": true, ",": true, ".": true, "=": true, "+": true, "-": true,
	"*": true, "/": true, "%": true, "!": true, "<": true, ">": true,
	"&": true, "|": true, "^": true, "~": true, "@": true, "?": true,
	":": true, "$": true, "\"": true, "'": true, "`": true, "#": true,
}

func registerTokenBuiltins(builtins map[string]*object.Builtin) {
	builtins["token_get_all"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.NewArray(nil)
			}
			eval := params.Context.(*Evaluator)
			source := eval.objectToString(params.Args[0], params.Env, params.Writer)
			if source == "" {
				return object.NewArray(nil)
			}

			// Manual scanning approach: PHP's token_get_all must produce
			// T_OPEN_TAG / T_OPEN_TAG_WITH_ECHO / T_CLOSE_TAG tokens.
			// GoPHP's lexer consumes these internally, so we must handle
			// them ourselves by splitting the source at PHP tag boundaries.
			var tokens []object.Object
			pos := 0
			line := 1

			for pos < len(source) {
				// Look for next PHP open tag
				phpStart := -1
				isEchoTag := false
				for i := pos; i < len(source); i++ {
					if i+5 <= len(source) && source[i:i+5] == "<?php" {
						phpStart = i
						break
					}
					if i+3 <= len(source) && source[i:i+3] == "<?=" {
						phpStart = i
						isEchoTag = true
						break
					}
				}

				if phpStart == -1 {
					// No more PHP tags — rest is inline HTML
					if pos < len(source) {
						html := source[pos:]
						if html != "" {
							tokens = append(tokens, object.NewArray([]object.Object{
								&object.Integer{Value: int64(phpT_INLINE_HTML)},
								&object.String{Value: html},
								&object.Integer{Value: int64(line)},
							}))
							line += countNewlines(html)
						}
					}
					break
				}

				// Emit inline HTML before this PHP tag
				if phpStart > pos {
					html := source[pos:phpStart]
					tokens = append(tokens, object.NewArray([]object.Object{
						&object.Integer{Value: int64(phpT_INLINE_HTML)},
						&object.String{Value: html},
						&object.Integer{Value: int64(line)},
					}))
					line += countNewlines(html)
				}

				if isEchoTag {
					// <?= tag
					tokens = append(tokens, object.NewArray([]object.Object{
						&object.Integer{Value: int64(phpT_OPEN_TAG_WITH_ECHO)},
						&object.String{Value: "<?="},
						&object.Integer{Value: int64(line)},
					}))
					pos = phpStart + 3
				} else {
					// <?php tag — include trailing whitespace as part of the tag
					tagEnd := phpStart + 5
					// PHP includes exactly one whitespace after "<?php" in the T_OPEN_TAG token
					if tagEnd < len(source) && (source[tagEnd] == ' ' || source[tagEnd] == '\t' || source[tagEnd] == '\n' || source[tagEnd] == '\r') {
						if source[tagEnd] == '\r' && tagEnd+1 < len(source) && source[tagEnd+1] == '\n' {
							tagEnd += 2
						} else {
							tagEnd++
						}
					}
					tagText := source[phpStart:tagEnd]
					tokens = append(tokens, object.NewArray([]object.Object{
						&object.Integer{Value: int64(phpT_OPEN_TAG)},
						&object.String{Value: tagText},
						&object.Integer{Value: int64(line)},
					}))
					line += countNewlines(tagText)
					pos = tagEnd
				}

				// Find matching ?> close tag (or end of string)
				closePos := -1
				// Track nesting of strings to avoid matching ?> inside strings
				inSingleQuote := false
				inDoubleQuote := false
				for i := pos; i < len(source); i++ {
					ch := source[i]
					if inSingleQuote {
						if ch == '\\' && i+1 < len(source) {
							i++ // skip escaped char
							continue
						}
						if ch == '\'' {
							inSingleQuote = false
						}
						continue
					}
					if inDoubleQuote {
						if ch == '\\' && i+1 < len(source) {
							i++ // skip escaped char
							continue
						}
						if ch == '"' {
							inDoubleQuote = false
						}
						continue
					}
					if ch == '\'' {
						inSingleQuote = true
						continue
					}
					if ch == '"' {
						inDoubleQuote = true
						continue
					}
					if ch == '?' && i+1 < len(source) && source[i+1] == '>' {
						closePos = i
						break
					}
				}

				// Tokenize the PHP code between open and close tags
				var phpCode string
				if closePos == -1 {
					phpCode = source[pos:]
					pos = len(source)
				} else {
					phpCode = source[pos:closePos]
					pos = closePos
				}

				if len(phpCode) > 0 {
					// Use lexer to tokenize the PHP code portion
					// We wrap it with <?php ... to make the lexer happy
					wrappedCode := "<?php " + phpCode
					l := lexer.New(wrappedCode)
					for {
						tok := l.NextToken()
						if tok.Type == token.EOF {
							break
						}

						literal := tok.Literal
						if literal == "" {
							literal = string(tok.Type)
						}

						// Skip T_INLINE_HTML that the lexer might produce
						if tok.Type == token.T_INLINE_HTML {
							continue
						}

						// Single-character tokens
						if len(literal) == 1 && singleCharTokens[literal] {
							tokens = append(tokens, &object.String{Value: literal})
							continue
						}

						// GoPHP's lexer strips quotes from string literals,
						// but PHP's token_get_all includes them in T_CONSTANT_ENCAPSED_STRING
						if tok.Type == token.STRING {
							literal = "\"" + literal + "\""
						} else if tok.Type == token.STRING_SINGLE {
							literal = "'" + literal + "'"
						}

						phpID := mapGoPHPTokenToPhpID(tok.Type)
						tokens = append(tokens, object.NewArray([]object.Object{
							&object.Integer{Value: int64(phpID)},
							&object.String{Value: literal},
							&object.Integer{Value: int64(line + tok.Line - 1)},
						}))
					}
					line += countNewlines(phpCode)
				}

				// Emit T_CLOSE_TAG if we found ?>
				if closePos != -1 {
					// Close tag includes optional trailing newline
					closeEnd := closePos + 2
					if closeEnd < len(source) && source[closeEnd] == '\n' {
						closeEnd++
					} else if closeEnd+1 < len(source) && source[closeEnd] == '\r' && source[closeEnd+1] == '\n' {
						closeEnd += 2
					} else if closeEnd < len(source) && source[closeEnd] == '\r' {
						closeEnd++
					}
					closeText := source[closePos:closeEnd]
					tokens = append(tokens, object.NewArray([]object.Object{
						&object.Integer{Value: int64(phpT_CLOSE_TAG)},
						&object.String{Value: closeText},
						&object.Integer{Value: int64(line)},
					}))
					line += countNewlines(closeText)
					pos = closeEnd
				}
			}

			return object.NewArray(tokens)
		},
	}

	builtins["token_name"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: "UNKNOWN"}
			}
			id := toInt64(params.Args[0])
			if name, ok := tokenNameMap[int(id)]; ok {
				return &object.String{Value: name}
			}
			return &object.String{Value: "UNKNOWN"}
		},
	}
}

// isKeywordToken checks if a GoPHP token type is a keyword
func isKeywordToken(t token.TokenType) bool {
	switch t {
	case token.T_IF, token.T_ELSE, token.T_ELSEIF,
		token.T_WHILE, token.T_FOR, token.T_FOREACH,
		token.T_FUNCTION, token.T_RETURN,
		token.T_CLASS, token.T_NEW,
		token.T_STATIC, token.T_ABSTRACT, token.T_FINAL,
		token.T_PRIVATE, token.T_PROTECTED, token.T_PUBLIC,
		token.T_INTERFACE, token.T_EXTENDS, token.T_IMPLEMENTS,
		token.T_NAMESPACE, token.T_USE, token.T_AS,
		token.T_CONST, token.T_TRY, token.T_CATCH,
		token.T_THROW, token.T_DO, token.T_INSTANCEOF,
		token.T_SWITCH, token.T_CASE, token.T_DEFAULT,
		token.T_BREAK, token.T_CONTINUE,
		token.T_ISSET, token.T_UNSET, token.T_EMPTY,
		token.T_LIST, token.T_ARRAY,
		token.T_TRAIT, token.T_FN, token.T_MATCH,
		token.T_YIELD, token.T_ECHO:
		return true
	}
	return false
}
