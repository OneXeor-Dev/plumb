package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/OneXeor-Dev/plumb/internal/discover"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseTOML(t *testing.T) {
	doc, err := parseTOML(`
# comment
[roles.android]   # trailing comment
color = ["a/Colors.kt", 'b/*.kt',
  "c/**/X.kt#Holder",   # inside a list
]
spacing = "one.kt"

[components]
"Select all" = { android = "CheckboxWithText", ios = "CheckboxWithTextView" }
'k#ey' = { android = "A" }

[policy]
off_scale = "nearest+warn"
`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"roles": map[string]any{"android": map[string]any{
			"color":   []any{"a/Colors.kt", "b/*.kt", "c/**/X.kt#Holder"},
			"spacing": "one.kt",
		}},
		"components": map[string]any{
			"Select all": map[string]any{"android": "CheckboxWithText", "ios": "CheckboxWithTextView"},
			"k#ey":       map[string]any{"android": "A"},
		},
		"policy": map[string]any{"off_scale": "nearest+warn"},
	}
	if !reflect.DeepEqual(doc, want) {
		t.Fatalf("got %#v", doc)
	}
}

func TestParseTOMLErrors(t *testing.T) {
	for _, src := range []string{
		"a = 1",                // numbers are not part of the subset
		"a = \"x",              // unterminated
		"a = \"x\"\na = \"y\"", // set twice
		"[a\nb = \"x\"",        // header
		"a = \"x\" b",          // trailing garbage
	} {
		if _, err := parseTOML(src); err == nil {
			t.Errorf("%q: no error", src)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "plumb.toml", `
[roles.android]
spacing = ["Spacing.kt"]
icon_size = ["IconSize.kt"]
[roles.ios]
color = ["Colors.swift"]
[components]
"Select all" = { android = "CheckboxWithText" }
[policy]
off_scale = "error"
`)
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.OffScale != OffScaleError || len(c.Roles) != 3 || len(c.Components) != 1 {
		t.Fatalf("got %+v", c)
	}
	if r := c.Roles[1]; r.Platform != discover.Android || r.Name != "spacing" || r.Category != discover.Spacing {
		t.Fatalf("roles sorted by platform then name: %+v", c.Roles)
	}
	if c.Roles[0].Category != discover.IconSize {
		t.Fatalf("icon_size: %+v", c.Roles[0])
	}
}

func TestLoadRejectsTypos(t *testing.T) {
	for body, want := range map[string]string{
		"[roles.android]\nspaceing = [\"x\"]": "unknown role roles.android.spaceing",
		"[roles.web]\ncolor = [\"x\"]":        "unknown platform roles.web",
		"[policy]\noff_scale = \"nearest\"":   "policy.off_scale must be",
		"[colours]\na = \"b\"":                "unknown table colours",
		"[components]\nX = { web = \"A\" }":   `components."X".web`,
		"[roles.android]\ncolor = []":         "non-empty list",
	} {
		p := write(t, t.TempDir(), "plumb.toml", body)
		if _, err := Load(p); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", body, err, want)
		}
	}
}

func TestResolve(t *testing.T) {
	root := t.TempDir()
	write(t, root, "ds/a/Colors.kt", "")
	write(t, root, "ds/a/b/Spacing.kt", "")
	write(t, root, "ds/build/Generated.kt", "")
	write(t, root, "res/drawable/ic_close.xml", "")
	write(t, root, "res/drawable/bg.xml", "")
	lib := t.TempDir()
	libFile := write(t, lib, "Tokens.swift", "")

	for _, c := range []struct {
		pattern string
		files   []string
		symbol  string
	}{
		{"ds/**/*.kt", []string{"ds/a/Colors.kt", "ds/a/b/Spacing.kt"}, ""}, // build/ skipped
		{"ds/a/*.kt#Holder", []string{"ds/a/Colors.kt"}, "Holder"},
		{"res/drawable/ic_*", []string{"res/drawable/ic_close.xml"}, ""},
		{"ds/a", []string{"ds/a/Colors.kt", "ds/a/b/Spacing.kt"}, ""}, // a directory is every file under it
		{libFile, []string{libFile}, ""},                              // outside the repository
	} {
		files, symbol, err := Resolve(root, c.pattern)
		if err != nil {
			t.Fatalf("%s: %v", c.pattern, err)
		}
		var got []string
		for _, f := range files {
			if rel, err := filepath.Rel(root, f); err == nil && !strings.HasPrefix(rel, "..") {
				f = filepath.ToSlash(rel)
			}
			got = append(got, f)
		}
		if !reflect.DeepEqual(got, c.files) || symbol != c.symbol {
			t.Errorf("%s: got %v %q, want %v %q", c.pattern, got, symbol, c.files, c.symbol)
		}
	}
}

func TestContractPathNotFound(t *testing.T) {
	root := t.TempDir()
	p := write(t, root, "plumb.toml", "[roles.android]\nspacing = [\"ds/Spacing.kt\", \"ds/**/Missing*.kt\"]\n")
	write(t, root, "ds/Spacing.kt", "")
	c, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Contract(root)
	if err == nil || !strings.Contains(err.Error(), "roles.android.spacing: ds/**/Missing*.kt matches nothing") {
		t.Fatalf("got %v", err)
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	if Find(root) != "" {
		t.Fatal("found a config in an empty directory")
	}
	p := write(t, root, FileName, "")
	if Find(root) != p {
		t.Fatalf("got %q", Find(root))
	}
}

func TestDisplay(t *testing.T) {
	root := t.TempDir()
	in := filepath.Join(root, "a", "X.kt")
	out := filepath.Join(filepath.Dir(root), "lib", "Y.kt")
	if got := display(root, in, false); got != "a/X.kt" {
		t.Errorf("inside: %s", got)
	}
	if got := display(root, out, true); got != "../lib/Y.kt" {
		t.Errorf("relative pattern outside: %s", got)
	}
	if got := display(root, out, false); got != filepath.ToSlash(out) {
		t.Errorf("absolute pattern outside: %s", got)
	}
}
