package lexer

import (
	"github.com/tang30000/gophp/pkg/token"
	"strings"
)

type Lexer struct {
	input        string
	position     int
	readPosition int
	ch           byte
	inPhpMode    bool
	Line         int
	Column       int
	Filename     string
}

func New(input string) *Lexer {
	l := &Lexer{input: input, Line: 1, Column: 0, Filename: "standard input"}
	l.readChar()
	return l
}

func (l *Lexer) SetFilename(filename string) {
	l.Filename = filename
}

func (l *Lexer) SetPHPMode(mode bool) {
	l.inPhpMode = mode
}

func (l *Lexer) readChar() {
	if l.readPosition >= len(l.input) {
		l.ch = 0
	} else {
		l.ch = l.input[l.readPosition]
	}
	if l.ch == '\n' {
		l.Line++
		l.Column = 0
	} else {
		l.Column++
	}
	l.position = l.readPosition
	l.readPosition++
}

func (l *Lexer) peekChar() byte {
	if l.readPosition >= len(l.input) {
		return 0
	}
	return l.input[l.readPosition]
}

// (cleaned comment)
func (l *Lexer) peekTwoChar() byte {
	if l.readPosition+1 >= len(l.input) {
		return 0
	}
	return l.input[l.readPosition+1]
}

func (l *Lexer) NextToken() token.Token {
	var tok token.Token
	tok.Filename = l.Filename

	if !l.inPhpMode {
		// Literal Mode: Read everything as HTML until we see <?
		if l.ch == 0 {
			tok.Type = token.EOF
			tok.Literal = ""
			tok.Line = l.Line
			tok.Column = l.Column
			return tok
		}

		if l.ch == '<' && l.peekChar() == '?' {
			l.readChar() // eat <
			l.readChar() // eat ?
			// Short echo tag <?=
			if l.ch == '=' {
				l.inPhpMode = true
				tok.Type = token.T_ECHO
				tok.Literal = "echo"
				tok.Line = l.Line
				tok.Column = l.Column
				l.readChar() // eat =
				return tok
			}
			// Look for 'php'
			if l.ch == 'p' && l.peekChar() == 'h' {
				l.readChar() // eat p
				l.readChar() // eat h
				if l.ch == 'p' {
					l.readChar() // eat p
				}
			}
			l.inPhpMode = true
			return l.NextToken()
		}

		tok.Type = token.T_INLINE_HTML
		tok.Literal = l.readInlineHTML()
		tok.Line = l.Line
		tok.Column = l.Column
		return tok
	}

	// PHP Mode: Parse tokens as usual
	l.skipWhitespace()

	switch l.ch {
	case '?':
		if l.peekChar() == '>' {
			l.readChar() // eat ?
			l.readChar() // eat >
			l.inPhpMode = false
			return l.NextToken()
		}
		if l.peekChar() == '-' && l.peekTwoChar() == '>' {
			// Null-safe object operator ?->
			line, col := l.Line, l.Column
			l.readChar() // consume -
			l.readChar() // consume >
			tok = token.Token{Filename: l.Filename,
				Type: token.T_NULLSAFE_OBJECT_OPERATOR, Literal: "?->", Line: line, Column: col}
		} else if l.peekChar() == '?' {
			line, col := l.Line, l.Column
			l.readChar() // consume first ?
			l.readChar() // consume second ?
			if l.ch == '=' {
				tok = token.Token{Filename: l.Filename,
					Type: token.COALESCE_ASSIGN, Literal: "??=", Line: line, Column: col}
			} else {
				return token.Token{Filename: l.Filename,
					Type: token.COALESCE, Literal: "??", Line: line, Column: col}
			}
		} else {
			tok = l.newToken(token.QUESTION, l.ch, l.Line, l.Column)
		}
	case '<':
		if l.peekChar() == '=' {
			if l.peekTwoChar() == '>' {
				// Spaceship operator <=>
				line, col := l.Line, l.Column
				l.readChar() // eat =
				l.readChar() // eat >
				tok = token.Token{Filename: l.Filename,
					Type: token.SPACESHIP, Literal: "<=>", Line: line, Column: col}
			} else {
				line, col := l.Line, l.Column
				l.readChar()
				tok = token.Token{Filename: l.Filename,
					Type: token.LTE, Literal: "<=", Line: line, Column: col}
			}
		} else if l.peekChar() == '<' {
			if l.peekTwoChar() == '<' {
				line, col := l.Line, l.Column
				l.readChar() // eat second <
				l.readChar() // eat third <
				l.readChar() // move past third <
				return l.readHeredoc(line, col)
			}
			line, col := l.Line, l.Column
			l.readChar()
			if l.peekChar() == '=' {
				l.readChar()
				tok = token.Token{Filename: l.Filename,
					Type: token.SHL_ASSIGN, Literal: "<<=", Line: line, Column: col}
			} else {
				tok = token.Token{Filename: l.Filename,
					Type: token.SHL, Literal: "<<", Line: line, Column: col}
			}
		} else {
			tok = l.newToken(token.LT, l.ch, l.Line, l.Column)
		}
	case '=':
		if l.peekChar() == '=' {
			if l.peekTwoChar() == '=' {
				line, col := l.Line, l.Column
				l.readChar()
				l.readChar()
				tok = token.Token{Filename: l.Filename,
					Type: token.EQ_STRICT, Literal: "===", Line: line, Column: col}
				l.readChar()
				return tok
			} else {
				line, col := l.Line, l.Column
				l.readChar()
				tok = token.Token{Filename: l.Filename,
					Type: token.EQ, Literal: "==", Line: line, Column: col}
				l.readChar()
				return tok
			}
		} else if l.peekChar() == '>' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.DOUBLE_ARROW, Literal: "=>", Line: line, Column: col}
			l.readChar()
			return tok
		} else {
			tok = l.newToken(token.ASSIGN, l.ch, l.Line, l.Column)
		}
	case '!':
		if l.peekChar() == '=' {
			if l.peekTwoChar() == '=' {
				line, col := l.Line, l.Column
				l.readChar()
				l.readChar()
				tok = token.Token{Filename: l.Filename,
					Type: token.NOT_EQ_STRICT, Literal: "!==", Line: line, Column: col}
			} else {
				line, col := l.Line, l.Column
				l.readChar()
				tok = token.Token{Filename: l.Filename,
					Type: token.NOT_EQ, Literal: "!=", Line: line, Column: col}
			}
		} else {
			tok = l.newToken(token.BANG, l.ch, l.Line, l.Column)
		}

	case '+':
		if l.peekChar() == '+' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.INC, Literal: "++", Line: line, Column: col}
		} else if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.PLUS_ASSIGN, Literal: "+=", Line: line, Column: col}
		} else {
			tok = l.newToken(token.PLUS, l.ch, l.Line, l.Column)
		}
	case '~':
		tok = l.newToken(token.BITWISE_NOT, l.ch, l.Line, l.Column)
	case '-':
		if l.peekChar() == '-' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.DEC, Literal: "--", Line: line, Column: col}
		} else if l.peekChar() == '>' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.T_OBJECT_OPERATOR, Literal: "->", Line: line, Column: col}
		} else if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.MINUS_ASSIGN, Literal: "-=", Line: line, Column: col}
		} else {
			tok = l.newToken(token.MINUS, l.ch, l.Line, l.Column)
		}

	case '/':
		if l.peekChar() == '/' {
			l.skipUntilNewline()
			return l.NextToken()
		}
		if l.peekChar() == '*' {
			l.skipMultiLineComment()
			return l.NextToken()
		}
		if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.SLASH_ASSIGN, Literal: "/=", Line: line, Column: col}
		} else {
			tok = l.newToken(token.SLASH, l.ch, l.Line, l.Column)
		}
	case '#':
		l.skipUntilNewline()
		return l.NextToken()
	case '*':
		// **, **=
		if l.peekChar() == '*' {
			line, col := l.Line, l.Column
			l.readChar() // consume first * (current is *, next was *, now current is *)
			if l.peekChar() == '=' {
				l.readChar() // consume second *
				tok = token.Token{Filename: l.Filename,
					Type: token.POW_ASSIGN, Literal: "**=", Line: line, Column: col}
			} else {
				tok = token.Token{Filename: l.Filename,
					Type: token.POW, Literal: "**", Line: line, Column: col}
			}
		} else if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.ASTERISK_ASSIGN, Literal: "*=", Line: line, Column: col}
		} else {
			tok = l.newToken(token.ASTERISK, l.ch, l.Line, l.Column)
		}
	case '%':
		if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.MOD_ASSIGN, Literal: "%=", Line: line, Column: col}
		} else {
			tok = l.newToken(token.MOD, l.ch, l.Line, l.Column)
		}
	case '>':
		if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.GTE, Literal: ">=", Line: line, Column: col}
		} else if l.peekChar() == '>' {
			line, col := l.Line, l.Column
			l.readChar()
			if l.peekChar() == '=' {
				l.readChar()
				tok = token.Token{Filename: l.Filename,
					Type: token.SHR_ASSIGN, Literal: ">>=", Line: line, Column: col}
			} else {
				tok = token.Token{Filename: l.Filename,
					Type: token.SHR, Literal: ">>", Line: line, Column: col}
			}
		} else {
			tok = l.newToken(token.GT, l.ch, l.Line, l.Column)
		}
	case ';':
		tok = l.newToken(token.SEMICOLON, l.ch, l.Line, l.Column)
	case '@':
		tok = l.newToken(token.AT, l.ch, l.Line, l.Column)
	case '&':
		if l.peekChar() == '&' {
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.AND, Literal: "&&", Line: l.Line, Column: l.Column - 1}
			l.readChar()
			return tok
		} else if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.AMPERSAND_ASSIGN, Literal: "&=", Line: line, Column: col}
		} else {
			tok = l.newToken(token.AMPERSAND, l.ch, l.Line, l.Column)
		}
	case '|':
		if l.peekChar() == '|' {
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.OR, Literal: "||", Line: l.Line, Column: l.Column - 1}
			l.readChar()
			return tok
		} else if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.OR_ASSIGN, Literal: "|=", Line: line, Column: col}
		} else {
			tok = l.newToken(token.BITWISE_OR, l.ch, l.Line, l.Column)
		}
	case '^':
		if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.XOR_ASSIGN, Literal: "^=", Line: line, Column: col}
		} else {
			tok = l.newToken(token.BITWISE_XOR, l.ch, l.Line, l.Column)
		}
	case ':':
		if l.peekChar() == ':' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.T_PAAMAYIM_NEKUDOTAYIM, Literal: "::", Line: line, Column: col}
		} else {
			tok = l.newToken(token.COLON, l.ch, l.Line, l.Column)
		}
	case ',':
		tok = l.newToken(token.COMMA, l.ch, l.Line, l.Column)
	case '(':
		tok = l.newToken(token.LPAREN, l.ch, l.Line, l.Column)
	case ')':
		tok = l.newToken(token.RPAREN, l.ch, l.Line, l.Column)
	case '[':
		tok = l.newToken(token.LBRACKET, l.ch, l.Line, l.Column)
	case ']':
		tok = l.newToken(token.RBRACKET, l.ch, l.Line, l.Column)
	case '{':
		tok = l.newToken(token.LBRACE, l.ch, l.Line, l.Column)
	case '}':
		tok = l.newToken(token.RBRACE, l.ch, l.Line, l.Column)
	case '\\':
		tok = l.newToken(token.T_NS_SEPARATOR, l.ch, l.Line, l.Column)
	case '.':
		if l.peekChar() == '.' && l.peekTwoChar() == '.' {
			line, col := l.Line, l.Column
			l.readChar() // eat second .
			l.readChar() // eat third .
			tok = token.Token{Filename: l.Filename,
				Type: token.T_ELLIPSIS, Literal: "...", Line: line, Column: col}
		} else if l.peekChar() == '=' {
			line, col := l.Line, l.Column
			l.readChar()
			tok = token.Token{Filename: l.Filename,
				Type: token.DOT_ASSIGN, Literal: ".=", Line: line, Column: col}
		} else if isDigit(l.peekChar()) {
			line, col := l.Line, l.Column
			tok.Literal = l.readNumber()
			tok.Type = token.FLOAT
			tok.Line = line
			tok.Column = col
			return tok
		} else {
			tok = l.newToken(token.DOT, l.ch, l.Line, l.Column)
		}
	case '"', '\'':
		if l.ch == '"' {
			tok.Type = token.STRING
		} else {
			tok.Type = token.STRING_SINGLE
		}
		tok.Literal = l.readString(l.ch)
		tok.Line = l.Line
		tok.Column = l.Column
		l.readChar()
		return tok
	case '$':
		line, col := l.Line, l.Column
		tok.Type = token.T_VARIABLE
		tok.Literal = l.readVariable()
		tok.Line = line
		tok.Column = col
		return tok
	case 0:
		tok.Literal = ""
		tok.Type = token.EOF
		tok.Line = l.Line
		tok.Column = l.Column
	default:
		if isLetter(l.ch) {
			line, col := l.Line, l.Column
			tok.Literal = l.readIdentifier()
			tok.Type = token.LookupIdent(tok.Literal)
			tok.Line = line
			tok.Column = col
			return tok
		} else if isDigit(l.ch) {
			line, col := l.Line, l.Column
			tok.Literal = l.readNumber()
			tok.Line = line
			tok.Column = col
			isFloat := strings.Contains(tok.Literal, ".")
			if !strings.HasPrefix(tok.Literal, "0x") && !strings.HasPrefix(tok.Literal, "0X") &&
				!strings.HasPrefix(tok.Literal, "0b") && !strings.HasPrefix(tok.Literal, "0B") &&
				!strings.HasPrefix(tok.Literal, "0o") && !strings.HasPrefix(tok.Literal, "0O") {
				if strings.ContainsAny(tok.Literal, "eE") {
					isFloat = true
				}
			}

			if isFloat {
				tok.Type = token.FLOAT
			} else {
				tok.Type = token.INT
			}
			return tok
		} else {
			tok = l.newToken(token.ILLEGAL, l.ch, l.Line, l.Column)
		}
	}

	l.readChar()
	return tok
}

