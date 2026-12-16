package discover

import (
	"strings"
	"unicode"

	"github.com/OneXeor-Dev/plumb/internal/canon"
	"github.com/OneXeor-Dev/plumb/internal/source"
)

// composeWeights maps Compose FontWeight constants to numeric weights.
var composeWeights = map[string]float64{
	"Thin": 100, "ExtraLight": 200, "Light": 300, "Normal": 400, "Medium": 500,
	"SemiBold": 600, "Bold": 700, "ExtraBold": 800, "Black": 900,
	"W100": 100, "W200": 200, "W300": 300, "W400": 400, "W500": 500,
	"W600": 600, "W700": 700, "W800": 800, "W900": 900,
}

type scope struct {
	name string
	typ  bool // a type body (object/class/...), not a function or lambda
}

// kotlin finds declarations at top level or in type bodies:
//
//	val md = 12.dp                         spacing / radius / dimension
//	val shape = RoundedCornerShape(8.dp)   radius
//	val brand = Color(0xFF1A2B3C)          colour
//	val title = TextStyle(fontSize = 16.sp, lineHeight = 24.sp, fontWeight = FontWeight.SemiBold)
//	val t = Typography(titleSmall = TextStyle(...))      one token per named argument
//	val c = lightColorScheme(primary = brand)            same, colours (dark mode from the callee name)
//	val edge = md                          alias
//
// Locals inside functions are not design-system tokens and are ignored.
func (c *collector) kotlin(file, src string) {
	toks := source.Lex(src)
	var stack []scope
	pending := ""
	pendingType := false
	var annotations []string
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t.Is("@") && i+1 < len(toks) && toks[i+1].Kind == source.Ident:
			annotations = append(annotations, toks[i+1].Text)
			i++
			if i+1 < len(toks) && toks[i+1].Is("(") && toks[i+1].Line == toks[i].Line {
				if end := source.Matching(toks, i+1); end > 0 {
					i = end
				}
			}
			continue
		case t.Kind == source.Ident && (t.Text == "object" || t.Text == "class" || t.Text == "interface"):
			annotations = nil
			if i+1 < len(toks) && toks[i+1].Kind == source.Ident {
				pending, pendingType = toks[i+1].Text, true
			} else if t.Text == "object" { // companion object
				pending, pendingType = "", true
			}
		case t.Is("fun"):
			pending, pendingType = "", false
			if inTypeBodies(stack) && (c.role || !privateBefore(toks, i)) {
				c.kotlinFactory(file, toks, i, names(stack))
				c.composable(file, toks, i, annotations)
			}
			annotations = nil
		case t.Is("{"):
			annotations = nil
			stack = append(stack, scope{name: pending, typ: pendingType})
			pending, pendingType = "", false
		case t.Is("}"):
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case (t.Is("val") || t.Is("var")) && inTypeBodies(stack) && (c.role || !privateBefore(toks, i)):
			annotations = nil
			i = c.kotlinDecl(file, toks, i, names(stack))
		}
	}
}

// composable records `@Composable fun Name(` (or `fun Receiver.Name(`) as
// a component when the name starts upper-case, as composables that draw UI
// are named. Previews (an annotation whose name starts with "Preview") are
// samples, not components.
func (c *collector) composable(file string, toks []source.Token, i int, annotations []string) {
	composable := false
	for _, a := range annotations {
		if strings.HasPrefix(a, "Preview") {
			return
		}
		if a == "Composable" {
			composable = true
		}
	}
	if !composable {
		return
	}
	j := i + 1
	if j < len(toks) && toks[j].Is("<") {
		for j < len(toks) && !toks[j].Is(">") {
			j++
		}
		j++
	}
	for j+2 < len(toks) && toks[j].Kind == source.Ident && toks[j+1].Is(".") {
		j += 2 // extension receiver
	}
	if j+1 >= len(toks) || toks[j].Kind != source.Ident || !toks[j+1].Is("(") {
		return
	}
	name := toks[j].Text
	if r := []rune(name); !unicode.IsUpper(r[0]) {
		return
	}
	c.add(Token{Platform: Android, Category: Component, Name: name, Qualified: name, File: file, Line: toks[j].Line})
}

// privateBefore reports a `private` modifier among the tokens on the same
// line before toks[i]. A private declaration cannot be shared, so it is not
// part of a design system.
func privateBefore(toks []source.Token, i int) bool {
	for j := i - 1; j >= 0 && toks[j].Line == toks[i].Line; j-- {
		if toks[j].Is("private") || toks[j].Is("fileprivate") {
			return true
		}
	}
	return false
}

