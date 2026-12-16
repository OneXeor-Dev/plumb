package figma

import (
	"encoding/json"
	"fmt"
	"github.com/OneXeor-Dev/plumb/internal/canon"
	"sort"
	"strings"
)

// Kind is what an element is on screen.
type Kind string

// Element kinds.
const (
	KindText      Kind = "text"
	KindContainer Kind = "container"
	KindComponent Kind = "component"
	KindImage     Kind = "image"
	KindIcon      Kind = "icon"
)

// Element is one Figma layer plumb reports, with its exact values.
type Element struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Kind  Kind   `json:"kind"`
	Text  string `json:"text,omitempty"` // characters of a text element
	Props []Prop `json:"props"`
}

// Prop is one design property of an element. Value is canonical: lengths
// are numbers in px (= dp = pt at 1x) rounded to 0.01, colours are
// #RRGGBBAA, type is "size/lineHeight/weight".
type Prop struct {
	Prop       string `json:"prop"`
	Value      string `json:"value"`
	FigmaName  string `json:"figma_name,omitempty"`
	VariableID string `json:"variable_id,omitempty"`
	// ComponentKey is the published key of an instance's main component,
	// for a design-system contract that maps components by key.
	ComponentKey string `json:"component_key,omitempty"`
}

// Elements walks every requested node and returns its elements in document
// order. Hidden layers and masks are skipped with their subtrees. A component
// instance is reported as one element: what is inside it is drawn by the
// component, not by the screen.
//
// With expand, instances are walked into as well: a screen built from large
// composite components has its values inside them.
func Elements(resp *NodesResponse, ids []string, expand bool) ([]Element, error) {
	var out []Element
	for _, id := range ids {
		entry, ok := resp.Nodes[id]
		if !ok || entry == nil || entry.Document == nil {
			return nil, fmt.Errorf("figma: node %s not found in the file", id)
		}
		w := walker{entry: entry, expand: expand}
		w.walk(entry.Document, nil, true)
		out = append(out, w.out...)
	}
	return out, nil
}

type walker struct {
	entry  *NodeEntry
	expand bool
	out    []Element
}

func (w *walker) walk(n *Node, parents []string, root bool) {
	if !n.visible() || n.IsMask {
		return
	}
	path := append(append([]string{}, parents...), n.Name)
	if !root {
		if el, ok := w.element(n, path); ok {
			w.out = append(w.out, el)
			if el.Kind == KindIcon {
				return // an icon is one picture, its shapes are not elements
			}
		}
	}
	if n.Type == "INSTANCE" && !root && !w.expand {
		return
	}
	for _, c := range n.Children {
		w.walk(c, path, false)
	}
}

func (w *walker) element(n *Node, path []string) (Element, bool) {
	el := Element{ID: n.ID, Path: strings.Join(path, "/"), Props: []Prop{}}
	switch {
	case n.Type == "TEXT":
		if name, ok := glyph(n); ok {
			el.Kind = KindIcon
			if name != "" {
				el.Props = append(el.Props, Prop{Prop: "icon", Value: name})
			}
			break
		}
		el.Kind = KindText
		el.Text = n.Characters
		el.Props = append(el.Props, w.textProps(n)...)
	case n.Type == "INSTANCE" && vectorOnly(n):
		el.Kind = KindIcon
		el.Props = append(el.Props, Prop{Prop: "icon", Value: w.componentProp(n).Value})
	case n.Type == "INSTANCE":
		el.Kind = KindComponent
		el.Props = append(el.Props, w.componentProp(n))
		el.Props = append(el.Props, w.boxProps(n)...)
	case isVector(n.Type) || ((n.Type == "FRAME" || n.Type == "GROUP") && (n.LayoutMode == "" || n.LayoutMode == "NONE") && vectorOnly(n)):
		// A drawing that is not a component instance has no identity: its
		// layer name is not an icon name.
		el.Kind = KindIcon
	case hasImageFill(n):
		el.Kind = KindImage
	default:
		props := w.boxProps(n)
		if len(props) == 0 {
			return Element{}, false
		}
		el.Kind = KindContainer
		el.Props = props
	}
	return el, true
}