func (l *Lexer) readInlineHTML() string {
	position := l.position
	for l.ch != 0 {
		if l.ch == '<' && l.peekChar() == '?' {
			break
		}
		l.readChar()
	}
	return l.input[position:l.position]
}

func (l *Lexer) readIdentifier() string {
	position := l.position
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}
	return l.input[position:l.position]
}

func (l *Lexer) readVariable() string {
	position := l.position
	l.readChar()
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}
	return l.input[position:l.position]
}

func (l *Lexer) readNumber() string {
	position := l.position
	if l.ch == '0' {
		peek := l.peekChar()
		if peek == 'x' || peek == 'X' {
			l.readChar() // 0
			l.readChar() // x
			for isHexDigit(l.ch) {
				l.readChar()
			}
			return l.input[position:l.position]
		}
		if peek == 'b' || peek == 'B' {
			l.readChar() // 0
			l.readChar() // b
			for l.ch == '0' || l.ch == '1' {
				l.readChar()
			}
			return l.input[position:l.position]
		}
		if peek == 'o' || peek == 'O' {
			l.readChar() // 0
			l.readChar() // o
			for l.ch >= '0' && l.ch <= '7' {
				l.readChar()
			}
			return l.input[position:l.position]
		}
	}

	for isDigit(l.ch) {
		l.readChar()
	}
	if l.ch == '.' {
		l.readChar()
		for isDigit(l.ch) {
			l.readChar()
		}
	}

	// Scientific notation: 1e6, 1.5e-10
	if l.ch == 'e' || l.ch == 'E' {
		l.readChar()
		if l.ch == '+' || l.ch == '-' {
			l.readChar()
		}
		for isDigit(l.ch) {
			l.readChar()
		}
	}

	return l.input[position:l.position]
}

