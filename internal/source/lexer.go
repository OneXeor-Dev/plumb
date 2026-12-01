// Package source turns Kotlin and Swift source into a token stream with line
// numbers. It is not a parser: it only knows identifiers, numbers, strings
// and punctuation, and it removes comments, so that pattern matching over
// the stream is not fooled by commented-out code or text inside strings.
package source

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind is a token kind.
type Kind int

// Token kinds.
const (
	Ident Kind = iota
	Number
	String
	Punct
)

// Token is one lexical token.
type Token struct {
	Kind Kind
	Text string // identifier, number literal, punctuation, or the string's content
	Line int
}

// Is reports whether t is the punctuation or identifier s.
func (t Token) Is(s string) bool { return (t.Kind == Punct || t.Kind == Ident) && t.Text == s }

// Lex tokenises Kotlin or Swift source. Both languages share the lexical
// shapes plumb needs: // and nested /* */ comments, "..." strings with
// backslash escapes, """...""" multi-line strings, and Swift raw strings
// #"..."#. Unknown characters become one-character punctuation.
func Lex(src string) []Token {
	l := lexer{src: src, line: 1}
	for l.pos < len(l.src) {
		l.next()
	}
	return l.out
}

type lexer struct {
	src  string
	pos  int
	line int
	out  []Token
}

func (l *lexer) peek(off int) byte {
	if l.pos+off < len(l.src) {
		return l.src[l.pos+off]
	}
	return 0
}

func (l *lexer) emit(k Kind, text string, line int) {
	l.out = append(l.out, Token{Kind: k, Text: text, Line: line})
}

func (l *lexer) next() {
	c := l.src[l.pos]
	switch {
	case c == '\n':
		l.line++
		l.pos++
	case c == ' ' || c == '\t' || c == '\r':
		l.pos++
	case c == '/' && l.peek(1) == '/':
		for l.pos < len(l.src) && l.src[l.pos] != '\n' {
			l.pos++
		}
	case c == '/' && l.peek(1) == '*':
		l.blockComment()
	case c == '"' || (c == '#' && l.rawStringAhead()):
		l.str()
	case c == '\'':
		l.char()
	case c == '`':
		l.backtick()
	case isDigit(c):
		l.number()
	case isIdentStart(l.src[l.pos:]):
		l.ident()
	default:
		start := l.line
		for _, p := range []string{"->", "?.", "::", "..", "==", "!="} {
			if strings.HasPrefix(l.src[l.pos:], p) {
				l.emit(Punct, p, start)
				l.pos += len(p)
				return
			}
		}
		_, size := utf8.DecodeRuneInString(l.src[l.pos:])
		l.emit(Punct, l.src[l.pos:l.pos+size], start)
		l.pos += size
	}
}

func (l *lexer) blockComment() {
	depth := 0
	for l.pos < len(l.src) {
		switch {
		case strings.HasPrefix(l.src[l.pos:], "/*"):
			depth++
			l.pos += 2
		case strings.HasPrefix(l.src[l.pos:], "*/"):
			depth--
			l.pos += 2
			if depth == 0 {
				return
			}
		default:
			if l.src[l.pos] == '\n' {
				l.line++
			}
			l.pos++
		}
	}
}

func (l *lexer) rawStringAhead() bool {
	i := l.pos
	for i < len(l.src) && l.src[i] == '#' {
		i++
	}
	return i < len(l.src) && l.src[i] == '"'
}

// str lexes "...", """...""" and Swift raw strings (#"..."#, ##"..."##).
func (l *lexer) str() {
	start := l.line
	hashes := 0
	for l.src[l.pos] == '#' {
		hashes++
		l.pos++
	}
	delim := `"`
	if strings.HasPrefix(l.src[l.pos:], `"""`) {
		delim = `"""`
	}
	l.pos += len(delim)
	closing := delim + strings.Repeat("#", hashes)
	var b strings.Builder
	for l.pos < len(l.src) {
		if strings.HasPrefix(l.src[l.pos:], closing) {
			l.pos += len(closing)
			l.emit(String, b.String(), start)
			return
		}
		c := l.src[l.pos]
		if c == '\\' && hashes == 0 && l.pos+1 < len(l.src) {
			b.WriteByte(l.src[l.pos+1])
			l.pos += 2
			continue
		}
		if c == '\n' {
			l.line++
			if delim == `"` {
				break // unterminated single-line string
			}
		}
		b.WriteByte(c)
		l.pos++
	}
	l.emit(String, b.String(), start)
}

func (l *lexer) char() {
	start := l.line
	l.pos++
	var b strings.Builder
	for l.pos < len(l.src) && l.src[l.pos] != '\'' && l.src[l.pos] != '\n' {
		if l.src[l.pos] == '\\' && l.pos+1 < len(l.src) {
			l.pos++
		}
		b.WriteByte(l.src[l.pos])
		l.pos++
	}
	if l.pos < len(l.src) && l.src[l.pos] == '\'' {
		l.pos++
	}
	l.emit(String, b.String(), start)
}

func (l *lexer) backtick() {
	start := l.line
	end := strings.IndexByte(l.src[l.pos+1:], '`')
	if end < 0 {
		l.emit(Punct, "`", start)
		l.pos++
		return
	}
	l.emit(Ident, l.src[l.pos+1:l.pos+1+end], start)
	l.pos += end + 2
}

// number lexes 12, 12.5, 0xFF00AA, 1_000, with an optional letter suffix
// (12f, 12L, 0xFFu). "12.dp" lexes as 12 . dp: a '.' is part of the number
// only when a digit follows it.
func (l *lexer) number() {
	start := l.pos
	if l.src[l.pos] == '0' && (l.peek(1) == 'x' || l.peek(1) == 'X') {
		l.pos += 2
		for l.pos < len(l.src) && (isHex(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
	} else {
		for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.pos++
		}
		if l.peek(0) == '.' && isDigit(l.peek(1)) {
			l.pos++
			for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.pos++
			}
		}
		if (l.peek(0) == 'e' || l.peek(0) == 'E') && (isDigit(l.peek(1)) || ((l.peek(1) == '-' || l.peek(1) == '+') && isDigit(l.peek(2)))) {
			l.pos += 2
			for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
				l.pos++
			}
		}
	}
	for l.pos < len(l.src) && strings.IndexByte("fFdDlLuU", l.src[l.pos]) >= 0 && !isIdentPart(l.peek(1)) {
		l.pos++
	}
	l.emit(Number, strings.ReplaceAll(l.src[start:l.pos], "_", ""), l.line)
}

func (l *lexer) ident() {
	start := l.pos
	for l.pos < len(l.src) {
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		if r != '_' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			break
		}
		l.pos += size
	}
	l.emit(Ident, l.src[start:l.pos], l.line)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHex(c byte) bool { return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') }

func isIdentPart(c byte) bool {
	return c == '_' || isDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentStart(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r == '_' || r == '$' || unicode.IsLetter(r)
}

// Matching returns the index of the bracket that closes the one at open
// ("(", "[" or "{"), or -1.
func Matching(toks []Token, open int) int {
	pairs := map[string]string{"(": ")", "[": "]", "{": "}"}
	want, ok := pairs[toks[open].Text]
	if !ok || toks[open].Kind != Punct {
		return -1
	}
	depth := 0
	for i := open; i < len(toks); i++ {
		if toks[i].Kind != Punct {
			continue
		}
		switch toks[i].Text {
		case toks[open].Text:
			depth++
		case want:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
