package ast

import (
	"bytes"
	"github.com/tang30000/gophp/pkg/token"
	"strings"
)

// (cleaned comment)
type Node interface {
	TokenLiteral() string
	String() string
	Position() (int, int)
	Filename() string
}

// (cleaned comment)
type Statement interface {
	Node
	statementNode()
}

// (cleaned comment)
type Expression interface {
	Node
	expressionNode()
}

// (cleaned comment)
type Program struct {
	Statements []Statement
}

func (p *Program) TokenLiteral() string {
	if len(p.Statements) > 0 {
		return p.Statements[0].TokenLiteral()
	}
	return ""
}

func (p *Program) Position() (int, int) {
	if len(p.Statements) > 0 {
		return p.Statements[0].Position()
	}
	return 1, 1
}

func (p *Program) Filename() string {
	if len(p.Statements) > 0 {
		return p.Statements[0].Filename()
	}
	return ""
}

func (p *Program) String() string {
	var out bytes.Buffer
	for _, s := range p.Statements {
		out.WriteString(s.String())
	}
	return out.String()
}

// (cleaned comment)
type VariableStatement struct {
	Token       token.Token // token.T_VARIABLE ($var)
	AssignToken token.Token // =, +=, .=
	Modifier    token.Token
	Name        *Identifier
	Value       Expression
	IsStatic    bool
}

func (vs *VariableStatement) statementNode()       {}
func (vs *VariableStatement) TokenLiteral() string { return vs.Token.Literal }
func (vs *VariableStatement) Position() (int, int) { return vs.Token.Line, vs.Token.Column }
func (vs *VariableStatement) Filename() string     { return vs.Token.Filename }
func (vs *VariableStatement) String() string {
	var out bytes.Buffer
	op := "="
	if vs.AssignToken.Literal != "" {
		op = vs.AssignToken.Literal
	}
	out.WriteString(vs.Token.Literal + " " + op + " ")
	if vs.Value != nil {
		out.WriteString(vs.Value.String())
	}
	out.WriteString(";")
	return out.String()
}

// (cleaned comment)
type Identifier struct {
	Token token.Token // token.IDENT or token.T_VARIABLE
	Value string
	Index int
}

func (i *Identifier) expressionNode()      {}
func (i *Identifier) TokenLiteral() string { return i.Token.Literal }
func (i *Identifier) Position() (int, int) { return i.Token.Line, i.Token.Column }
func (i *Identifier) Filename() string     { return i.Token.Filename }
func (i *Identifier) String() string       { return i.Value }

// (cleaned comment)
type ExpressionStatement struct {
	Token      token.Token
	Expression Expression
}

func (es *ExpressionStatement) statementNode()       {}
func (es *ExpressionStatement) TokenLiteral() string { return es.Token.Literal }
func (es *ExpressionStatement) Position() (int, int) { return es.Token.Line, es.Token.Column }
func (es *ExpressionStatement) Filename() string     { return es.Token.Filename }
func (es *ExpressionStatement) String() string {
	if es.Expression != nil {
		return es.Expression.String()
	}
	return ""
}

// (cleaned comment)
type CastExpression struct {
	Token    token.Token // '('
	CastType string      // int, string, etc.
	Value    Expression
}

func (ce *CastExpression) expressionNode()      {}
func (ce *CastExpression) TokenLiteral() string { return ce.Token.Literal }
func (ce *CastExpression) Position() (int, int) { return ce.Token.Line, ce.Token.Column }
func (ce *CastExpression) Filename() string     { return ce.Token.Filename }
func (ce *CastExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(ce.CastType)
	out.WriteString(") ")
	out.WriteString(ce.Value.String())
	return out.String()
}

// (cleaned comment)
type UnsetStatement struct {
	Token     token.Token // 'unset' token
	Variables []Expression
}

func (us *UnsetStatement) statementNode()       {}
func (us *UnsetStatement) TokenLiteral() string { return us.Token.Literal }
func (us *UnsetStatement) Position() (int, int) { return us.Token.Line, us.Token.Column }
func (us *UnsetStatement) Filename() string     { return us.Token.Filename }
func (us *UnsetStatement) String() string {
	var out bytes.Buffer
	out.WriteString("unset(")
	vars := []string{}
	for _, v := range us.Variables {
		vars = append(vars, v.String())
	}
	out.WriteString(strings.Join(vars, ", "))
	out.WriteString(");")
	return out.String()
}

// (cleaned comment)
type IntegerLiteral struct {
	Token token.Token
	Value int64
}

func (il *IntegerLiteral) expressionNode()      {}
func (il *IntegerLiteral) TokenLiteral() string { return il.Token.Literal }
func (il *IntegerLiteral) Position() (int, int) { return il.Token.Line, il.Token.Column }
func (il *IntegerLiteral) Filename() string     { return il.Token.Filename }
func (il *IntegerLiteral) String() string       { return il.Token.Literal }

// (cleaned comment)
type FloatLiteral struct {
	Token token.Token
	Value float64
}

func (fl *FloatLiteral) expressionNode()      {}
func (fl *FloatLiteral) TokenLiteral() string { return fl.Token.Literal }
func (fl *FloatLiteral) Position() (int, int) { return fl.Token.Line, fl.Token.Column }
func (fl *FloatLiteral) Filename() string     { return fl.Token.Filename }
func (fl *FloatLiteral) String() string       { return fl.Token.Literal }

// (cleaned comment)
type PrefixExpression struct {
	Token    token.Token // !, -
	Operator string
	Right    Expression
}

func (pe *PrefixExpression) expressionNode()      {}
func (pe *PrefixExpression) TokenLiteral() string { return pe.Token.Literal }
func (pe *PrefixExpression) Position() (int, int) { return pe.Token.Line, pe.Token.Column }
func (pe *PrefixExpression) Filename() string     { return pe.Token.Filename }
func (pe *PrefixExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(pe.Operator)
	out.WriteString(pe.Right.String())
	out.WriteString(")")
	return out.String()
}

// (cleaned comment)
type CloneExpression struct {
	Token token.Token // 'clone' token
	Value Expression
}

func (ce *CloneExpression) expressionNode()      {}
func (ce *CloneExpression) TokenLiteral() string { return ce.Token.Literal }
func (ce *CloneExpression) Position() (int, int) { return ce.Token.Line, ce.Token.Column }
func (ce *CloneExpression) Filename() string     { return ce.Token.Filename }
func (ce *CloneExpression) String() string {
	var out bytes.Buffer
	out.WriteString("clone ")
	out.WriteString(ce.Value.String())
	return out.String()
}

// SpreadExpression represents the spread/unpack operator: ...$args
type SpreadExpression struct {
	Token token.Token // '...' token
	Right Expression
}

func (se *SpreadExpression) expressionNode()      {}
func (se *SpreadExpression) TokenLiteral() string { return se.Token.Literal }
func (se *SpreadExpression) Position() (int, int) { return se.Token.Line, se.Token.Column }
func (se *SpreadExpression) Filename() string     { return se.Token.Filename }
func (se *SpreadExpression) String() string {
	return "..." + se.Right.String()
}

