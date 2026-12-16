package match

import (
	"testing"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
)

func contractRep(policy string, toks ...discover.Token) *discover.Report {
	return &discover.Report{
		Platforms: []discover.Platform{discover.Android},
		Tokens:    toks,
		Contract: &discover.Contract{Policy: policy, Sources: []discover.Source{
			{Platform: discover.Android, Category: discover.Spacing},
			{Platform: discover.Android, Category: discover.Colour},
		}},
	}
}

func ctok(cat discover.Category, q, v string) discover.Token {
	return discover.Token{Platform: discover.Android, Category: cat, Name: q, Qualified: q, Value: v}
}

func gap(id, v string) figma.Element {
	return figma.Element{ID: id, Path: "Frame", Kind: figma.KindContainer, Props: []figma.Prop{{Prop: "gap", Value: v}}}
}

func TestStrictCategoryIgnoresDimensions(t *testing.T) {
	rep := contractRep("", ctok(discover.Spacing, "Spacing.md", "12"), ctok(discover.Dimension, "IconSize.sm", "20"))
	m := Build([]figma.Element{gap("1:1", "20")}, rep)
	if ref := m.Elements[0].Props[0].Refs[discover.Android]; ref.Match != OffScale {
		t.Fatalf("got %+v", ref)
	}
	rep.Contract = nil // no contract: a dimension is eligible for spacing
	m = Build([]figma.Element{gap("1:1", "20")}, rep)
	if ref := m.Elements[0].Props[0].Refs[discover.Android]; ref.Match != ByValue || ref.Token != "IconSize.sm" {
		t.Fatalf("got %+v", ref)
	}
}

func TestNearestWarn(t *testing.T) {
	rep := contractRep("nearest+warn",
		ctok(discover.Spacing, "Spacing.sm", "8"), ctok(discover.Spacing, "Spacing.md", "12"), ctok(discover.Spacing, "Spacing.xl", "32"),
		ctok(discover.Colour, "onSurface", "#0F0F0FFF"), ctok(discover.Colour, "primary", "#8C5ECEFF"))
	els := []figma.Element{gap("1:1", "14"), gap("1:2", "10"), gap("1:3", "12"),
		{ID: "1:4", Path: "Text", Kind: figma.KindText, Props: []figma.Prop{{Prop: "fill", Value: "#111111FF"}}}}
	m := Build(els, rep)
	ref := func(i int) *Ref { return m.Elements[i].Props[0].Refs[discover.Android] }
	if r := ref(0); r.Match != Nearest || r.Token != "Spacing.md" || r.Value != "12" {
		t.Fatalf("14: %+v", r)
	}
	if r := ref(1); r.Match != OffScale || len(r.Candidates) != 2 {
		t.Fatalf("10 is as near to 8 as to 12, nothing is chosen: %+v", r)
	}
	if r := ref(2); r.Match != ByValue {
		t.Fatalf("12: %+v", r)
	}
	if r := ref(3); r.Match != Nearest || r.Token != "onSurface" {
		t.Fatalf("colour: %+v", r)
	}
	if len(m.Warnings) != 2 || m.Warnings[0].Kind != WarnNearest || m.Warnings[0].ElementID != "1:1" || m.Warnings[0].Token != "Spacing.md" {
		t.Fatalf("warnings = %+v", m.Warnings)
	}
}

func TestErrorPolicy(t *testing.T) {
	rep := contractRep("error", ctok(discover.Spacing, "Spacing.md", "12"))
	m := Build([]figma.Element{gap("1:1", "14")}, rep)
	if r := m.Elements[0].Props[0].Refs[discover.Android]; r.Match != OffScale {
		t.Fatalf("got %+v", r)
	}
	if len(m.Warnings) != 1 || m.Warnings[0].Kind != WarnOffScale {
		t.Fatalf("warnings = %+v", m.Warnings)
	}
}

func TestComponentMapping(t *testing.T) {
	rep := contractRep("", ctok(discover.Component, "CheckboxWithText", ""), ctok(discover.Component, "Badge", ""))
	rep.Contract.Components = map[string]map[discover.Platform]string{
		"Select all":     {discover.Android: "CheckboxWithText"},
		"FIXTUREKEY-tag": {discover.Android: "Badge"},
	}
	comp := func(id, name, key string) figma.Element {
		return figma.Element{ID: id, Path: name, Kind: figma.KindComponent, Props: []figma.Prop{{Prop: "component", Value: name, ComponentKey: key}}}
	}
	m := Build([]figma.Element{comp("1:1", "Select all", ""), comp("1:2", "Tag", "FIXTUREKEY-tag"), comp("1:3", "Toast", "")}, rep)
	for i, want := range []string{"CheckboxWithText", "Badge"} {
		if r := m.Elements[i].Props[0].Refs[discover.Android]; r.Match != Mapped || r.Token != want {
			t.Fatalf("%d: %+v", i, r)
		}
	}
	if len(m.Warnings) != 1 || m.Warnings[0].Kind != WarnNotMapped || m.Warnings[0].Value != "Toast" {
		t.Fatalf("warnings = %+v", m.Warnings)
	}
}

func TestDistance(t *testing.T) {
	for _, c := range []struct {
		cat  discover.Category
		a, b string
		want float64
	}{
		{discover.Spacing, "20", "16", 4},
		{discover.Colour, "#000000FF", "#030400FF", 5},
		{discover.Type, "14/20/600", "14/20/500", 1},
		{discover.Type, "16/24/400", "14/-/400", 2}, // line height only where both state it
	} {
		if d, ok := distance(c.cat, c.a, c.b); !ok || d != c.want {
			t.Errorf("%s %s %s: %v %v", c.cat, c.a, c.b, d, ok)
		}
	}
}
