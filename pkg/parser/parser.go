package parser

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/ast"
	"github.com/tang30000/gophp/pkg/lexer"
	"github.com/tang30000/gophp/pkg/token"
	"path/filepath"
	"strconv"
	"strings"
)

// (cleaned comment)
const (
	_ int = iota
	LOWEST
	LOGICAL_OR_LOW  // or
	LOGICAL_XOR_LOW // xor
	LOGICAL_AND_LOW // and
	ASSIGNMENT      // =
	TERNARY         // ? :
	NULL_COALESCE   // ??
	LOGICAL_OR      // ||
	LOGICAL_AND     // &&
	BITWISE_OR      // |
	BITWISE_XOR     // ^
	AMPERSAND       // &
	EQUALS          // ==
	LESSGREATER     // > or <
	BITWISE_SHIFT   // << or >>
	SUM             // +
	PRODUCT         // *
	EXPONENT        // **
	PREFIX          // -X or !X
	INSTANCEOF_PREC // instanceof (higher than ! per PHP spec)
	INC_DEC         // ++X, --X, X++, X--
	CALL            // myFunction(X)
	INDEX           // array[index]
	MEMBER          // ->
)

var precedences = map[token.TokenType]int{
	token.OR:                         LOGICAL_OR,
	token.AND:                        LOGICAL_AND,
	token.COALESCE:                   NULL_COALESCE,
	token.QUESTION:                   TERNARY,
	token.EQ:                         EQUALS,
	token.NOT_EQ:                     EQUALS,
	token.EQ_STRICT:                  EQUALS,
	token.NOT_EQ_STRICT:              EQUALS,
	token.LT:                         LESSGREATER,
	token.GT:                         LESSGREATER,
	token.LTE:                        LESSGREATER,
	token.GTE:                        LESSGREATER,
	token.T_INSTANCEOF:               INSTANCEOF_PREC,
	token.PLUS:                       SUM,
	token.MINUS:                      SUM,
	token.POW:                        EXPONENT,
	token.ASSIGN:                     ASSIGNMENT,
	token.PLUS_ASSIGN:                ASSIGNMENT,
	token.MINUS_ASSIGN:               ASSIGNMENT,
	token.DOT_ASSIGN:                 ASSIGNMENT,
	token.POW_ASSIGN:                 ASSIGNMENT,
	token.SHL_ASSIGN:                 ASSIGNMENT,
	token.SHR_ASSIGN:                 ASSIGNMENT,
	token.ASTERISK_ASSIGN:            ASSIGNMENT,
	token.SLASH_ASSIGN:               ASSIGNMENT,
	token.MOD_ASSIGN:                 ASSIGNMENT,
	token.SLASH:                      PRODUCT,
	token.MOD:                        PRODUCT,
	token.ASTERISK:                   PRODUCT,
	token.AMPERSAND:                  AMPERSAND,
	token.BITWISE_XOR:                BITWISE_XOR,
	token.BITWISE_OR:                 BITWISE_OR,
	token.AMPERSAND_ASSIGN:           ASSIGNMENT,
	token.OR_ASSIGN:                  ASSIGNMENT,
	token.XOR_ASSIGN:                 ASSIGNMENT,
	token.COALESCE_ASSIGN:            ASSIGNMENT,
	token.LPAREN:                     CALL,
	token.LBRACKET:                   INDEX,
	token.DOT:                        SUM,
	token.INC:                        INC_DEC,
	token.DEC:                        INC_DEC,
	token.T_OBJECT_OPERATOR:          MEMBER,
	token.T_NULLSAFE_OBJECT_OPERATOR: MEMBER,
	token.T_PAAMAYIM_NEKUDOTAYIM:     MEMBER, // :: operator
	token.T_LOGICAL_AND:              LOGICAL_AND_LOW,
	token.T_LOGICAL_OR:               LOGICAL_OR_LOW,
	token.T_LOGICAL_XOR:              LOGICAL_XOR_LOW,
	token.SHL:                        BITWISE_SHIFT,
	token.SHR:                        BITWISE_SHIFT,
	token.SPACESHIP:                  LESSGREATER,
}

type (
	prefixParseFn func() ast.Expression
	infixParseFn  func(ast.Expression) ast.Expression
)

type Parser struct {
	l      *lexer.Lexer
	errors []string

	curToken  token.Token
	peekToken token.Token

	prefixParseFns map[token.TokenType]prefixParseFn
	infixParseFns  map[token.TokenType]infixParseFn

	filename         string
	anonClassCounter int // counter for unique anonymous class names
}

func New(l *lexer.Lexer) *Parser {
	p := &Parser{
		l:      l,
		errors: []string{},
	}
	p.filename = "standard input" // Default

	p.prefixParseFns = make(map[token.TokenType]prefixParseFn)
	p.registerPrefix(token.IDENT, p.parseIdentifier)
	p.registerPrefix(token.T_VARIABLE, p.parseVariableExpression)
	p.registerPrefix(token.INT, p.parseIntegerLiteral)
	p.registerPrefix(token.FLOAT, p.parseFloatLiteral)
	p.registerPrefix(token.BANG, p.parsePrefixExpression)
	p.registerPrefix(token.PLUS, p.parsePrefixExpression)
	p.registerPrefix(token.MINUS, p.parsePrefixExpression)
	p.registerPrefix(token.T_TRUE, p.parseBoolean)
	p.registerPrefix(token.T_FALSE, p.parseBoolean)
	p.registerPrefix(token.LPAREN, p.parseGroupedExpression)
	p.registerPrefix(token.LBRACE, p.parseBraceExpression)
	p.registerPrefix(token.T_IF, p.parseIfExpression)
	//p.registerPrefix(token.T_ELSEIF, p.parseIfExpression)
	//p.registerPrefix(token.T_ELSE, p.parseIfExpression)
	p.registerPrefix(token.STRING, p.parseStringLiteral)
	p.registerPrefix(token.STRING_SINGLE, p.parseStringLiteral)
	p.registerPrefix(token.T_FUNCTION, p.parseFunctionLiteral)
	p.registerPrefix(token.T_FUNCTION, p.parseFunctionLiteral)
	p.registerPrefix(token.LBRACKET, p.parseArrayLiteral)
	p.registerPrefix(token.T_ARRAY, p.parseArrayKeywordExpression)
	p.registerPrefix(token.T_ISSET, p.parseIssetExpression)
	p.registerPrefix(token.T_EMPTY, p.parseEmptyExpression)
	p.registerPrefix(token.T_EXIT, p.parseExitExpression)
	p.registerPrefix(token.T_NEW, p.parseNewExpression)
	p.registerPrefix(token.T_THROW, p.parseThrowExpression)
	p.registerPrefix(token.T_SELF, p.parseSelfExpression)
	p.registerPrefix(token.T_STATIC, p.parseStaticExpression)
	p.registerPrefix(token.T_PARENT, p.parseParentExpression)
	p.registerPrefix(token.INC, p.parsePreIncDecExpression)
	p.registerPrefix(token.DEC, p.parsePreIncDecExpression)
	p.registerPrefix(token.AMPERSAND, p.parsePrefixExpression)
	p.registerPrefix(token.AT, p.parsePrefixExpression)
	p.registerPrefix(token.T_INCLUDE, p.parseIncludeExpression)
	p.registerPrefix(token.T_INCLUDE_ONCE, p.parseIncludeExpression)
	p.registerPrefix(token.T_REQUIRE, p.parseIncludeExpression)
	p.registerPrefix(token.T_REQUIRE_ONCE, p.parseIncludeExpression)
	p.registerPrefix(token.BITWISE_NOT, p.parsePrefixExpression)
	p.registerPrefix(token.T_LIST, p.parseListExpression)
	p.registerPrefix(token.T_CLONE, p.parseCloneExpression)
	p.registerPrefix(token.T_MATCH, p.parseMatchExpression)
	p.registerPrefix(token.T_NAMESPACE, p.parseNamespaceStatement)
	p.registerPrefix(token.T_USE, p.parseUseStatement)
	p.registerPrefix(token.T_NS_SEPARATOR, p.parseIdentifier)   // Handle leading backslash
	p.registerPrefix(token.T_ELLIPSIS, p.parseSpreadExpression) // Handle ...$args in calls
	p.registerPrefix(token.T_FN, p.parseArrowFunction)          // fn($x) => expr
	p.registerPrefix(token.T_YIELD, p.parseYieldExpression)     // yield / yield $val / yield $key => $val

	p.infixParseFns = make(map[token.TokenType]infixParseFn)
	p.registerInfix(token.PLUS, p.parseInfixExpression)
	p.registerInfix(token.AMPERSAND, p.parseInfixExpression)
	p.registerInfix(token.BITWISE_XOR, p.parseInfixExpression)
	p.registerInfix(token.BITWISE_OR, p.parseInfixExpression)
	p.registerInfix(token.MINUS, p.parseInfixExpression)
	p.registerInfix(token.SLASH, p.parseInfixExpression)
	p.registerInfix(token.MOD, p.parseInfixExpression)
	p.registerInfix(token.ASTERISK, p.parseInfixExpression)
	p.registerInfix(token.POW, p.parseInfixExpression)
	p.registerInfix(token.EQ, p.parseInfixExpression)
	p.registerInfix(token.NOT_EQ, p.parseInfixExpression)
	p.registerInfix(token.EQ_STRICT, p.parseInfixExpression)
	p.registerInfix(token.NOT_EQ_STRICT, p.parseInfixExpression)
	p.registerInfix(token.LT, p.parseInfixExpression)
	p.registerInfix(token.GT, p.parseInfixExpression)
	p.registerInfix(token.LTE, p.parseInfixExpression)
	p.registerInfix(token.GTE, p.parseInfixExpression)
	p.registerInfix(token.SHL, p.parseInfixExpression)
	p.registerInfix(token.SHR, p.parseInfixExpression)
	p.registerInfix(token.SPACESHIP, p.parseInfixExpression)
	p.registerInfix(token.LPAREN, p.parseCallExpression)
	p.registerInfix(token.LBRACKET, p.parseIndexExpression)
	p.registerInfix(token.DOT, p.parseInfixExpression)
	p.registerInfix(token.AND, p.parseInfixExpression)
	p.registerInfix(token.OR, p.parseInfixExpression)
	p.registerInfix(token.T_LOGICAL_AND, p.parseInfixExpression)
	p.registerInfix(token.T_LOGICAL_OR, p.parseInfixExpression)
	p.registerInfix(token.T_LOGICAL_XOR, p.parseInfixExpression)
	p.registerInfix(token.ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.T_INSTANCEOF, p.parseInstanceofExpression)
	p.registerInfix(token.PLUS_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.MINUS_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.DOT_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.POW_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.SHL_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.SHR_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.ASTERISK_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.SLASH_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.MOD_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.AMPERSAND_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.OR_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.XOR_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.COALESCE_ASSIGN, p.parseAssignmentExpression)
	p.registerInfix(token.QUESTION, p.parseTernaryExpression)
	p.registerInfix(token.COALESCE, p.parseNullCoalesceExpression)
	p.registerInfix(token.T_OBJECT_OPERATOR, p.parseMemberIndexExpression)
	p.registerInfix(token.T_NULLSAFE_OBJECT_OPERATOR, p.parseMemberIndexExpression)
	p.registerInfix(token.T_PAAMAYIM_NEKUDOTAYIM, p.parseStaticMemberExpression)
	p.registerInfix(token.INC, p.parsePostIncDecExpression)
	p.registerInfix(token.DEC, p.parsePostIncDecExpression)

	// (cleaned comment)
	p.nextToken()
	p.nextToken()

	return p
}

func (p *Parser) nextToken() {
	p.curToken = p.peekToken
	p.peekToken = p.l.NextToken()
}

func (p *Parser) ParseProgram() *ast.Program {
	program := &ast.Program{}
	program.Statements = []ast.Statement{}

	for p.curToken.Type != token.EOF {
		stmt := p.parseStatement()
		if stmt != nil {
			program.Statements = append(program.Statements, stmt)
		}
		p.nextToken()
	}

	return program
}