// NamedArgument represents a named argument: name: value
type NamedArgument struct {
	Token token.Token // the name token (IDENT)
	Name  string      // argument name (without $)
	Value Expression  // argument value
}

func (na *NamedArgument) expressionNode()      {}
func (na *NamedArgument) TokenLiteral() string { return na.Token.Literal }
func (na *NamedArgument) Position() (int, int) { return na.Token.Line, na.Token.Column }
func (na *NamedArgument) Filename() string     { return na.Token.Filename }
func (na *NamedArgument) String() string {
	return na.Name + ": " + na.Value.String()
}

// (cleaned comment)
type InfixExpression struct {
	Token    token.Token // +, -, *, /, ==, >, <
	Left     Expression
	Operator string
	Right    Expression
}

func (oe *InfixExpression) expressionNode()      {}
func (oe *InfixExpression) TokenLiteral() string { return oe.Token.Literal }
func (oe *InfixExpression) Position() (int, int) { return oe.Token.Line, oe.Token.Column }
func (oe *InfixExpression) Filename() string     { return oe.Token.Filename }
func (oe *InfixExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(oe.Left.String())
	out.WriteString(" " + oe.Operator + " ")
	out.WriteString(oe.Right.String())
	out.WriteString(")")
	return out.String()
}

// (cleaned comment)
type PostIncDecExpression struct {
	Token    token.Token // ++ or --
	Left     Expression
	Operator string
}

func (pe *PostIncDecExpression) expressionNode()      {}
func (pe *PostIncDecExpression) TokenLiteral() string { return pe.Token.Literal }
func (pe *PostIncDecExpression) Position() (int, int) { return pe.Token.Line, pe.Token.Column }
func (pe *PostIncDecExpression) Filename() string     { return pe.Token.Filename }
func (pe *PostIncDecExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(pe.Left.String())
	out.WriteString(pe.Operator)
	out.WriteString(")")
	return out.String()
}

// (cleaned comment)
type PreIncDecExpression struct {
	Token    token.Token // ++ or --
	Operator string
	Right    Expression
}

func (pe *PreIncDecExpression) expressionNode()      {}
func (pe *PreIncDecExpression) TokenLiteral() string { return pe.Token.Literal }
func (pe *PreIncDecExpression) Position() (int, int) { return pe.Token.Line, pe.Token.Column }
func (pe *PreIncDecExpression) Filename() string     { return pe.Token.Filename }
func (pe *PreIncDecExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(pe.Operator)
	out.WriteString(pe.Right.String())
	out.WriteString(")")
	return out.String()
}

// (cleaned comment)
type TernaryExpression struct {
	Token       token.Token // '?' token
	Condition   Expression
	Consequence Expression
	Alternative Expression
}

func (te *TernaryExpression) expressionNode()      {}
func (te *TernaryExpression) TokenLiteral() string { return te.Token.Literal }
func (te *TernaryExpression) Position() (int, int) { return te.Token.Line, te.Token.Column }
func (te *TernaryExpression) Filename() string     { return te.Token.Filename }
func (te *TernaryExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	if te.Condition != nil {
		out.WriteString(te.Condition.String())
	}
	out.WriteString(" ? ")
	if te.Consequence != nil {
		out.WriteString(te.Consequence.String())
	}
	out.WriteString(" : ")
	if te.Alternative != nil {
		out.WriteString(te.Alternative.String())
	}
	out.WriteString(")")
	return out.String()
}

// (cleaned comment)
type NullCoalesceExpression struct {
	Token token.Token // '??' token
	Left  Expression
	Right Expression
}

func (nce *NullCoalesceExpression) expressionNode()      {}
func (nce *NullCoalesceExpression) TokenLiteral() string { return nce.Token.Literal }
func (nce *NullCoalesceExpression) Position() (int, int) { return nce.Token.Line, nce.Token.Column }
func (nce *NullCoalesceExpression) Filename() string     { return nce.Token.Filename }
func (nce *NullCoalesceExpression) String() string {
	var out bytes.Buffer
	out.WriteString("(")
	out.WriteString(nce.Left.String())
	out.WriteString(" ?? ")
	out.WriteString(nce.Right.String())
	out.WriteString(")")
	return out.String()
}

// (cleaned comment)
type Boolean struct {
	Token token.Token
	Value bool
}

func (b *Boolean) expressionNode()      {}
func (b *Boolean) TokenLiteral() string { return b.Token.Literal }
func (b *Boolean) Position() (int, int) { return b.Token.Line, b.Token.Column }
func (b *Boolean) Filename() string     { return b.Token.Filename }
func (b *Boolean) String() string       { return b.Token.Literal }

// (cleaned comment)
type MatchExpression struct {
	Token     token.Token // 'match' token
	Condition Expression
	Arms      []*MatchArm
}

func (me *MatchExpression) expressionNode()      {}
func (me *MatchExpression) TokenLiteral() string { return me.Token.Literal }
func (me *MatchExpression) Position() (int, int) { return me.Token.Line, me.Token.Column }
func (me *MatchExpression) Filename() string     { return me.Token.Filename }
func (me *MatchExpression) String() string {
	var out bytes.Buffer
	out.WriteString("match (")
	out.WriteString(me.Condition.String())
	out.WriteString(") { ")
	for _, arm := range me.Arms {
		out.WriteString(arm.String())
		out.WriteString(", ")
	}
	out.WriteString("}")
	return out.String()
}

type MatchArm struct {
	Token      token.Token // 'default' or first expression token
	Conditions []Expression
	IsDefault  bool
	Body       Expression
}

func (ma *MatchArm) String() string {
	var out bytes.Buffer
	if ma.IsDefault {
		out.WriteString("default")
	} else {
		conds := []string{}
		for _, c := range ma.Conditions {
			conds = append(conds, c.String())
		}
		out.WriteString(strings.Join(conds, ", "))
	}
	out.WriteString(" => ")
	out.WriteString(ma.Body.String())
	return out.String()
}

// (cleaned comment)
type IfExpression struct {
	Token       token.Token // 'if' token
	Condition   Expression
	Consequence *BlockStatement
	ElseIfs     []*ElseIfClause
	Alternative *BlockStatement
}

type ElseIfClause struct {
	Token       token.Token // 'elseif' token
	Condition   Expression
	Consequence *BlockStatement
}

func (ie *IfExpression) expressionNode()      {}
func (ie *IfExpression) TokenLiteral() string { return ie.Token.Literal }
func (ie *IfExpression) Position() (int, int) { return ie.Token.Line, ie.Token.Column }
func (ie *IfExpression) Filename() string     { return ie.Token.Filename }

func (eic *ElseIfClause) String() string {
	var out bytes.Buffer
	out.WriteString("elseif")
	out.WriteString(eic.Condition.String())
	out.WriteString(" ")
	out.WriteString(eic.Consequence.String())
	return out.String()
}