// kotlinFactory handles a theme factory function, common in Compose because
// fonts need a composable context:
//
//	fun AppTypography(): Typography { return Typography(titleSmall = TextStyle(...)) }
//	fun AppColors() = lightColorScheme(primary = Ink)
//
// The returned call's named arguments become tokens qualified by the
// function name.
func (c *collector) kotlinFactory(file string, toks []source.Token, i int, scopes []string) {
	if i+2 >= len(toks) || toks[i+1].Kind != source.Ident || !toks[i+2].Is("(") {
		return
	}
	name := toks[i+1].Text
	params := source.Matching(toks, i+2)
	if params < 0 {
		return
	}
	j := params + 1
	for j < len(toks) && !toks[j].Is("{") && !toks[j].Is("=") && toks[j].Line == toks[params].Line {
		j++ // return type
	}
	if j >= len(toks) {
		return
	}
	call := -1
	switch {
	case toks[j].Is("="):
		call = j + 1
	case toks[j].Is("{"):
		end := source.Matching(toks, j)
		depth := 0
		for k := j + 1; k < end; k++ {
			switch {
			case toks[k].Is("{") || toks[k].Is("("):
				depth++
			case toks[k].Is("}") || toks[k].Is(")"):
				depth--
			case depth == 0 && toks[k].Is("return"):
				call = k + 1
			}
		}
	}
	qualified := strings.Join(append(append([]string{}, scopes...), name), ".")
	if c.role && call >= 0 && call < len(toks) {
		if base, open, ok := copyChain(toks, call); ok {
			if close := source.Matching(toks, open); close > 0 {
				c.copiedArgs(file, toks[open+1:close], base, qualified, scopes)
			}
			return
		}
	}
	if call < 0 || call+1 >= len(toks) || toks[call].Kind != source.Ident || !toks[call+1].Is("(") {
		return
	}
	close := source.Matching(toks, call+1)
	if close < 0 {
		return
	}
	c.namedArgs(file, toks[call+2:close], toks[call].Text, qualified, scopes)
}

func inTypeBodies(stack []scope) bool {
	for _, s := range stack {
		if !s.typ {
			return false
		}
	}
	return true
}

func names(stack []scope) []string {
	var out []string
	for _, s := range stack {
		if s.name != "" {
			out = append(out, s.name)
		}
	}
	return out
}

// kotlinDecl handles `val NAME [: Type] = EXPR` starting at toks[i] and
// returns the index to continue from.
func (c *collector) kotlinDecl(file string, toks []source.Token, i int, scopes []string) int {
	if i+1 >= len(toks) || toks[i+1].Kind != source.Ident {
		return i
	}
	name := toks[i+1].Text
	j := i + 2
	if c.role {
		// An extension property (`val Typography.labelBold: TextStyle
		// get() = labelLarge.copy(...)`) is named by its last part, and its
		// getter is its value.
		for j+1 < len(toks) && toks[j].Is(".") && toks[j+1].Kind == source.Ident {
			name = toks[j+1].Text
			j += 2
		}
		k := j
		for k < len(toks) && !toks[k].Is("=") && !toks[k].Is("get") && toks[k].Line == toks[i].Line {
			k++
		}
		if k+3 < len(toks) && toks[k].Is("get") && toks[k+1].Is("(") && toks[k+2].Is(")") && toks[k+3].Is("=") {
			j = k + 3
		}
	}
	for j < len(toks) && !toks[j].Is("=") && toks[j].Line == toks[i].Line {
		j++ // skip a type annotation
	}
	if j >= len(toks) || !toks[j].Is("=") || j+1 >= len(toks) {
		return i
	}
	qualified := strings.Join(append(append([]string{}, scopes...), name), ".")
	end := c.kotlinExpr(file, toks, j+1, name, qualified, scopes, toks[i].Line)
	return max(end, i)
}