func (p *Parser) parseStatement() ast.Statement {
	switch p.curToken.Type {
	case token.ILLEGAL:
		p.peekError(token.ILLEGAL)
		return nil
	case token.T_VARIABLE:
		if isAssignmentOp(p.peekToken.Type) {
			return p.parseVariableStatement()
		}
		if p.peekTokenIs(token.LBRACKET) || p.peekTokenIs(token.T_OBJECT_OPERATOR) || p.peekTokenIs(token.T_NULLSAFE_OBJECT_OPERATOR) {
			// (cleaned comment)
			expr := p.parseExpression(LOWEST)
			if idxExpr, ok := expr.(*ast.IndexExpression); ok && isAssignmentOp(p.peekToken.Type) {
				return p.parseIndexAssignment(idxExpr)
			}
			if memExpr, ok := expr.(*ast.MemberIndexExpression); ok && isAssignmentOp(p.peekToken.Type) {
				return p.parseMemberAssignment(memExpr)
			}
			exprStmt := &ast.ExpressionStatement{Token: p.curToken, Expression: expr}
			if p.peekTokenIs(token.SEMICOLON) {
				p.nextToken()
			}
			return exprStmt
		}
		return p.parseExpressionStatement()
	case token.T_ECHO, token.T_PRINT:
		return p.parseEchoStatement()
	case token.LBRACE:
		return p.parseBlockStatement()
	case token.SEMICOLON:
		return nil
	case token.RBRACE:
		return nil
	case token.T_IF:
		return p.parseExpressionStatement()
	case token.T_RETURN:
		return p.parseReturnStatement()
	case token.T_TRY:
		return p.parseTryCatchStatement()
	case token.T_THROW:
		return p.parseThrowStatement()
	case token.T_FOR:
		return p.parseForStatement()
	case token.T_FOREACH:
		return p.parseForeachStatement()
	case token.T_WHILE:
		return p.parseWhileStatement()
	case token.T_DO:
		return p.parseDoWhileStatement()
	case token.T_BREAK:
		return p.parseBreakStatement()
	case token.T_CONTINUE:
		return p.parseContinueStatement()
	case token.T_GLOBAL:
		return p.parseGlobalStatement()
	case token.T_INLINE_HTML:
		return p.parseInlineHTMLStatement()
	case token.T_SWITCH:
		return p.parseSwitchStatement()
	case token.T_FUNCTION:
		if p.peekTokenIs(token.LPAREN) {
			return p.parseExpressionStatement()
		}
		return p.parseFunctionStatement()
	case token.T_CLASS:
		return p.parseClassStatement()
	case token.T_INTERFACE:
		return p.parseInterfaceStatement()
	case token.T_TRAIT:
		return p.parseTraitStatement()
	case token.T_ABSTRACT:
		if p.peekTokenIs(token.T_CLASS) {
			p.nextToken() // move to CLASS
			stmt := p.parseClassStatement()
			if classStmt, ok := stmt.(*ast.ClassStatement); ok {
				classStmt.IsAbstract = true
			}
			return stmt
		}
		return nil
	case token.T_FINAL:
		if p.peekTokenIs(token.T_CLASS) {
			p.nextToken() // move to CLASS
			stmt := p.parseClassStatement()
			if classStmt, ok := stmt.(*ast.ClassStatement); ok {
				classStmt.IsFinal = true
			}
			return stmt
		}
		return nil
	case token.T_CONST:
		return p.parseConstStatement()
	case token.T_PUBLIC, token.T_PROTECTED, token.T_PRIVATE:
		modifier := p.curToken
		p.nextToken()
		stmt := p.parseStatement()
		// (cleaned comment)
		if vs, ok := stmt.(*ast.VariableStatement); ok {
			vs.Modifier = modifier
		} else if fs, ok := stmt.(*ast.FunctionStatement); ok {
			fs.Modifier = modifier
		}
		return stmt
	case token.T_STATIC:
		if p.peekTokenIs(token.T_VARIABLE) {
			return p.parseStaticStatement()
		}
		// Check if this is a typed static property: static TypeHint $var
		// e.g., static string|null $var, static ?int $var
		if p.isPropertyTypeHintAhead() {
			p.skipPropertyTypeHint()
			// After skipping type hint, peekToken should be $variable
			// Advance so curToken is $variable, then parse as variable statement
			p.nextToken() // now curToken = $variable
			vs := p.parseVariableStatement()
			if vs == nil {
				return nil
			}
			vs.IsStatic = true
			return vs
		}
		return p.parseExpressionStatement()
	case token.T_UNSET:
		return p.parseUnsetStatement()
	case token.T_NAMESPACE:
		// If followed by '\', this is a namespace\func() expression, not a declaration
		if p.peekTokenIs(token.T_NS_SEPARATOR) {
			return p.parseExpressionStatement()
		}
		return p.parseNamespaceStatementNode()
	case token.T_USE:
		return p.parseUseStatementNode()
	case token.T_DECLARE:
		// PHP declare(strict_types=1); — skip as no-op
		// Consume everything up to and including the closing )
		if p.peekTokenIs(token.LPAREN) {
			depth := 0
			p.nextToken() // consume (
			depth++
			for depth > 0 && !p.curTokenIs(token.EOF) {
				p.nextToken()
				if p.curTokenIs(token.LPAREN) {
					depth++
				} else if p.curTokenIs(token.RPAREN) {
					depth--
				}
			}
		}
		// Consume optional semicolon or block body
		if p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		} else if p.peekTokenIs(token.LBRACE) {
			// declare(...) { body } — parse the block body as normal statements
			p.nextToken()
			return p.parseBlockStatement()
		}
		return nil
	case token.T_GOTO:
		// goto label; — skip as no-op
		p.nextToken() // consume label name
		if p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}
		return nil
	default:
		// Check for goto labels: IDENT followed by COLON (e.g., "beginning:")
		if p.curTokenIs(token.IDENT) && p.peekTokenIs(token.COLON) {
			p.nextToken() // consume the colon
			return nil    // label is a no-op
		}
		return p.parseExpressionStatement()
	}
}

// isPropertyTypeHintAhead checks if the next tokens form a type hint pattern
// followed by a $variable. Uses a simple heuristic: if peek is a likely type token,
// this is probably a typed property declaration.
func (p *Parser) isPropertyTypeHintAhead() bool {
	// After 'static', check if peek is a type-like token (not $variable, not =, not ;)
	next := p.peekToken.Type
	return next == token.IDENT || next == token.QUESTION ||
		next == token.T_ARRAY || next == token.T_CALLABLE ||
		next == token.T_SELF || next == token.T_PARENT ||
		next == token.T_NS_SEPARATOR
}

// skipPropertyTypeHint consumes type hint tokens (including union types)
// until the parser's peek is positioned at the $variable token.
// e.g., for "static string|null $var", after calling this,
// peekToken will be $var.
func (p *Parser) skipPropertyTypeHint() {
	// Handle nullable prefix: ?
	if p.peekTokenIs(token.QUESTION) {
		p.nextToken()
	}

	// Skip type name tokens (identifiers, backslashes for FQCN, keywords like array/callable/self)
	for p.peekIsTypeName() || p.peekTokenIs(token.T_NS_SEPARATOR) {
		p.nextToken()
	}

	// Skip union types: |TypeName or &TypeName
	for p.peekTokenIs(token.BITWISE_OR) || p.peekTokenIs(token.AMPERSAND) {
		p.nextToken() // skip | or &
		// Skip the following type name
		for p.peekIsTypeName() || p.peekTokenIs(token.T_NS_SEPARATOR) {
			p.nextToken()
		}
	}
}

// peekIsTypeName checks if the peek token could be part of a type name
func (p *Parser) peekIsTypeName() bool {
	next := p.peekToken.Type
	return next == token.IDENT || next == token.T_ARRAY ||
		next == token.T_CALLABLE || next == token.T_SELF ||
		next == token.T_PARENT || next == token.T_STATIC
}

func (p *Parser) parseInlineHTMLStatement() *ast.EchoStatement {
	stmt := &ast.EchoStatement{Token: p.curToken}
	stmt.Expressions = []ast.Expression{
		&ast.StringLiteral{Token: p.curToken, Value: p.curToken.Literal},
	}
	return stmt
}