func (ie *IfExpression) String() string {
	var out bytes.Buffer
	out.WriteString("if")
	out.WriteString(ie.Condition.String())
	out.WriteString(" ")
	out.WriteString(ie.Consequence.String())

	for _, eif := range ie.ElseIfs {
		out.WriteString(eif.String())
	}

	if ie.Alternative != nil {
		out.WriteString("else")
		out.WriteString(ie.Alternative.String())
	}
	return out.String()
}

// (cleaned comment)
type ReturnStatement struct {
	Token       token.Token // 'return' token
	ReturnValue Expression
}

func (rs *ReturnStatement) statementNode()       {}
func (rs *ReturnStatement) TokenLiteral() string { return rs.Token.Literal }
func (rs *ReturnStatement) Position() (int, int) { return rs.Token.Line, rs.Token.Column }
func (rs *ReturnStatement) Filename() string     { return rs.Token.Filename }
func (rs *ReturnStatement) String() string {
	var out bytes.Buffer

	out.WriteString(rs.TokenLiteral() + " ")

	if rs.ReturnValue != nil {
		out.WriteString(rs.ReturnValue.String())
	}

	out.WriteString(";")

	return out.String()
}

// (cleaned comment)
type Parameter struct {
	Type                *Identifier // NEW: parameter type hint
	IsNullable          bool        // NEW: nullable type hint (?Type)
	Name                *Identifier
	Default             Expression
	IsReference         bool
	IsVariadic          bool   // NEW: variadic parameter (...)
	PromotionVisibility string // PHP 8.0 constructor promotion: "public", "protected", "private", or "" for none
}

func (p *Parameter) String() string {
	var out bytes.Buffer
	if p.IsNullable {
		out.WriteString("?")
	}
	if p.Type != nil {
		out.WriteString(p.Type.String() + " ")
	}
	if p.IsVariadic {
		out.WriteString("...")
	}
	if p.IsReference {
		out.WriteString("&")
	}
	out.WriteString(p.Name.String())
	if p.Default != nil {
		out.WriteString(" = ")
		out.WriteString(p.Default.String())
	}
	return out.String()
}

// (cleaned comment)
// Also represents arrow functions: fn($p1) => expr
type FunctionLiteral struct {
	Token                token.Token // 'function' or 'fn' token
	Parameters           []*Parameter
	FreeVariables        []*Parameter
	ReturnType           *Identifier // NEW: return type hint
	IsReturnTypeNullable bool        // NEW: nullable return type hint
	IsStatic             bool        // NEW: for static methods
	IsArrow              bool        // NEW: true for fn() => expr
	ArrowExpr            Expression  // NEW: the expression for arrow functions
	Body                 *BlockStatement
}

func (fl *FunctionLiteral) expressionNode()      {}
func (fl *FunctionLiteral) TokenLiteral() string { return fl.Token.Literal }
func (fl *FunctionLiteral) Position() (int, int) { return fl.Token.Line, fl.Token.Column }
func (fl *FunctionLiteral) Filename() string     { return fl.Token.Filename }
func (fl *FunctionLiteral) String() string {
	var out bytes.Buffer

	params := []string{}
	for _, p := range fl.Parameters {
		params = append(params, p.String())
	}

	if fl.IsArrow {
		out.WriteString("fn(")
		out.WriteString(strings.Join(params, ", "))
		out.WriteString(") => ")
		if fl.ArrowExpr != nil {
			out.WriteString(fl.ArrowExpr.String())
		}
		return out.String()
	}

	out.WriteString(fl.TokenLiteral())
	out.WriteString("(")
	out.WriteString(strings.Join(params, ", "))
	out.WriteString(") ")

	if len(fl.FreeVariables) > 0 {
		out.WriteString("use (")
		vars := []string{}
		for _, v := range fl.FreeVariables {
			vars = append(vars, v.String())
		}
		out.WriteString(strings.Join(vars, ", "))
		out.WriteString(") ")
	}

	if fl.ReturnType != nil {
		out.WriteString(": ")
		out.WriteString(fl.ReturnType.String())
		out.WriteString(" ")
	}

	out.WriteString(fl.Body.String())

	return out.String()
}

// (cleaned comment)
type FunctionStatement struct {
	Token                token.Token // 'function'
	Modifier             token.Token
	Name                 *Identifier
	Parameters           []*Parameter
	ReturnType           *Identifier // NEW: return type hint
	IsReturnTypeNullable bool        // NEW: nullable return type hint
	Body                 *BlockStatement
	IsStatic             bool
	IsAbstract           bool
	IsFinal              bool
	ReturnsReference     bool
}

func (fs *FunctionStatement) statementNode()       {}
func (fs *FunctionStatement) TokenLiteral() string { return fs.Token.Literal }
func (fs *FunctionStatement) Position() (int, int) { return fs.Token.Line, fs.Token.Column }
func (fs *FunctionStatement) Filename() string     { return fs.Token.Filename }
func (fs *FunctionStatement) String() string {
	var out bytes.Buffer

	params := []string{}
	for _, p := range fs.Parameters {
		params = append(params, p.String())
	}

	out.WriteString(fs.TokenLiteral())
	out.WriteString(" ")
	out.WriteString(fs.Name.String())
	out.WriteString("(")
	out.WriteString(strings.Join(params, ", "))
	out.WriteString(") ")

	if fs.ReturnType != nil {
		out.WriteString(": ")
		out.WriteString(fs.ReturnType.String())
		out.WriteString(" ")
	}

	out.WriteString(fs.Body.String())

	return out.String()
}

// (cleaned comment)
type CallExpression struct {
	Token         token.Token // '(' token
	Function      Expression  // Identifier or FunctionLiteral
	Arguments     []Expression
	CachedBuiltin interface{}
}

func (ce *CallExpression) expressionNode()      {}
func (ce *CallExpression) TokenLiteral() string { return ce.Token.Literal }
func (ce *CallExpression) Position() (int, int) { return ce.Token.Line, ce.Token.Column }
func (ce *CallExpression) Filename() string     { return ce.Token.Filename }
func (ce *CallExpression) String() string {
	var out bytes.Buffer

	args := []string{}
	for _, a := range ce.Arguments {
		args = append(args, a.String())
	}

	out.WriteString(ce.Function.String())
	out.WriteString("(")
	out.WriteString(strings.Join(args, ", "))
	out.WriteString(")")

	return out.String()
}

// (cleaned comment)
type CatchBlock struct {
	Type         *Identifier // e.g. Exception
	ExceptionVar *Identifier
	Body         *BlockStatement
}

func (cb *CatchBlock) String() string {
	var out bytes.Buffer
	out.WriteString("catch (")
	if cb.Type != nil {
		out.WriteString(cb.Type.String())
		out.WriteString(" ")
	}
	if cb.ExceptionVar != nil {
		out.WriteString(cb.ExceptionVar.String())
	}
	out.WriteString(") ")
	out.WriteString(cb.Body.String())
	return out.String()
}

