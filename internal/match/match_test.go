package match

import (
	"reflect"
	"testing"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
)

func TestWords(t *testing.T) {
	cases := map[string][]string{
		"Text Styles/Title/S": {"text", "styles", "title", "small"},
		"titleSmall":          {"title", "small"},
		"title_s":             {"title", "small"},
		"TitleS":              {"title", "small"},
		"Spacing.md":          {"spacing", "medium"},
		"heading2XL":          {"heading", "2extralarge"},
		"surface-raised":      {"surface", "raised"},
		"XLTitle":             {"extralarge", "title"},
	}
	for in, want := range cases {
		if got := Words(in); !reflect.DeepEqual(got, want) {
			t.Errorf("Words(%q) = %q, want %q", in, got, want)
		}
	}
}

func tok(cat discover.Category, name, value string) discover.Token {
	return discover.Token{Platform: discover.Android, Category: cat, Name: name, Qualified: "T." + name, Value: value, File: "T.kt", Line: 1}
}

func TestNameWinsAndLongestSuffix(t *testing.T) {
	toks := []discover.Token{tok(discover.Type, "small", "12/16/400"), tok(discover.Type, "titleSmall", "16/24/600")}
	ref, drift := resolve(figma.Prop{Prop: "type", Value: "16/24/600", FigmaName: "Text/Title/S"}, discover.Type, toks)
	if ref.Match != ByName || ref.Token != "T.titleSmall" || drift != nil {
		t.Fatalf("ref=%+v drift=%+v", ref, drift)
	}
}

func TestNameMatchWithDifferentValueIsDrift(t *testing.T) {
	toks := []discover.Token{tok(discover.Type, "labelLarge", "14/20/500")}
	ref, drift := resolve(figma.Prop{Prop: "type", Value: "14/20/600", FigmaName: "Label/L"}, discover.Type, toks)
	if ref.Match != ByName || drift == nil || drift.CodeValue != "14/20/500" || drift.FigmaValue != "14/20/600" {
		t.Fatalf("ref=%+v drift=%+v", ref, drift)
	}
}

func TestValueMatchExactOnly(t *testing.T) {
	toks := []discover.Token{tok(discover.Spacing, "sm", "8"), tok(discover.Spacing, "md", "12"), tok(discover.Spacing, "lg", "16")}
	if ref, _ := resolve(figma.Prop{Prop: "gap", Value: "12"}, discover.Spacing, toks); ref.Match != ByValue || ref.Token != "T.md" {
		t.Fatalf("12 -> %+v", ref)
	}
	ref, _ := resolve(figma.Prop{Prop: "gap", Value: "13"}, discover.Spacing, toks)
	want := []Candidate{{Token: "T.md", Value: "12", File: "T.kt", Line: 1}, {Token: "T.lg", Value: "16", File: "T.kt", Line: 1}}
	if ref.Match != OffScale || !reflect.DeepEqual(ref.Candidates, want) {
		t.Fatalf("13 -> %+v", ref)
	}
}

func TestAmbiguousValueListsAll(t *testing.T) {
	toks := []discover.Token{tok(discover.Spacing, "md", "12"), tok(discover.Spacing, "cardPadding", "12")}
	ref, _ := resolve(figma.Prop{Prop: "gap", Value: "12"}, discover.Spacing, toks)
	if ref.Match != Ambiguous || len(ref.Candidates) != 2 {
		t.Fatalf("ref = %+v", ref)
	}
}

func TestAliasIsNotASecondCandidate(t *testing.T) {
	alias := tok(discover.Spacing, "edge", "12")
	alias.AliasOf = "T.md"
	toks := []discover.Token{tok(discover.Spacing, "md", "12"), alias}
	if ref, _ := resolve(figma.Prop{Prop: "gap", Value: "12"}, discover.Spacing, toks); ref.Match != ByValue || ref.Token != "T.md" {
		t.Fatalf("ref = %+v", ref)
	}
}

func TestTypeComparesStatedParts(t *testing.T) {
	if !SameValue(discover.Type, "16/24/600", "16/-/600") {
		t.Error("SwiftUI font without line height must match on size and weight")
	}
	if SameValue(discover.Type, "16/24/600", "16/-/700") {
		t.Error("different weight must not match")
	}
	if SameValue(discover.Type, "16/24/600", "-/-/600") {
		t.Error("a token without size is not comparable")
	}
}

func TestColourHasNoNearest(t *testing.T) {
	toks := []discover.Token{tok(discover.Colour, "ink", "#000000FF")}
	ref, _ := resolve(figma.Prop{Prop: "fill", Value: "#000001FF"}, discover.Colour, toks)
	if ref.Match != OffScale || len(ref.Candidates) != 0 {
		t.Fatalf("ref = %+v", ref)
	}
}

