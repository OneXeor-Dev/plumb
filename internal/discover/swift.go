package discover

import (
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/canon"
	"github.com/OneXeor-Dev/plumb/internal/source"
)

// swiftWeights maps SwiftUI Font.Weight cases to numeric weights.
var swiftWeights = map[string]float64{
	"ultraLight": 100, "thin": 200, "light": 300, "regular": 400, "medium": 500,
	"semibold": 600, "bold": 700, "heavy": 800, "black": 900,
}

// swift finds `static let|var NAME [: T] = EXPR` (and top-level `let`) in
// type bodies and extensions:
//
//	static let titleSmall = Font.system(size: 16, weight: .semibold)   type (no line height in SwiftUI)
//	static let display = Font.custom("Family", size: 32)               type (weight unknown)
//	static let brand = Color(red: 0.1, green: 0.2, blue: 0.3)          colour
//	static let surface = Color("Surface")                              alias to an asset-catalog colour
//	static let md: CGFloat = 12                                        spacing / radius / dimension
//	static let edge = md                                               alias
func (c *collector) swift(file, src string) {
	toks := source.Lex(src)
	var stack []scope
	pending := ""
	pendingType := false
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t.Kind == source.Ident && (t.Text == "struct" || t.Text == "enum" || t.Text == "class" || t.Text == "extension"):
			if i+1 < len(toks) && toks[i+1].Kind == source.Ident {
				pending, pendingType = toks[i+1].Text, true
				if t.Text == "struct" && inTypeBodies(stack) && (c.role || !privateBefore(toks, i)) && conformsToView(toks, c.afterGenerics(toks, i+2)) {
					c.add(Token{Platform: IOS, Category: Component, Name: pending, Qualified: pending, File: file, Line: t.Line})
				}
			}
		case t.Is("func") || t.Is("init"):
			pending, pendingType = "", false
		case t.Is("{"):
			stack = append(stack, scope{name: pending, typ: pendingType})
			pending, pendingType = "", false
		case t.Is("}"):
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case (t.Is("let") || t.Is("var")) && inTypeBodies(stack) && (len(stack) == 0 || i > 0 && toks[i-1].Is("static")) && (c.role || !privateBefore(toks, i)):
			i = c.swiftDecl(file, toks, i, names(stack))
		}
	}
}

// afterGenerics skips a generic parameter clause (`<Label: View>`) at
// toks[j] in a role file, where the contract says the views are.
func (c *collector) afterGenerics(toks []source.Token, j int) int {
	if !c.role || j >= len(toks) || !toks[j].Is("<") {
		return j
	}
	depth := 0
	for k := j; k < len(toks); k++ {
		switch {
		case toks[k].Is("<"):
			depth++
		case toks[k].Is(">"):
			depth--
			if depth == 0 {
				return k + 1
			}
		}
	}
	return j
}

// conformsToView reports `: ... View ... {` after a struct name: a SwiftUI
// view. Preview providers conform to PreviewProvider, not View.
func conformsToView(toks []source.Token, j int) bool {
	if j >= len(toks) || !toks[j].Is(":") {
		return false
	}
	for k := j + 1; k < len(toks) && !toks[k].Is("{"); k++ {
		if toks[k].Is("View") {
			return true
		}
	}
	return false
}

func (c *collector) swiftDecl(file string, toks []source.Token, i int, scopes []string) int {
	if i+1 >= len(toks) || toks[i+1].Kind != source.Ident {
		return i
	}
	name := toks[i+1].Text
	line := toks[i].Line
	j := i + 2
	typ := ""
	if j < len(toks) && toks[j].Is(":") && j+1 < len(toks) {
		typ = toks[j+1].Text
		j += 2
	}
	if j >= len(toks) || !toks[j].Is("=") || j+1 >= len(toks) {
		return i // computed property or no initial value
	}
	qualified := strings.Join(append(append([]string{}, scopes...), name), ".")
	add := func(cat Category, value string) {
		c.add(Token{Platform: IOS, Category: cat, Name: name, Qualified: qualified, Value: value, File: file, Line: line})
	}
	k := j + 1
	t := toks[k]

	// Number literal: a length when declared CGFloat or named like one.
	if t.Kind == source.Number {
		v, ok := canon.ParseNumber(t.Text)
		cat := lengthCategory(name, scopes, file)
		if ok && (typ == "CGFloat" || cat != Dimension) {
			add(cat, canon.Num(v))
		}
		return k
	}

	// Font.system(...) / .system(...) / Font.custom(...)
	callee, open := swiftCallee(toks, k)
	if open > 0 {
		close := source.Matching(toks, open)
		if close < 0 {
			return k
		}
		args := toks[open+1 : close]
		switch callee {
		case "system", "Font.system":
			if v, ok := swiftFont(args); ok {
				add(Type, v)
			} else {
				c.skip(Unresolved{Platform: IOS, Category: Type, Name: name, File: file, Line: line, Reason: "font has no literal size"})
			}
		case "custom", "Font.custom":
			if v, ok := swiftFont(args); ok {
				add(Type, v)
			} else {
				c.skip(Unresolved{Platform: IOS, Category: Type, Name: name, File: file, Line: line, Reason: "font has no literal size"})
			}
		case "Color", "UIColor":
			if len(args) == 1 && args[0].Kind == source.String {
				c.add(Token{Platform: IOS, Category: Colour, Name: name, Qualified: qualified, File: file, Line: line, alias: args[0].Text})
			} else if hex, ok := swiftRGB(args); ok {
				add(Colour, hex)
			} else {
				c.skip(Unresolved{Platform: IOS, Category: Colour, Name: name, File: file, Line: line, Reason: "colour is not literal red/green/blue"})
			}
		default:
			c.swiftHexArgs(file, args, qualified)
		}
		return close
	}

	// Alias: a bare lower-case name ending the line.
	if t.Kind == source.Ident && k+1 < len(toks) && toks[k+1].Line != line && strings.ToLower(t.Text[:1]) == t.Text[:1] {
		c.add(Token{Platform: IOS, Name: name, Qualified: qualified, File: file, Line: line, alias: t.Text,
			Category: lengthCategory(name, scopes, file)})
	}
	return k
}

