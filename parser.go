package easelang

import (
	"fmt"
	"strconv"
)

type ParserError struct {
	Line    int
	Column  int
	Message string
}

func (e *ParserError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
}

type Parser struct {
	tokens []Token
	pos    int
}

func Parse(tokens []Token) (*Program, error) {
	p := &Parser{tokens: tokens}
	program := &Program{}
	for !p.check(tokenEOF) {
		p.skipNewlines()
		if p.check(tokenEOF) {
			break
		}
		if p.check(tokenDedent) {
			p.advance()
			continue
		}
		stmt, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		program.Statements = append(program.Statements, stmt)
	}
	return program, nil
}

func (p *Parser) current() Token {
	if p.pos >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[p.pos]
}

func (p *Parser) advance() Token {
	t := p.current()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return t
}

func (p *Parser) check(types ...TokenType) bool {
	t := p.current().Type
	for _, typ := range types {
		if t == typ {
			return true
		}
	}
	return false
}

func (p *Parser) match(types ...TokenType) bool {
	if p.check(types...) {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) expect(typ TokenType, message string) (Token, error) {
	if p.check(typ) {
		return p.advance(), nil
	}
	t := p.current()
	return t, &ParserError{Line: t.Line, Column: t.Column, Message: message}
}

func (p *Parser) skipNewlines() {
	for p.check(tokenNewline) {
		p.advance()
	}
}

func (p *Parser) parseStatement() (stmt Statement, parseErr error) {
	p.skipNewlines()
	start := p.current()
	defer func() {
		if stmt != nil {
			stmt.(PositionSetter).SetPosition(SourcePosition{Line: start.Line, Column: start.Column})
		}
	}()
	if p.check(tokenIdentifier) {
		word := p.current().Literal
		switch word {
		case "fn":
			return p.parseFunction()
		case "when":
			return p.parseWhen()
		case "repeat":
			return p.parseRepeat()
		case "for":
			return p.parseFor()
		case "while":
			return p.parseWhile()
		case "try":
			return p.parseTry()
		case "pass":
			p.advance()
			p.consumeLineEnd()
			return &PassStatement{}, nil
		case "return":
			p.advance()
			var value Expr
			if !p.check(tokenNewline, tokenEOF) {
				var err error
				value, err = p.parseExpression()
				if err != nil {
					return nil, err
				}
			}
			p.consumeLineEnd()
			return &ReturnStatement{Value: value}, nil
		case "break":
			p.advance()
			p.consumeLineEnd()
			return &BreakStatement{}, nil
		case "output":
			p.advance()
			values, err := p.parseCallArguments()
			if err != nil {
				return nil, err
			}
			p.consumeLineEnd()
			return &OutputStatement{Values: values}, nil
		}
	}

	if p.check(tokenIdentifier) {
		name := p.advance()
		if p.match(tokenEqual) {
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			p.consumeLineEnd()
			return &AssignStatement{Name: name.Literal, Value: value}, nil
		}
		p.pos--
	}

	expr, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	p.consumeLineEnd()
	return &ExprStatement{Expr: expr}, nil
}

func (p *Parser) consumeLineEnd() {
	p.skipNewlines()
}

func (p *Parser) parseBlock() ([]Statement, error) {
	p.skipNewlines()
	if _, err := p.expect(tokenIndent, "expected indented block"); err != nil {
		return nil, err
	}
	var statements []Statement
	for !p.check(tokenDedent, tokenEOF) {
		p.skipNewlines()
		if p.check(tokenDedent, tokenEOF) {
			break
		}
		stmt, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		statements = append(statements, stmt)
	}
	p.match(tokenDedent)
	return statements, nil
}

func (p *Parser) parseFunction() (Statement, error) {
	p.advance()
	name, err := p.expect(tokenIdentifier, "expected function name")
	if err != nil {
		return nil, err
	}
	if _, err = p.expect(tokenLeftParen, "expected '(' after function name"); err != nil {
		return nil, err
	}
	params := []string{}
	seen := make(map[string]bool)
	if !p.check(tokenRightParen) {
		for {
			param, err := p.expect(tokenIdentifier, "expected parameter name")
			if err != nil {
				return nil, err
			}
			if seen[param.Literal] {
				return nil, &ParserError{Line: param.Line, Column: param.Column, Message: fmt.Sprintf("duplicate parameter %q", param.Literal)}
			}
			seen[param.Literal] = true
			params = append(params, param.Literal)
			if !p.match(tokenComma) {
				break
			}
		}
	}
	if _, err = p.expect(tokenRightParen, "expected ')' after parameters"); err != nil {
		return nil, err
	}
	if _, err = p.expect(tokenNewline, "expected newline after function header"); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &FunctionStatement{Name: name.Literal, Params: params, Body: body}, nil
}

func (p *Parser) parseWhen() (Statement, error) {
	p.advance()
	condition, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if _, err = p.expect(tokenNewline, "expected newline after when condition"); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	cases := []WhenCase{{Condition: condition, Body: body}}
	var elseBody []Statement

	for p.check(tokenIdentifier) && p.current().Literal == "otherwise" {
		p.advance()
		if p.check(tokenIdentifier) && p.current().Literal == "when" {
			p.advance()
			otherwiseCondition, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if _, err = p.expect(tokenNewline, "expected newline after otherwise when condition"); err != nil {
				return nil, err
			}
			otherwiseBody, err := p.parseBlock()
			if err != nil {
				return nil, err
			}
			cases = append(cases, WhenCase{Condition: otherwiseCondition, Body: otherwiseBody})
		} else {
			if _, err = p.expect(tokenNewline, "expected newline after otherwise"); err != nil {
				return nil, err
			}
			elseBody, err = p.parseBlock()
			if err != nil {
				return nil, err
			}
			break
		}
	}
	return &WhenStatement{Cases: cases, Else: elseBody}, nil
}

func (p *Parser) parseRepeat() (Statement, error) {
	p.advance()
	count, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if p.check(tokenIdentifier) && p.current().Literal == "times" {
		p.advance()
	}
	if _, err = p.expect(tokenNewline, "expected newline after repeat count"); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &RepeatStatement{Count: count, Body: body}, nil
}

func (p *Parser) parseFor() (Statement, error) {
	p.advance()
	name, err := p.expect(tokenIdentifier, "expected loop variable")
	if err != nil {
		return nil, err
	}
	if p.check(tokenIdentifier) && p.current().Literal == "in" {
		p.advance()
	} else {
		t := p.current()
		return nil, &ParserError{Line: t.Line, Column: t.Column, Message: "expected 'in' in for statement"}
	}
	iterable, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if _, err = p.expect(tokenNewline, "expected newline after for iterable"); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ForStatement{Name: name.Literal, Iterable: iterable, Body: body}, nil
}

func (p *Parser) parseWhile() (Statement, error) {
	p.advance()
	condition, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if _, err = p.expect(tokenNewline, "expected newline after while condition"); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &WhileStatement{Condition: condition, Body: body}, nil
}

func (p *Parser) parseTry() (Statement, error) {
	p.advance()
	if _, err := p.expect(tokenNewline, "expected newline after try"); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(tokenIdentifier, "expected catch"); err != nil {
		return nil, err
	}
	t := p.tokens[p.pos-1]
	if t.Literal != "catch" {
		return nil, &ParserError{Line: t.Line, Column: t.Column, Message: "expected catch"}
	}
	errorName, err := p.expect(tokenIdentifier, "expected catch variable")
	if err != nil {
		return nil, err
	}
	if _, err = p.expect(tokenNewline, "expected newline after catch"); err != nil {
		return nil, err
	}
	catchBody, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &TryStatement{Body: body, ErrorName: errorName.Literal, Catch: catchBody}, nil
}

func (p *Parser) parseCallArguments() ([]Expr, error) {
	if _, err := p.expect(tokenLeftParen, "expected '('"); err != nil {
		return nil, err
	}
	args := []Expr{}
	if !p.check(tokenRightParen) {
		for {
			arg, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
			if !p.match(tokenComma) {
				break
			}
		}
	}
	if _, err := p.expect(tokenRightParen, "expected ')'"); err != nil {
		return nil, err
	}
	return args, nil
}

func (p *Parser) parseExpression() (Expr, error) {
	return p.parsePipeline()
}

func (p *Parser) parsePipeline() (Expr, error) {
	left, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.match(tokenPipe) {
		stages := []Expr{}
		for {
			stage, err := p.parseOr()
			if err != nil {
				return nil, err
			}
			stages = append(stages, stage)
			if !p.match(tokenPipe) {
				break
			}
		}
		return &PipelineExpr{Source: left, Stages: stages}, nil
	}
	return left, nil
}

func (p *Parser) parseOr() (Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.check(tokenOr) {
		op := p.advance().Literal
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Left: left, Op: op, Right: right}
	}
	return left, nil
}

