package figma

import (
	"reflect"
	"testing"
)

func loadFixture(t *testing.T) *NodesResponse {
	t.Helper()
	resp, err := LoadFile("../../testdata/figma/card.json")
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func byID(els []Element) map[string]Element {
	m := map[string]Element{}
	for _, e := range els {
		m[e.ID] = e
	}
	return m
}

func TestElementsWalk(t *testing.T) {
	els, err := Elements(loadFixture(t), []string{"1:1"}, false)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range els {
		ids = append(ids, e.ID)
	}
	// Root frame is the screen (not an element); hidden text, mask, empty
	// frame and the instance's inner label are not elements.
	want := []string{"1:10", "1:12", "1:14", "1:20", "1:30", "1:60"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
}

func TestContainerProps(t *testing.T) {
	els, _ := Elements(loadFixture(t), []string{"1:1"}, false)
	card := byID(els)["1:10"]
	want := []Prop{
		{Prop: "padding_top", Value: "12"},
		{Prop: "padding_right", Value: "12"},
		{Prop: "padding_bottom", Value: "12"}, // 12.000000001 is float noise
		{Prop: "padding_left", Value: "12"},
		{Prop: "gap", Value: "8", VariableID: "VariableID:1:2"},
		{Prop: "radius", Value: "10"},
		{Prop: "fill", Value: "#F4F6F8FF", FigmaName: "Surface/Raised"},
	}
	if card.Kind != KindContainer || card.Path != "Screen/Card" {
		t.Fatalf("card = %+v", card)
	}
	if !reflect.DeepEqual(card.Props, want) {
		t.Fatalf("props = %+v\nwant  %+v", card.Props, want)
	}
}

func TestTextProps(t *testing.T) {
	els, _ := Elements(loadFixture(t), []string{"1:1"}, false)
	title := byID(els)["1:12"]
	want := []Prop{
		{Prop: "type", Value: "16/24/600", FigmaName: "Title/S"},
		{Prop: "fill", Value: "#1A1A1A80"}, // paint opacity 0.5 multiplied into alpha
	}
	if title.Kind != KindText || !reflect.DeepEqual(title.Props, want) {
		t.Fatalf("title = %+v", title)
	}
}

func TestInstanceUsesComponentSetName(t *testing.T) {
	els, _ := Elements(loadFixture(t), []string{"1:1"}, false)
	btn := byID(els)["1:20"]
	if btn.Kind != KindComponent || btn.Props[0] != (Prop{Prop: "component", Value: "Button"}) {
		t.Fatalf("instance = %+v", btn)
	}
}

func TestMixedCornersAndStroke(t *testing.T) {
	els, _ := Elements(loadFixture(t), []string{"1:1"}, false)
	chip := byID(els)["1:60"]
	want := []Prop{{Prop: "radius", Value: "4 4 0 0"}, {Prop: "stroke", Value: "#000000FF"}}
	if !reflect.DeepEqual(chip.Props, want) {
		t.Fatalf("chip = %+v", chip.Props)
	}
}

func TestMissingNode(t *testing.T) {
	if _, err := Elements(loadFixture(t), []string{"9:9"}, false); err == nil {
		t.Fatal("want error for a node not in the response")
	}
}

func TestParseRef(t *testing.T) {
	cases := []struct {
		in   string
		key  string
		ids  []string
		fail bool
	}{
		{in: "FIXTUREKEY000:1:2", key: "FIXTUREKEY000", ids: []string{"1:2"}},
		{in: "FIXTUREKEY000:1:2,3:4", key: "FIXTUREKEY000", ids: []string{"1:2", "3:4"}},
		{in: "https://www.figma.com/design/FIXTUREKEY000/Name?node-id=1-2", key: "FIXTUREKEY000", ids: []string{"1:2"}},
		{in: "https://www.figma.com/design/FIXTUREKEY000/Name", fail: true},
		{in: "nokey", fail: true},
	}
	for _, c := range cases {
		key, ids, err := ParseRef(c.in)
		if c.fail {
			if err == nil {
				t.Errorf("ParseRef(%q): want error", c.in)
			}
			continue
		}
		if err != nil || key != c.key || !reflect.DeepEqual(ids, c.ids) {
			t.Errorf("ParseRef(%q) = %q %v %v", c.in, key, ids, err)
		}
	}
}

func TestExpandWalksIntoInstances(t *testing.T) {
	els, err := Elements(loadFixture(t), []string{"1:1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := byID(els)["I1:20;1:1"]; !ok {
		t.Fatalf("instance child missing with expand: %v", els)
	}
}

func TestIcons(t *testing.T) {
	resp, err := LoadFile("../../testdata/figma/toolbar.json")
	if err != nil {
		t.Fatal(err)
	}
	els, err := Elements(resp, []string{"2:1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var ids []string
	for _, e := range els {
		ids = append(ids, e.ID)
		v := string(e.Kind)
		for _, p := range e.Props {
			if p.Prop == "icon" || p.Prop == "component" {
				v += " " + p.Value
			}
		}
		got[e.ID] = v
	}
	want := map[string]string{
		"2:10": "icon Icons/Arrow Back",            // vector-only instance, set name
		"2:11": "icon Icons/Close",                 // vector + empty bounds rectangle
		"2:12": "icon search",                      // ligature in an icon font
		"2:13": "icon",                             // bare drawing: identity unknown
		"2:16": "icon",                             // private-use glyph: identity unknown
		"2:20": "component Buttons/Primary Button", // has text: a component
		"2:21": "component Badge",                  // has text
		"2:22": "component Divider",                // shapes but no vector
		"2:23": "text",                             // not an icon-font family
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s = %q, want %q", id, got[id], w)
		}
	}
	for _, id := range ids {
		if id == "I2:10;1:1" || id == "2:14" || id == "I2:11;1:2" {
			t.Errorf("shapes inside an icon must not be elements: %s", id)
		}
	}
}