// (cleaned comment)
type TryCatchStatement struct {
	Token   token.Token // 'try' token
	Try     *BlockStatement
	Catches []*CatchBlock
	Finally *BlockStatement
}

func (tcs *TryCatchStatement) statementNode()       {}
func (tcs *TryCatchStatement) TokenLiteral() string { return tcs.Token.Literal }
func (tcs *TryCatchStatement) Position() (int, int) { return tcs.Token.Line, tcs.Token.Column }
func (tcs *TryCatchStatement) Filename() string     { return tcs.Token.Filename }
func (tcs *TryCatchStatement) String() string {
	var out bytes.Buffer

	out.WriteString("try ")
	out.WriteString(tcs.Try.String())

	for _, cb := range tcs.Catches {
		out.WriteString(" ")
		out.WriteString(cb.String())
	}

	if tcs.Finally != nil {
		out.WriteString(" finally ")
		out.WriteString(tcs.Finally.String())
	}

	return out.String()
}

// (cleaned comment)
type ThrowStatement struct {
	Token      token.Token // 'throw' token
	Expression Expression
}

func (ts *ThrowStatement) statementNode()       {}
func (ts *ThrowStatement) expressionNode()      {} // PHP 8.0: throw as expression
func (ts *ThrowStatement) TokenLiteral() string { return ts.Token.Literal }
func (ts *ThrowStatement) Position() (int, int) { return ts.Token.Line, ts.Token.Column }
func (ts *ThrowStatement) Filename() string     { return ts.Token.Filename }
func (ts *ThrowStatement) String() string {
	var out bytes.Buffer

	out.WriteString("throw ")
	if ts.Expression != nil {
		out.WriteString(ts.Expression.String())
	}
	out.WriteString(";")

	return out.String()
}

// (cleaned comment)
type BlockStatement struct {
	Token      token.Token // '{' token
	Statements []Statement
}

func (bs *BlockStatement) statementNode()       {}
func (bs *BlockStatement) TokenLiteral() string { return bs.Token.Literal }
func (bs *BlockStatement) Position() (int, int) { return bs.Token.Line, bs.Token.Column }
func (bs *BlockStatement) Filename() string     { return bs.Token.Filename }
func (bs *BlockStatement) String() string {
	var out bytes.Buffer
	out.WriteString("{")
	for _, s := range bs.Statements {
		out.WriteString(s.String())
	}
	out.WriteString("}")
	return out.String()
}

// (cleaned comment)
type GlobalStatement struct {
	Token     token.Token // 'global' token
	Variables []*Identifier
}

func (gs *GlobalStatement) statementNode()       {}
func (gs *GlobalStatement) TokenLiteral() string { return gs.Token.Literal }
func (gs *GlobalStatement) Position() (int, int) { return gs.Token.Line, gs.Token.Column }
func (gs *GlobalStatement) Filename() string     { return gs.Token.Filename }
func (gs *GlobalStatement) String() string {
	var out bytes.Buffer
	out.WriteString(gs.Token.Literal + " ")
	var vars []string
	for _, v := range gs.Variables {
		vars = append(vars, v.String())
	}
	out.WriteString(strings.Join(vars, ", "))
	out.WriteString(";")
	return out.String()
}

// (cleaned comment)
type StaticVariableDeclaration struct {
	Token token.Token // name token ($a)
	Name  *Identifier
	Value Expression
}

func (svd *StaticVariableDeclaration) String() string {
	var out bytes.Buffer
	out.WriteString(svd.Name.String())
	if svd.Value != nil {
		out.WriteString(" = ")
		out.WriteString(svd.Value.String())
	}
	return out.String()
}

// (cleaned comment)
type StaticStatement struct {
	Token        token.Token // 'static' token
	Declarations []*StaticVariableDeclaration
}

func (ss *StaticStatement) statementNode()       {}
func (ss *StaticStatement) TokenLiteral() string { return ss.Token.Literal }
func (ss *StaticStatement) Position() (int, int) { return ss.Token.Line, ss.Token.Column }
func (ss *StaticStatement) Filename() string     { return ss.Token.Filename }
func (ss *StaticStatement) String() string {
	var out bytes.Buffer
	out.WriteString(ss.Token.Literal + " ")
	var decls []string
	for _, d := range ss.Declarations {
		decls = append(decls, d.String())
	}
	out.WriteString(strings.Join(decls, ", "))
	out.WriteString(";")
	return out.String()
}

// (cleaned comment)
type EchoStatement struct {
	Token       token.Token // 'echo' token
	Expressions []Expression
}

func (es *EchoStatement) statementNode()       {}
func (es *EchoStatement) TokenLiteral() string { return es.Token.Literal }
func (es *EchoStatement) Position() (int, int) { return es.Token.Line, es.Token.Column }
func (es *EchoStatement) Filename() string     { return es.Token.Filename }
func (es *EchoStatement) String() string {
	var out bytes.Buffer
	out.WriteString(es.Token.Literal + " ")
	var exprStrings []string
	for _, e := range es.Expressions {
		exprStrings = append(exprStrings, e.String())
	}
	out.WriteString(strings.Join(exprStrings, ", "))
	out.WriteString(";")
	return out.String()
}

// (cleaned comment)
type StringLiteral struct {
	Token    token.Token
	Value    string
	IsDouble bool
}

func (sl *StringLiteral) expressionNode()      {}
func (sl *StringLiteral) TokenLiteral() string { return sl.Token.Literal }
func (sl *StringLiteral) Position() (int, int) { return sl.Token.Line, sl.Token.Column }
func (sl *StringLiteral) Filename() string     { return sl.Token.Filename }
func (sl *StringLiteral) String() string       { return sl.Token.Literal }

// (cleaned comment)
type ArrayLiteral struct {
	Token    token.Token // '[' token
	Elements []Expression
}

func (al *ArrayLiteral) expressionNode()      {}
func (al *ArrayLiteral) TokenLiteral() string { return al.Token.Literal }
func (al *ArrayLiteral) Position() (int, int) { return al.Token.Line, al.Token.Column }
func (al *ArrayLiteral) Filename() string     { return al.Token.Filename }
func (al *ArrayLiteral) String() string {
	var out bytes.Buffer

	elements := []string{}
	for _, el := range al.Elements {
		if el == nil {
			elements = append(elements, "")
		} else {
			elements = append(elements, el.String())
		}
	}

	out.WriteString("[")
	out.WriteString(strings.Join(elements, ", "))
	out.WriteString("]")

	return out.String()
}

// (cleaned comment)
type ListExpression struct {
	Token    token.Token // 'list' token
	Elements []Expression
}

func (le *ListExpression) expressionNode()      {}
func (le *ListExpression) TokenLiteral() string { return le.Token.Literal }
func (le *ListExpression) Position() (int, int) { return le.Token.Line, le.Token.Column }
func (le *ListExpression) Filename() string     { return le.Token.Filename }
func (le *ListExpression) String() string {
	var out bytes.Buffer

	elements := []string{}
	for _, el := range le.Elements {
		if el == nil {
			elements = append(elements, "")
		} else {
			elements = append(elements, el.String())
		}
	}

	out.WriteString("list(")
	out.WriteString(strings.Join(elements, ", "))
	out.WriteString(")")

	return out.String()
}

