package easelang

type Node interface{ isNode() }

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

type ExprStatement struct{ Expr Expr }

func (*ExprStatement) isNode()      {}
func (*ExprStatement) isStatement() {}

type AssignStatement struct {
	Name  string
	Value Expr
}

func (*AssignStatement) isNode()      {}
func (*AssignStatement) isStatement() {}

type OutputStatement struct{ Values []Expr }

func (*OutputStatement) isNode()      {}
func (*OutputStatement) isStatement() {}

type ReturnStatement struct{ Value Expr }

func (*ReturnStatement) isNode()      {}
func (*ReturnStatement) isStatement() {}

type BreakStatement struct{}

func (*BreakStatement) isNode()      {}
func (*BreakStatement) isStatement() {}

type WhenStatement struct {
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
	Count Expr
	Body  []Statement
}

func (*RepeatStatement) isNode()      {}
func (*RepeatStatement) isStatement() {}

type ForStatement struct {
	Name     string
	Iterable Expr
	Body     []Statement
}

func (*ForStatement) isNode()      {}
func (*ForStatement) isStatement() {}

type FunctionStatement struct {
	Name   string
	Params []string
	Body   []Statement
}

func (*FunctionStatement) isNode()      {}
func (*FunctionStatement) isStatement() {}

type TryStatement struct {
	Body      []Statement
	ErrorName string
	Catch     []Statement
}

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
