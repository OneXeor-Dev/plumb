package scaffold

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
	"github.com/OneXeor-Dev/plumb/internal/match"
)

func cardElements(t *testing.T) []figma.Element {
	t.Helper()
	resp, err := figma.LoadFile("../../testdata/figma/card.json")
	if err != nil {
		t.Fatal(err)
	}
	els, err := figma.Elements(resp, []string{"1:1"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return els
}

// A scaffolded theme, discovered back, matches every named Figma style by
// name with no drift.
func TestRoundTrip(t *testing.T) {
	els := cardElements(t)
	for _, c := range []struct{ platform, file string }{{Compose, "Theme.kt"}, {SwiftUI, "Theme.swift"}} {
		var out bytes.Buffer
		if _, err := Write(&out, c.platform, els); err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, c.file), out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		rep, err := discover.Repo(root)
		if err != nil {
			t.Fatal(err)
		}
		m := match.Build(els, rep)
		named := 0
		for _, el := range m.Elements {
			for _, p := range el.Props {
				if p.FigmaName == "" || (p.Prop.Prop != "type" && p.Prop.Prop != "fill" && p.Prop.Prop != "stroke") {
					continue
				}
				named++
				for pl, ref := range p.Refs {
					if ref.Match != match.ByName {
						t.Errorf("%s: %s %s on %s = %+v", c.platform, el.ID, p.FigmaName, pl, ref)
					}
				}
			}
		}
		if named == 0 || len(m.Drift) != 0 {
			t.Errorf("%s: named=%d drift=%+v\n%s", c.platform, named, m.Drift, out.String())
		}
	}
}

func TestConflictLeftOut(t *testing.T) {
	els := []figma.Element{{Props: []figma.Prop{
		{Prop: "fill", Value: "#000000FF", FigmaName: "Ink"},
		{Prop: "fill", Value: "#111111FF", FigmaName: "ink"},
		{Prop: "fill", Value: "#222222FF"},
	}}}
	var out bytes.Buffer
	conflicts, _ := Write(&out, Compose, els)
	if len(conflicts) != 1 || conflicts[0].Ident != "ink" || strings.Contains(out.String(), "val ink") {
		t.Fatalf("conflicts=%+v\n%s", conflicts, out.String())
	}
	if strings.Contains(out.String(), "222222") {
		t.Fatal("an unnamed value must not get an invented name")
	}
}

func TestIdent(t *testing.T) {
	for in, want := range map[string]string{"Text Styles/Title/S": "textStylesTitleSmall", "Surface/Raised": "surfaceRaised", "2XL/Display": "_2extralargeDisplay"} {
		if got := ident(in); got != want {
			t.Errorf("ident(%q) = %q, want %q", in, got, want)
		}
	}
}
