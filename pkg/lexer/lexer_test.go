package lexer

import (
	"github.com/tang30000/gophp/pkg/token"
	"testing"
)

func TestNextToken(t *testing.T) {
	input := `
$a = 10;
if ($a > 5) {
    echo "large";
} else {
    echo "small";
}
$b = 20;
if ($b == 20) {
    echo "equal";
}
`

	tests := []struct {
		expectedType    token.TokenType
		expectedLiteral string
	}{
		{token.T_VARIABLE, "$a"},
		{token.ASSIGN, "="},
		{token.INT, "10"},
		{token.SEMICOLON, ";"},
		{token.T_IF, "if"},
		{token.LPAREN, "("},
		{token.T_VARIABLE, "$a"},
		{token.GT, ">"},
		{token.INT, "5"},
		{token.RPAREN, ")"},
		{token.LBRACE, "{"},
		{token.T_ECHO, "echo"},
		{token.STRING, "large"},
		{token.SEMICOLON, ";"},
		{token.RBRACE, "}"},
		{token.T_ELSE, "else"},
		{token.LBRACE, "{"},
		{token.T_ECHO, "echo"},
		{token.STRING, "small"},
		{token.SEMICOLON, ";"},
		{token.RBRACE, "}"},
		{token.T_VARIABLE, "$b"},
		{token.ASSIGN, "="},
		{token.INT, "20"},
		{token.SEMICOLON, ";"},
		{token.T_IF, "if"},
		{token.LPAREN, "("},
		{token.T_VARIABLE, "$b"},
		{token.EQ, "=="},
		{token.INT, "20"},
		{token.RPAREN, ")"},
		{token.LBRACE, "{"},
		{token.T_ECHO, "echo"},
		{token.STRING, "equal"},
		{token.SEMICOLON, ";"},
		{token.RBRACE, "}"},
		{token.EOF, ""},
	}

	// For TestNextToken, we need to force PHP mode because it doesn't have <?php
	l := New(input)
	l.SetPHPMode(true)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.expectedType {
			t.Fatalf("tests[%d] - tokentype wrong. expected=%q, got=%q",
				i, tt.expectedType, tok.Type)
		}

		if tok.Literal != tt.expectedLiteral {
			t.Fatalf("tests[%d] - literal wrong. expected=%q, got=%q",
				i, tt.expectedLiteral, tok.Literal)
		}
	}
}

func TestStrictEquality(t *testing.T) {
	input := `<?php $a === 1; $b !== 2;`

	tests := []struct {
		expectedType    token.TokenType
		expectedLiteral string
	}{
		{token.T_VARIABLE, "$a"},
		{token.EQ_STRICT, "==="},
		{token.INT, "1"},
		{token.SEMICOLON, ";"},
		{token.T_VARIABLE, "$b"},
		{token.NOT_EQ_STRICT, "!=="},
		{token.INT, "2"},
		{token.SEMICOLON, ";"},
		{token.EOF, ""},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.expectedType {
			t.Fatalf("tests[%d] - tokentype wrong at index %d. expected=%q, got=%q",
				i, i, tt.expectedType, tok.Type)
		}

		if tok.Literal != tt.expectedLiteral {
			t.Fatalf("tests[%d] - literal wrong at index %d. expected=%q, got=%q",
				i, i, tt.expectedLiteral, tok.Literal)
		}
	}
}