func (p *Parser) parseVariableStatement() *ast.VariableStatement {
	stmt := &ast.VariableStatement{Token: p.curToken}

	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

	if !isAssignmentOp(p.peekToken.Type) {
		return nil
	}
	p.nextToken()
	stmt.AssignToken = p.curToken

	p.nextToken()
	stmt.Value = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseReturnStatement() *ast.ReturnStatement {
	stmt := &ast.ReturnStatement{Token: p.curToken}

	p.nextToken()

	// (cleaned comment)
	if !p.curTokenIs(token.SEMICOLON) {
		stmt.ReturnValue = p.parseExpression(LOWEST)
	}

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseIndexAssignment(idxExpr *ast.IndexExpression) *ast.IndexAssignmentStatement {
	stmt := &ast.IndexAssignmentStatement{
		Token: p.peekToken, // The assign operator
		Left:  idxExpr,
	}

	if !isAssignmentOp(p.peekToken.Type) {
		return nil
	}

	p.nextToken() // move to operator
	stmt.Token = p.curToken

	p.nextToken() // move to value
	stmt.Value = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseEchoStatement() *ast.EchoStatement {
	stmt := &ast.EchoStatement{Token: p.curToken}
	p.nextToken()

	stmt.Expressions = []ast.Expression{}
	stmt.Expressions = append(stmt.Expressions, p.parseExpression(LOWEST))

	for p.peekTokenIs(token.COMMA) {
		p.nextToken()
		p.nextToken()
		stmt.Expressions = append(stmt.Expressions, p.parseExpression(LOWEST))
	}

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseTryCatchStatement() *ast.TryCatchStatement {
	stmt := &ast.TryCatchStatement{Token: p.curToken}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	stmt.Try = p.parseBlockStatement()

	// Parse Catches
	for p.peekTokenIs(token.T_CATCH) {
		p.nextToken() // cur is catch

		if !p.expectPeek(token.LPAREN) {
			return nil
		}

		cb := &ast.CatchBlock{}

		// Optional Exception Type (e.g. Exception, \TypeError, App\Exc)
		// Also supports PHP 7.1+ multi-catch: catch (Error|BadMethodCallException $e)
		if p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR) {
			p.nextToken()
			typeExp := p.parseIdentifier()
			if ident, ok := typeExp.(*ast.Identifier); ok {
				cb.Type = ident
			}
			// Consume additional |ExceptionClass parts (PHP 7.1+ multi-catch)
			for p.peekTokenIs(token.BITWISE_OR) {
				p.nextToken() // consume |
				p.nextToken() // move to next exception class
				// Parse and discard additional exception class name
				p.parseIdentifier()
			}
		}

		// Exception variable is optional (PHP 8.0 non-capturing catch)
		if p.peekTokenIs(token.T_VARIABLE) {
			p.nextToken()
			cb.ExceptionVar = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal}
		}

		if !p.expectPeek(token.RPAREN) {
			return nil
		}

		if !p.expectPeek(token.LBRACE) {
			return nil
		}

		cb.Body = p.parseBlockStatement()
		stmt.Catches = append(stmt.Catches, cb)
	}

	// Parse Finally (optional)
	if p.peekTokenIs(token.T_FINALLY) {
		p.nextToken()

		if !p.expectPeek(token.LBRACE) {
			return nil
		}

		stmt.Finally = p.parseBlockStatement()
	}

	return stmt
}

func (p *Parser) parseThrowStatement() *ast.ThrowStatement {
	stmt := &ast.ThrowStatement{Token: p.curToken}

	p.nextToken()

	stmt.Expression = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

// parseThrowExpression handles PHP 8.0 throw expressions (e.g., $x ?? throw new Exception)
func (p *Parser) parseThrowExpression() ast.Expression {
	stmt := &ast.ThrowStatement{Token: p.curToken}
	p.nextToken()
	stmt.Expression = p.parseExpression(LOWEST)
	return stmt
}

func (p *Parser) parseExpressionStatement() *ast.ExpressionStatement {
	stmt := &ast.ExpressionStatement{Token: p.curToken}

	stmt.Expression = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseExpression(precedence int) ast.Expression {
	prefix := p.prefixParseFns[p.curToken.Type]
	if prefix == nil {
		p.noPrefixParseFnError(p.curToken.Type)
		return nil
	}
	leftExp := prefix()

	for !p.peekTokenIs(token.SEMICOLON) && precedence < p.peekPrecedence() {
		// Stop infix parsing if left is a block-level expression (if, try, etc.)
		// These don't end with ';', so without this check, `if {} ++expr` is
		// misparsed as `(if{})++` followed by `expr`.
		switch leftExp.(type) {
		case *ast.IfExpression:
			return leftExp
		}

		infix := p.infixParseFns[p.peekToken.Type]
		if infix == nil {
			return leftExp
		}

		p.nextToken()

		leftExp = infix(leftExp)
	}

	return leftExp
}

func (p *Parser) parseIdentifier() ast.Expression {
	tok := p.curToken
	var name strings.Builder

	if p.curTokenIs(token.T_NS_SEPARATOR) {
		name.WriteString("\\")
		p.nextToken()
		// Consume additional leading backslashes (e.g., \\LightnCandy is two NS separators)
		for p.curTokenIs(token.T_NS_SEPARATOR) {
			p.nextToken()
		}
	}

	if !p.curTokenIs(token.IDENT) {
		// If it's just a backslash and then not an ident, it's weird but let's handle it
		if name.Len() > 0 {
			return &ast.Identifier{Token: tok, Value: name.String(), Index: -1}
		}
		p.peekError(token.IDENT)
		return nil
	}

	name.WriteString(p.curToken.Literal)
	// Handle complex qualified names like A\B\C
	for p.peekTokenIs(token.T_NS_SEPARATOR) {
		p.nextToken() // consume \
		name.WriteString("\\")
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		name.WriteString(p.curToken.Literal)
	}

	val := name.String()
	upper := strings.ToUpper(val)
	switch upper {
	case "__FILE__":
		return &ast.StringLiteral{Token: tok, Value: p.filename}
	case "__DIR__":
		return &ast.StringLiteral{Token: tok, Value: filepath.Dir(p.filename)}
	case "__LINE__":
		return &ast.IntegerLiteral{Token: tok, Value: int64(tok.Line)}
	}
	return &ast.Identifier{Token: tok, Value: val, Index: -1}
}

func (p *Parser) parseVariableExpression() ast.Expression {
	// (cleaned comment)
	if p.curToken.Literal == "$" {
		vv := &ast.VariableVariable{Token: p.curToken}
		p.nextToken()

		// (cleaned comment)
		if p.curTokenIs(token.LBRACE) {
			p.nextToken()
			vv.Name = p.parseExpression(LOWEST)
			if !p.expectPeek(token.RBRACE) {
				return nil
			}
		} else {
			// (cleaned comment)
			vv.Name = p.parseExpression(PREFIX)
		}
		return vv
	}

	// (cleaned comment)
	return &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}
}

func (p *Parser) parseIntegerLiteral() ast.Expression {
	lit := &ast.IntegerLiteral{Token: p.curToken}

	value, err := strconv.ParseInt(p.curToken.Literal, 0, 64)
	if err != nil {
		msg := fmt.Sprintf("[Line %d, Column %d] could not parse %q as integer", p.curToken.Line, p.curToken.Column, p.curToken.Literal)
		p.errors = append(p.errors, msg)
		return nil
	}

	lit.Value = value
	return lit
}

func (p *Parser) parseFloatLiteral() ast.Expression {
	lit := &ast.FloatLiteral{Token: p.curToken}

	value, err := strconv.ParseFloat(p.curToken.Literal, 64)
	if err != nil {
		msg := fmt.Sprintf("[Line %d, Column %d] could not parse %q as float", p.curToken.Line, p.curToken.Column, p.curToken.Literal)
		p.errors = append(p.errors, msg)
		return nil
	}

	lit.Value = value
	return lit
}

func (p *Parser) parseStringLiteral() ast.Expression {
	return &ast.StringLiteral{
		Token:    p.curToken,
		Value:    p.curToken.Literal,
		IsDouble: p.curToken.Type == token.STRING,
	}
}

func (p *Parser) parsePrefixExpression() ast.Expression {
	expression := &ast.PrefixExpression{
		Token:    p.curToken,
		Operator: p.curToken.Literal,
	}

	p.nextToken()

	expression.Right = p.parseExpression(PREFIX)

	// Handle !$var = expr as !($var = expr) — PHP assigns lower precedence to =
	// but !$var = expr is always !($var = expr) since you can't assign to negation.
	if expression.Operator == "!" && p.peekTokenIs(token.ASSIGN) {
		switch expression.Right.(type) {
		case *ast.Identifier, *ast.IndexExpression, *ast.MemberIndexExpression:
			assignToken := p.peekToken
			p.nextToken() // consume =
			p.nextToken() // move to RHS expression
			rhs := p.parseExpression(LOWEST)
			assignment := &ast.AssignmentExpression{
				Token: assignToken,
				Left:  expression.Right,
				Value: rhs,
			}
			expression.Right = assignment
			return expression
		}
	}

	// (cleaned comment)
	folded := p.foldPrefixConstant(expression)
	if folded != nil {
		return folded
	}

	return expression
}

func (p *Parser) foldPrefixConstant(exp *ast.PrefixExpression) ast.Expression {
	right, ok := exp.Right.(*ast.IntegerLiteral)
	if !ok {
		return nil
	}

	if exp.Operator == "-" {
		val := -right.Value
		return &ast.IntegerLiteral{
			Token: token.Token{Type: token.INT, Literal: strconv.FormatInt(val, 10)},
			Value: val,
		}
	}

	return nil
}

func (p *Parser) parsePreIncDecExpression() ast.Expression {
	expression := &ast.PreIncDecExpression{
		Token:    p.curToken,
		Operator: p.curToken.Literal,
	}

	p.nextToken()

	expression.Right = p.parseExpression(PREFIX)

	return expression
}

func (p *Parser) parseSpreadExpression() ast.Expression {
	expression := &ast.SpreadExpression{
		Token: p.curToken,
	}
	p.nextToken()
	expression.Right = p.parseExpression(PREFIX)
	return expression
}

func (p *Parser) parsePostIncDecExpression(left ast.Expression) ast.Expression {
	return &ast.PostIncDecExpression{
		Token:    p.curToken,
		Left:     left,
		Operator: p.curToken.Literal,
	}
}

func (p *Parser) parseInfixExpression(left ast.Expression) ast.Expression {
	expression := &ast.InfixExpression{
		Token:    p.curToken,
		Operator: p.curToken.Literal,
		Left:     left,
	}

	precedence := p.curPrecedence()
	p.nextToken()

	// Handle Right Associativity for **
	if expression.Operator == "**" {
		expression.Right = p.parseExpression(precedence - 1)
	} else {
		expression.Right = p.parseExpression(precedence)
	}

	// PHP allows assignment on the RHS of &&, ||, and comparison operators:
	//   count($x) < $n && $possible = get_comments(...)
	//   false !== $lastPos = strrpos($subPath, '\\')
	// After parsing RHS normally, if peek is = and we're in such an operator,
	// absorb the assignment into the RHS expression.
	if isComparisonOrLogicalOp(expression.Operator) && isAssignmentOp(p.peekToken.Type) {
		p.nextToken() // consume assignment operator
		assignExpr := &ast.AssignmentExpression{
			Token: p.curToken,
			Left:  expression.Right,
		}
		p.nextToken() // move to value
		assignExpr.Value = p.parseExpression(ASSIGNMENT - 1)
		expression.Right = assignExpr
	}

	// (cleaned comment)
	folded := p.foldConstant(expression)
	if folded != nil {
		return folded
	}

	return expression
}

func (p *Parser) parseAssignmentExpression(left ast.Expression) ast.Expression {
	expression := &ast.AssignmentExpression{
		Token: p.curToken,
		Left:  left,
	}

	precedence := p.curPrecedence()
	p.nextToken()
	// Assignment is right-associative
	expression.Value = p.parseExpression(precedence - 1)

	return expression
}

func (p *Parser) parseInstanceofExpression(left ast.Expression) ast.Expression {
	exp := &ast.InstanceofExpression{
		Token: p.curToken,
		Left:  left,
	}

	precedence := p.curPrecedence()
	p.nextToken()
	exp.Right = p.parseExpression(precedence)

	return exp
}

func (p *Parser) foldConstant(exp *ast.InfixExpression) ast.Expression {
	left, leftOk := exp.Left.(*ast.IntegerLiteral)
	right, rightOk := exp.Right.(*ast.IntegerLiteral)

	if !leftOk || !rightOk {
		return nil
	}

	var result int64
	switch exp.Operator {
	case "+":
		result = left.Value + right.Value
	case "-":
		result = left.Value - right.Value
	case "*":
		result = left.Value * right.Value
	case "/":
		if right.Value == 0 {
			return nil
		}
		// PHP division: returns float if result is not exact integer
		if left.Value%right.Value != 0 {
			fResult := float64(left.Value) / float64(right.Value)
			return &ast.FloatLiteral{
				Token: token.Token{Type: token.FLOAT, Literal: strconv.FormatFloat(fResult, 'f', -1, 64)},
				Value: fResult,
			}
		}
		result = left.Value / right.Value
	default:
		return nil
	}

	return &ast.IntegerLiteral{
		Token: token.Token{Type: token.INT, Literal: strconv.FormatInt(result, 10)},
		Value: result,
	}
}

func (p *Parser) parseBoolean() ast.Expression {
	return &ast.Boolean{Token: p.curToken, Value: p.curTokenIs(token.T_TRUE)}
}

func (p *Parser) parseGroupedExpression() ast.Expression {
	startTok := p.curToken
	p.nextToken() // consume (

	// Check for potential cast
	castType := strings.ToLower(p.curToken.Literal)
	if isCastType(castType) && p.peekTokenIs(token.RPAREN) {
		p.nextToken() // move to cast type
		p.nextToken() // move to )

		ce := &ast.CastExpression{
			Token:    startTok,
			CastType: castType,
		}
		ce.Value = p.parseExpression(PREFIX)
		return ce
	}

	exp := p.parseExpression(LOWEST)

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	return exp
}

func (p *Parser) parseBraceExpression() ast.Expression {
	be := &ast.BraceExpression{Token: p.curToken}
	p.nextToken() // consume {

	be.Braced = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RBRACE) {
		return nil
	}

	return be
}

func isCastType(t string) bool {
	switch t {
	case "int", "integer", "string", "binary", "float", "double", "real", "bool", "boolean", "array", "object", "unset":
		return true
	}
	return false
}

func isAssignmentOp(t token.TokenType) bool {
	switch t {
	case token.ASSIGN, token.PLUS_ASSIGN, token.MINUS_ASSIGN, token.DOT_ASSIGN,
		token.ASTERISK_ASSIGN, token.SLASH_ASSIGN, token.MOD_ASSIGN, token.POW_ASSIGN,
		token.SHL_ASSIGN, token.SHR_ASSIGN,
		token.AMPERSAND_ASSIGN, token.OR_ASSIGN, token.XOR_ASSIGN,
		token.COALESCE_ASSIGN:
		return true
	}
	return false
}

// isComparisonOrLogicalOp returns true for operators whose RHS should absorb
// assignment expressions in PHP (e.g., false !== $var = expr()).
func isComparisonOrLogicalOp(op string) bool {
	switch op {
	case "&&", "||", "and", "or", "xor",
		"==", "!=", "===", "!==", "<>",
		"<", ">", "<=", ">=", "<=>":
		return true
	}
	return false
}

func (p *Parser) parseFunctionLiteral() ast.Expression {
	lit := &ast.FunctionLiteral{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	lit.Parameters = p.parseFunctionParameters()

	// (cleaned comment)
	if p.peekTokenIs(token.T_USE) {
		p.nextToken()

		if !p.expectPeek(token.LPAREN) {
			return nil
		}

		lit.FreeVariables = p.parseFunctionParameters()
	}

	if p.peekTokenIs(token.COLON) {
		p.nextToken() // move to ":"
		p.nextToken() // move to start of type
		lit.ReturnType, lit.IsReturnTypeNullable = p.parseTypeIdentifier()
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	lit.Body = p.parseBlockStatement()

	return lit
}

// parseArrowFunction parses fn($x, $y) => expr
func (p *Parser) parseArrowFunction() ast.Expression {
	lit := &ast.FunctionLiteral{Token: p.curToken, IsArrow: true}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	lit.Parameters = p.parseFunctionParameters()

	// Optional return type: fn(): int => expr
	if p.peekTokenIs(token.COLON) {
		p.nextToken() // move to ":"
		p.nextToken() // move to start of type
		lit.ReturnType, lit.IsReturnTypeNullable = p.parseTypeIdentifier()
	}

	// Expect =>
	if !p.expectPeek(token.DOUBLE_ARROW) {
		return nil
	}

	// Parse the body expression
	p.nextToken()
	lit.ArrowExpr = p.parseExpression(LOWEST)

	return lit
}

// parseYieldExpression parses yield / yield $val / yield $key => $val / yield from $expr
func (p *Parser) parseYieldExpression() ast.Expression {
	yieldTok := p.curToken

	// Check for "yield from" - peek is an IDENT with literal "from"
	if p.peekTokenIs(token.IDENT) && strings.ToLower(p.peekToken.Literal) == "from" {
		p.nextToken() // consume 'from'
		p.nextToken() // move to the expression
		value := p.parseExpression(LOWEST)
		return &ast.YieldFromExpression{
			Token: yieldTok,
			Value: value,
		}
	}

	expr := &ast.YieldExpression{Token: yieldTok}

	// Bare yield (e.g., at end of statement or before ; or ) or , or =>)
	if p.peekTokenIs(token.SEMICOLON) || p.peekTokenIs(token.RPAREN) ||
		p.peekTokenIs(token.RBRACKET) || p.peekTokenIs(token.EOF) ||
		p.peekTokenIs(token.RBRACE) {
		return expr
	}

	// Parse the first expression (could be value or key)
	p.nextToken()
	first := p.parseExpression(LOWEST)

	// Check if this is yield $key => $value
	if p.peekTokenIs(token.DOUBLE_ARROW) {
		p.nextToken() // consume =>
		p.nextToken() // move to value
		expr.Key = first
		expr.Value = p.parseExpression(LOWEST)
	} else {
		// yield $value
		expr.Value = first
	}

	return expr
}

func (p *Parser) parseFunctionStatement() ast.Statement {
	stmt := &ast.FunctionStatement{Token: p.curToken}

	if p.peekTokenIs(token.AMPERSAND) {
		p.nextToken()
		stmt.ReturnsReference = true
	}

	if !p.expectPeek(token.IDENT) && !p.isKeywordToken(p.peekToken.Type) {
		return nil
	}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	stmt.Parameters = p.parseFunctionParameters()

	if p.peekTokenIs(token.COLON) {
		p.nextToken() // move to ":"
		p.nextToken() // move to start of type
		stmt.ReturnType, stmt.IsReturnTypeNullable = p.parseTypeIdentifier()
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	stmt.Body = p.parseBlockStatement()

	return stmt
}

func (p *Parser) parseArrayKeywordExpression() ast.Expression {
	tokenStart := p.curToken

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	return p.parseArrayBody(tokenStart, token.RPAREN)
}

func (p *Parser) parseArrayLiteral() ast.Expression {
	return p.parseArrayBody(p.curToken, token.RBRACKET)
}

func (p *Parser) parseArrayBody(tokenStart token.Token, endToken token.TokenType) ast.Expression {
	elements := []ast.Expression{}
	pairs := []ast.HashPairLiteral{}
	isHash := false
	nextIdx := int64(0)

	if p.peekTokenIs(endToken) {
		p.nextToken()
		return &ast.ArrayLiteral{Token: tokenStart, Elements: elements}
	}

	for !p.peekTokenIs(endToken) {
		// Handle empty elements (only for list(), array() should technically error on ,, but we preserve existing behavior for now)
		if p.peekTokenIs(token.COMMA) {
			if isHash {
				key := &ast.IntegerLiteral{
					Token: token.Token{Type: token.INT, Literal: strconv.FormatInt(nextIdx, 10)},
					Value: nextIdx,
				}
				pairs = append(pairs, ast.HashPairLiteral{Key: key, Value: nil})
			} else {
				elements = append(elements, nil)
			}
			nextIdx++
			p.nextToken()
			continue
		}

		p.nextToken()
		expr := p.parseExpression(LOWEST)

		if p.peekTokenIs(token.DOUBLE_ARROW) {
			if !isHash {
				isHash = true
				// Convert existing sequential elements to pairs
				for i, el := range elements {
					key := &ast.IntegerLiteral{
						Token: token.Token{Type: token.INT, Literal: strconv.Itoa(i)},
						Value: int64(i),
					}
					pairs = append(pairs, ast.HashPairLiteral{Key: key, Value: el})
				}
				elements = nil
			}
			p.nextToken() // consume =>
			p.nextToken() // move to value
			val := p.parseExpression(LOWEST)
			pairs = append(pairs, ast.HashPairLiteral{Key: expr, Value: val})

			// Update nextIdx if key is an integer literal
			if il, ok := expr.(*ast.IntegerLiteral); ok {
				if il.Value >= nextIdx {
					nextIdx = il.Value + 1
				}
			}
		} else {
			if isHash {
				key := &ast.IntegerLiteral{
					Token: token.Token{Type: token.INT, Literal: strconv.FormatInt(nextIdx, 10)},
					Value: nextIdx,
				}
				pairs = append(pairs, ast.HashPairLiteral{Key: key, Value: expr})
			} else {
				elements = append(elements, expr)
			}
			nextIdx++
		}

		if p.peekTokenIs(token.COMMA) {
			p.nextToken()
		} else if !p.peekTokenIs(endToken) {
			break
		}
	}

	if !p.expectPeek(endToken) {
		return nil
	}

	if isHash {
		return &ast.HashLiteral{Token: tokenStart, Pairs: pairs}
	}
	return &ast.ArrayLiteral{Token: tokenStart, Elements: elements}
}

func (p *Parser) parseListExpression() ast.Expression {
	expr := &ast.ListExpression{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	// parseArrayBody handles the elements and the final RPAREN
	// It returns an ArrayLiteral, we need its Elements
	arrayBody := p.parseArrayBody(expr.Token, token.RPAREN)
	if arrayBody == nil {
		return nil
	}
	if arrLit, ok := arrayBody.(*ast.ArrayLiteral); ok {
		expr.Elements = arrLit.Elements
	} else {
		// This case should ideally not happen if parseArrayBody is correctly used for list()
		// but it's good to handle defensively.
		p.errors = append(p.errors, fmt.Sprintf("[%d, %d] Expected array literal for list() elements", expr.Token.Line, expr.Token.Column))
		return nil
	}

	return expr
}

func (p *Parser) parseCloneExpression() ast.Expression {
	expr := &ast.CloneExpression{Token: p.curToken}

	p.nextToken()

	expr.Value = p.parseExpression(PREFIX)

	return expr
}

func (p *Parser) parseMatchExpression() ast.Expression {
	expr := &ast.MatchExpression{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()
	expr.Condition = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	p.nextToken()

	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		if p.curTokenIs(token.COMMA) {
			p.nextToken()
			continue
		}

		arm := &ast.MatchArm{Token: p.curToken}

		if p.curTokenIs(token.T_DEFAULT) {
			arm.IsDefault = true
		} else {
			for {
				cond := p.parseExpression(LOWEST)
				arm.Conditions = append(arm.Conditions, cond)

				if p.peekTokenIs(token.COMMA) {
					p.nextToken()
					p.nextToken()
				} else {
					break
				}
			}
		}

		if !p.expectPeek(token.DOUBLE_ARROW) {
			return nil
		}

		p.nextToken()
		arm.Body = p.parseExpression(LOWEST)
		expr.Arms = append(expr.Arms, arm)

		if p.peekTokenIs(token.COMMA) {
			p.nextToken()
		}

		p.nextToken()
	}

	return expr
}

func (p *Parser) parseTernaryExpression(condition ast.Expression) ast.Expression {
	expression := &ast.TernaryExpression{
		Token:     p.curToken,
		Condition: condition,
	}

	p.nextToken()

	if p.curTokenIs(token.COLON) {
		// (cleaned comment)
		expression.Consequence = nil
	} else {
		expression.Consequence = p.parseExpression(LOWEST)
		if !p.expectPeek(token.COLON) {
			return nil
		}
	}

	p.nextToken()
	// Parse alternative at LOGICAL_AND_LOW (= ASSIGNMENT-1) precedence.
	// This allows assignment expressions ($c .= 'd') to appear in the alternative,
	// but prevents absorbing low-precedence keyword operators (or, xor, and)
	// which should bind OUTSIDE the ternary per PHP's precedence rules.
	// e.g., $a ? $b : $c or $d → ($a ? $b : $c) or $d  (not $a ? $b : ($c or $d))
	expression.Alternative = p.parseExpression(LOGICAL_AND_LOW)

	return expression
}

func (p *Parser) parseNullCoalesceExpression(left ast.Expression) ast.Expression {
	expression := &ast.NullCoalesceExpression{
		Token: p.curToken,
		Left:  left,
	}

	// Use LOWEST precedence for right side: PHP's ?? has higher precedence
	// than =, so $a ?? $b = $c parses as $a ?? ($b = $c).
	p.nextToken()
	expression.Right = p.parseExpression(LOWEST)

	return expression
}

func (p *Parser) parseFunctionParameters() []*ast.Parameter {
	parameters := []*ast.Parameter{}

	if p.peekTokenIs(token.RPAREN) {
		p.nextToken()
		return parameters
	}

	p.nextToken()

	for {
		param := &ast.Parameter{}

		// PHP 8.0+ constructor promotion: check for visibility modifiers
		switch p.curToken.Type {
		case token.T_PUBLIC:
			param.PromotionVisibility = "public"
			p.nextToken()
		case token.T_PROTECTED:
			param.PromotionVisibility = "protected"
			p.nextToken()
		case token.T_PRIVATE:
			param.PromotionVisibility = "private"
			p.nextToken()
		}
		// Also handle 'readonly' keyword after or instead of visibility
		if p.curToken.Type == token.IDENT && p.curToken.Literal == "readonly" {
			if param.PromotionVisibility == "" {
				param.PromotionVisibility = "public" // readonly without visibility defaults to public promotion
			}
			p.nextToken()
		}

		// Check for type hint (including nullable and namespaced)
		if p.curTokenIs(token.QUESTION) || p.curTokenIs(token.T_NS_SEPARATOR) || p.curTokenIs(token.IDENT) || p.isKeywordToken(p.curToken.Type) {
			param.Type, param.IsNullable = p.parseTypeIdentifier()
			p.nextToken()
		}

		if p.curTokenIs(token.AMPERSAND) {
			param.IsReference = true
			p.nextToken()
		}

		if p.curTokenIs(token.T_ELLIPSIS) {
			param.IsVariadic = true
			p.nextToken()
		}

		if !p.curTokenIs(token.T_VARIABLE) && !p.curTokenIs(token.IDENT) {
			// Error: expected variable name
		}

		param.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

		if p.peekTokenIs(token.ASSIGN) {
			if param.IsVariadic {
				p.errors = append(p.errors, fmt.Sprintf("[%d, %d] Variadic parameter $%s cannot have a default value", p.curToken.Line, p.curToken.Column, param.Name.Value))
			}
			p.nextToken()
			p.nextToken()
			param.Default = p.parseExpression(LOWEST)
		}
		parameters = append(parameters, param)

		if param.IsVariadic && p.peekTokenIs(token.COMMA) {
			p.errors = append(p.errors, fmt.Sprintf("[%d, %d] Only the last parameter can be variadic", p.curToken.Line, p.curToken.Column))
		}

		if p.peekTokenIs(token.COMMA) {
			p.nextToken()
			// PHP 7.3+: trailing comma in parameter lists — function foo($a, $b,)
			if p.peekTokenIs(token.RPAREN) {
				break
			}
			p.nextToken()
		} else {
			break
		}
	}

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	return parameters
}

func (p *Parser) parseCallExpression(function ast.Expression) ast.Expression {
	lparenTok := p.curToken
	// PHP 8.1 First Class Callable Syntax: func(...) -> Closure::fromCallable(func)
	// Detect pattern: LPAREN ELLIPSIS RPAREN
	if p.peekTokenIs(token.T_ELLIPSIS) {
		// Look ahead: after '...' is ')' ?
		saved := p.peekToken
		_ = saved
		// Consume '...'
		p.nextToken() // now on T_ELLIPSIS
		if p.peekTokenIs(token.RPAREN) {
			p.nextToken() // consume ')'
			// Return a special CallableRef node — reuse SpreadExpression with nil Right
			// to signal "this is a first-class callable reference"
			_ = lparenTok
			return &ast.SpreadExpression{Token: p.curToken, Right: function}
		}
		// Not callable syntax — backtrack by pushing back and fall through
		// We consumed ELLIPSIS but peekToken is not RPAREN.
		// In practice, valid PHP code can't have just '...' followed by non-')' as sole arg,
		// but handle gracefully: treat as spread of function (unusual but parseable)
		exp := &ast.CallExpression{Token: lparenTok, Function: function}
		args := []ast.Expression{&ast.SpreadExpression{Token: p.curToken, Right: p.parseExpression(LOWEST)}}
		for p.peekTokenIs(token.COMMA) {
			p.nextToken()
			p.nextToken()
			args = append(args, p.parseExpressionOrNamedArg())
		}
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
		exp.Arguments = args
		return exp
	}
	exp := &ast.CallExpression{Token: lparenTok, Function: function}
	exp.Arguments = p.parseExpressionList(token.RPAREN)
	return exp
}

func (p *Parser) parseIndexExpression(left ast.Expression) ast.Expression {
	exp := &ast.IndexExpression{Token: p.curToken, Left: left}

	// (cleaned comment)
	if p.peekTokenIs(token.RBRACKET) {
		p.nextToken()
		exp.Index = nil
		return exp
	}

	p.nextToken()
	exp.Index = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RBRACKET) {
		return nil
	}

	return exp
}

func (p *Parser) parseIssetExpression() ast.Expression {
	exp := &ast.IssetExpression{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	exp.Arguments = p.parseExpressionList(token.RPAREN)

	return exp
}

func (p *Parser) parseEmptyExpression() ast.Expression {
	exp := &ast.EmptyExpression{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()
	exp.Argument = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	return exp
}

func (p *Parser) parseExitExpression() ast.Expression {
	exp := &ast.ExitExpression{Token: p.curToken}

	// (cleaned comment)
	if p.peekTokenIs(token.LPAREN) {
		p.nextToken()

		if p.peekTokenIs(token.RPAREN) {
			p.nextToken()
			return exp
		}

		p.nextToken()
		exp.Argument = p.parseExpression(LOWEST)

		if !p.expectPeek(token.RPAREN) {
			return nil
		}
	} else {
		// (cleaned comment)
		// (cleaned comment)
		// (cleaned comment)
		// (cleaned comment)
	}

	return exp
}

func (p *Parser) parseExpressionList(end token.TokenType) []ast.Expression {
	list := []ast.Expression{}

	if p.peekTokenIs(end) {
		p.nextToken()
		return list
	}

	p.nextToken()
	list = append(list, p.parseExpressionOrNamedArg())

	for p.peekTokenIs(token.COMMA) {
		p.nextToken()
		// PHP 7.3+: trailing comma in function calls — foo($a, $b,)
		if p.peekTokenIs(end) {
			p.nextToken()
			return list
		}
		p.nextToken()
		list = append(list, p.parseExpressionOrNamedArg())
	}

	if !p.expectPeek(end) {
		return nil
	}

	return list
}

// parseExpressionOrNamedArg parses either a named argument (name: expr) or a regular expression.
func (p *Parser) parseExpressionOrNamedArg() ast.Expression {
	// Check for named argument: IDENT (or keyword used as arg name) followed by COLON (not ::)
	// PHP 8.0+ allows any keyword as a named argument name (e.g. default:, match:, fn:)
	isNamedArgCandidate := p.curToken.Type == token.IDENT
	if !isNamedArgCandidate {
		// Check if current token is a keyword that could be used as named arg name
		switch p.curToken.Type {
		case token.T_DEFAULT, token.T_MATCH, token.T_FN, token.T_CLASS,
			token.T_ARRAY, token.T_LIST, token.T_FUNCTION,
			token.T_SWITCH, token.T_CASE, token.T_FOR, token.T_FOREACH,
			token.T_WHILE, token.T_DO, token.T_IF, token.T_ELSE,
			token.T_RETURN, token.T_ECHO, token.T_PRINT,
			token.T_TRY, token.T_CATCH, token.T_FINALLY,
			token.T_THROW, token.T_NEW, token.T_STATIC,
			token.T_PUBLIC, token.T_PROTECTED, token.T_PRIVATE,
			token.T_ABSTRACT, token.T_FINAL, token.T_INTERFACE,
			token.T_EXTENDS, token.T_IMPLEMENTS, token.T_CONST,
			token.T_GLOBAL, token.T_ISSET, token.T_UNSET,
			token.T_EMPTY, token.T_NAMESPACE, token.T_USE, token.T_AS,
			token.T_INCLUDE, token.T_REQUIRE, token.T_TRAIT,
			token.T_TRUE, token.T_FALSE, token.T_CLONE:
			isNamedArgCandidate = true
		}
	}
	if isNamedArgCandidate && p.peekTokenIs(token.COLON) {
		nameToken := p.curToken
		name := p.curToken.Literal
		p.nextToken() // consume name (move to :)
		p.nextToken() // consume : (move to value)
		value := p.parseExpression(LOWEST)
		return &ast.NamedArgument{Token: nameToken, Name: name, Value: value}
	}
	return p.parseExpression(LOWEST)
}

func (p *Parser) parseClassStatement() ast.Statement {
	stmt := &ast.ClassStatement{Token: p.curToken}

	if !p.expectPeek(token.IDENT) {
		return nil
	}

	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

	if p.peekTokenIs(token.T_EXTENDS) {
		p.nextToken()
		if p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR) {
			p.nextToken()
			stmt.Parent = p.parseIdentifier().(*ast.Identifier)
		} else {
			return nil
		}
	}

	if p.peekTokenIs(token.T_IMPLEMENTS) {
		p.nextToken()
		for {
			if p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR) {
				p.nextToken()
				stmt.Implements = append(stmt.Implements, p.parseIdentifier().(*ast.Identifier))
			} else {
				return nil
			}
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
			} else {
				break
			}
		}
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	p.nextToken()
	stmt.Body, stmt.Traits = p.parseClassOrTraitBody()

	return stmt
}

func (p *Parser) parseTraitStatement() ast.Statement {
	stmt := &ast.TraitStatement{Token: p.curToken}

	if !p.expectPeek(token.IDENT) {
		return nil
	}

	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	p.nextToken()
	stmt.Body, stmt.Traits = p.parseClassOrTraitBody()

	return stmt
}

func (p *Parser) parseClassOrTraitBody() (*ast.BlockStatement, []*ast.Identifier) {
	body := &ast.BlockStatement{Token: p.curToken, Statements: []ast.Statement{}}
	var traits []*ast.Identifier

	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		if p.curTokenIs(token.SEMICOLON) {
			p.nextToken()
			continue
		}

		// Parse modifiers
		isStatic := false
		isAbstract := false
		isFinal := false
		var visibilityToken token.Token

		for {
			if p.curTokenIs(token.T_STATIC) {
				isStatic = true
				p.nextToken()
			} else if p.curTokenIs(token.T_ABSTRACT) {
				isAbstract = true
				p.nextToken()
			} else if p.curTokenIs(token.T_FINAL) {
				isFinal = true
				p.nextToken()
			} else if p.curTokenIs(token.T_PUBLIC) || p.curTokenIs(token.T_PROTECTED) || p.curTokenIs(token.T_PRIVATE) {
				visibilityToken = p.curToken
				p.nextToken()
			} else {
				break
			}
		}

		// Handle optional const (can have visibility)
		if p.curTokenIs(token.T_CONST) {
			stmt := &ast.ClassConstantStatement{Token: p.curToken, Modifier: visibilityToken}
			p.nextToken() // consume 'const'

			if !p.curTokenIs(token.IDENT) && !p.isKeywordToken(p.curToken.Type) {
				continue
			}
			stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

			if !p.expectPeek(token.ASSIGN) {
				continue
			}
			p.nextToken() // move to value

			stmt.Value = p.parseExpression(LOWEST)

			if p.peekTokenIs(token.SEMICOLON) {
				p.nextToken()
			}
			p.nextToken()
			body.Statements = append(body.Statements, stmt)
			continue
		}

		// Now parse member: function or property
		if p.curTokenIs(token.T_FUNCTION) {
			fnToken := p.curToken
			p.nextToken()

			returnsRef := false
			if p.curTokenIs(token.AMPERSAND) {
				returnsRef = true
				p.nextToken()
			}

			if !p.curTokenIs(token.IDENT) && !p.isKeywordToken(p.curToken.Type) {
				continue
			}

			methodName := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}
			if !p.expectPeek(token.LPAREN) {
				continue
			}

			params := p.parseFunctionParameters()

			var returnType *ast.Identifier
			var isReturnTypeNullable bool
			if p.peekTokenIs(token.COLON) {
				p.nextToken() // move to ":"
				p.nextToken() // move to start of type
				returnType, isReturnTypeNullable = p.parseTypeIdentifier()
			}

			var methodBody *ast.BlockStatement

			if isAbstract {
				if !p.expectPeek(token.SEMICOLON) {
					continue
				}
				p.nextToken()
			} else {
				if !p.expectPeek(token.LBRACE) {
					continue
				}
				methodBody = p.parseBlockStatement()
				p.nextToken()
			}

			fnStmt := &ast.FunctionStatement{
				Token:                fnToken,
				Name:                 methodName,
				Parameters:           params,
				ReturnType:           returnType,
				IsReturnTypeNullable: isReturnTypeNullable,
				Body:                 methodBody,
				Modifier:             visibilityToken,
				IsStatic:             isStatic,
				IsAbstract:           isAbstract,
				IsFinal:              isFinal,
				ReturnsReference:     returnsRef,
			}
			body.Statements = append(body.Statements, fnStmt)
			continue
		} else if p.curTokenIs(token.T_USE) {
			useStmt := &ast.UseTraitStatement{Token: p.curToken}
			p.nextToken()

			for {
				// Support both bare names and FQCN (e.g., \A\T or Namespace\TraitName)
				if !p.curTokenIs(token.IDENT) && !p.curTokenIs(token.T_NS_SEPARATOR) {
					break
				}
				parsed := p.parseIdentifier()
				if parsed == nil {
					break
				}
				if ident, ok := parsed.(*ast.Identifier); ok {
					useStmt.Traits = append(useStmt.Traits, ident)
				}
				if p.peekTokenIs(token.COMMA) {
					p.nextToken()
					p.nextToken()
				} else {
					break
				}
			}

			// Handle both `use Trait;` and `use Trait { ... }` (conflict resolution)
			if p.peekTokenIs(token.LBRACE) {
				// Conflict resolution block: use A, B { A::foo insteadof B; A::bar as baz; }
				p.nextToken() // consume {
				p.nextToken() // move into block body
				for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
					// Skip entire conflict resolution body for now—
					// consume tokens until we hit the closing brace.
					p.nextToken()
				}
				// curToken is now RBRACE
			} else if !p.expectPeek(token.SEMICOLON) {
				continue
			}
			body.Statements = append(body.Statements, useStmt)
			for _, t := range useStmt.Traits {
				traits = append(traits, t)
			}
			p.nextToken()
			continue
		}

		// Skip typed property type hints: e.g. "private static array $vars = []"
		// After modifiers, current token may be a type hint (int, string, array, bool, ?Type, \FQCN)
		// Supports union types (Type|Type2) and intersection types (Type&Type2)
		// If so, skip it so the T_VARIABLE branch below handles the property.
		if p.curTokenIs(token.QUESTION) && (p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR)) {
			// Nullable type hint: ?Type $prop
			p.nextToken() // skip '?'
			for p.peekTokenIs(token.T_NS_SEPARATOR) || p.peekTokenIs(token.IDENT) {
				p.nextToken()
			}
			// Handle union after nullable: ?Type|Type2 (unusual but valid in PHP 8.0+)
			for p.peekTokenIs(token.BITWISE_OR) || p.peekTokenIs(token.AMPERSAND) {
				p.nextToken() // skip | or &
				for p.peekIsTypeName() || p.peekTokenIs(token.T_NS_SEPARATOR) {
					p.nextToken()
				}
			}
			if p.peekTokenIs(token.T_VARIABLE) {
				p.nextToken() // move to $variable
			}
		} else if (p.curTokenIs(token.IDENT) || p.curTokenIs(token.T_ARRAY) || p.curTokenIs(token.T_CALLABLE) || p.curTokenIs(token.T_SELF)) &&
			(p.peekTokenIs(token.T_VARIABLE) || p.peekTokenIs(token.BITWISE_OR) || p.peekTokenIs(token.AMPERSAND)) {
			// Simple type, union type, or intersection type: Type $prop, Type|Type2 $prop
			if p.peekTokenIs(token.T_VARIABLE) {
				// Simple type: type $prop
				p.nextToken() // skip type hint, now on $variable
			} else {
				// Union or intersection type: Type|Type2 $prop
				for p.peekTokenIs(token.BITWISE_OR) || p.peekTokenIs(token.AMPERSAND) {
					p.nextToken() // skip | or &
					// Consume the following type name (may be FQCN)
					for p.peekIsTypeName() || p.peekTokenIs(token.T_NS_SEPARATOR) {
						p.nextToken()
					}
				}
				if p.peekTokenIs(token.T_VARIABLE) {
					p.nextToken() // move to $variable
				}
			}
		} else if p.curTokenIs(token.T_NS_SEPARATOR) && p.peekTokenIs(token.IDENT) {
			// FQCN type hint: \Namespace\Type $prop
			for p.peekTokenIs(token.T_NS_SEPARATOR) || p.peekTokenIs(token.IDENT) {
				p.nextToken()
			}
			// Handle union after FQCN: \Ns\Type|Type2 $prop
			for p.peekTokenIs(token.BITWISE_OR) || p.peekTokenIs(token.AMPERSAND) {
				p.nextToken() // skip | or &
				for p.peekIsTypeName() || p.peekTokenIs(token.T_NS_SEPARATOR) {
					p.nextToken()
				}
			}
			if p.peekTokenIs(token.T_VARIABLE) {
				p.nextToken()
			}
		} else if p.curTokenIs(token.IDENT) && p.peekTokenIs(token.T_NS_SEPARATOR) {
			// Non-leading-backslash FQCN: Namespace\Type $prop
			for p.peekTokenIs(token.T_NS_SEPARATOR) || p.peekTokenIs(token.IDENT) {
				p.nextToken()
			}
			// Handle union after FQCN
			for p.peekTokenIs(token.BITWISE_OR) || p.peekTokenIs(token.AMPERSAND) {
				p.nextToken() // skip | or &
				for p.peekIsTypeName() || p.peekTokenIs(token.T_NS_SEPARATOR) {
					p.nextToken()
				}
			}
			if p.peekTokenIs(token.T_VARIABLE) {
				p.nextToken()
			}
		}

		if p.curTokenIs(token.T_VARIABLE) {
			propToken := p.curToken
			propName := &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

			var value ast.Expression
			if p.peekTokenIs(token.ASSIGN) {
				p.nextToken()
				p.nextToken()
				value = p.parseExpression(LOWEST)
			}

			propStmt := &ast.VariableStatement{
				Token:       propToken,
				Name:        propName,
				Value:       value,
				Modifier:    visibilityToken,
				IsStatic:    isStatic,
				AssignToken: token.Token{Type: token.ASSIGN, Literal: "="},
			}
			body.Statements = append(body.Statements, propStmt)

			if p.peekTokenIs(token.SEMICOLON) {
				p.nextToken()
			}
			p.nextToken()
			continue
		}

		if !p.curTokenIs(token.EOF) && !p.curTokenIs(token.RBRACE) {
			p.nextToken()
		}
	}

	return body, traits
}
func (p *Parser) parseInterfaceStatement() ast.Statement {
	stmt := &ast.InterfaceStatement{Token: p.curToken}

	if !p.expectPeek(token.IDENT) {
		return nil
	}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

	if p.peekTokenIs(token.T_EXTENDS) {
		p.nextToken()
		for {
			if p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR) {
				p.nextToken()
				stmt.Extends = append(stmt.Extends, p.parseIdentifier().(*ast.Identifier))
			} else {
				return nil
			}
			if p.peekTokenIs(token.COMMA) {
				p.nextToken()
			} else {
				break
			}
		}
	}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	p.nextToken()
	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		if p.curTokenIs(token.SEMICOLON) {
			p.nextToken()
			continue
		}

		// Skip visibility modifiers (public is default in interfaces)
		if p.curTokenIs(token.T_PUBLIC) {
			p.nextToken()
		}

		// Handle const declarations (e.g. const DBO_DEBUG = 1;)
		if p.curTokenIs(token.T_CONST) {
			constStmt := &ast.ClassConstantStatement{Token: p.curToken}
			p.nextToken() // consume 'const'

			if !p.curTokenIs(token.IDENT) && !p.isKeywordToken(p.curToken.Type) {
				p.nextToken()
				continue
			}
			constStmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

			if !p.expectPeek(token.ASSIGN) {
				p.nextToken()
				continue
			}
			p.nextToken() // move to value

			constStmt.Value = p.parseExpression(LOWEST)

			if p.peekTokenIs(token.SEMICOLON) {
				p.nextToken()
			}
			p.nextToken()
			stmt.Constants = append(stmt.Constants, constStmt)
			continue
		}

		if p.curTokenIs(token.T_FUNCTION) {
			method := p.parseInterfaceMethodSignature()
			if method != nil {
				stmt.Methods = append(stmt.Methods, method)
			} else {
				// Report error and skip to next semicolon/RBRACE to avoid infinite loop.
				p.errors = append(p.errors, fmt.Sprintf(
					"[Line %d, Column %d] failed to parse interface method signature near %s (%q)",
					p.curToken.Line, p.curToken.Column, p.curToken.Type, p.curToken.Literal))
				for !p.curTokenIs(token.SEMICOLON) && !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
					p.nextToken()
				}
				if p.curTokenIs(token.SEMICOLON) {
					p.nextToken()
				}
			}
		} else {
			p.nextToken()
		}
	}

	return stmt
}

