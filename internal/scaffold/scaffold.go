// Package scaffold prints a theme file built from the named Figma styles of
// a frame, for a codebase that has no design system yet. It only prints;
// it never writes into a repository.
package scaffold

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/figma"
	"github.com/OneXeor-Dev/plumb/internal/match"
)

// Platforms scaffold can print for.
const (
	Compose = "compose"
	SwiftUI = "swiftui"
)

type style struct {
	ident, figmaName, value string
}

// Conflict is a code name two Figma styles with different values map to;
// neither is printed.
type Conflict struct {
	Ident  string
	Styles []string
}

// Styles collects the named text and colour styles of elements, keyed by
// the code name they get (words of the Figma name, camelCase). Unnamed
// values are left out: a name is never invented.
func styles(els []figma.Element) (types, colours []style, conflicts []Conflict) {
	byIdent := map[string]map[string]style{} // category+ident -> value -> style
	for _, el := range els {
		for _, p := range el.Props {
			cat := ""
			switch {
			case p.FigmaName == "":
				continue
			case p.Prop == "type":
				cat = "type"
			case p.Prop == "fill" || p.Prop == "stroke":
				cat = "colour"
			default:
				continue
			}
			id := ident(p.FigmaName)
			if id == "" {
				continue
			}
			key := cat + "\x00" + id
			if byIdent[key] == nil {
				byIdent[key] = map[string]style{}
			}
			byIdent[key][p.Value] = style{ident: id, figmaName: p.FigmaName, value: p.Value}
		}
	}
	keys := make([]string, 0, len(byIdent))
	for k := range byIdent {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		cat, id, _ := strings.Cut(k, "\x00")
		vals := byIdent[k]
		if len(vals) > 1 {
			c := Conflict{Ident: id}
			for _, s := range vals {
				c.Styles = append(c.Styles, s.figmaName+" "+s.value)
			}
			sort.Strings(c.Styles)
			conflicts = append(conflicts, c)
			continue
		}
		for _, s := range vals {
			if cat == "type" {
				types = append(types, s)
			} else {
				colours = append(colours, s)
			}
		}
	}
	return types, colours, conflicts
}

// ident turns a Figma style name into a camelCase code name with the same
// words plumb matches on ("Title/S" -> titleSmall), so the scaffolded file
// matches the design by name.
func ident(figmaName string) string {
	var b strings.Builder
	for i, w := range match.Words(figmaName) {
		if i == 0 {
			b.WriteString(w)
		} else {
			b.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
	}
	s := b.String()
	if s != "" && s[0] >= '0' && s[0] <= '9' {
		s = "_" + s
	}
	return s
}

// Write prints the theme file for a platform and returns the conflicts it
// left out.
func Write(w io.Writer, platform string, els []figma.Element) ([]Conflict, error) {
	types, colours, conflicts := styles(els)
	switch platform {
	case Compose:
		compose(w, types, colours)
	case SwiftUI:
		swiftUI(w, types, colours)
	default:
		return nil, fmt.Errorf("unknown platform %q (compose or swiftui)", platform)
	}
	return conflicts, nil
}

func compose(w io.Writer, types, colours []style) {
	fmt.Fprintln(w, "// Theme from Figma styles, printed by plumb scaffold. Review before use.")
	fmt.Fprintln(w, "import androidx.compose.ui.graphics.Color")
	fmt.Fprintln(w, "import androidx.compose.ui.text.TextStyle")
	fmt.Fprintln(w, "import androidx.compose.ui.text.font.FontWeight")
	fmt.Fprintln(w, "import androidx.compose.ui.unit.sp")
	fmt.Fprintln(w, "\nobject FigmaColors {")
	for _, s := range colours {
		fmt.Fprintf(w, "    val %s = Color(0x%s) // %s\n", s.ident, argb(s.value), s.figmaName)
	}
	fmt.Fprintln(w, "}\n\nobject FigmaTypography {")
	for _, s := range types {
		size, lh, weight := typeParts(s.value)
		var args []string
		if size != "" {
			args = append(args, "fontSize = "+size+".sp")
		}
		if lh != "" {
			args = append(args, "lineHeight = "+lh+".sp")
		}
		if weight != "" {
			args = append(args, "fontWeight = FontWeight("+weight+")")
		}
		fmt.Fprintf(w, "    val %s = TextStyle(%s) // %s\n", s.ident, strings.Join(args, ", "), s.figmaName)
	}
	fmt.Fprintln(w, "}")
}

// swiftWeights are the SwiftUI weights for the CSS weights Figma uses.
var swiftWeights = map[string]string{
	"100": "ultraLight", "200": "thin", "300": "light", "400": "regular", "500": "medium",
	"600": "semibold", "700": "bold", "800": "heavy", "900": "black",
}

func swiftUI(w io.Writer, types, colours []style) {
	fmt.Fprintln(w, "// Theme from Figma styles, printed by plumb scaffold. Review before use.")
	fmt.Fprintln(w, "import SwiftUI")
	fmt.Fprintln(w, "\nextension Color {")
	for _, s := range colours {
		r, g, b, a := channels(s.value)
		fmt.Fprintf(w, "    static let %s = Color(red: %s, green: %s, blue: %s, opacity: %s) // %s\n", s.ident, r, g, b, a, s.figmaName)
	}
	fmt.Fprintln(w, "}\n\nextension Font {")
	for _, s := range types {
		size, lh, weight := typeParts(s.value)
		if size == "" {
			continue
		}
		args := "size: " + size
		note := s.figmaName
		if sw, ok := swiftWeights[weight]; ok {
			args += ", weight: ." + sw
		} else if weight != "" {
			note += ", weight " + weight + " has no SwiftUI case"
		}
		if lh != "" {
			note += ", line height " + lh // SwiftUI fonts carry no line height
		}
		fmt.Fprintf(w, "    static let %s = Font.system(%s) // %s\n", s.ident, args, note)
	}
	fmt.Fprintln(w, "}")
}

// typeParts splits "size/lineHeight/weight"; "-" parts are empty.
func typeParts(v string) (string, string, string) {
	p := strings.Split(v, "/")
	for len(p) < 3 {
		p = append(p, "-")
	}
	for i := range p {
		if p[i] == "-" {
			p[i] = ""
		}
	}
	return p[0], p[1], p[2]
}

// argb turns #RRGGBBAA into AARRGGBB.
func argb(v string) string {
	h := strings.TrimPrefix(v, "#")
	return h[6:8] + h[0:6]
}

// channels turns #RRGGBBAA into 0..1 components with three decimals.
func channels(v string) (string, string, string, string) {
	h := strings.TrimPrefix(v, "#")
	c := func(i int) string {
		n, _ := strconv.ParseUint(h[i:i+2], 16, 8)
		return strconv.FormatFloat(float64(n)/255, 'f', 3, 64)
	}
	return c(0), c(2), c(4), c(6)
}