// (cleaned comment)
type IndexExpression struct {
	Token token.Token // '[' token
	Left  Expression
	Index Expression
}

func (ie *IndexExpression) expressionNode()      {}
func (ie *IndexExpression) TokenLiteral() string { return ie.Token.Literal }
func (ie *IndexExpression) Position() (int, int) { return ie.Token.Line, ie.Token.Column }
func (ie *IndexExpression) Filename() string     { return ie.Token.Filename }
func (ie *IndexExpression) String() string {
	var out bytes.Buffer

	out.WriteString("(")
	out.WriteString(ie.Left.String())
	out.WriteString(ie.Token.Literal) // Use ie.Token.Literal for '['
	out.WriteString(ie.Index.String())
	out.WriteString("])")

	return out.String()
}

// (cleaned comment)
type IndexAssignmentStatement struct {
	Token token.Token // '=' token
	Left  *IndexExpression
	Value Expression
}

func (ias *IndexAssignmentStatement) statementNode()       {}
func (ias *IndexAssignmentStatement) TokenLiteral() string { return ias.Token.Literal }
func (ias *IndexAssignmentStatement) Position() (int, int) { return ias.Token.Line, ias.Token.Column }
func (ias *IndexAssignmentStatement) Filename() string     { return ias.Token.Filename }
func (ias *IndexAssignmentStatement) String() string {
	var out bytes.Buffer

	out.WriteString(ias.Left.String())
	out.WriteString(" " + ias.Token.Literal + " ")
	out.WriteString(ias.Value.String())
	out.WriteString(";")

	return out.String()
}

// (cleaned comment)
type AssignmentExpression struct {
	Token token.Token // '='
	Left  Expression  // Identifier, IndexExpression, etc.
	Value Expression
}

func (ae *AssignmentExpression) expressionNode()      {}
func (ae *AssignmentExpression) TokenLiteral() string { return ae.Token.Literal }
func (ae *AssignmentExpression) Position() (int, int) { return ae.Token.Line, ae.Token.Column }
func (ae *AssignmentExpression) Filename() string     { return ae.Token.Filename }
func (ae *AssignmentExpression) String() string {
	var out bytes.Buffer

	out.WriteString("(")
	out.WriteString(ae.Left.String())
	out.WriteString(" " + ae.Token.Literal + " ")
	out.WriteString(ae.Value.String())
	out.WriteString(")")

	return out.String()
}

// (cleaned comment)
type CaseStatement struct {
	Token token.Token // 'case' or 'default'
	Value Expression
	Body  []Statement
}

func (cs *CaseStatement) statementNode()       {}
func (cs *CaseStatement) TokenLiteral() string { return cs.Token.Literal }
func (cs *CaseStatement) Position() (int, int) { return cs.Token.Line, cs.Token.Column }
func (cs *CaseStatement) Filename() string     { return cs.Token.Filename }
func (cs *CaseStatement) String() string {
	var out bytes.Buffer

	if cs.Value != nil {
		out.WriteString("case ")
		out.WriteString(cs.Value.String())
	} else {
		out.WriteString("default")
	}
	out.WriteString(":\n")
	for _, s := range cs.Body {
		out.WriteString("\t")
		out.WriteString(s.String())
		out.WriteString("\n")
	}

	return out.String()
}

// (cleaned comment)
type SwitchStatement struct {
	Token        token.Token // 'switch' token
	Discriminant Expression
	Cases        []*CaseStatement
	IsStatic     bool
}

func (ss *SwitchStatement) statementNode()       {}
func (ss *SwitchStatement) TokenLiteral() string { return ss.Token.Literal }
func (ss *SwitchStatement) Position() (int, int) { return ss.Token.Line, ss.Token.Column }
func (ss *SwitchStatement) Filename() string     { return ss.Token.Filename }
func (ss *SwitchStatement) String() string {
	var out bytes.Buffer

	out.WriteString("switch (")
	out.WriteString(ss.Discriminant.String())
	out.WriteString(") {\n")
	for _, c := range ss.Cases {
		out.WriteString(c.String())
	}
	out.WriteString("}")

	return out.String()
}

// HashPairLiteral represents a key-value pair in a HashLiteral
type HashPairLiteral struct {
	Key   Expression
	Value Expression
}

// (cleaned comment)
type HashLiteral struct {
	Token token.Token // '[' token
	Pairs []HashPairLiteral
}

func (hl *HashLiteral) expressionNode()      {}
func (hl *HashLiteral) TokenLiteral() string { return hl.Token.Literal }
func (hl *HashLiteral) Position() (int, int) { return hl.Token.Line, hl.Token.Column }
func (hl *HashLiteral) Filename() string     { return hl.Token.Filename }
func (hl *HashLiteral) String() string {
	var out bytes.Buffer

	pairs := []string{}
	for _, pair := range hl.Pairs {
		pairs = append(pairs, pair.Key.String()+"=>"+pair.Value.String())
	}

	out.WriteString("[")
	out.WriteString(strings.Join(pairs, ", "))
	out.WriteString("]")

	return out.String()
}

// (cleaned comment)
type WhileStatement struct {
	Token     token.Token // 'while' token
	Condition Expression
	Body      *BlockStatement
}

func (ws *WhileStatement) statementNode()       {}
func (ws *WhileStatement) TokenLiteral() string { return ws.Token.Literal }
func (ws *WhileStatement) Position() (int, int) { return ws.Token.Line, ws.Token.Column }
func (ws *WhileStatement) Filename() string     { return ws.Token.Filename }
func (ws *WhileStatement) String() string {
	var out bytes.Buffer
	out.WriteString("while (")
	out.WriteString(ws.Condition.String())
	out.WriteString(") ")
	out.WriteString(ws.Body.String())
	return out.String()
}

// (cleaned comment)
type ForStatement struct {
	Token     token.Token // 'for' token
	Init      []Expression
	Condition []Expression
	Iter      []Expression
	Body      *BlockStatement
}

func (fs *ForStatement) statementNode()       {}
func (fs *ForStatement) TokenLiteral() string { return fs.Token.Literal }
func (fs *ForStatement) Position() (int, int) { return fs.Token.Line, fs.Token.Column }
func (fs *ForStatement) Filename() string     { return fs.Token.Filename }
func (fs *ForStatement) String() string {
	var out bytes.Buffer
	out.WriteString("for (")
	if len(fs.Init) > 0 {
		var inits []string
		for _, e := range fs.Init {
			inits = append(inits, e.String())
		}
		out.WriteString(strings.Join(inits, ", "))
	}
	out.WriteString("; ")
	if len(fs.Condition) > 0 {
		var conds []string
		for _, e := range fs.Condition {
			conds = append(conds, e.String())
		}
		out.WriteString(strings.Join(conds, ", "))
	}
	out.WriteString("; ")
	if len(fs.Iter) > 0 {
		var iters []string
		for _, e := range fs.Iter {
			iters = append(iters, e.String())
		}
		out.WriteString(strings.Join(iters, ", "))
	}
	out.WriteString(") ")
	out.WriteString(fs.Body.String())
	return out.String()
}