func (p *Parser) parseInterfaceMethodSignature() *ast.FunctionStatement {
	stmt := &ast.FunctionStatement{Token: p.curToken}

	// Support reference-return methods: function &name()
	if p.peekTokenIs(token.AMPERSAND) {
		p.nextToken() // consume '&'
		stmt.ReturnsReference = true
	}

	// Accept both regular identifiers and keyword tokens as method names
	// (PHP allows keywords like empty, clone, list as method names)
	if p.peekTokenIs(token.IDENT) || p.isKeywordToken(p.peekToken.Type) {
		p.nextToken()
	} else {
		p.peekError(token.IDENT)
		return nil
	}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	stmt.Parameters = p.parseFunctionParameters()

	if p.peekTokenIs(token.COLON) {
		p.nextToken() // move to ":"
		p.nextToken() // move to start of type
		stmt.ReturnType, stmt.IsReturnTypeNullable = p.parseTypeIdentifier()
	}

	if !p.expectPeek(token.SEMICOLON) {
		return nil
	}

	return stmt
}

func (p *Parser) parseNewExpression() ast.Expression {
	exp := &ast.NewExpression{Token: p.curToken}

	p.nextToken() // consume new

	// Anonymous class: new class { ... } or new class(...) extends X implements Y { ... }
	if p.curTokenIs(token.T_CLASS) {
		classStmt := &ast.ClassStatement{Token: p.curToken}

		// Generate a unique anonymous class name
		p.anonClassCounter++
		classStmt.Name = &ast.Identifier{
			Token: p.curToken,
			Value: fmt.Sprintf("class@anonymous_%d", p.anonClassCounter),
			Index: -1,
		}

		// Optional constructor arguments: new class($arg1, $arg2) { ... }
		if p.peekTokenIs(token.LPAREN) {
			p.nextToken()
			exp.Arguments = p.parseExpressionList(token.RPAREN)
		} else {
			exp.Arguments = []ast.Expression{}
		}

		// Optional extends
		if p.peekTokenIs(token.T_EXTENDS) {
			p.nextToken()
			if p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR) {
				p.nextToken()
				classStmt.Parent = p.parseIdentifier().(*ast.Identifier)
			}
		}

		// Optional implements
		if p.peekTokenIs(token.T_IMPLEMENTS) {
			p.nextToken()
			for {
				if p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR) {
					p.nextToken()
					classStmt.Implements = append(classStmt.Implements, p.parseIdentifier().(*ast.Identifier))
				} else {
					break
				}
				if p.peekTokenIs(token.COMMA) {
					p.nextToken()
				} else {
					break
				}
			}
		}

		// Parse class body
		if !p.expectPeek(token.LBRACE) {
			return nil
		}
		p.nextToken()
		classStmt.Body, classStmt.Traits = p.parseClassOrTraitBody()

		exp.Class = classStmt
		return exp
	}

	// Parse at CALL precedence so array access like $conf['class'] is included
	exp.Class = p.parseExpression(CALL)

	if p.peekTokenIs(token.LPAREN) {
		p.nextToken()
		exp.Arguments = p.parseExpressionList(token.RPAREN)
	} else {
		exp.Arguments = []ast.Expression{}
	}

	return exp
}

