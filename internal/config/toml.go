package config

import (
	"fmt"
	"strings"
)

// parseTOML reads the subset of TOML a plumb config uses: comments, table
// headers ([a.b], quoted keys allowed), key = value pairs with bare or quoted
// keys, and values that are strings ("..." or '...'), arrays of strings
// (may span lines) or inline tables of strings. Anything else is an error
// naming the line, so a config never half-loads.
func parseTOML(src string) (map[string]any, error) {
	root := map[string]any{}
	cur := root
	p := &tomlParser{src: []rune(src), line: 1}
	for {
		p.skipBlank()
		if p.eof() {
			return root, nil
		}
		line := p.line
		if p.peek() == '[' {
			p.pos++
			keys, err := p.keyPath(']')
			if err != nil {
				return nil, err
			}
			if !p.eat(']') {
				return nil, p.errf("expected ] after table name")
			}
			t, err := table(root, keys, line)
			if err != nil {
				return nil, err
			}
			cur = t
			if err := p.endOfLine(); err != nil {
				return nil, err
			}
			continue
		}
		keys, err := p.keyPath('=')
		if err != nil {
			return nil, err
		}
		if !p.eat('=') {
			return nil, p.errf("expected = after key")
		}
		v, err := p.value()
		if err != nil {
			return nil, err
		}
		parent, err := table(cur, keys[:len(keys)-1], line)
		if err != nil {
			return nil, err
		}
		last := keys[len(keys)-1]
		if _, dup := parent[last]; dup {
			return nil, fmt.Errorf("line %d: %s is set twice", line, last)
		}
		parent[last] = v
		if err := p.endOfLine(); err != nil {
			return nil, err
		}
	}
}

// table returns the nested table at keys under t, creating missing ones.
func table(t map[string]any, keys []string, line int) (map[string]any, error) {
	for _, k := range keys {
		next, ok := t[k]
		if !ok {
			m := map[string]any{}
			t[k] = m
			t = m
			continue
		}
		m, ok := next.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("line %d: %s is a value, not a table", line, k)
		}
		t = m
	}
	return t, nil
}

type tomlParser struct {
	src  []rune
	pos  int
	line int
}

func (p *tomlParser) eof() bool  { return p.pos >= len(p.src) }
func (p *tomlParser) peek() rune { return p.src[p.pos] }

func (p *tomlParser) errf(format string, args ...any) error {
	return fmt.Errorf("line %d: %s", p.line, fmt.Sprintf(format, args...))
}

func (p *tomlParser) eat(r rune) bool {
	p.skipSpace()
	if !p.eof() && p.peek() == r {
		p.pos++
		return true
	}
	return false
}

// skipSpace skips spaces and tabs on the current line.
func (p *tomlParser) skipSpace() {
	for !p.eof() && (p.peek() == ' ' || p.peek() == '\t') {
		p.pos++
	}
}

// skipBlank skips whitespace, newlines and comments.
func (p *tomlParser) skipBlank() {
	for !p.eof() {
		switch p.peek() {
		case ' ', '\t', '\r':
			p.pos++
		case '\n':
			p.pos++
			p.line++
		case '#':
			for !p.eof() && p.peek() != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

func (p *tomlParser) endOfLine() error {
	p.skipSpace()
	if !p.eof() && p.peek() == '#' {
		for !p.eof() && p.peek() != '\n' {
			p.pos++
		}
	}
	if !p.eof() && p.peek() == '\r' {
		p.pos++
	}
	if p.eof() {
		return nil
	}
	if p.peek() != '\n' {
		return p.errf("unexpected %q", string(p.peek()))
	}
	return nil
}

// keyPath reads dotted keys up to (not including) stop.
func (p *tomlParser) keyPath(stop rune) ([]string, error) {
	var keys []string
	for {
		p.skipSpace()
		if p.eof() {
			return nil, p.errf("unexpected end of file in a key")
		}
		var k string
		switch r := p.peek(); {
		case r == '"' || r == '\'':
			s, err := p.str()
			if err != nil {
				return nil, err
			}
			k = s
		default:
			start := p.pos
			for !p.eof() && isBare(p.peek()) {
				p.pos++
			}
			k = string(p.src[start:p.pos])
			if k == "" {
				return nil, p.errf("expected a key, found %q", string(r))
			}
		}
		keys = append(keys, k)
		p.skipSpace()
		if !p.eof() && p.peek() == '.' {
			p.pos++
			continue
		}
		if p.eof() || p.peek() != stop {
			return nil, p.errf("expected %q after key %s", string(stop), k)
		}
		return keys, nil
	}
}

func isBare(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-'
}

func (p *tomlParser) value() (any, error) {
	p.skipSpace()
	if p.eof() {
		return nil, p.errf("missing value")
	}
	switch p.peek() {
	case '"', '\'':
		return p.str()
	case '[':
		p.pos++
		var list []any
		for {
			p.skipBlank()
			if p.eof() {
				return nil, p.errf("unterminated array")
			}
			if p.peek() == ']' {
				p.pos++
				return list, nil
			}
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			list = append(list, v)
			p.skipBlank()
			if !p.eof() && p.peek() == ',' {
				p.pos++
			}
		}
	case '{':
		p.pos++
		t := map[string]any{}
		for {
			p.skipSpace()
			if p.eof() {
				return nil, p.errf("unterminated inline table")
			}
			if p.peek() == '}' {
				p.pos++
				return t, nil
			}
			keys, err := p.keyPath('=')
			if err != nil {
				return nil, err
			}
			p.pos++ // =
			v, err := p.value()
			if err != nil {
				return nil, err
			}
			parent, err := table(t, keys[:len(keys)-1], p.line)
			if err != nil {
				return nil, err
			}
			parent[keys[len(keys)-1]] = v
			p.skipSpace()
			if !p.eof() && p.peek() == ',' {
				p.pos++
			}
		}
	}
	return nil, p.errf("unsupported value (plumb config values are strings, lists of strings or inline tables)")
}

// str reads a basic ("...", with escapes) or literal ('...') string.
func (p *tomlParser) str() (string, error) {
	quote := p.peek()
	p.pos++
	var b strings.Builder
	for {
		if p.eof() || p.peek() == '\n' {
			return "", p.errf("unterminated string")
		}
		r := p.peek()
		p.pos++
		switch {
		case r == quote:
			return b.String(), nil
		case r == '\\' && quote == '"':
			if p.eof() {
				return "", p.errf("unterminated string")
			}
			e := p.peek()
			p.pos++
			switch e {
			case '"', '\\':
				b.WriteRune(e)
			case 'n':
				b.WriteRune('\n')
			case 't':
				b.WriteRune('\t')
			default:
				return "", p.errf("unsupported escape \\%c", e)
			}
		default:
			b.WriteRune(r)
		}
	}
}