// swiftCallee reads `Font.system(`, `.system(`, `Color(` at toks[k] and
// returns the callee text and the index of "(".
func swiftCallee(toks []source.Token, k int) (string, int) {
	var parts []string
	i := k
	if toks[i].Is(".") {
		i++
	}
	for i < len(toks) && toks[i].Kind == source.Ident {
		parts = append(parts, toks[i].Text)
		if i+1 < len(toks) && toks[i+1].Is(".") {
			i += 2
			continue
		}
		i++
		break
	}
	if len(parts) == 0 || i >= len(toks) || !toks[i].Is("(") {
		return "", -1
	}
	return strings.Join(parts, "."), i
}

// swiftHexArgs reads a palette built by an initializer, one colour per
// labelled 0xAARRGGBB argument of the call itself (as Compose Color(0x...)):
//
//	static let moneyman = BrandColorScheme(primary: 0xFF8F_DB15, warningContainer: 0xFFFF_E5CF)
func (c *collector) swiftHexArgs(file string, args []source.Token, qualified string) {
	depth := 0
	for i := 0; i+2 < len(args); i++ {
		switch {
		case args[i].Is("(") || args[i].Is("[") || args[i].Is("{"):
			depth++
		case args[i].Is(")") || args[i].Is("]") || args[i].Is("}"):
			depth--
		}
		if depth != 0 || args[i].Kind != source.Ident || !args[i+1].Is(":") || args[i+2].Kind != source.Number || (i > 0 && !args[i-1].Is(",")) {
			continue
		}
		lit := args[i+2].Text
		if !strings.HasPrefix(strings.ToLower(lit), "0x") || len(lit) != 10 || i+3 < len(args) && !args[i+3].Is(",") {
			continue
		}
		if hex, ok := canon.ARGBHex(lit); ok {
			c.add(Token{Platform: IOS, Category: Colour, Name: args[i].Text, Qualified: qualified + "." + args[i].Text, Value: hex, File: file, Line: args[i].Line})
		}
	}
}

// swiftFont reads size: N and weight: .w from Font.system/.custom args.
func swiftFont(args []source.Token) (string, bool) {
	var size, weight *float64
	for i := 0; i+2 < len(args); i++ {
		if !args[i+1].Is(":") {
			continue
		}
		switch args[i].Text {
		case "size":
			if args[i+2].Kind == source.Number {
				if v, ok := canon.ParseNumber(args[i+2].Text); ok {
					size = &v
				}
			}
		case "weight":
			if i+3 < len(args) && args[i+2].Is(".") {
				if w, ok := swiftWeights[args[i+3].Text]; ok {
					weight = &w
				}
			}
		}
	}
	if size == nil {
		return "", false
	}
	return canon.Type(size, nil, weight), true
}

// swiftRGB reads Color(red:green:blue:[opacity:]) with 0..1 literals,
// optionally preceded by a colour space argument.
func swiftRGB(args []source.Token) (string, bool) {
	vals := map[string]float64{"opacity": 1}
	for i := 0; i+2 < len(args); i++ {
		if args[i+1].Is(":") && args[i+2].Kind == source.Number {
			if v, ok := canon.ParseNumber(args[i+2].Text); ok {
				vals[args[i].Text] = v
			}
		}
	}
	r, okR := vals["red"]
	g, okG := vals["green"]
	b, okB := vals["blue"]
	if !okR || !okG || !okB || r > 1 || g > 1 || b > 1 {
		return "", false
	}
	return canon.RGBA(r, g, b, vals["opacity"]), true
}
