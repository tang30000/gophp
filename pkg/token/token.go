package token

import (
	"strings"
)

type TokenType string

type Token struct {
	Type     TokenType
	Literal  string
	Line     int
	Column   int
	Filename string
}

const (
	ILLEGAL = "ILLEGAL"
	EOF     = "EOF"

	// (cleaned comment)
	IDENT         = "IDENT"
	INT           = "INT"
	FLOAT         = "FLOAT"
	STRING        = "STRING"
	STRING_SINGLE = "STRING_SINGLE"
	T_VARIABLE    = "T_VARIABLE"
	T_INLINE_HTML = "INLINE_HTML"

	// (cleaned comment)
	ASSIGN          = "="
	PLUS_ASSIGN     = "+="
	DOT_ASSIGN      = ".="
	PLUS            = "+"
	MINUS           = "-"
	MINUS_ASSIGN    = "-="
	BANG            = "!"
	ASTERISK        = "*"
	POW             = "**"
	POW_ASSIGN      = "**="
	SLASH           = "/"
	MOD             = "%"
	ASTERISK_ASSIGN = "*="
	SLASH_ASSIGN    = "/="
	MOD_ASSIGN      = "%="
	INC             = "++"
	DEC             = "--"

	LT  = "<"
	GT  = ">"
	LTE = "<="
	GTE = ">="

	EQ                         = "=="
	NOT_EQ                     = "!="
	EQ_STRICT                  = "==="
	NOT_EQ_STRICT              = "!=="
	DOUBLE_ARROW               = "=>"
	DOT                        = "."
	AND                        = "&&"
	OR                         = "||"
	BITWISE_OR                 = "|"
	BITWISE_XOR                = "^"
	AMPERSAND                  = "&"
	AMPERSAND_ASSIGN           = "&="
	OR_ASSIGN                  = "|="
	XOR_ASSIGN                 = "^="
	QUESTION                   = "?"
	COLON                      = ":"
	COALESCE                   = "??"
	COALESCE_ASSIGN            = "??="
	T_OBJECT_OPERATOR          = "->"
	T_NULLSAFE_OBJECT_OPERATOR = "?->"
	T_PAAMAYIM_NEKUDOTAYIM     = "::"
	AT                         = "@"
	BITWISE_NOT                = "~"

	SHL        = "<<"
	SHR        = ">>"
	SHL_ASSIGN = "<<="
	SHR_ASSIGN = ">>="
	SPACESHIP  = "<=>"

	T_PUBLIC    = "PUBLIC"
	T_PROTECTED = "PROTECTED"
	T_PRIVATE   = "PRIVATE"
	T_STATIC    = "STATIC"
	T_EXTENDS   = "EXTENDS"

	// (cleaned comment)
	COMMA     = ","
	SEMICOLON = ";"

	LPAREN = "("
	RPAREN = ")"
	LBRACE = "{"
	RBRACE = "}"

	LBRACKET = "["
	RBRACKET = "]"

	// (cleaned comment)
	T_FUNCTION     = "FUNCTION"
	T_IF           = "IF"
	T_ELSE         = "ELSE"
	T_ELSEIF       = "ELSEIF"
	T_RETURN       = "RETURN"
	T_TRUE         = "TRUE"
	T_FALSE        = "FALSE"
	T_ECHO         = "ECHO"
	T_USE          = "USE"
	T_TRY          = "TRY"
	T_CATCH        = "CATCH"
	T_THROW        = "THROW"
	T_FOR          = "FOR"
	T_FOREACH      = "FOREACH"
	T_WHILE        = "WHILE"
	T_AS           = "AS"
	T_ISSET        = "ISSET"
	T_EMPTY        = "EMPTY"
	T_EXIT         = "EXIT"
	T_BREAK        = "BREAK"
	T_CONTINUE     = "CONTINUE"
	T_DO           = "DO"
	T_GLOBAL       = "GLOBAL"
	T_CLASS        = "CLASS"
	T_INTERFACE    = "INTERFACE"
	T_IMPLEMENTS   = "IMPLEMENTS"
	T_NEW          = "NEW"
	T_SELF         = "SELF"
	T_PARENT       = "PARENT"
	T_SWITCH       = "SWITCH"
	T_CASE         = "CASE"
	T_DEFAULT      = "DEFAULT"
	T_INSTANCEOF   = "INSTANCEOF"
	T_ABSTRACT     = "ABSTRACT"
	T_TRAIT        = "TRAIT"
	T_CONST        = "CONST"
	T_FINAL        = "FINAL"
	T_FINALLY      = "FINALLY"
	T_UNSET        = "UNSET"
	T_INCLUDE      = "INCLUDE"
	T_INCLUDE_ONCE = "INCLUDE_ONCE"
	T_REQUIRE      = "REQUIRE"
	T_REQUIRE_ONCE = "REQUIRE_ONCE"
	T_ARRAY        = "ARRAY"
	T_ENDIF        = "ENDIF"
	T_ENDWHILE     = "ENDWHILE"
	T_ENDFOR       = "ENDFOR"
	T_ENDFOREACH   = "ENDFOREACH"
	T_ENDSWITCH    = "ENDSWITCH"
	T_CALLABLE     = "CALLABLE"
	T_LIST         = "LIST"
	T_CLONE        = "CLONE"
	T_MATCH        = "MATCH"
	T_ELLIPSIS     = "..."
	T_NAMESPACE    = "NAMESPACE"
	T_NS_SEPARATOR = "\\"
	T_LOGICAL_AND  = "LOGICAL_AND"
	T_LOGICAL_OR   = "LOGICAL_OR"
	T_LOGICAL_XOR  = "LOGICAL_XOR"
	T_PRINT        = "PRINT"
	T_FN           = "FN"
	T_YIELD        = "YIELD"
	T_YIELD_FROM   = "YIELD_FROM"
	T_DECLARE      = "DECLARE"
	T_GOTO         = "GOTO"
)

