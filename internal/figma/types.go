// Package figma reads Figma frames over the REST API (or from a saved
// `nodes` response) and turns them into plumb elements.
package figma

import "encoding/json"

// NodesResponse is the body of GET /v1/files/:key/nodes.
type NodesResponse struct {
	Name    string                `json:"name"`
	Version string                `json:"version"`
	Nodes   map[string]*NodeEntry `json:"nodes"`
}

// NodeEntry is one requested node with the lookup tables Figma returns next
// to it. Figma sends `null` for an id it cannot find.
type NodeEntry struct {
	Document      *Node                   `json:"document"`
	Components    map[string]Component    `json:"components"`
	ComponentSets map[string]ComponentSet `json:"componentSets"`
	Styles        map[string]Style        `json:"styles"`
}

// Component is an entry of NodeEntry.Components.
type Component struct {
	Key            string `json:"key"`
	Name           string `json:"name"`
	ComponentSetID string `json:"componentSetId"`
	Remote         bool   `json:"remote"`
}

// ComponentSet is an entry of NodeEntry.ComponentSets.
type ComponentSet struct {
	Name string `json:"name"`
}

// Style is an entry of NodeEntry.Styles (text, fill, stroke or effect style).
type Style struct {
	Name      string `json:"name"`
	StyleType string `json:"styleType"`
}

// Node is a Figma document node. Only the fields plumb reads are declared.
type Node struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Visible  *bool   `json:"visible"`
	IsMask   bool    `json:"isMask"`
	Children []*Node `json:"children"`

	Characters string     `json:"characters"`
	Style      *TypeStyle `json:"style"`

	LayoutMode    string   `json:"layoutMode"`
	ItemSpacing   *float64 `json:"itemSpacing"`
	PaddingLeft   *float64 `json:"paddingLeft"`
	PaddingRight  *float64 `json:"paddingRight"`
	PaddingTop    *float64 `json:"paddingTop"`
	PaddingBottom *float64 `json:"paddingBottom"`

	CornerRadius         *float64   `json:"cornerRadius"`
	RectangleCornerRadii []float64  `json:"rectangleCornerRadii"`
	Fills                []Paint    `json:"fills"`
	Strokes              []Paint    `json:"strokes"`
	StrokeWeight         *float64   `json:"strokeWeight"`
	AbsoluteBoundingBox  *Rectangle `json:"absoluteBoundingBox"`

	ComponentID string `json:"componentId"`

	// Styles maps a style kind ("text", "fill", "stroke", "effect") to a
	// style id in NodeEntry.Styles.
	Styles map[string]string `json:"styles"`

	// BoundVariables maps a property to its variable alias(es). The shape
	// differs per property (object or list), so it is kept raw.
	BoundVariables map[string]json.RawMessage `json:"boundVariables"`
}

// TypeStyle is the text style of a TEXT node.
type TypeStyle struct {
	FontFamily    string   `json:"fontFamily"`
	FontWeight    *float64 `json:"fontWeight"`
	FontSize      *float64 `json:"fontSize"`
	LineHeightPx  *float64 `json:"lineHeightPx"`
	LetterSpacing *float64 `json:"letterSpacing"`
}

// Paint is a fill or stroke.
type Paint struct {
	Type    string   `json:"type"`
	Visible *bool    `json:"visible"`
	Opacity *float64 `json:"opacity"`
	Color   *Color   `json:"color"`
}

// Color is an RGBA colour with channels in 0..1.
type Color struct {
	R float64 `json:"r"`
	G float64 `json:"g"`
	B float64 `json:"b"`
	A float64 `json:"a"`
}

// Rectangle is a node bounding box in absolute coordinates.
type Rectangle struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func (n *Node) visible() bool { return n.Visible == nil || *n.Visible }

func (p Paint) visible() bool { return p.Visible == nil || *p.Visible }