func (p *Parser) parseMemberIndexExpression(left ast.Expression) ast.Expression {
	exp := &ast.MemberIndexExpression{Token: p.curToken, Left: left, NullSafe: p.curToken.Type == token.T_NULLSAFE_OBJECT_OPERATOR}

	p.nextToken() // consume ->

	// (cleaned comment)
	if p.isKeywordToken(p.curToken.Type) {
		exp.Member = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}
	} else {
		// (cleaned comment)
		exp.Member = p.parseExpression(MEMBER)
	}

	return exp
}

func (p *Parser) parseMemberAssignment(memExpr *ast.MemberIndexExpression) *ast.MemberAssignmentStatement {
	stmt := &ast.MemberAssignmentStatement{
		Token: p.peekToken, // The assign operator
		Left:  memExpr,
	}

	if !isAssignmentOp(p.peekToken.Type) {
		return nil
	}

	p.nextToken() // move to operator
	stmt.Token = p.curToken

	p.nextToken() // move to value
	stmt.Value = p.parseExpression(LOWEST)

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseIfExpression() ast.Expression {
	expression := &ast.IfExpression{Token: p.curToken}
	// if (cond)
	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()
	expression.Condition = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	isAlternative := p.peekTokenIs(token.COLON)
	if isAlternative {
		p.nextToken() // move to ":"
		expression.Consequence = p.parseAlternativeBlock(token.T_ELSEIF, token.T_ELSE, token.T_ENDIF)
	} else {
		expression.Consequence = p.parseBlockStatementOrSingleStatement()
	}

	// (cleaned comment)
	expression.ElseIfs = []*ast.ElseIfClause{}
	for {
		if !p.curTokenIn(token.T_ELSEIF, token.T_ELSE) && p.peekTokenIn(token.T_ELSEIF, token.T_ELSE) {
			p.nextToken()
		}

		// (cleaned comment)
		if p.curTokenIs(token.T_ELSEIF) {
			// (cleaned comment)
			elseifClause := &ast.ElseIfClause{Token: p.curToken}

			// (cleaned comment)
			if !p.expectPeek(token.LPAREN) {
				return nil
			}
			p.nextToken()
			elseifClause.Condition = p.parseExpression(LOWEST)

			if !p.expectPeek(token.RPAREN) {
				return nil
			}

			if isAlternative {
				if !p.expectPeek(token.COLON) {
					return nil
				}
				elseifClause.Consequence = p.parseAlternativeBlock(token.T_ELSEIF, token.T_ELSE, token.T_ENDIF)
			} else {
				elseifClause.Consequence = p.parseBlockStatementOrSingleStatement()
			}

			// (cleaned comment)
			expression.ElseIfs = append(expression.ElseIfs, elseifClause)

			// (cleaned comment)
			continue
		}
		if p.curTokenIs(token.T_ELSE) {
			if isAlternative {
				if !p.expectPeek(token.COLON) {
					return nil
				}
				expression.Alternative = p.parseAlternativeBlock(token.T_ENDIF)
			} else {
				expression.Alternative = p.parseBlockStatementOrSingleStatement()
			}
			break
		}

		// (cleaned comment)
		break
	}

	if isAlternative {
		if !p.curTokenIs(token.T_ENDIF) {
			p.peekError(token.T_ENDIF)
			return nil
		}
		if p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}
	}

	return expression
}