// (cleaned comment)
type ForeachStatement struct {
	Token       token.Token // 'foreach' token
	Array       Expression
	Key         Expression // *Identifier or *MemberIndexExpression
	Value       Expression // *Identifier, *ListExpression, or *ArrayLiteral for destructuring
	IsReference bool
	Body        *BlockStatement
}

func (fes *ForeachStatement) statementNode()       {}
func (fes *ForeachStatement) TokenLiteral() string { return fes.Token.Literal }
func (fes *ForeachStatement) Position() (int, int) { return fes.Token.Line, fes.Token.Column }
func (fes *ForeachStatement) Filename() string     { return fes.Token.Filename }
func (fes *ForeachStatement) String() string {
	var out bytes.Buffer
	out.WriteString("foreach (")
	out.WriteString(fes.Array.String())
	out.WriteString(" as ")
	if fes.Key != nil {
		out.WriteString(fes.Key.String())
		out.WriteString(" => ")
	}
	if fes.IsReference {
		out.WriteString("&")
	}
	out.WriteString(fes.Value.String())
	out.WriteString(") ")
	out.WriteString(fes.Body.String())
	return out.String()
}

// (cleaned comment)
type IssetExpression struct {
	Token     token.Token // 'isset' token
	Arguments []Expression
}

func (ie *IssetExpression) expressionNode()      {}
func (ie *IssetExpression) TokenLiteral() string { return ie.Token.Literal }
func (ie *IssetExpression) Position() (int, int) { return ie.Token.Line, ie.Token.Column }
func (ie *IssetExpression) Filename() string     { return ie.Token.Filename }
func (ie *IssetExpression) String() string {
	var out bytes.Buffer

	args := []string{}
	for _, a := range ie.Arguments {
		args = append(args, a.String())
	}

	out.WriteString("isset(")
	out.WriteString(strings.Join(args, ", "))
	out.WriteString(")")

	return out.String()
}

// (cleaned comment)
type EmptyExpression struct {
	Token    token.Token // 'empty' token
	Argument Expression
}

func (ee *EmptyExpression) expressionNode()      {}
func (ee *EmptyExpression) TokenLiteral() string { return ee.Token.Literal }
func (ee *EmptyExpression) Position() (int, int) { return ee.Token.Line, ee.Token.Column }
func (ee *EmptyExpression) Filename() string     { return ee.Token.Filename }
func (ee *EmptyExpression) String() string {
	var out bytes.Buffer

	out.WriteString("empty(")
	out.WriteString(ee.Argument.String())
	out.WriteString(")")

	return out.String()
}

// (cleaned comment)
type ExitExpression struct {
	Token    token.Token // 'exit' token
	Argument Expression
}

func (ee *ExitExpression) expressionNode()      {}
func (ee *ExitExpression) TokenLiteral() string { return ee.Token.Literal }
func (ee *ExitExpression) Position() (int, int) { return ee.Token.Line, ee.Token.Column }
func (ee *ExitExpression) Filename() string     { return ee.Token.Filename }
func (ee *ExitExpression) String() string {
	var out bytes.Buffer
	out.WriteString(ee.Token.Literal)
	if ee.Argument != nil {
		out.WriteString("(")
		out.WriteString(ee.Argument.String())
		out.WriteString(")")
	}
	return out.String()
}

// (cleaned comment)
type BreakStatement struct {
	Token token.Token
	Level int // break N level, default 1
}

func (bs *BreakStatement) statementNode()       {}
func (bs *BreakStatement) TokenLiteral() string { return bs.Token.Literal }
func (bs *BreakStatement) Position() (int, int) { return bs.Token.Line, bs.Token.Column }
func (bs *BreakStatement) Filename() string     { return bs.Token.Filename }
func (bs *BreakStatement) String() string       { return bs.Token.Literal + ";" }

// (cleaned comment)
type ContinueStatement struct {
	Token token.Token
	Level int // continue N level, default 1
}

func (cs *ContinueStatement) statementNode()       {}
func (cs *ContinueStatement) TokenLiteral() string { return cs.Token.Literal }
func (cs *ContinueStatement) Position() (int, int) { return cs.Token.Line, cs.Token.Column }
func (cs *ContinueStatement) Filename() string     { return cs.Token.Filename }
func (cs *ContinueStatement) String() string       { return cs.Token.Literal + ";" }

// (cleaned comment)
type DoWhileStatement struct {
	Token     token.Token // 'do' token
	Condition Expression
	Body      *BlockStatement
}

func (dws *DoWhileStatement) statementNode()       {}
func (dws *DoWhileStatement) TokenLiteral() string { return dws.Token.Literal }
func (dws *DoWhileStatement) Position() (int, int) { return dws.Token.Line, dws.Token.Column }
func (dws *DoWhileStatement) Filename() string     { return dws.Token.Filename }
func (dws *DoWhileStatement) String() string {
	var out bytes.Buffer
	out.WriteString("do ")
	out.WriteString(dws.Body.String())
	out.WriteString(" while (")
	out.WriteString(dws.Condition.String())
	out.WriteString(");")
	return out.String()
}

// (cleaned comment)
type ClassStatement struct {
	Token      token.Token // 'class' token
	Name       *Identifier
	Parent     *Identifier
	Implements []*Identifier
	Body       *BlockStatement
	IsAbstract bool          // Abstract class flag
	IsFinal    bool          // NEW: Final class flag
	Traits     []*Identifier // Traits used by this class
}

func (cs *ClassStatement) statementNode()       {}
func (cs *ClassStatement) expressionNode()      {} // Also an expression for anonymous classes: new class { ... }
func (cs *ClassStatement) TokenLiteral() string { return cs.Token.Literal }
func (cs *ClassStatement) Position() (int, int) { return cs.Token.Line, cs.Token.Column }
func (cs *ClassStatement) Filename() string     { return cs.Token.Filename }
func (cs *ClassStatement) String() string {
	var out bytes.Buffer
	out.WriteString("class ")
	out.WriteString(cs.Name.String())
	if cs.Parent != nil {
		out.WriteString(" extends ")
		out.WriteString(cs.Parent.String())
	}
	out.WriteString(" ")
	out.WriteString(cs.Body.String())
	return out.String()
}

// ClassConstantStatement represents: const MY_CONST = "value";
type ClassConstantStatement struct {
	Token    token.Token // 'const' token
	Name     *Identifier
	Value    Expression
	Modifier token.Token // Visibility modifier (public/protected/private)
}