func (w *walker) textProps(n *Node) []Prop {
	var props []Prop
	if s := n.Style; s != nil && s.FontSize != nil && s.LineHeightPx != nil && s.FontWeight != nil {
		props = append(props, Prop{
			Prop:       "type",
			Value:      canon.Num(*s.FontSize) + "/" + canon.Num(*s.LineHeightPx) + "/" + canon.Num(*s.FontWeight),
			FigmaName:  w.styleName(n, "text"),
			VariableID: firstVariable(n, "fontSize", "fontWeight", "lineHeight"),
		})
	}
	if c, ok := firstSolid(n.Fills); ok {
		props = append(props, Prop{Prop: "fill", Value: c, FigmaName: w.styleName(n, "fill"), VariableID: paintVariable(n, "fills")})
	}
	return props
}

func (w *walker) boxProps(n *Node) []Prop {
	var props []Prop
	if n.LayoutMode != "" && n.LayoutMode != "NONE" {
		// Figma omits a padding key whose value is 0 on auto-layout frames.
		for _, side := range []struct {
			name string
			v    *float64
			vb   string
		}{
			{"padding_top", n.PaddingTop, "paddingTop"},
			{"padding_right", n.PaddingRight, "paddingRight"},
			{"padding_bottom", n.PaddingBottom, "paddingBottom"},
			{"padding_left", n.PaddingLeft, "paddingLeft"},
		} {
			if side.v != nil && *side.v != 0 {
				props = append(props, Prop{Prop: side.name, Value: canon.Num(*side.v), VariableID: firstVariable(n, side.vb)})
			}
		}
		if n.ItemSpacing != nil && *n.ItemSpacing != 0 {
			props = append(props, Prop{Prop: "gap", Value: canon.Num(*n.ItemSpacing), VariableID: firstVariable(n, "itemSpacing")})
		}
	}
	if r, ok := radius(n); ok {
		props = append(props, Prop{Prop: "radius", Value: r, VariableID: firstVariable(n, "topLeftRadius", "cornerRadius")})
	}
	if c, ok := firstSolid(n.Fills); ok {
		props = append(props, Prop{Prop: "fill", Value: c, FigmaName: w.styleName(n, "fill"), VariableID: paintVariable(n, "fills")})
	}
	if c, ok := firstSolid(n.Strokes); ok && n.StrokeWeight != nil && *n.StrokeWeight > 0 {
		props = append(props, Prop{Prop: "stroke", Value: c, FigmaName: w.styleName(n, "stroke"), VariableID: paintVariable(n, "strokes")})
	}
	return props
}

func (w *walker) componentProp(n *Node) Prop {
	comp := w.entry.Components[n.ComponentID]
	name := comp.Name
	if set, ok := w.entry.ComponentSets[comp.ComponentSetID]; ok && set.Name != "" {
		// Variant components are named by their properties ("Size=M");
		// the set carries the component's name.
		name = set.Name
	}
	if name == "" {
		name = n.Name
	}
	return Prop{Prop: "component", Value: name, ComponentKey: comp.Key}
}

func (w *walker) styleName(n *Node, kind string) string {
	if id, ok := n.Styles[kind]; ok {
		return w.entry.Styles[id].Name
	}
	return ""
}

// radius returns the corner radius: one number when all corners agree,
// otherwise "tl tr br bl".
func radius(n *Node) (string, bool) {
	if len(n.RectangleCornerRadii) == 4 {
		r := n.RectangleCornerRadii
		if r[0] == r[1] && r[1] == r[2] && r[2] == r[3] {
			if r[0] == 0 {
				return "", false
			}
			return canon.Num(r[0]), true
		}
		return canon.Num(r[0]) + " " + canon.Num(r[1]) + " " + canon.Num(r[2]) + " " + canon.Num(r[3]), true
	}
	if n.CornerRadius != nil && *n.CornerRadius != 0 {
		return canon.Num(*n.CornerRadius), true
	}
	return "", false
}