func (p *Parser) parseAnd() (Expr, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	for p.check(tokenAnd) {
		op := p.advance().Literal
		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Left: left, Op: op, Right: right}
	}
	return left, nil
}

func (p *Parser) parseEquality() (Expr, error) {
	left, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for p.check(tokenEqualEqual, tokenBangEqual) {
		op := p.advance().Literal
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Left: left, Op: op, Right: right}
	}
	return left, nil
}

func (p *Parser) parseComparison() (Expr, error) {
	left, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	for p.check(tokenLess, tokenLessEqual, tokenGreater, tokenGreaterEqual) {
		op := p.advance().Literal
		right, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Left: left, Op: op, Right: right}
	}
	return left, nil
}

func (p *Parser) parseTerm() (Expr, error) {
	left, err := p.parseFactor()
	if err != nil {
		return nil, err
	}
	for p.check(tokenPlus, tokenMinus) {
		op := p.advance().Literal
		right, err := p.parseFactor()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Left: left, Op: op, Right: right}
	}
	return left, nil
}

func (p *Parser) parseFactor() (Expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.check(tokenStar, tokenSlash, tokenPercent) {
		op := p.advance().Literal
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &BinaryExpr{Left: left, Op: op, Right: right}
	}
	return left, nil
}

func (p *Parser) parseUnary() (Expr, error) {
	if p.match(tokenMinus) {
		if p.check(tokenNumber) && p.current().Literal == "9223372036854775808" {
			p.advance()
			return &LiteralExpr{Value: int64(-1 << 63)}, nil
		}
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &UnaryExpr{Op: "-", Right: right}, nil
	}
	if p.match(tokenNot) {
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &UnaryExpr{Op: "not", Right: right}, nil
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() (Expr, error) {
	expr, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		if p.match(tokenLeftParen) {
			args := []Expr{}
			if !p.check(tokenRightParen) {
				for {
					arg, err := p.parseExpression()
					if err != nil {
						return nil, err
					}
					args = append(args, arg)
					if !p.match(tokenComma) {
						break
					}
				}
			}
			if _, err = p.expect(tokenRightParen, "expected ')' after arguments"); err != nil {
				return nil, err
			}
			expr = &CallExpr{Callee: expr, Args: args}
			continue
		}
		if p.match(tokenDot) {
			prop, err := p.expect(tokenIdentifier, "expected property name")
			if err != nil {
				return nil, err
			}
			expr = &MemberExpr{Object: expr, Property: prop.Literal}
			continue
		}
		if p.match(tokenLeftBracket) {
			index, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if _, err = p.expect(tokenRightBracket, "expected ']' after index"); err != nil {
				return nil, err
			}
			expr = &IndexExpr{Object: expr, Index: index}
			continue
		}
		break
	}
	return expr, nil
}

func (p *Parser) parsePrimary() (Expr, error) {
	if p.match(tokenNumber) {
		t := p.tokens[p.pos-1]
		if _, err := strconv.ParseFloat(t.Literal, 64); err != nil {
			return nil, &ParserError{Line: t.Line, Column: t.Column, Message: "invalid number"}
		}
		if !containsDot(t.Literal) {
			n, err := strconv.ParseInt(t.Literal, 10, 64)
			if err != nil {
				return nil, &ParserError{Line: t.Line, Column: t.Column, Message: "integer is out of range"}
			}
			return &LiteralExpr{Value: n}, nil
		}
		n, _ := strconv.ParseFloat(t.Literal, 64)
		return &LiteralExpr{Value: n}, nil
	}
	if p.match(tokenString) {
		t := p.tokens[p.pos-1]
		return &LiteralExpr{Value: t.Literal}, nil
	}
	if p.check(tokenIdentifier) {
		t := p.advance()
		switch t.Literal {
		case "true":
			return &LiteralExpr{Value: true}, nil
		case "false":
			return &LiteralExpr{Value: false}, nil
		case "null", "none":
			return &LiteralExpr{Value: nil}, nil
		default:
			if t.Literal == "ask" && !p.check(tokenNewline, tokenEOF, tokenRightParen, tokenComma, tokenRightBracket, tokenPipe, tokenAnd, tokenOr, tokenEqualEqual, tokenBangEqual, tokenLess, tokenLessEqual, tokenGreater, tokenGreaterEqual, tokenPlus, tokenMinus, tokenStar, tokenSlash, tokenPercent) {
				arg, err := p.parsePostfix()
				if err != nil {
					return nil, err
				}
				return &CallExpr{Callee: &IdentifierExpr{Name: "ask"}, Args: []Expr{arg}}, nil
			}
			if t.Literal == "ask" {
				return &CallExpr{Callee: &IdentifierExpr{Name: "ask"}, Args: nil}, nil
			}
			return &IdentifierExpr{Name: t.Literal}, nil
		}
	}
	if p.match(tokenLeftBracket) {
		elements := []Expr{}
		if !p.check(tokenRightBracket) {
			for {
				element, err := p.parseExpression()
				if err != nil {
					return nil, err
				}
				elements = append(elements, element)
				if !p.match(tokenComma) {
					break
				}
			}
		}
		if _, err := p.expect(tokenRightBracket, "expected ']' after list"); err != nil {
			return nil, err
		}
		return &ListExpr{Elements: elements}, nil
	}
	if p.match(tokenLeftBrace) {
		entries := []MapEntry{}
		if !p.check(tokenRightBrace) {
			for {
				var key Token
				if p.check(tokenString, tokenIdentifier) {
					key = p.advance()
				} else {
					t := p.current()
					return nil, &ParserError{Line: t.Line, Column: t.Column, Message: "expected quoted or bare map key"}
				}
				if _, err := p.expect(tokenColon, "expected ':' after map key"); err != nil {
					return nil, err
				}
				value, err := p.parseExpression()
				if err != nil {
					return nil, err
				}
				entries = append(entries, MapEntry{Key: key.Literal, Value: value})
				if !p.match(tokenComma) {
					break
				}
			}
		}
		if _, err := p.expect(tokenRightBrace, "expected '}' after map"); err != nil {
			return nil, err
		}
		return &MapExpr{Entries: entries}, nil
	}
	if p.match(tokenLeftParen) {
		if p.check(tokenIdentifier) || p.check(tokenRightParen) {
			start := p.pos
			params := []string{}
			seen := make(map[string]bool)
			if p.check(tokenIdentifier) {
				for {
					param := p.advance()
					if seen[param.Literal] {
						return nil, &ParserError{Line: param.Line, Column: param.Column, Message: fmt.Sprintf("duplicate parameter %q", param.Literal)}
					}
					seen[param.Literal] = true
					params = append(params, param.Literal)
					if !p.match(tokenComma) {
						break
					}
				}
			}
			if p.match(tokenRightParen) && p.match(tokenArrow) {
				body, err := p.parseExpression()
				if err != nil {
					return nil, err
				}
				return &LambdaExpr{Params: params, Body: body}, nil
			}
			p.pos = start
		}
		expr, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		if _, err = p.expect(tokenRightParen, "expected ')'"); err != nil {
			return nil, err
		}
		return expr, nil
	}
	t := p.current()
	return nil, &ParserError{Line: t.Line, Column: t.Column, Message: fmt.Sprintf("unexpected token %q", t.Literal)}
}

func containsDot(s string) bool {
	for _, r := range s {
		if r == '.' {
			return true
		}
	}
	return false
}
