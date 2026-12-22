package easelang

type Node interface{ isNode() }

type SourcePosition struct {
	Line   int
	Column int
}

func (p *SourcePosition) SetPosition(position SourcePosition) { *p = position }
func (p *SourcePosition) GetPosition() SourcePosition         { return *p }

type PositionSetter interface {
	SetPosition(SourcePosition)
	GetPosition() SourcePosition
}

type Program struct {
	Statements []Statement
}

func (*Program) isNode() {}

type Statement interface {
	Node
	isStatement()
}

type Expr interface {
	Node
	isExpr()
}

type ExprStatement struct {
	SourcePosition
	Expr Expr
}

func (*ExprStatement) isNode()      {}
func (*ExprStatement) isStatement() {}

type AssignStatement struct {
	SourcePosition
	Name  string
	Value Expr
}

func (*AssignStatement) isNode()      {}
func (*AssignStatement) isStatement() {}

type OutputStatement struct {
	SourcePosition
	Values []Expr
}

func (*OutputStatement) isNode()      {}
func (*OutputStatement) isStatement() {}

type ReturnStatement struct {
	SourcePosition
	Value Expr
}

func (*ReturnStatement) isNode()      {}
func (*ReturnStatement) isStatement() {}

type BreakStatement struct{ SourcePosition }

func (*BreakStatement) isNode()      {}
func (*BreakStatement) isStatement() {}

type WhenStatement struct {
	SourcePosition
	Cases []WhenCase
	Else  []Statement
}
type WhenCase struct {
	Condition Expr
	Body      []Statement
}

func (*WhenStatement) isNode()      {}
func (*WhenStatement) isStatement() {}

type RepeatStatement struct {
	SourcePosition
	Count Expr
	Body  []Statement
}

func (*RepeatStatement) isNode()      {}
func (*RepeatStatement) isStatement() {}

type ForStatement struct {
	SourcePosition
	Name     string
	Iterable Expr
	Body     []Statement
}

func (*ForStatement) isNode()      {}
func (*ForStatement) isStatement() {}

type FunctionStatement struct {
	SourcePosition
	Name   string
	Params []string
	Body   []Statement
}

func (*FunctionStatement) isNode()      {}
func (*FunctionStatement) isStatement() {}

type TryStatement struct {
	SourcePosition
	Body      []Statement
	ErrorName string
	Catch     []Statement
}

type PassStatement struct{ SourcePosition }

func (*PassStatement) isNode()      {}
func (*PassStatement) isStatement() {}

type WhileStatement struct {
	SourcePosition
	Condition Expr
	Body      []Statement
}

func (*WhileStatement) isNode()      {}
func (*WhileStatement) isStatement() {}

func (*TryStatement) isNode()      {}
func (*TryStatement) isStatement() {}

type LiteralExpr struct{ Value any }

func (*LiteralExpr) isNode() {}
func (*LiteralExpr) isExpr() {}

type IdentifierExpr struct{ Name string }

func (*IdentifierExpr) isNode() {}
func (*IdentifierExpr) isExpr() {}

type UnaryExpr struct {
	Op    string
	Right Expr
}

func (*UnaryExpr) isNode() {}
func (*UnaryExpr) isExpr() {}

type BinaryExpr struct {
	Left  Expr
	Op    string
	Right Expr
}

func (*BinaryExpr) isNode() {}
func (*BinaryExpr) isExpr() {}

type PipelineExpr struct {
	Source Expr
	Stages []Expr
}

func (*PipelineExpr) isNode() {}
func (*PipelineExpr) isExpr() {}

type ListExpr struct{ Elements []Expr }

func (*ListExpr) isNode() {}
func (*ListExpr) isExpr() {}

type MapEntry struct {
	Key   string
	Value Expr
}

type MapExpr struct{ Entries []MapEntry }

func (*MapExpr) isNode() {}
func (*MapExpr) isExpr() {}

type CallExpr struct {
	Callee Expr
	Args   []Expr
}

func (*CallExpr) isNode() {}
func (*CallExpr) isExpr() {}

type MemberExpr struct {
	Object   Expr
	Property string
}

func (*MemberExpr) isNode() {}
func (*MemberExpr) isExpr() {}

type IndexExpr struct {
	Object Expr
	Index  Expr
}

func (*IndexExpr) isNode() {}
func (*IndexExpr) isExpr() {}

type LambdaExpr struct {
	Params []string
	Body   Expr
}

func (*LambdaExpr) isNode() {}
func (*LambdaExpr) isExpr() {}
