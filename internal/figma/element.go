package figma

import (
	"encoding/json"
	"fmt"
	"math"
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
)

// Element is one Figma layer plumb reports, with its exact values.
type Element struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Kind  Kind   `json:"kind"`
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
}

// Elements walks every requested node and returns its elements in document
// order. Hidden layers and masks are skipped with their subtrees. A component
// instance is reported as one element: what is inside it is drawn by the
// component, not by the screen.
func Elements(resp *NodesResponse, ids []string) ([]Element, error) {
	var out []Element
	for _, id := range ids {
		entry, ok := resp.Nodes[id]
		if !ok || entry == nil || entry.Document == nil {
			return nil, fmt.Errorf("figma: node %s not found in the file", id)
		}
		w := walker{entry: entry}
		w.walk(entry.Document, nil, true)
		out = append(out, w.out...)
	}
	return out, nil
}

type walker struct {
	entry *NodeEntry
	out   []Element
}

func (w *walker) walk(n *Node, parents []string, root bool) {
	if !n.visible() || n.IsMask {
		return
	}
	path := append(append([]string{}, parents...), n.Name)
	if !root {
		if el, ok := w.element(n, path); ok {
			w.out = append(w.out, el)
		}
	}
	if n.Type == "INSTANCE" && !root {
		return
	}
	for _, c := range n.Children {
		w.walk(c, path, false)
	}
}

func (w *walker) element(n *Node, path []string) (Element, bool) {
	el := Element{ID: n.ID, Path: strings.Join(path, "/")}
	switch {
	case n.Type == "TEXT":
		el.Kind = KindText
		el.Props = append(el.Props, w.textProps(n)...)
	case n.Type == "INSTANCE":
		el.Kind = KindComponent
		el.Props = append(el.Props, w.componentProp(n))
		el.Props = append(el.Props, w.boxProps(n)...)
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
			Value:      num(*s.FontSize) + "/" + num(*s.LineHeightPx) + "/" + num(*s.FontWeight),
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
				props = append(props, Prop{Prop: side.name, Value: num(*side.v), VariableID: firstVariable(n, side.vb)})
			}
		}
		if n.ItemSpacing != nil && *n.ItemSpacing != 0 {
			props = append(props, Prop{Prop: "gap", Value: num(*n.ItemSpacing), VariableID: firstVariable(n, "itemSpacing")})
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
	return Prop{Prop: "component", Value: name}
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
			return num(r[0]), true
		}
		return num(r[0]) + " " + num(r[1]) + " " + num(r[2]) + " " + num(r[3]), true
	}
	if n.CornerRadius != nil && *n.CornerRadius != 0 {
		return num(*n.CornerRadius), true
	}
	return "", false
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
		return fmt.Sprintf("#%02X%02X%02X%02X", channel(p.Color.R), channel(p.Color.G), channel(p.Color.B), channel(a)), true
	}
	return "", false
}

func channel(v float64) int { return int(math.Round(v * 255)) }

// num formats a length rounded to 0.01 without trailing zeros. The rounding
// removes float noise from the API (12.000000001) and nothing more.
func num(v float64) string {
	r := math.Round(v*100) / 100
	s := fmt.Sprintf("%.2f", r)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		return "0"
	}
	return s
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