func (l *Lexer) readHeredoc(line, col int) token.Token {
	l.skipWhitespace() // Skip whitespace before identifier

	var identifier string
	var isNowdoc bool

	if l.ch == '\'' {
		isNowdoc = true
		l.readChar()
		identifier = l.readIdentifier()
		if l.ch == '\'' {
			l.readChar()
		}
	} else if l.ch == '"' {
		l.readChar()
		identifier = l.readIdentifier()
		if l.ch == '"' {
			l.readChar()
		}
	} else {
		identifier = l.readIdentifier()
	}

	// Skip until newline after the opening <<<IDENT
	for l.ch != '\n' && l.ch != '\r' && l.ch != 0 {
		l.readChar()
	}
	if l.ch == '\r' && l.peekChar() == '\n' {
		l.readChar()
	}
	if l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}

	var bodyLines []string
	var closingIndent string
	found := false

	for {
		if l.ch == 0 {
			break
		}

		linePos := l.position
		// Read one line
		for l.ch != '\n' && l.ch != '\r' && l.ch != 0 {
			l.readChar()
		}
		currentLine := l.input[linePos:l.position]

		// Check if this is the closing line
		trimmed := strings.TrimLeft(currentLine, " \t")
		indent := currentLine[:len(currentLine)-len(trimmed)]

		if strings.HasPrefix(trimmed, identifier) {
			rest := trimmed[len(identifier):]
			isComma := false
			if strings.HasPrefix(rest, ";") {
				rest = rest[1:]
			} else if strings.HasPrefix(rest, ",") {
				isComma = true
				rest = rest[1:]
			}
			if strings.TrimSpace(rest) == "" {
				// Found it!
				closingIndent = indent
				found = true
				if isComma {
					// Rewind position so the , becomes the next token
					// linePos is where the line started, identifier ends at linePos + len(indent) + len(identifier)
					rewindTo := linePos + len(indent) + len(identifier)
					l.position = rewindTo
					l.readPosition = rewindTo + 1
					l.ch = l.input[rewindTo]
				} else {
					// Consume the newline(s) after identifier (semicolon or bare)
					if l.ch == '\r' && l.peekChar() == '\n' {
						l.readChar()
					}
					if l.ch == '\n' || l.ch == '\r' {
						l.readChar()
					}
				}
				break
			}
		}

		// Not closing line, add to body
		bodyLines = append(bodyLines, currentLine)

		// Consume newline for the body line
		if l.ch == '\r' && l.peekChar() == '\n' {
			l.readChar()
		}
		if l.ch == '\n' || l.ch == '\r' {
			l.readChar()
		}
	}

	if !found {
		return token.Token{Type: token.ILLEGAL, Literal: "Unterminated heredoc", Line: line, Column: col, Filename: l.Filename}
	}

	// Process body: strip closingIndent from each line
	var finalContent strings.Builder
	for i, bLine := range bodyLines {
		if strings.HasPrefix(bLine, closingIndent) {
			finalContent.WriteString(bLine[len(closingIndent):])
		} else {
			finalContent.WriteString(bLine)
		}
		if i < len(bodyLines)-1 {
			// Add newline back (we normalize to \n for internal representation)
			finalContent.WriteString("\n")
		}
	}

	var tokType token.TokenType
	if isNowdoc {
		tokType = token.STRING_SINGLE
	} else {
		tokType = token.STRING
	}

	return token.Token{
		Type:     tokType,
		Literal:  finalContent.String(),
		Line:     line,
		Column:   col,
		Filename: l.Filename,
	}
}

