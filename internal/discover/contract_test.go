package discover

import (
	"path/filepath"
	"strings"
	"testing"
)

// lib is a design system outside the repository, as library sources are.
const libDir = "../../testdata/contract-lib"

func src(pl Platform, cat Category, rel, symbol string) Source {
	return Source{Platform: pl, Category: cat, Path: filepath.Join(libDir, rel), Name: "lib/" + rel, Symbol: symbol}
}

func contractReport(t *testing.T, ct *Contract) *Report {
	t.Helper()
	r, err := Repo("../../testdata/projects/contract")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(ct); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestApplyStrictCategory(t *testing.T) {
	r := contractReport(t, &Contract{Sources: []Source{
		src(Android, Spacing, "android/Spacing.kt", ""),
		src(Android, IconSize, "android/IconSize.kt", ""),
	}})
	var spacing []string
	for _, tok := range r.Tokens {
		if tok.Platform == Android && tok.Category == Spacing {
			spacing = append(spacing, tok.Qualified+"="+tok.Value)
		}
	}
	if strings.Join(spacing, " ") != "Spacing.sm=8 Spacing.md=12 Spacing.lg=16 Spacing.xl=32" {
		t.Fatalf("spacing = %v", spacing)
	}
	if tok, ok := find(r, Android, "IconSize.sm", ""); !ok || tok.Category != IconSize || tok.File != "lib/android/IconSize.kt" {
		t.Fatalf("icon size = %+v", tok)
	}
	// The repository's own length (no word says spacing or radius) stays a
	// dimension; matching no longer offers it for a strict category.
	if tok, ok := find(r, Android, "AppIconSize.sm", ""); !ok || tok.Category != Dimension {
		t.Fatalf("repo dimension = %+v", tok)
	}
	if !r.Contract.Strict(Android, Spacing) || r.Contract.Strict(Android, Radius) || r.Contract.Strict(IOS, Spacing) {
		t.Fatal("strict is per platform and category")
	}
	if !hasSummary(r, Android, IconSize, 1) {
		t.Fatalf("summary = %+v", r.Summary)
	}
}

func TestApplyThemeRoles(t *testing.T) {
	r := contractReport(t, &Contract{Sources: []Source{
		src(Android, Colour, "android/Colors.kt", ""),
		src(Android, Type, "android/Typography.kt", ""),
	}})
	// A private scheme in a role file is the design system by declaration.
	if tok, ok := find(r, Android, "LightColors.onSurface", ""); !ok || tok.Value != "#0F0F0FFF" {
		t.Fatalf("private scheme: %+v", tok)
	}
	// The copy overrides the role it names; the base's primary is gone.
	if tok, ok := find(r, Android, "brandColorScheme.primary", ""); !ok || tok.Value != "#8C5ECEFF" {
		t.Fatalf("copy: %+v", tok)
	}
	if _, ok := find(r, Android, "LightColors.primary", ""); ok {
		t.Fatal("the copied role still has the base value")
	}
	// An extension property built by copying a role.
	if tok, ok := find(r, Android, "headlineSmallBold", ""); !ok || tok.Category != Type || tok.Value != "24/30/700" {
		t.Fatalf("extension: %+v", tok)
	}
}

func TestApplySymbolAndKMPFile(t *testing.T) {
	r := contractReport(t, &Contract{Sources: []Source{
		src(IOS, Spacing, "ios/Tokens.swift", "Space"),
		src(IOS, Radius, "ios/Tokens.swift", "Corner"),
		src(IOS, IconSize, "android/IconSize.kt", ""), // a Kotlin Multiplatform file as an iOS role
	}})
	for q, cat := range map[string]Category{"Space.lg": Spacing, "Corner.lg": Radius, "IconSize.sm": IconSize} {
		if tok, ok := find(r, IOS, q, ""); !ok || tok.Category != cat {
			t.Errorf("%s: %+v", q, tok)
		}
	}
	for _, tok := range r.Tokens {
		if strings.HasPrefix(tok.Qualified, "Corner.") && tok.Category != Radius {
			t.Fatalf("the symbol filter let a corner into %s", tok.Category)
		}
	}
}

func TestApplyComponents(t *testing.T) {
	ct := &Contract{
		Sources: []Source{
			src(Android, Component, "android/Components.kt", ""),
			src(IOS, Component, "ios/Views.swift", ""),
		},
		Components: map[string]map[Platform]string{"Select all": {Android: "CheckboxWithText", IOS: "CheckboxWithTextView"}},
	}
	r := contractReport(t, ct)
	// A generic SwiftUI view in a role file is a component.
	if _, ok := find(r, IOS, "CheckboxWithTextView", ""); !ok {
		t.Fatal("generic view not found")
	}
	// Components are additive: the repository's own stay.
	if _, ok := find(r, Android, "Consent", ""); !ok {
		t.Fatal("repository component dropped")
	}

	ct.Components["Badge"] = map[Platform]string{Android: "Badge"}
	rep, err := Repo("../../testdata/projects/contract")
	if err != nil {
		t.Fatal(err)
	}
	err = rep.Apply(ct)
	if err == nil || !strings.Contains(err.Error(), `components."Badge": android component Badge is not found`) {
		t.Fatalf("got %v", err)
	}
}

func TestApplyNilKeepsReport(t *testing.T) {
	a, _ := Repo("../../testdata/projects/contract")
	b, _ := Repo("../../testdata/projects/contract")
	if err := b.Apply(nil); err != nil {
		t.Fatal(err)
	}
	if len(a.Tokens) != len(b.Tokens) || len(a.Summary) != len(b.Summary) {
		t.Fatal("a nil contract changed the report")
	}
}

func hasSummary(r *Report, pl Platform, cat Category, n int) bool {
	for _, e := range r.Summary {
		if e.Platform == pl && e.Category == cat {
			return e.Count == n
		}
	}
	return false
}