// (cleaned comment)
func (p *Parser) curTokenIn(tokens ...token.TokenType) bool {
	for _, t := range tokens {
		if p.curToken.Type == t {
			return true
		}
	}
	return false
}

func (p *Parser) peekTokenIn(tokens ...token.TokenType) bool {
	for _, t := range tokens {
		if p.peekToken.Type == t {
			return true
		}
	}
	return false
}

func (p *Parser) parseAlternativeBlock(stopTokens ...token.TokenType) *ast.BlockStatement {
	block := &ast.BlockStatement{Token: p.curToken}
	block.Statements = []ast.Statement{}

	// Enter with ":" as curToken
	p.nextToken() // move past ":"

	for !p.curTokenIn(stopTokens...) && !p.curTokenIs(token.EOF) {
		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}

		if !p.peekTokenIn(stopTokens...) && p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}
		p.nextToken()
	}
	return block
}

func (p *Parser) parseBlockStatementOrSingleStatement() *ast.BlockStatement {
	if p.peekTokenIs(token.LBRACE) {
		p.nextToken()
		return p.parseBlockStatement()
	}
	// (cleaned comment)
	p.nextToken()
	stmt := p.parseStatement()
	return &ast.BlockStatement{
		Token:      p.curToken,
		Statements: []ast.Statement{stmt},
	}
}

func (p *Parser) parseBlockStatement() *ast.BlockStatement {
	block := &ast.BlockStatement{Token: p.curToken}
	block.Statements = []ast.Statement{}

	p.nextToken()

	for !p.curTokenIs(token.RBRACE) && !p.curTokenIs(token.EOF) {
		stmt := p.parseStatement()
		if stmt != nil {
			block.Statements = append(block.Statements, stmt)
		}

		// (cleaned comment)
		if !p.peekTokenIs(token.RBRACE) && p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}

		p.nextToken()
	}
	// (cleaned comment)
	return block
}