func (l *Lexer) readString(quote byte) string {
	var out []byte
	l.readChar() // skip opening quote
	for l.ch != quote {
		if l.ch == '\\' {
			l.readChar()
			if quote == '"' {
				// (cleaned comment)
				out = append(out, '\\')
				out = append(out, l.ch)
			} else {
				// (cleaned comment)
				switch l.ch {
				case '\'':
					out = append(out, '\'')
				case '\\':
					out = append(out, '\\')
				default:
					out = append(out, '\\')
					out = append(out, l.ch)
				}
			}
		} else {
			out = append(out, l.ch)
		}
		l.readChar()
	}
	return string(out)
}

func (l *Lexer) skipMultiLineComment() {
	l.readChar()
	l.readChar()

	for l.ch != 0 {
		if l.ch == '*' && l.peekChar() == '/' {
			l.readChar()
			l.readChar()
			return
		}
		l.readChar()
	}
}

func (l *Lexer) skipUntilNewline() {
	for l.ch != '\n' && l.ch != '\r' && l.ch != 0 {
		if l.ch == '?' && l.peekChar() == '>' {
			break
		}
		l.readChar()
	}
	l.skipWhitespace()
}

func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}
}

func isLetter(ch byte) bool {
	return 'a' <= ch && ch <= 'z' || 'A' <= ch && ch <= 'Z' || ch == '_' || ch >= 0x7f
}

func isDigit(ch byte) bool {
	return '0' <= ch && ch <= '9'
}

func isHexDigit(ch byte) bool {
	return isDigit(ch) || ('a' <= ch && ch <= 'f') || ('A' <= ch && ch <= 'F')
}

func (l *Lexer) newToken(tokenType token.TokenType, ch byte, line int, col int) token.Token {
	return token.Token{Type: tokenType, Literal: string(ch), Line: line, Column: col, Filename: l.Filename}
}