func TestNoTokensIsNone(t *testing.T) {
	if ref, _ := resolve(figma.Prop{Prop: "radius", Value: "4"}, discover.Radius, nil); ref.Match != None {
		t.Fatalf("ref = %+v", ref)
	}
}

func TestSituationsAndCandidates(t *testing.T) {
	els := []figma.Element{
		{ID: "1", Kind: figma.KindContainer, Props: []figma.Prop{{Prop: "radius", Value: "6"}, {Prop: "fill", Value: "#FFFFFFFF", FigmaName: "Surface"}}},
		{ID: "2", Kind: figma.KindContainer, Props: []figma.Prop{{Prop: "radius", Value: "6"}}},
	}
	rep := &discover.Report{Platforms: []discover.Platform{discover.Android}, Tokens: []discover.Token{tok(discover.Spacing, "md", "12")}}
	m := Build(els, rep)
	got := map[discover.Category]string{}
	for _, s := range m.Situations {
		got[s.Category] = s.Situation
	}
	want := map[discover.Category]string{discover.Type: Nowhere, discover.Colour: FigmaOnly, discover.Spacing: CodeOnly, discover.Radius: Nowhere}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("situations = %v", got)
	}
	if len(m.DSCandidates) != 1 || m.DSCandidates[0].Value != "6" || !reflect.DeepEqual(m.DSCandidates[0].Nodes, []string{"1", "2"}) {
		t.Fatalf("candidates = %+v", m.DSCandidates)
	}
}

func TestDarkTokensNotMatched(t *testing.T) {
	dark := tok(discover.Colour, "surface", "#000000FF")
	dark.Mode = "dark"
	rep := &discover.Report{Platforms: []discover.Platform{discover.Android}, Tokens: []discover.Token{dark}}
	if got := Tokens(rep, discover.Android, discover.Colour); len(got) != 0 {
		t.Fatalf("dark token used: %+v", got)
	}
}

func TestIdenticalVariantDeclarationsAreOneToken(t *testing.T) {
	a := tok(discover.Colour, "surface", "#F0F0F0FF")
	b := a
	b.File = "variantB/T.kt"
	rep := &discover.Report{Platforms: []discover.Platform{discover.Android}, Tokens: []discover.Token{a, b}}
	toks := Tokens(rep, discover.Android, discover.Colour)
	if ref, _ := resolve(figma.Prop{Prop: "fill", Value: "#F0F0F0FF"}, discover.Colour, toks); ref.Match != ByValue {
		t.Fatalf("ref = %+v", ref)
	}
	c := a
	c.File, c.Value = "variantC/T.kt", "#000000FF"
	rep.Tokens = append(rep.Tokens, c)
	if got := Tokens(rep, discover.Android, discover.Colour); len(got) != 2 {
		t.Fatalf("a different value in another variant must stay: %+v", got)
	}
}

func TestDriftReportedOncePerStyle(t *testing.T) {
	els := []figma.Element{
		{ID: "1", Props: []figma.Prop{{Prop: "type", Value: "14/20/600", FigmaName: "Label/L"}}},
		{ID: "2", Props: []figma.Prop{{Prop: "type", Value: "14/20/600", FigmaName: "Label/L"}}},
	}
	rep := &discover.Report{Platforms: []discover.Platform{discover.Android}, Tokens: []discover.Token{tok(discover.Type, "labelLarge", "14/20/500")}}
	if m := Build(els, rep); len(m.Drift) != 1 {
		t.Fatalf("drift = %+v", m.Drift)
	}
}

func icon(name, qualified string) discover.Token {
	return discover.Token{Platform: discover.Android, Category: discover.Icon, Name: name, Qualified: qualified, File: "x", Line: 1}
}

func TestByIdentity(t *testing.T) {
	toks := []discover.Token{icon("arrow_back", "R.drawable.arrow_back"), icon("ic_close", "R.drawable.ic_close"), icon("bg_door_close", "R.drawable.bg_door_close"), icon("star", "R.drawable.star")}
	if r := byIdentity("Icons/Arrow Back", toks); r.Match != ByName || r.Token != "R.drawable.arrow_back" {
		t.Errorf("suffix match: %+v", r)
	}
	r := byIdentity("Icons/Close", toks)
	if r.Match != Ambiguous || len(r.Candidates) != 2 {
		t.Errorf("leaf words are candidates only, never a match: %+v", r)
	}
	if r := byIdentity("Icons/Settings", toks); r.Match != None {
		t.Errorf("no name: %+v", r)
	}
	if r := byIdentity("Icons/Star", nil); r.Match != None {
		t.Errorf("empty inventory: %+v", r)
	}
	two := []discover.Token{icon("star", "R.drawable.star"), icon("star", "Res.drawable.star")}
	if r := byIdentity("Star", two); r.Match != Ambiguous {
		t.Errorf("two names: %+v", r)
	}
}