func (ccs *ClassConstantStatement) statementNode()       {}
func (ccs *ClassConstantStatement) TokenLiteral() string { return ccs.Token.Literal }
func (ccs *ClassConstantStatement) Position() (int, int) { return ccs.Token.Line, ccs.Token.Column }
func (ccs *ClassConstantStatement) Filename() string     { return ccs.Token.Filename }
func (ccs *ClassConstantStatement) String() string {
	var out bytes.Buffer
	out.WriteString("const ")
	out.WriteString(ccs.Name.String())
	out.WriteString(" = ")
	out.WriteString(ccs.Value.String())
	out.WriteString(";")
	return out.String()
}

// TraitStatement represents a trait definition
type TraitStatement struct {
	Token  token.Token // 'trait' token
	Name   *Identifier
	Body   *BlockStatement
	Traits []*Identifier // NEW: Traits used by this trait
}

func (ts *TraitStatement) statementNode()       {}
func (ts *TraitStatement) TokenLiteral() string { return ts.Token.Literal }
func (ts *TraitStatement) Position() (int, int) { return ts.Token.Line, ts.Token.Column }
func (ts *TraitStatement) Filename() string     { return ts.Token.Filename }
func (ts *TraitStatement) String() string {
	var out bytes.Buffer
	out.WriteString("trait ")
	out.WriteString(ts.Name.String())
	out.WriteString(" ")
	out.WriteString(ts.Body.String())
	return out.String()
}

// UseTraitStatement represents a trait usage: use MyTrait;
type UseTraitStatement struct {
	Token  token.Token // 'use' token
	Traits []*Identifier
}

func (uts *UseTraitStatement) statementNode()       {}
func (uts *UseTraitStatement) TokenLiteral() string { return uts.Token.Literal }
func (uts *UseTraitStatement) Position() (int, int) { return uts.Token.Line, uts.Token.Column }
func (uts *UseTraitStatement) Filename() string     { return uts.Token.Filename }
func (uts *UseTraitStatement) String() string {
	var out bytes.Buffer
	out.WriteString("use ")
	traits := []string{}
	for _, t := range uts.Traits {
		traits = append(traits, t.String())
	}
	out.WriteString(strings.Join(traits, ", "))
	out.WriteString(";")
	return out.String()
}

// InterfaceStatement represents an interface definition
type InterfaceStatement struct {
	Token     token.Token // 'interface' token
	Name      *Identifier
	Extends   []*Identifier
	Methods   []*FunctionStatement      // Method signatures (no body)
	Constants []*ClassConstantStatement // Interface constants
}

func (is *InterfaceStatement) statementNode()       {}
func (is *InterfaceStatement) TokenLiteral() string { return is.Token.Literal }
func (is *InterfaceStatement) Position() (int, int) { return is.Token.Line, is.Token.Column }
func (is *InterfaceStatement) Filename() string     { return is.Token.Filename }
func (is *InterfaceStatement) String() string {
	var out bytes.Buffer
	out.WriteString("interface ")
	out.WriteString(is.Name.String())
	if len(is.Extends) > 0 {
		out.WriteString(" extends ")
		for i, ext := range is.Extends {
			if i > 0 {
				out.WriteString(", ")
			}
			out.WriteString(ext.String())
		}
	}
	return out.String()
}

// (cleaned comment)
type NewExpression struct {
	Token     token.Token // 'new' token
	Class     Expression
	Arguments []Expression
}

func (ne *NewExpression) expressionNode()      {}
func (ne *NewExpression) TokenLiteral() string { return ne.Token.Literal }
func (ne *NewExpression) Position() (int, int) { return ne.Token.Line, ne.Token.Column }
func (ne *NewExpression) Filename() string     { return ne.Token.Filename }
func (ne *NewExpression) String() string {
	var out bytes.Buffer
	out.WriteString("new ")
	out.WriteString(ne.Class.String())
	out.WriteString("(")
	args := []string{}
	for _, a := range ne.Arguments {
		args = append(args, a.String())
	}
	out.WriteString(strings.Join(args, ", "))
	out.WriteString(")")
	return out.String()
}

// (cleaned comment)
type MemberIndexExpression struct {
	Token    token.Token // '->' or '?->' token
	Left     Expression
	Member   Expression
	NullSafe bool // true for ?-> (null-safe operator)
}

func (mie *MemberIndexExpression) expressionNode()      {}
func (mie *MemberIndexExpression) TokenLiteral() string { return mie.Token.Literal }
func (mie *MemberIndexExpression) Position() (int, int) { return mie.Token.Line, mie.Token.Column }
func (mie *MemberIndexExpression) Filename() string     { return mie.Token.Filename }
func (mie *MemberIndexExpression) String() string {
	var out bytes.Buffer
	out.WriteString(mie.Left.String())
	out.WriteString("->")
	out.WriteString(mie.Member.String())
	return out.String()
}

// (cleaned comment)
type BraceExpression struct {
	Token  token.Token // '{' token
	Braced Expression
}

func (be *BraceExpression) expressionNode()      {}
func (be *BraceExpression) TokenLiteral() string { return be.Token.Literal }
func (be *BraceExpression) Position() (int, int) { return be.Token.Line, be.Token.Column }
func (be *BraceExpression) Filename() string     { return be.Token.Filename }
func (be *BraceExpression) String() string {
	var out bytes.Buffer
	out.WriteString("{")
	out.WriteString(be.Braced.String())
	out.WriteString("}")
	return out.String()
}

// (cleaned comment)
type MemberAssignmentStatement struct {
	Token token.Token // '=' token
	Left  *MemberIndexExpression
	Value Expression
}

func (mas *MemberAssignmentStatement) statementNode()       {}
func (mas *MemberAssignmentStatement) TokenLiteral() string { return mas.Token.Literal }
func (mas *MemberAssignmentStatement) Position() (int, int) { return mas.Token.Line, mas.Token.Column }
func (mas *MemberAssignmentStatement) Filename() string     { return mas.Token.Filename }
func (mas *MemberAssignmentStatement) String() string {
	var out bytes.Buffer
	out.WriteString(mas.Left.String())
	out.WriteString(" " + mas.Token.Literal + " ")
	out.WriteString(mas.Value.String())
	out.WriteString(";")
	return out.String()
}

// StaticMemberExpression represents ClassName::member or self::member or parent::member
type StaticMemberExpression struct {
	Token      token.Token // :: token
	Class      Expression  // Can be Identifier (ClassName), SelfExpression, or ParentExpression
	Member     Expression  // Property (Identifier for $prop) or method (Identifier for method name)
	IsProperty bool        // true for ::$prop, false for ::method()
}

func (sme *StaticMemberExpression) expressionNode()      {}
func (sme *StaticMemberExpression) TokenLiteral() string { return sme.Token.Literal }
func (sme *StaticMemberExpression) Position() (int, int) { return sme.Token.Line, sme.Token.Column }
func (sme *StaticMemberExpression) Filename() string     { return sme.Token.Filename }
func (sme *StaticMemberExpression) String() string {
	var out bytes.Buffer
	out.WriteString(sme.Class.String())
	out.WriteString("::")
	if sme.IsProperty {
		out.WriteString("$")
	}
	out.WriteString(sme.Member.String())
	return out.String()
}