func isVector(t string) bool { return t == "VECTOR" || t == "BOOLEAN_OPERATION" }

// vectorOnly reports a node whose visible subtree is drawn by shapes only,
// with at least one vector: no text, no nested instance, no image. That is
// what an icon is, whatever its size or name.
func vectorOnly(n *Node) bool {
	vectors := 0
	var ok func(n *Node, root bool) bool
	ok = func(n *Node, root bool) bool {
		if !n.visible() {
			return true
		}
		if hasImageFill(n) {
			return false
		}
		switch n.Type {
		case "VECTOR", "BOOLEAN_OPERATION":
			vectors++
			return true
		case "ELLIPSE", "LINE", "STAR", "REGULAR_POLYGON", "RECTANGLE":
			return true
		case "FRAME", "GROUP", "COMPONENT":
		case "INSTANCE":
			if !root {
				return false
			}
		default:
			return false
		}
		for _, c := range n.Children {
			if !ok(c, false) {
				return false
			}
		}
		return true
	}
	return ok(n, true) && vectors > 0
}

// glyph reports a text node that draws an icon: characters that are all
// private-use code points (identity unknown), or one lower-case ligature
// name set in an icon font (a family named with "icons" or "symbols", as
// the platform icon fonts are), whose name is the identity.
func glyph(n *Node) (string, bool) {
	chars := n.Characters
	if chars == "" {
		return "", false
	}
	private := true
	for _, r := range chars {
		if !(r >= 0xE000 && r <= 0xF8FF) && !(r >= 0xF0000 && r <= 0x10FFFD) {
			private = false
		}
	}
	if private {
		return "", true
	}
	family := ""
	if n.Style != nil {
		family = strings.ToLower(n.Style.FontFamily)
	}
	if !strings.Contains(family, "icons") && !strings.Contains(family, "symbols") {
		return "", false
	}
	for _, r := range chars {
		if !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r != '_' {
			return "", false
		}
	}
	return chars, true
}

func hasImageFill(n *Node) bool {
	for _, p := range n.Fills {
		if p.visible() && p.Type == "IMAGE" {
			return true
		}
	}
	return false
}

// firstSolid returns the top-most visible solid paint as #RRGGBBAA, with the
// paint opacity multiplied into alpha. Figma lists paints bottom to top.
func firstSolid(paints []Paint) (string, bool) {
	for i := len(paints) - 1; i >= 0; i-- {
		p := paints[i]
		if !p.visible() || p.Type != "SOLID" || p.Color == nil {
			continue
		}
		a := p.Color.A
		if p.Opacity != nil {
			a *= *p.Opacity
		}
		return canon.RGBA(p.Color.R, p.Color.G, p.Color.B, a), true
	}
	return "", false
}

type variableAlias struct {
	ID string `json:"id"`
}

// firstVariable returns the variable id bound to the first listed property
// that has one.
func firstVariable(n *Node, props ...string) string {
	for _, p := range props {
		raw, ok := n.BoundVariables[p]
		if !ok {
			continue
		}
		var one variableAlias
		if json.Unmarshal(raw, &one) == nil && one.ID != "" {
			return one.ID
		}
		var many []variableAlias
		if json.Unmarshal(raw, &many) == nil && len(many) > 0 {
			return many[0].ID
		}
	}
	return ""
}

// paintVariable returns the variable bound to the top-most paint of fills or
// strokes (Figma lists one alias per paint, bottom to top).
func paintVariable(n *Node, prop string) string {
	raw, ok := n.BoundVariables[prop]
	if !ok {
		return ""
	}
	var many []variableAlias
	if json.Unmarshal(raw, &many) != nil {
		return ""
	}
	for i := len(many) - 1; i >= 0; i-- {
		if many[i].ID != "" {
			return many[i].ID
		}
	}
	return ""
}

// SortedIDs returns the node ids of a response in a stable order.
func SortedIDs(resp *NodesResponse) []string {
	ids := make([]string, 0, len(resp.Nodes))
	for id := range resp.Nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