func (p *Parser) parseSwitchStatement() ast.Statement {
	stmt := &ast.SwitchStatement{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()
	stmt.Discriminant = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	isAlternative := p.peekTokenIs(token.COLON)
	if isAlternative {
		p.nextToken() // move to ":"
	} else if !p.expectPeek(token.LBRACE) {
		return nil
	}

	p.nextToken()

	isStatic := true
	for !p.curTokenIn(token.RBRACE, token.T_ENDSWITCH) && !p.curTokenIs(token.EOF) {
		// (cleaned comment)
		if !p.curTokenIs(token.T_CASE) && !p.curTokenIs(token.T_DEFAULT) {
			p.nextToken()
			continue
		}

		caseStmt := &ast.CaseStatement{Token: p.curToken}
		if p.curTokenIs(token.T_CASE) {
			p.nextToken()
			caseStmt.Value = p.parseExpression(LOWEST)
			if !p.isStaticExpression(caseStmt.Value) {
				isStatic = false
			}
		} else {
			// default
			caseStmt.Value = nil
		}

		// (cleaned comment)
		if !p.peekTokenIs(token.COLON) && !p.peekTokenIs(token.SEMICOLON) {
			if !p.curTokenIs(token.COLON) && !p.curTokenIs(token.SEMICOLON) {
				// (cleaned comment)
			}
		} else {
			p.nextToken()
		}

		p.nextToken()

		// (cleaned comment)
		for !p.curTokenIn(token.T_CASE, token.T_DEFAULT, token.RBRACE, token.T_ENDSWITCH) && !p.curTokenIs(token.EOF) {
			s := p.parseStatement()
			if s != nil {
				caseStmt.Body = append(caseStmt.Body, s)
			}

			if !p.peekTokenIn(token.T_CASE, token.T_DEFAULT, token.RBRACE, token.T_ENDSWITCH) && p.peekTokenIs(token.SEMICOLON) {
				p.nextToken()
			}
			p.nextToken()
		}
		stmt.Cases = append(stmt.Cases, caseStmt)
	}

	if isAlternative {
		if !p.curTokenIs(token.T_ENDSWITCH) {
			p.peekError(token.T_ENDSWITCH)
			return nil
		}
		if p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}
	}

	stmt.IsStatic = isStatic
	return stmt
}

func (p *Parser) isStaticExpression(expr ast.Expression) bool {
	switch expr.(type) {
	case *ast.IntegerLiteral, *ast.FloatLiteral, *ast.StringLiteral, *ast.Boolean:
		return true
	}
	return false
}

// (cleaned comment)

func (p *Parser) curTokenIs(t token.TokenType) bool {
	return p.curToken.Type == t
}

func (p *Parser) peekTokenIs(t token.TokenType) bool {
	return p.peekToken.Type == t
}

func (p *Parser) expectPeek(t token.TokenType) bool {
	if p.peekTokenIs(t) {
		p.nextToken()
		return true
	} else {
		p.peekError(t)
		return false
	}
}

func (p *Parser) SetFilename(filename string) {
	p.filename = filename
}

func (p *Parser) Errors() []string {
	return p.errors
}

func (p *Parser) peekError(t token.TokenType) {
	if t == token.ILLEGAL {
		msg := fmt.Sprintf("illegal character detected at line %d, column %d: %s",
			p.curToken.Line, p.curToken.Column, p.curToken.Literal)
		p.errors = append(p.errors, msg)
		return
	}
	msg := fmt.Sprintf("[Line %d, Column %d] expected next token to be %s, got %s (%q) instead",
		p.peekToken.Line, p.peekToken.Column, t, p.peekToken.Type, p.peekToken.Literal)
	p.errors = append(p.errors, msg)
}

func (p *Parser) noPrefixParseFnError(t token.TokenType) {
	msg := fmt.Sprintf("[Line %d, Column %d] no prefix parse function for %s (%q) found", p.curToken.Line, p.curToken.Column, t, p.curToken.Literal)
	p.errors = append(p.errors, msg)
}

func (p *Parser) peekPrecedence() int {
	if p, ok := precedences[p.peekToken.Type]; ok {
		return p
	}
	return LOWEST
}

func (p *Parser) curPrecedence() int {
	if p, ok := precedences[p.curToken.Type]; ok {
		return p
	}
	return LOWEST
}

func (p *Parser) registerPrefix(tokenType token.TokenType, fn prefixParseFn) {
	p.prefixParseFns[tokenType] = fn
}

func (p *Parser) registerInfix(tokenType token.TokenType, fn infixParseFn) {
	p.infixParseFns[tokenType] = fn
}

func (p *Parser) parseWhileStatement() *ast.WhileStatement {
	stmt := &ast.WhileStatement{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()
	stmt.Condition = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	if p.peekTokenIs(token.COLON) {
		p.nextToken() // move to ":"
		stmt.Body = p.parseAlternativeBlock(token.T_ENDWHILE)
		if !p.curTokenIs(token.T_ENDWHILE) {
			p.peekError(token.T_ENDWHILE)
			return nil
		}
		if p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}
	} else {
		stmt.Body = p.parseBlockStatementOrSingleStatement()
	}

	return stmt
}

func (p *Parser) parseForStatement() *ast.ForStatement {
	stmt := &ast.ForStatement{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	// 1. Initialization
	p.nextToken()
	if !p.curTokenIs(token.SEMICOLON) {
		stmt.Init = p.parseForExpressionList(token.SEMICOLON)
	}

	if !p.curTokenIs(token.SEMICOLON) {
		if !p.expectPeek(token.SEMICOLON) {
			return nil
		}
	}

	// 2. Condition
	p.nextToken()
	if !p.curTokenIs(token.SEMICOLON) {
		stmt.Condition = p.parseForExpressionList(token.SEMICOLON)
	}

	if !p.curTokenIs(token.SEMICOLON) {
		if !p.expectPeek(token.SEMICOLON) {
			return nil
		}
	}

	// 3. Iteration
	p.nextToken()
	if !p.curTokenIs(token.RPAREN) {
		stmt.Iter = p.parseForExpressionList(token.RPAREN)
	}

	// After parsing iteration expressions, curToken may be ')' from
	// an inner function call (e.g. prev($arr)), not the for loop's ')'.
	// Always advance to the for loop's closing ')'.
	if !p.curTokenIs(token.RPAREN) {
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
	} else if p.peekTokenIs(token.RPAREN) {
		// curToken is ')' from inner expression, peekToken is for's ')'
		p.nextToken()
	}

	if p.peekTokenIs(token.COLON) {
		p.nextToken() // move to ":"
		stmt.Body = p.parseAlternativeBlock(token.T_ENDFOR)
		if !p.curTokenIs(token.T_ENDFOR) {
			p.peekError(token.T_ENDFOR)
			return nil
		}
		if p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}
	} else {
		stmt.Body = p.parseBlockStatementOrSingleStatement()
	}

	return stmt
}

func (p *Parser) parseForExpressionList(end token.TokenType) []ast.Expression {
	var list []ast.Expression

	if p.curTokenIs(end) {
		return list
	}

	list = append(list, p.parseExpression(LOWEST))

	for p.peekTokenIs(token.COMMA) {
		p.nextToken() // consume separator
		p.nextToken() // move to next expression
		list = append(list, p.parseExpression(LOWEST))
	}

	return list
}