// StaticExpression represents 'static' keyword in static member access
type StaticExpression struct {
	Token token.Token // 'static' token
}

func (se *StaticExpression) expressionNode()      {}
func (se *StaticExpression) TokenLiteral() string { return se.Token.Literal }
func (se *StaticExpression) Position() (int, int) { return se.Token.Line, se.Token.Column }
func (se *StaticExpression) Filename() string     { return se.Token.Filename }
func (se *StaticExpression) String() string       { return "static" }

// SelfExpression represents the 'self' keyword
type SelfExpression struct {
	Token token.Token // 'self' token
}

func (se *SelfExpression) expressionNode()      {}
func (se *SelfExpression) TokenLiteral() string { return se.Token.Literal }
func (se *SelfExpression) Position() (int, int) { return se.Token.Line, se.Token.Column }
func (se *SelfExpression) Filename() string     { return se.Token.Filename }
func (se *SelfExpression) String() string       { return "self" }

// ParentExpression represents the 'parent' keyword
type ParentExpression struct {
	Token token.Token // 'parent' token
}

func (pe *ParentExpression) expressionNode()      {}
func (pe *ParentExpression) TokenLiteral() string { return pe.Token.Literal }
func (pe *ParentExpression) Position() (int, int) { return pe.Token.Line, pe.Token.Column }
func (pe *ParentExpression) Filename() string     { return pe.Token.Filename }
func (pe *ParentExpression) String() string       { return "parent" }

// InstanceofExpression represents an expression like $obj instanceof MyClass
type InstanceofExpression struct {
	Token token.Token // The 'instanceof' token
	Left  Expression  // The object being checked
	Right Expression  // The class or interface name (Identifier or Variable)
}

func (ie *InstanceofExpression) expressionNode()      {}
func (ie *InstanceofExpression) TokenLiteral() string { return ie.Token.Literal }
func (ie *InstanceofExpression) Position() (int, int) { return ie.Token.Line, ie.Token.Column }
func (ie *InstanceofExpression) Filename() string     { return ie.Token.Filename }
func (ie *InstanceofExpression) String() string {
	return ie.Left.String() + " instanceof " + ie.Right.String()
}

// (cleaned comment)
type VariableVariable struct {
	Token token.Token // '$' token
	Name  Expression
}

func (vv *VariableVariable) expressionNode()      {}
func (vv *VariableVariable) TokenLiteral() string { return vv.Token.Literal }
func (vv *VariableVariable) Position() (int, int) { return vv.Token.Line, vv.Token.Column }
func (vv *VariableVariable) Filename() string     { return vv.Token.Filename }
func (vv *VariableVariable) String() string {
	var out bytes.Buffer
	out.WriteString("$")
	// (cleaned comment)
	if _, ok := vv.Name.(*Identifier); ok {
		out.WriteString(vv.Name.String())
	} else {
		out.WriteString("{" + vv.Name.String() + "}")
	}
	return out.String()
}

// IncludeExpression represents: include 'file.php'; require_once $file;
type IncludeExpression struct {
	Token     token.Token // include, require, include_once, require_once
	Path      Expression
	Once      bool
	MustExist bool
}

func (ie *IncludeExpression) expressionNode()      {}
func (ie *IncludeExpression) TokenLiteral() string { return ie.Token.Literal }
func (ie *IncludeExpression) Position() (int, int) { return ie.Token.Line, ie.Token.Column }
func (ie *IncludeExpression) Filename() string     { return ie.Token.Filename }
func (ie *IncludeExpression) String() string {
	return ie.Token.Literal + " " + ie.Path.String()
}

// (cleaned comment)
type NamespaceStatement struct {
	Token       token.Token // 'namespace' token
	Name        *Identifier
	Body        *BlockStatement
	IsBracketed bool
}

func (ns *NamespaceStatement) statementNode()       {}
func (ns *NamespaceStatement) TokenLiteral() string { return ns.Token.Literal }
func (ns *NamespaceStatement) Position() (int, int) { return ns.Token.Line, ns.Token.Column }
func (ns *NamespaceStatement) Filename() string     { return ns.Token.Filename }
func (ns *NamespaceStatement) String() string {
	var out bytes.Buffer
	out.WriteString("namespace")
	if ns.Name != nil {
		out.WriteString(" ")
		out.WriteString(ns.Name.String())
	}
	if ns.IsBracketed {
		out.WriteString(" ")
		out.WriteString(ns.Body.String())
	} else {
		out.WriteString(";")
	}
	return out.String()
}

// (cleaned comment)
type UsePair struct {
	Name  *Identifier
	Alias *Identifier
}

// (cleaned comment)
type UseStatement struct {
	Token token.Token // 'use' token
	Uses  []UsePair
}

func (us *UseStatement) statementNode()       {}
func (us *UseStatement) TokenLiteral() string { return us.Token.Literal }
func (us *UseStatement) Position() (int, int) { return us.Token.Line, us.Token.Column }
func (us *UseStatement) Filename() string     { return us.Token.Filename }
func (us *UseStatement) String() string {
	var out bytes.Buffer
	out.WriteString("use ")
	uses := []string{}
	for _, u := range us.Uses {
		s := u.Name.String()
		if u.Alias != nil {
			s += " as " + u.Alias.String()
		}
		uses = append(uses, s)
	}
	out.WriteString(strings.Join(uses, ", "))
	out.WriteString(";")
	return out.String()
}

// YieldExpression represents yield / yield $value / yield $key => $value
type YieldExpression struct {
	Token token.Token // 'yield' token
	Key   Expression  // optional key expression (before =>)
	Value Expression  // optional value expression
}

func (ye *YieldExpression) expressionNode()      {}
func (ye *YieldExpression) TokenLiteral() string { return ye.Token.Literal }
func (ye *YieldExpression) Position() (int, int) { return ye.Token.Line, ye.Token.Column }
func (ye *YieldExpression) Filename() string     { return ye.Token.Filename }
func (ye *YieldExpression) String() string {
	var out bytes.Buffer
	out.WriteString("yield")
	if ye.Key != nil {
		out.WriteString(" ")
		out.WriteString(ye.Key.String())
		out.WriteString(" => ")
		out.WriteString(ye.Value.String())
	} else if ye.Value != nil {
		out.WriteString(" ")
		out.WriteString(ye.Value.String())
	}
	return out.String()
}

// YieldFromExpression represents yield from $expr
type YieldFromExpression struct {
	Token token.Token // 'yield' token
	Value Expression  // the iterable/generator expression
}

func (yf *YieldFromExpression) expressionNode()      {}
func (yf *YieldFromExpression) TokenLiteral() string { return yf.Token.Literal }
func (yf *YieldFromExpression) Position() (int, int) { return yf.Token.Line, yf.Token.Column }
func (yf *YieldFromExpression) Filename() string     { return yf.Token.Filename }
func (yf *YieldFromExpression) String() string {
	return "yield from " + yf.Value.String()
}