// kotlinExpr evaluates the expression at toks[k] for the declaration name.
// It returns the index of the last token it consumed.
func (c *collector) kotlinExpr(file string, toks []source.Token, k int, name, qualified string, scopes []string, line int) int {
	add := func(cat Category, value string) {
		c.add(Token{Platform: Android, Category: cat, Name: name, Qualified: qualified, Value: value, File: file, Line: line})
	}
	t := toks[k]
	// 12.dp
	if v, ok := dpLiteral(toks, k); ok {
		add(lengthCategory(name, scopes, file), canon.Num(v))
		return k + 2
	}
	// In a role file a bare number (`val gap = 12f`) is a length too: the
	// contract says what the file holds.
	if c.role && t.Kind == source.Number && (k+1 >= len(toks) || toks[k+1].Line != line || toks[k+1].Is(",") || toks[k+1].Is(")")) {
		if v, ok := canon.ParseNumber(t.Text); ok {
			add(lengthCategory(name, scopes, file), canon.Num(v))
		}
		return k
	}
	if t.Kind != source.Ident {
		return k
	}
	if c.role {
		if base, open, ok := copyChain(toks, k); ok {
			close := source.Matching(toks, open)
			if close < 0 {
				return k
			}
			args := toks[open+1 : close]
			if parts, ok := textStyleCopy(args); ok {
				segs := strings.Split(base, ".")
				c.add(Token{Platform: Android, Category: Type, Name: name, Qualified: qualified, File: file, Line: line,
					alias: segs[len(segs)-1], overlay: &parts})
			} else {
				c.copiedArgs(file, args, base, qualified, scopes)
			}
			return close
		}
	}
	// Call: Ident ( args )
	if k+1 < len(toks) && toks[k+1].Is("(") {
		close := source.Matching(toks, k+1)
		if close < 0 {
			return k
		}
		args := toks[k+2 : close]
		switch t.Text {
		case "Color":
			if len(args) == 1 && args[0].Kind == source.Number {
				if hex, ok := canon.ARGBHex(args[0].Text); ok {
					add(Colour, hex)
					return close
				}
			}
			c.skip(Unresolved{Platform: Android, Category: Colour, Name: name, File: file, Line: line, Reason: "colour is not a 0xAARRGGBB literal"})
		case "TextStyle":
			if v, ok := textStyle(args); ok {
				add(Type, v)
			} else {
				c.skip(Unresolved{Platform: Android, Category: Type, Name: name, File: file, Line: line, Reason: "text style has no literal fontSize"})
			}
		case "RoundedCornerShape":
			if v, ok := dpLiteral(args, 0); ok && len(args) == 3 {
				add(Radius, canon.Num(v))
			} else {
				c.skip(Unresolved{Platform: Android, Category: Radius, Name: name, File: file, Line: line, Reason: "shape is not one literal dp radius"})
			}
		default:
			c.namedArgs(file, args, t.Text, qualified, scopes)
		}
		return close
	}
	// Alias: a bare (possibly qualified) name on the same line.
	end := k
	ref := t.Text
	for end+2 < len(toks) && toks[end+1].Is(".") && toks[end+2].Kind == source.Ident && toks[end+2].Line == line {
		ref = ref + "." + toks[end+2].Text
		end += 2
	}
	if end+1 < len(toks) && toks[end+1].Line == line && !toks[end+1].Is("}") && !toks[end+1].Is(",") && !toks[end+1].Is(")") {
		return end // part of a larger expression; not a token
	}
	switch ref {
	case "true", "false", "null":
		return end
	}
	c.add(Token{Platform: Android, Name: name, Qualified: qualified, File: file, Line: line, alias: ref,
		Category: lengthCategory(name, scopes, file)})
	return end
}

// namedArgs turns `Callee(name = <token expr>, ...)` into one token per
// argument whose value is a style, colour, length or alias. Colour schemes
// built by a callee whose name contains "dark" are the dark mode.
func (c *collector) namedArgs(file string, args []source.Token, callee, qualified string, scopes []string) {
	mode := ""
	if strings.Contains(strings.ToLower(callee), "dark") {
		mode = "dark"
	}
	depth := 0
	for i := 0; i+2 < len(args); i++ {
		switch {
		case args[i].Is("(") || args[i].Is("[") || args[i].Is("{"):
			depth++
		case args[i].Is(")") || args[i].Is("]") || args[i].Is("}"):
			depth--
		}
		// Only this call's own arguments, not those of nested calls.
		if depth != 0 || args[i].Kind != source.Ident || !args[i+1].Is("=") || (i > 0 && !args[i-1].Is(",")) {
			continue
		}
		name := args[i].Text
		before := len(c.tokens)
		c.kotlinExpr(file, args, i+2, name, qualified+"."+name, append(append([]string{}, scopes...), callee), args[i].Line)
		for t := before; t < len(c.tokens); t++ {
			if c.tokens[t].Category == Colour || c.tokens[t].alias != "" {
				c.tokens[t].Mode = mode
			}
		}
	}
}

