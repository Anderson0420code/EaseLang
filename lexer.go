package easelang

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type TokenType int

const (
	tokenEOF TokenType = iota
	tokenIdentifier
	tokenNumber
	tokenString
	tokenNewline
	tokenIndent
	tokenDedent
	tokenPlus
	tokenMinus
	tokenStar
	tokenSlash
	tokenPercent
	tokenEqual
	tokenEqualEqual
	tokenBangEqual
	tokenLess
	tokenLessEqual
	tokenGreater
	tokenGreaterEqual
	tokenAnd
	tokenOr
	tokenNot
	tokenPipe
	tokenArrow
	tokenLeftParen
	tokenRightParen
	tokenLeftBracket
	tokenRightBracket
	tokenLeftBrace
	tokenRightBrace
	tokenComma
	tokenColon
	tokenDot
)

type Token struct {
	Type    TokenType
	Literal string
	Line    int
	Column  int
}

type LexerError struct {
	Line    int
	Column  int
	Message string
}

func (e *LexerError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Message)
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func Lexer(source string) ([]Token, error) {
	lines := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n")
	tokens := []Token{}
	indents := []int{0}
	expectingBlock := false

	for lineIndex, line := range lines {
		lineNumber := lineIndex + 1
		column := 1
		for column-1 < len(line) && (line[column-1] == ' ' || line[column-1] == '\t') {
			column++
		}
		leading := line[:column-1]
		content := strings.TrimLeft(line[column-1:], " \t")

		trimmedContent := strings.TrimSpace(content)
		if trimmedContent == "" || strings.HasPrefix(trimmedContent, "#") {
			if expectingBlock && strings.HasPrefix(trimmedContent, "#") {
				indent := indentationWidth(leading)
				if indent > indents[len(indents)-1] {
					indents = append(indents, indent)
					tokens = append(tokens, Token{Type: tokenIndent, Line: lineNumber, Column: 1})
					expectingBlock = false
				}
			}
			continue
		}

		indent := indentationWidth(leading)
		usedTabs := strings.Contains(leading, "\t")
		if usedTabs && strings.Contains(leading, " ") {
			return nil, &LexerError{Line: lineNumber, Column: 1, Message: "tabs and spaces must not be mixed for indentation"}
		}

		if indent > indents[len(indents)-1] {
			indents = append(indents, indent)
			tokens = append(tokens, Token{Type: tokenIndent, Literal: "", Line: lineNumber, Column: 1})
		} else {
			for indent < indents[len(indents)-1] {
				indents = indents[:len(indents)-1]
				tokens = append(tokens, Token{Type: tokenDedent, Literal: "", Line: lineNumber, Column: 1})
			}
			if indent != indents[len(indents)-1] {
				return nil, &LexerError{Line: lineNumber, Column: 1, Message: "invalid indentation"}
			}
		}

		i := 0
		for i < len(content) {
			ch, size := utf8.DecodeRuneInString(content[i:])
			col := utf8.RuneCountInString(leading) + utf8.RuneCountInString(content[:i]) + 1
			switch ch {
			case ' ', '\t':
				i += size
			case '#':
				i = len(content)
			case '"', '\'':
				startCol := col
				quote := ch
				i++
				var value strings.Builder
				closed := false
				for i < len(content) {
					r, size := utf8.DecodeRuneInString(content[i:])
					if r == quote {
						i++
						closed = true
						break
					}
					if r == '\\' && i+1 < len(content) {
						i++
						next, nextSize := utf8.DecodeRuneInString(content[i:])
						switch next {
						case 'n':
							value.WriteByte('\n')
						case 'r':
							value.WriteByte('\r')
						case 't':
							value.WriteByte('\t')
						case '\\':
							value.WriteByte('\\')
						case '"':
							value.WriteByte('"')
						case '\'':
							value.WriteByte('\'')
						default:
							value.WriteRune(next)
						}
						i += nextSize
						continue
					}
					value.WriteRune(r)
					i += size
				}
				if !closed {
					return nil, &LexerError{Line: lineNumber, Column: startCol, Message: "unterminated string"}
				}
				tokens = append(tokens, Token{Type: tokenString, Literal: value.String(), Line: lineNumber, Column: startCol})
			case '(':
				tokens = append(tokens, Token{Type: tokenLeftParen, Literal: "(", Line: lineNumber, Column: col})
				i++
			case ')':
				tokens = append(tokens, Token{Type: tokenRightParen, Literal: ")", Line: lineNumber, Column: col})
				i++
			case '[':
				tokens = append(tokens, Token{Type: tokenLeftBracket, Literal: "[", Line: lineNumber, Column: col})
				i++
			case ']':
				tokens = append(tokens, Token{Type: tokenRightBracket, Literal: "]", Line: lineNumber, Column: col})
				i++
			case '{':
				tokens = append(tokens, Token{Type: tokenLeftBrace, Literal: "{", Line: lineNumber, Column: col})
				i++
			case '}':
				tokens = append(tokens, Token{Type: tokenRightBrace, Literal: "}", Line: lineNumber, Column: col})
				i++
			case ',':
				tokens = append(tokens, Token{Type: tokenComma, Literal: ",", Line: lineNumber, Column: col})
				i++
			case ':':
				tokens = append(tokens, Token{Type: tokenColon, Literal: ":", Line: lineNumber, Column: col})
				i++
			case '.':
				tokens = append(tokens, Token{Type: tokenDot, Literal: ".", Line: lineNumber, Column: col})
				i++
			case '+':
				tokens = append(tokens, Token{Type: tokenPlus, Literal: "+", Line: lineNumber, Column: col})
				i++
			case '-':
				tokens = append(tokens, Token{Type: tokenMinus, Literal: "-", Line: lineNumber, Column: col})
				i++
			case '*':
				tokens = append(tokens, Token{Type: tokenStar, Literal: "*", Line: lineNumber, Column: col})
				i++
			case '/':
				tokens = append(tokens, Token{Type: tokenSlash, Literal: "/", Line: lineNumber, Column: col})
				i++
			case '%':
				tokens = append(tokens, Token{Type: tokenPercent, Literal: "%", Line: lineNumber, Column: col})
				i++
			case '|':
				tokens = append(tokens, Token{Type: tokenPipe, Literal: "|", Line: lineNumber, Column: col})
				i++
			case '=':
				if i+1 < len(content) && content[i+1] == '=' {
					tokens = append(tokens, Token{Type: tokenEqualEqual, Literal: "==", Line: lineNumber, Column: col})
					i += 2
				} else if i+1 < len(content) && content[i+1] == '>' {
					tokens = append(tokens, Token{Type: tokenArrow, Literal: "=>", Line: lineNumber, Column: col})
					i += 2
				} else {
					tokens = append(tokens, Token{Type: tokenEqual, Literal: "=", Line: lineNumber, Column: col})
					i++
				}
			case '!':
				if i+1 < len(content) && content[i+1] == '=' {
					tokens = append(tokens, Token{Type: tokenBangEqual, Literal: "!=", Line: lineNumber, Column: col})
					i += 2
				} else {
					tokens = append(tokens, Token{Type: tokenNot, Literal: "!", Line: lineNumber, Column: col})
					i++
				}
			case '<':
				if i+1 < len(content) && content[i+1] == '=' {
					tokens = append(tokens, Token{Type: tokenLessEqual, Literal: "<=", Line: lineNumber, Column: col})
					i += 2
				} else {
					tokens = append(tokens, Token{Type: tokenLess, Literal: "<", Line: lineNumber, Column: col})
					i++
				}
			case '>':
				if i+1 < len(content) && content[i+1] == '=' {
					tokens = append(tokens, Token{Type: tokenGreaterEqual, Literal: ">=", Line: lineNumber, Column: col})
					i += 2
				} else {
					tokens = append(tokens, Token{Type: tokenGreater, Literal: ">", Line: lineNumber, Column: col})
					i++
				}
			default:
				if unicode.IsLetter(ch) || ch == '_' {
					start := i
					i += size
					for i < len(content) {
						r, size := utf8.DecodeRuneInString(content[i:])
						if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
							break
						}
						i += size
					}
					word := content[start:i]
					switch word {
					case "and":
						tokens = append(tokens, Token{Type: tokenAnd, Literal: word, Line: lineNumber, Column: col})
					case "or":
						tokens = append(tokens, Token{Type: tokenOr, Literal: word, Line: lineNumber, Column: col})
					case "not":
						tokens = append(tokens, Token{Type: tokenNot, Literal: word, Line: lineNumber, Column: col})
					default:
						tokens = append(tokens, Token{Type: tokenIdentifier, Literal: word, Line: lineNumber, Column: col})
					}
					continue
				}
				if isDigit(ch) {
					start := i
					i++
					dots := 0
					for i < len(content) {
						r := rune(content[i])
						if isDigit(r) {
							i++
						} else if r == '.' && dots == 0 {
							dots++
							i++
						} else {
							break
						}
					}
					tokens = append(tokens, Token{Type: tokenNumber, Literal: content[start:i], Line: lineNumber, Column: col})
					continue
				}
				return nil, &LexerError{Line: lineNumber, Column: col, Message: fmt.Sprintf("unexpected character %q", ch)}
			}
		}
		tokens = append(tokens, Token{Type: tokenNewline, Literal: "\n", Line: lineNumber, Column: utf8.RuneCountInString(line) + 1})
		expectingBlock = lineStartsBlock(content)
	}

	for i := len(indents) - 1; i > 0; i-- {
		tokens = append(tokens, Token{Type: tokenDedent, Literal: "", Line: len(lines) + 1, Column: 1})
	}
	tokens = append(tokens, Token{Type: tokenEOF, Literal: "", Line: len(lines) + 1, Column: 1})
	return tokens, nil
}

func indentationWidth(leading string) int {
	indent := 0
	for _, r := range leading {
		if r == '\t' {
			indent += 4 - (indent % 4)
		} else {
			indent++
		}
	}
	return indent
}

func lineStartsBlock(content string) bool {
	fields := strings.Fields(strings.TrimSpace(content))
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "fn", "when", "otherwise", "repeat", "for", "while", "try", "catch":
		return true
	default:
		return false
	}
}
