package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "golden", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from golden:\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

func TestMatrixText(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"matrix", "--figma-json", "../../testdata/figma/card.json", "--repo", "../../testdata/projects/basic"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	golden(t, "card.matrix.txt", out.Bytes())
}

func TestMatrixJSON(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"matrix", "--figma-json", "../../testdata/figma/card.json", "--repo", "../../testdata/projects/basic", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	golden(t, "card.matrix.json", out.Bytes())
}

func TestDiscoverGolden(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"basic.discover.txt", []string{"discover", "--repo", "../../testdata/projects/basic"}},
		{"basic.discover.json", []string{"discover", "--repo", "../../testdata/projects/basic", "--json"}},
	} {
		var out, errOut bytes.Buffer
		if code := run(c.args, &out, &errOut); code != 0 {
			t.Fatalf("%s: exit %d: %s", c.name, code, errOut.String())
		}
		golden(t, c.name, out.Bytes())
	}
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"nope"},
		{"matrix"},
		{"matrix", "--figma", "K:1:1", "--figma-json", "x.json"},
		{"matrix", "--figma-json", "does-not-exist.json"},
		{"discover", "--repo", "does-not-exist"},
	} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 2 {
			t.Errorf("run(%v) = %d, want 2", args, code)
		}
	}
}