var keywords = map[string]TokenType{
	"function":     T_FUNCTION,
	"use":          T_USE,
	"try":          T_TRY,
	"catch":        T_CATCH,
	"throw":        T_THROW,
	"if":           T_IF,
	"elseif":       T_ELSEIF,
	"else":         T_ELSE,
	"return":       T_RETURN,
	"true":         T_TRUE,
	"false":        T_FALSE,
	"echo":         T_ECHO,
	"for":          T_FOR,
	"foreach":      T_FOREACH,
	"while":        T_WHILE,
	"as":           T_AS,
	"isset":        T_ISSET,
	"empty":        T_EMPTY,
	"exit":         T_EXIT,
	"die":          T_EXIT,
	"break":        T_BREAK,
	"continue":     T_CONTINUE,
	"do":           T_DO,
	"global":       T_GLOBAL,
	"class":        T_CLASS,
	"interface":    T_INTERFACE,
	"implements":   T_IMPLEMENTS,
	"new":          T_NEW,
	"trait":        T_TRAIT,
	"switch":       T_SWITCH,
	"case":         T_CASE,
	"default":      T_DEFAULT,
	"public":       T_PUBLIC,
	"protected":    T_PROTECTED,
	"private":      T_PRIVATE,
	"static":       T_STATIC,
	"extends":      T_EXTENDS,
	"self":         T_SELF,
	"parent":       T_PARENT,
	"instanceof":   T_INSTANCEOF,
	"abstract":     T_ABSTRACT,
	"const":        T_CONST,
	"final":        T_FINAL,
	"finally":      T_FINALLY,
	"unset":        T_UNSET,
	"include":      T_INCLUDE,
	"include_once": T_INCLUDE_ONCE,
	"require":      T_REQUIRE,
	"require_once": T_REQUIRE_ONCE,
	"array":        T_ARRAY,
	"endif":        T_ENDIF,
	"endwhile":     T_ENDWHILE,
	"endfor":       T_ENDFOR,
	"endforeach":   T_ENDFOREACH,
	"endswitch":    T_ENDSWITCH,
	"callable":     T_CALLABLE,
	"list":         T_LIST,
	"clone":        T_CLONE,
	"match":        T_MATCH,
	"namespace":    T_NAMESPACE,
	"and":          T_LOGICAL_AND,
	"or":           T_LOGICAL_OR,
	"xor":          T_LOGICAL_XOR,
	"print":        T_PRINT,
	"fn":           T_FN,
	"yield":        T_YIELD,
	"declare":      T_DECLARE,
	"goto":         T_GOTO,
}

func LookupIdent(ident string) TokenType {
	if tok, ok := keywords[strings.ToLower(ident)]; ok {
		return tok
	}
	return IDENT
}