// copiedArgs reads the arguments of a theme copy (`base.copy(name = ...)`):
// the roles it names override the same roles of the base theme.
func (c *collector) copiedArgs(file string, args []source.Token, base, qualified string, scopes []string) {
	before := len(c.tokens)
	c.namedArgs(file, args, base, qualified, scopes)
	for t := before; t < len(c.tokens); t++ {
		c.tokens[t].copied = true
	}
}

// dpLiteral reads `N.dp` at toks[k].
func dpLiteral(toks []source.Token, k int) (float64, bool) {
	if k+2 >= len(toks) || toks[k].Kind != source.Number || !toks[k+1].Is(".") || !toks[k+2].Is("dp") {
		return 0, false
	}
	return canon.ParseNumber(toks[k].Text)
}

// typeParts are the parts of a text style plumb compares; nil when unset.
type typeParts struct {
	size, lineHeight, weight *float64
}

// apply overlays the set parts on a canonical type value ("16/24/400").
func (p typeParts) apply(value string) string {
	parts := strings.Split(value, "/")
	if len(parts) != 3 {
		return value
	}
	for i, v := range []*float64{p.size, p.lineHeight, p.weight} {
		if v != nil {
			parts[i] = canon.Num(*v)
		}
	}
	return strings.Join(parts, "/")
}

// copyChain reads `a.b().c.copy(` at toks[k]: a chain of names and empty
// calls ending in `.copy(`. It returns the chain before copy ("a.b.c") and
// the index of the "(" opening copy's arguments.
func copyChain(toks []source.Token, k int) (string, int, bool) {
	var parts []string
	i := k
	for i < len(toks) && toks[i].Kind == source.Ident {
		if toks[i].Is("copy") && len(parts) > 0 && i+1 < len(toks) && toks[i+1].Is("(") {
			return strings.Join(parts, "."), i + 1, true
		}
		parts = append(parts, toks[i].Text)
		i++
		if i+1 < len(toks) && toks[i].Is("(") && toks[i+1].Is(")") {
			i += 2
		}
		if i >= len(toks) || !toks[i].Is(".") {
			return "", 0, false
		}
		i++
	}
	return "", 0, false
}

// textStyleCopy reads the arguments of `style.copy(...)`: ok when they are
// text-style arguments; parts holds the literal size, line height and weight.
func textStyleCopy(args []source.Token) (typeParts, bool) {
	styleArg := false
	for i := 0; i+1 < len(args); i++ {
		if args[i+1].Is("=") && (i == 0 || args[i-1].Is(",")) {
			switch args[i].Text {
			case "fontSize", "lineHeight", "fontWeight", "letterSpacing", "fontFamily", "fontStyle", "textDecoration":
				styleArg = true
			}
		}
	}
	size, lh, weight := styleArgs(args)
	return typeParts{size: size, lineHeight: lh, weight: weight}, styleArg
}

// textStyle reads fontSize, lineHeight and fontWeight from TextStyle args.
func textStyle(args []source.Token) (string, bool) {
	size, lh, weight := styleArgs(args)
	if size == nil {
		return "", false
	}
	return canon.Type(size, lh, weight), true
}

// styleArgs reads literal fontSize, lineHeight and fontWeight arguments.
func styleArgs(args []source.Token) (size, lh, weight *float64) {
	for i := 0; i+2 < len(args); i++ {
		if !args[i+1].Is("=") {
			continue
		}
		switch args[i].Text {
		case "fontSize", "lineHeight":
			if i+4 < len(args) && args[i+2].Kind == source.Number && args[i+3].Is(".") && args[i+4].Is("sp") {
				if v, ok := canon.ParseNumber(args[i+2].Text); ok {
					if args[i].Text == "fontSize" {
						size = &v
					} else {
						lh = &v
					}
				}
			}
		case "fontWeight":
			if w, ok := composeWeight(args[i+2:]); ok {
				weight = &w
			}
		}
	}
	return size, lh, weight
}

// composeWeight reads FontWeight.Bold, FontWeight.W600 or FontWeight(600).
func composeWeight(toks []source.Token) (float64, bool) {
	if len(toks) >= 3 && toks[0].Is("FontWeight") && toks[1].Is(".") {
		w, ok := composeWeights[toks[2].Text]
		return w, ok
	}
	if len(toks) >= 4 && toks[0].Is("FontWeight") && toks[1].Is("(") && toks[2].Kind == source.Number {
		return canon.ParseNumber(toks[2].Text)
	}
	return 0, false
}