func (p *Parser) parseForeachStatement() *ast.ForeachStatement {
	stmt := &ast.ForeachStatement{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()
	stmt.Array = p.parseExpression(LOWEST)

	if !p.expectPeek(token.T_AS) {
		return nil
	}

	p.nextToken()

	// Check if key => value
	// We need to parse first identifier.
	if p.curTokenIs(token.AMPERSAND) {
		stmt.IsReference = true
		p.nextToken()
	}

	// Check if the value is a list() or [...] destructuring
	if p.curTokenIs(token.T_LIST) || (p.curTokenIs(token.LBRACKET) && !p.curTokenIs(token.T_VARIABLE)) {
		// foreach ($arr as list($a, $b)) or foreach ($arr as [$a, $b])
		stmt.Value = p.parseExpression(LOWEST)
	} else {
		// Parse a full expression to support $obj->prop as key or value
		keyOrValue := p.parseExpression(LOWEST)

		if p.peekTokenIs(token.DOUBLE_ARROW) {
			// Key => [ & ] Value
			if stmt.IsReference {
				// In PHP, key cannot be reference
			}
			stmt.Key = keyOrValue
			p.nextToken() // cur is =>
			p.nextToken() // cur is [ & ] Value

			if p.curTokenIs(token.AMPERSAND) {
				stmt.IsReference = true
				p.nextToken()
			}

			// Value might be list() or [...]
			if p.curTokenIs(token.T_LIST) || p.curTokenIs(token.LBRACKET) {
				stmt.Value = p.parseExpression(LOWEST)
			} else {
				stmt.Value = p.parseExpression(LOWEST)
			}
		} else {
			// Just [ & ] Value
			stmt.Value = keyOrValue
		}
	}

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	if p.peekTokenIs(token.COLON) {
		p.nextToken() // move to ":"
		stmt.Body = p.parseAlternativeBlock(token.T_ENDFOREACH)
		if !p.curTokenIs(token.T_ENDFOREACH) {
			p.peekError(token.T_ENDFOREACH)
			return nil
		}
		if p.peekTokenIs(token.SEMICOLON) {
			p.nextToken()
		}
	} else {
		stmt.Body = p.parseBlockStatementOrSingleStatement()
	}

	return stmt
}

func (p *Parser) parseBreakStatement() *ast.BreakStatement {
	stmt := &ast.BreakStatement{Token: p.curToken, Level: 1}
	// Check for optional level argument: break N;
	if p.peekTokenIs(token.INT) {
		p.nextToken()
		n, err := strconv.Atoi(p.curToken.Literal)
		if err == nil && n >= 1 {
			stmt.Level = n
		}
	}
	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
	return stmt
}

func (p *Parser) parseContinueStatement() *ast.ContinueStatement {
	stmt := &ast.ContinueStatement{Token: p.curToken, Level: 1}
	// Check for optional level argument: continue N;
	if p.peekTokenIs(token.INT) {
		p.nextToken()
		n, err := strconv.Atoi(p.curToken.Literal)
		if err == nil && n >= 1 {
			stmt.Level = n
		}
	}
	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
	return stmt
}

func (p *Parser) parseDoWhileStatement() *ast.DoWhileStatement {
	stmt := &ast.DoWhileStatement{Token: p.curToken}

	if !p.expectPeek(token.LBRACE) {
		return nil
	}

	stmt.Body = p.parseBlockStatement()

	if !p.expectPeek(token.T_WHILE) {
		return nil
	}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()
	stmt.Condition = p.parseExpression(LOWEST)

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseStaticStatement() ast.Statement {
	stmt := &ast.StaticStatement{Token: p.curToken}
	stmt.Declarations = []*ast.StaticVariableDeclaration{}

	p.nextToken() // skip 'static'

	for {
		if !p.curTokenIs(token.T_VARIABLE) {
			p.peekError(token.T_VARIABLE)
			return nil
		}

		decl := &ast.StaticVariableDeclaration{Token: p.curToken}
		decl.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}

		if p.peekTokenIs(token.ASSIGN) {
			p.nextToken()
			p.nextToken()
			decl.Value = p.parseExpression(LOWEST)
		}

		stmt.Declarations = append(stmt.Declarations, decl)

		if p.peekTokenIs(token.COMMA) {
			p.nextToken()
			p.nextToken()
		} else {
			break
		}
	}

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseGlobalStatement() *ast.GlobalStatement {
	stmt := &ast.GlobalStatement{Token: p.curToken}
	stmt.Variables = []*ast.Identifier{}

	if !p.expectPeek(token.T_VARIABLE) {
		return nil
	}

	// Handle $$var (variable variable) in global declarations
	ident := p.curToken
	if ident.Literal == "$" && p.peekTokenIs(token.T_VARIABLE) {
		// This is $$var: the lexer tokenized it as "$" followed by "$var"
		p.nextToken()
		// Store as "$$var" to signal evalGlobalStatement to resolve dynamically
		combined := "$" + p.curToken.Literal // "$" + "$var" = "$$var"
		stmt.Variables = append(stmt.Variables, &ast.Identifier{Token: ident, Value: combined, Index: -1})
	} else {
		stmt.Variables = append(stmt.Variables, &ast.Identifier{Token: ident, Value: ident.Literal, Index: -1})
	}

	for p.peekTokenIs(token.COMMA) {
		p.nextToken()
		if !p.expectPeek(token.T_VARIABLE) {
			return nil
		}
		ident = p.curToken
		if ident.Literal == "$" && p.peekTokenIs(token.T_VARIABLE) {
			p.nextToken()
			combined := "$" + p.curToken.Literal
			stmt.Variables = append(stmt.Variables, &ast.Identifier{Token: ident, Value: combined, Index: -1})
		} else {
			stmt.Variables = append(stmt.Variables, &ast.Identifier{Token: ident, Value: ident.Literal, Index: -1})
		}
	}

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseSelfExpression() ast.Expression {
	return &ast.SelfExpression{Token: p.curToken}
}

func (p *Parser) parseStaticExpression() ast.Expression {
	if p.peekTokenIs(token.T_FUNCTION) {
		p.nextToken() // move to 'function'
		lit := p.parseFunctionLiteral()
		if fl, ok := lit.(*ast.FunctionLiteral); ok {
			fl.IsStatic = true
		}
		return lit
	}
	// PHP 8.0+: static fn() => expr (static arrow function)
	if p.peekTokenIs(token.T_FN) {
		p.nextToken() // move to 'fn'
		lit := p.parseArrowFunction()
		if fl, ok := lit.(*ast.FunctionLiteral); ok {
			fl.IsStatic = true
		}
		return lit
	}
	return &ast.StaticExpression{Token: p.curToken}
}

func (p *Parser) parseParentExpression() ast.Expression {
	return &ast.ParentExpression{Token: p.curToken}
}

func (p *Parser) parseStaticMemberExpression(left ast.Expression) ast.Expression {
	expr := &ast.StaticMemberExpression{
		Token: p.curToken, // :: token
		Class: left,       // ClassName, self, or parent
	}

	p.nextToken() // move past ::

	// Check if it's a property (starts with $)
	if p.curTokenIs(token.T_VARIABLE) {
		if p.curToken.Literal == "$" {
			// Dynamic static property: Class::${$var} or Class::$$var
			// Reuse existing variable-variable parsing
			expr.IsProperty = true
			expr.Member = p.parseVariableExpression()
		} else {
			expr.IsProperty = true
			// For static property, Member is just the variable name without $
			expr.Member = &ast.Identifier{
				Token: p.curToken,
				Value: p.curToken.Literal[1:], // Remove $ prefix
			}
		}
	} else if p.curTokenIs(token.LBRACE) {
		// Dynamic member: Class::{'methodName'} or Class::{$var}
		// Parse expression inside {} as the member name
		p.nextToken() // move past {
		expr.IsProperty = false
		expr.Member = p.parseExpression(LOWEST)
		if !p.expectPeek(token.RBRACE) {
			return nil
		}
	} else if p.curTokenIs(token.IDENT) || p.curTokenIs(token.T_CLASS) || p.isKeywordToken(p.curToken.Type) {
		// It's a method name, constant, ::class, or keyword
		expr.IsProperty = false
		expr.Member = &ast.Identifier{
			Token: p.curToken,
			Value: p.curToken.Literal,
		}
	} else {
		p.peekError(token.IDENT)
		return nil
	}

	return expr
}

func (p *Parser) isKeywordToken(t token.TokenType) bool {
	// Most keywords can be used as property/method names
	// This list covers visibility modifiers and other common keywords found in WP core
	switch t {
	case token.T_PUBLIC, token.T_PROTECTED, token.T_PRIVATE,
		token.T_STATIC, token.T_ABSTRACT, token.T_FINAL,
		token.T_FUNCTION, token.T_CLASS, token.T_INTERFACE, token.T_TRAIT,
		token.T_CONST, token.T_EXTENDS, token.T_IMPLEMENTS,
		token.T_IF, token.T_ELSE, token.T_ELSEIF,
		token.T_RETURN, token.T_TRUE, token.T_FALSE, token.T_ECHO,
		token.T_TRY, token.T_CATCH, token.T_FINALLY, token.T_THROW,
		token.T_FOR, token.T_FOREACH, token.T_WHILE, token.T_DO,
		token.T_SWITCH, token.T_CASE, token.T_DEFAULT,
		token.T_BREAK, token.T_CONTINUE, token.T_GLOBAL,
		token.T_NEW, token.T_CLONE, token.T_MATCH, token.T_INSTANCEOF,
		token.T_UNSET, token.T_ISSET, token.T_EMPTY, token.T_EXIT,
		token.T_INCLUDE, token.T_INCLUDE_ONCE, token.T_REQUIRE, token.T_REQUIRE_ONCE,
		token.T_ARRAY, token.T_LIST, token.T_CALLABLE,
		token.T_NAMESPACE, token.T_USE, token.T_AS,
		token.T_SELF, token.T_PARENT, token.T_PRINT, token.T_FN,
		token.T_LOGICAL_AND, token.T_LOGICAL_OR:
		return true
	}
	return false
}

func (p *Parser) parseTypeIdentifier() (*ast.Identifier, bool) {
	isNullable := false
	if p.curTokenIs(token.QUESTION) {
		isNullable = true
		p.nextToken()
	}

	// Handle namespaced type: \Foo\Bar or Foo\Bar
	if p.curTokenIs(token.T_NS_SEPARATOR) || p.curTokenIs(token.IDENT) || p.isKeywordToken(p.curToken.Type) {
		tok := p.curToken
		var name strings.Builder

		// Handle leading backslash(es)
		if p.curTokenIs(token.T_NS_SEPARATOR) {
			name.WriteString("\\")
			p.nextToken()
			for p.curTokenIs(token.T_NS_SEPARATOR) {
				p.nextToken()
			}
		}

		if p.curTokenIs(token.IDENT) || p.isKeywordToken(p.curToken.Type) {
			name.WriteString(p.curToken.Literal)
			// Handle qualified names: A\B\C
			for p.peekTokenIs(token.T_NS_SEPARATOR) {
				p.nextToken() // consume \
				name.WriteString("\\")
				if !p.expectPeek(token.IDENT) {
					break
				}
				name.WriteString(p.curToken.Literal)
			}
		}

		// Check for 'null' literal in union making it nullable
		firstType := name.String()
		if strings.EqualFold(firstType, "null") {
			isNullable = true
		}

		// PHP 8.0+ union types: int|string|null — consume additional |type parts
		// We discard the union members (GoPHP doesn't enforce types), just track nullable
		for p.peekTokenIs(token.BITWISE_OR) {
			p.nextToken() // consume |
			p.nextToken() // move to next type name
			// Parse next type component (namespaced or bare name)
			if p.curTokenIs(token.T_NS_SEPARATOR) {
				p.nextToken()
				for p.curTokenIs(token.T_NS_SEPARATOR) {
					p.nextToken()
				}
			}
			if p.curTokenIs(token.IDENT) || p.isKeywordToken(p.curToken.Type) {
				if strings.EqualFold(p.curToken.Literal, "null") {
					isNullable = true
				}
				// Consume qualified names like A\B\C
				for p.peekTokenIs(token.T_NS_SEPARATOR) {
					p.nextToken()
					if !p.expectPeek(token.IDENT) {
						break
					}
				}
			}
		}

		ident := &ast.Identifier{Token: tok, Value: firstType, Index: -1}
		return ident, isNullable
	}

	return nil, isNullable
}

func (p *Parser) parseUnsetStatement() *ast.UnsetStatement {
	stmt := &ast.UnsetStatement{Token: p.curToken}

	if !p.expectPeek(token.LPAREN) {
		return nil
	}

	p.nextToken()

	stmt.Variables = []ast.Expression{}
	stmt.Variables = append(stmt.Variables, p.parseExpression(LOWEST))

	for p.peekTokenIs(token.COMMA) {
		p.nextToken() // consume ,
		// PHP 7.3+: trailing comma in unset() — unset($a, $b,)
		if p.peekTokenIs(token.RPAREN) {
			break
		}
		p.nextToken() // move to next expr
		stmt.Variables = append(stmt.Variables, p.parseExpression(LOWEST))
	}

	if !p.expectPeek(token.RPAREN) {
		return nil
	}

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}
func (p *Parser) parseIncludeExpression() ast.Expression {
	exp := &ast.IncludeExpression{Token: p.curToken}

	switch p.curToken.Type {
	case token.T_INCLUDE_ONCE, token.T_REQUIRE_ONCE:
		exp.Once = true
	}
	switch p.curToken.Type {
	case token.T_REQUIRE, token.T_REQUIRE_ONCE:
		exp.MustExist = true
	}

	p.nextToken()

	// (cleaned comment)
	hasParen := p.curTokenIs(token.LPAREN)
	if hasParen {
		p.nextToken()
	}

	exp.Path = p.parseExpression(LOWEST)

	if hasParen {
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
	}

	return exp
}

func (p *Parser) parseNamespaceStatementNode() ast.Statement {
	stmt := &ast.NamespaceStatement{Token: p.curToken}

	if p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR) {
		p.nextToken()
		stmt.Name = p.parseIdentifier().(*ast.Identifier)
	}

	if p.peekTokenIs(token.LBRACE) {
		p.nextToken()
		stmt.IsBracketed = true
		stmt.Body = p.parseBlockStatement()
	} else if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
		stmt.IsBracketed = false
	} else {
		// Global namespace: namespace;
		stmt.IsBracketed = false
	}

	return stmt
}

func (p *Parser) parseNamespaceStatement() ast.Expression {
	tok := p.curToken // 'namespace' token
	// If followed by '\', this is a current-namespace-qualified call/reference:
	// namespace\func_name(...) or namespace\ClassName
	// Build a qualified identifier string like "namespace\funcName"
	if p.peekTokenIs(token.T_NS_SEPARATOR) {
		p.nextToken() // consume '\'
		// Now build the rest of the qualified name
		var name strings.Builder
		name.WriteString("namespace\\")
		for p.peekTokenIs(token.IDENT) || p.peekTokenIs(token.T_NS_SEPARATOR) || p.isKeywordToken(p.peekToken.Type) {
			p.nextToken()
			if p.curTokenIs(token.T_NS_SEPARATOR) {
				name.WriteString("\\")
			} else {
				name.WriteString(p.curToken.Literal)
			}
		}
		return &ast.Identifier{Token: tok, Value: name.String(), Index: -1}
	}
	// Otherwise it's a namespace declaration statement used as expression (unusual)
	res := p.parseNamespaceStatementNode()
	if res == nil {
		return nil
	}
	return &ast.Identifier{Token: p.curToken, Value: "namespace"}
}

func (p *Parser) parseUseStatementNode() ast.Statement {
	stmt := &ast.UseStatement{Token: p.curToken}
	stmt.Uses = []ast.UsePair{}

	// Skip 'function' or 'const' after 'use' (e.g. `use function Foo\bar;` or `use const Foo\BAR;`)
	if p.peekTokenIs(token.T_FUNCTION) || p.peekTokenIs(token.T_CONST) {
		p.nextToken() // skip 'function' or 'const'
	}

	for {
		p.nextToken() // move to first part of qualified name

		// Handle group use: use Foo\Bar\{Baz, Qux};
		// At this point, if we parsed a namespace prefix and see '{', handle the group
		parsed := p.parseIdentifier()
		if parsed == nil {
			// Skip to semicolon
			for !p.curTokenIs(token.SEMICOLON) && !p.curTokenIs(token.EOF) {
				p.nextToken()
			}
			return stmt
		}
		ident, ok := parsed.(*ast.Identifier)
		if !ok {
			for !p.curTokenIs(token.SEMICOLON) && !p.curTokenIs(token.EOF) {
				p.nextToken()
			}
			return stmt
		}

		// Check for group use syntax: use Namespace\{Class1, Class2};
		if p.peekTokenIs(token.LBRACE) {
			prefix := ident.Value
			p.nextToken() // consume '{'
			for {
				p.nextToken() // move to next name
				if p.curTokenIs(token.RBRACE) || p.curTokenIs(token.EOF) {
					break
				}
				innerParsed := p.parseIdentifier()
				if innerParsed == nil {
					break
				}
				if innerIdent, ok := innerParsed.(*ast.Identifier); ok {
					pair := ast.UsePair{}
					pair.Name = &ast.Identifier{
						Token: innerIdent.Token,
						Value: prefix + "\\" + innerIdent.Value,
						Index: -1,
					}
					if p.peekTokenIs(token.T_AS) {
						p.nextToken() // consume 'as'
						if p.expectPeek(token.IDENT) {
							pair.Alias = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}
						}
					}
					stmt.Uses = append(stmt.Uses, pair)
				}
				if p.peekTokenIs(token.COMMA) {
					p.nextToken()
				} else {
					break
				}
			}
			// Consume closing '}'
			if p.peekTokenIs(token.RBRACE) {
				p.nextToken()
			}
			break
		}

		pair := ast.UsePair{}
		pair.Name = ident

		if p.peekTokenIs(token.T_AS) {
			p.nextToken() // consume 'as'
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			pair.Alias = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}
		}

		stmt.Uses = append(stmt.Uses, pair)

		if p.peekTokenIs(token.COMMA) {
			p.nextToken()
		} else {
			break
		}
	}

	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}

	return stmt
}

func (p *Parser) parseConstStatement() ast.Statement {
	stmt := &ast.ClassConstantStatement{Token: p.curToken}
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	stmt.Name = &ast.Identifier{Token: p.curToken, Value: p.curToken.Literal, Index: -1}
	if !p.expectPeek(token.ASSIGN) {
		return nil
	}
	p.nextToken()
	stmt.Value = p.parseExpression(LOWEST)
	if p.peekTokenIs(token.SEMICOLON) {
		p.nextToken()
	}
	return stmt
}

func (p *Parser) parseUseStatement() ast.Expression {
	res := p.parseUseStatementNode()
	if res == nil {
		return nil
	}
	return &ast.Identifier{Token: p.curToken, Value: "use"}
}
