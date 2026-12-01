package check

import (
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/canon"
	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/source"
)

// Usage kinds: where in code a design property is set.
const (
	useFont       = "font"
	useTextColour = "text colour"
	useBackground = "background"
	usePadding    = "padding"
	useGap        = "gap"
	useRadius     = "radius"
)

// usage is one place in code that sets a property. Values holds the value
// expressions it passes (padding may pass several).
type usage struct {
	Line   int
	Values [][]source.Token
}

// usages finds the usage sites of a kind in a site. The patterns are the
// platform APIs (Compose and SwiftUI), not project names:
//
//	font         style = X, textStyle = X          .font(X)
//	text colour  color = X                          .foregroundColor(X), .foregroundStyle(X)
//	background   background(X), containerColor = X  .background(X), .fill(X)
//	padding      padding(X...), PaddingValues(X...) .padding(X...)
//	gap          spacedBy(X)                        spacing: X
//	radius       RoundedCornerShape(X), clip(X), shape = X   .cornerRadius(X), cornerRadius: X
func usages(site *Site, kind string, p discover.Platform) []usage {
	t := site.Toks
	var out []usage
	named := func(i int, names ...string) bool { // `name =` (Kotlin) or `name:` (Swift)
		if i+1 >= len(t) || t[i].Kind != source.Ident || !(t[i+1].Is("=") || t[i+1].Is(":")) {
			return false
		}
		if i > 0 && !(t[i-1].Is("(") || t[i-1].Is(",")) {
			return false
		}
		for _, n := range names {
			if t[i].Text == n {
				return true
			}
		}
		return false
	}
	call := func(i int, names ...string) bool { // name( ; a Swift modifier is .name(
		if i+1 >= len(t) || t[i].Kind != source.Ident || !t[i+1].Is("(") {
			return false
		}
		if p == discover.IOS && (i == 0 || !t[i-1].Is(".")) {
			return false
		}
		for _, n := range names {
			if t[i].Text == n {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(t); i++ {
		var u *usage
		switch kind {
		case useFont:
			switch {
			case p == discover.Android && named(i, "style", "textStyle"):
				u = &usage{Values: [][]source.Token{expr(t, i+2)}}
			case p == discover.IOS && call(i, "font"):
				u = &usage{Values: args(t, i+1)[:1]}
			}
		case useTextColour:
			switch {
			case p == discover.Android && named(i, "color"):
				u = &usage{Values: [][]source.Token{expr(t, i+2)}}
			case p == discover.IOS && call(i, "foregroundColor", "foregroundStyle"):
				u = &usage{Values: args(t, i+1)[:1]}
			}
		case useBackground:
			switch {
			case p == discover.Android && named(i, "containerColor", "backgroundColor"):
				u = &usage{Values: [][]source.Token{expr(t, i+2)}}
			case call(i, "background", "fill"):
				a := args(t, i+1)
				u = &usage{Values: a[:1]}
				if p == discover.Android {
					if v := namedArg(a, "color"); v != nil {
						u.Values = [][]source.Token{v}
					}
				}
			}
		case usePadding:
			if call(i, "padding") || (p == discover.Android && call(i, "PaddingValues")) {
				u = &usage{}
				for _, a := range args(t, i+1) {
					if v := valueArg(a); v != nil {
						u.Values = append(u.Values, v)
					}
				}
			}
		case useGap:
			switch {
			case p == discover.Android && call(i, "spacedBy"):
				u = &usage{Values: args(t, i+1)[:1]}
			case p == discover.IOS && named(i, "spacing"):
				u = &usage{Values: [][]source.Token{expr(t, i+2)}}
			}
		case useRadius:
			switch {
			case p == discover.Android && call(i, "RoundedCornerShape"):
				u = &usage{Values: args(t, i+1)}
			case p == discover.Android && call(i, "clip"):
				if a := args(t, i+1)[0]; !isShapeCall(a) {
					u = &usage{Values: [][]source.Token{a}}
				}
			case p == discover.Android && named(i, "shape"):
				if a := expr(t, i+2); !isShapeCall(a) {
					u = &usage{Values: [][]source.Token{a}}
				}
			case p == discover.IOS && call(i, "cornerRadius"):
				u = &usage{Values: args(t, i+1)[:1]}
			case p == discover.IOS && named(i, "cornerRadius"):
				u = &usage{Values: [][]source.Token{expr(t, i+2)}}
			}
		}
		if u != nil {
			u.Line = t[i].Line
			out = append(out, *u)
		}
	}
	return out
}

// isShapeCall reports an inline RoundedCornerShape(...): its own usage is
// counted where the call is, not again by clip/shape around it.
func isShapeCall(e []source.Token) bool {
	return len(e) > 1 && e[0].Is("RoundedCornerShape") && e[1].Is("(")
}

// expr returns the expression starting at t[i], up to a `,` or closing
// bracket at depth 0, or the end of the line.
func expr(t []source.Token, i int) []source.Token {
	depth := 0
	for j := i; j < len(t); j++ {
		switch {
		case t[j].Is("(") || t[j].Is("[") || t[j].Is("{"):
			depth++
		case t[j].Is(")") || t[j].Is("]") || t[j].Is("}"):
			if depth == 0 {
				return t[i:j]
			}
			depth--
		case depth == 0 && t[j].Is(","):
			return t[i:j]
		case depth == 0 && j > i && t[j].Line != t[i].Line && !t[j].Is(".") && !t[j-1].Is("."):
			return t[i:j]
		}
	}
	return t[i:]
}

// args splits the argument list of the call whose "(" is at t[open]. It
// always returns at least one (possibly empty) argument.
func args(t []source.Token, open int) [][]source.Token {
	end := source.Matching(t, open)
	if end < 0 {
		return [][]source.Token{nil}
	}
	var out [][]source.Token
	for i := open + 1; i < end; {
		e := expr(t, i)
		out = append(out, e)
		i += len(e) + 1
	}
	if out == nil {
		out = [][]source.Token{nil}
	}
	return out
}

// namedArg returns the value of `name = value` among args.
func namedArg(a [][]source.Token, name string) []source.Token {
	for _, x := range a {
		if len(x) > 2 && x[0].Is(name) && (x[1].Is("=") || x[1].Is(":")) {
			return x[2:]
		}
	}
	return nil
}

// valueArg drops a parameter label (`horizontal = X`, `top: X`) and SwiftUI
// edge sets (`.horizontal`), which say where padding goes, not how much.
func valueArg(a []source.Token) []source.Token {
	if len(a) > 2 && a[0].Kind == source.Ident && (a[1].Is("=") || a[1].Is(":")) {
		return a[2:]
	}
	if len(a) >= 2 && a[0].Is(".") && isEdgeSet(a[1].Text) && (len(a) == 2 || a[2].Is(",")) {
		return nil
	}
	if len(a) > 0 && a[0].Is("[") { // [.top, .leading]
		return nil
	}
	return a
}

func isEdgeSet(s string) bool {
	switch s {
	case "all", "horizontal", "vertical", "top", "bottom", "leading", "trailing":
		return true
	}
	return false
}

// value is what an expression evaluates to: a token reference, a literal,
// or neither.
type value struct {
	ref     []string // dotted name, without a leading "."
	literal string   // canonical value
}

// eval reads a value expression:
//
//	Spacing.md, MaterialTheme.typography.titleSmall, .titleSmall   reference
//	colorResource(R.color.x), dimensionResource(R.dimen.x)          reference (lower-case helper with one argument)
//	Color("Asset")                                                  reference to an asset colour
//	12.dp, 12, Color(0xFF112233)                                    literal
func eval(e []source.Token) value {
	if len(e) == 0 {
		return value{}
	}
	if len(e) == 3 && e[0].Kind == source.Number && e[1].Is(".") && e[2].Is("dp") {
		if v, ok := canon.ParseNumber(e[0].Text); ok {
			return value{literal: canon.Num(v)}
		}
	}
	if len(e) == 1 && e[0].Kind == source.Number {
		if v, ok := canon.ParseNumber(e[0].Text); ok {
			return value{literal: canon.Num(v)}
		}
	}
	if len(e) >= 3 && e[0].Kind == source.Ident && e[1].Is("(") && source.Matching(e, 1) == len(e)-1 {
		inner := e[2 : len(e)-1]
		switch {
		case e[0].Text == "Color" && len(inner) == 1 && inner[0].Kind == source.Number:
			if hex, ok := canon.ARGBHex(inner[0].Text); ok {
				return value{literal: hex}
			}
		case e[0].Text == "Color" && len(inner) == 1 && inner[0].Kind == source.String:
			return value{ref: []string{inner[0].Text}}
		case strings.ToLower(e[0].Text[:1]) == e[0].Text[:1]:
			return eval(inner)
		}
		return value{}
	}
	var ref []string
	i := 0
	if e[0].Is(".") {
		i = 1
	}
	for ; i < len(e); i += 2 {
		if e[i].Kind != source.Ident {
			return value{}
		}
		ref = append(ref, e[i].Text)
		if i+1 < len(e) && !e[i+1].Is(".") {
			return value{} // a call or an operator: computed
		}
	}
	return value{ref: ref}
}
