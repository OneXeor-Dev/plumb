package figma

import (
	"os"
	"path/filepath"
	"testing"
)

func writeVars(t *testing.T, body string) Variables {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vars.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	vars, err := LoadVariables(path)
	if err != nil {
		t.Fatal(err)
	}
	return vars
}

func TestLoadVariables(t *testing.T) {
	vars := writeVars(t, `{
		"a": "#f4f6f8", "b": "#11223380", "c": "8", "d": 12.5, "e": "#12345",
		"f": "Font(family: \"X\", size: 16)", "g": "#GGGGGG", "h": true, "i": " 4 "
	}`)
	want := Variables{"a": "#F4F6F8FF", "b": "#11223380", "c": "8", "d": "12.5", "i": "4"}
	if len(vars) != len(want) {
		t.Fatalf("got %v, want %v", vars, want)
	}
	for k, v := range want {
		if vars[k] != v {
			t.Errorf("%s = %q, want %q", k, vars[k], v)
		}
	}
}

func TestLoadVariablesErrors(t *testing.T) {
	if _, err := LoadVariables(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("missing file: want error")
	}
	path := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(path, []byte(`["not", "an", "object"]`), 0o644)
	if _, err := LoadVariables(path); err == nil {
		t.Error("array: want error")
	}
}

func TestVariablesName(t *testing.T) {
	els := []Element{{Props: []Prop{
		{Prop: "fill", Value: "#F4F6F8FF", VariableID: "V:1"},                      // one variable -> named
		{Prop: "gap", Value: "8", VariableID: "V:2"},                               // two variables with 8 -> ambiguous
		{Prop: "padding_top", Value: "12"},                                         // typed in, not bound -> no name
		{Prop: "radius", Value: "12", VariableID: "V:3"},                           // bound -> named
		{Prop: "stroke", Value: "#000000FF", FigmaName: "Line", VariableID: "V:4"}, // style name kept
		{Prop: "type", Value: "16/24/600", VariableID: "V:5"},                      // set by several variables
		{Prop: "fill", Value: "#999999FF", VariableID: "V:6"},                      // no variable has the value
	}}}
	vars := Variables{"surface": "#F4F6F8FF", "space/a": "8", "space/b": "8", "space/md": "12", "line": "#000000FF", "type": "16/24/600"}
	if n := vars.Name(els); n != 2 {
		t.Errorf("named %d, want 2", n)
	}
	want := []string{"surface", "", "", "space/md", "Line", "", ""}
	for i, p := range els[0].Props {
		if p.FigmaName != want[i] {
			t.Errorf("%s %s: name %q, want %q", p.Prop, p.Value, p.FigmaName, want[i])
		}
	}
}
