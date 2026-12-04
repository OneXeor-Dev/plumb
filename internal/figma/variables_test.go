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
	want := map[string]string{"a": "#F4F6F8FF", "b": "#11223380", "c": "8", "d": "12.5", "i": "4"}
	if len(vars.ByValue) != len(want) || len(vars.ByID) != 0 {
		t.Fatalf("got %v, want %v", vars, want)
	}
	for k, v := range want {
		if vars.ByValue[k] != v {
			t.Errorf("%s = %q, want %q", k, vars.ByValue[k], v)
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
	vars := Variables{ByValue: map[string]string{"surface": "#F4F6F8FF", "space/a": "8", "space/b": "8", "space/md": "12", "line": "#000000FF", "type": "16/24/600"}}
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

func TestLoadVariablesByID(t *testing.T) {
	vars := writeVars(t, `{"VariableID:abc/1:2": "Color/Surface", "VariableID:3:4": "", "VariableID:5:6": 7, "Spacing/S": "8"}`)
	if len(vars.ByID) != 1 || vars.ByID["VariableID:abc/1:2"] != "Color/Surface" || vars.ByValue["Spacing/S"] != "8" {
		t.Fatalf("got %+v", vars)
	}
}

func TestVariablesNameByID(t *testing.T) {
	els := []Element{{Props: []Prop{
		{Prop: "fill", Value: "#FFFFFFFF", VariableID: "VariableID:k1/1:1"}, // id listed: exact, even though two values match
		{Prop: "fill", Value: "#FFFFFFFF", VariableID: "VariableID:k9/9:9"}, // id not listed: by value, ambiguous
		{Prop: "gap", Value: "8", VariableID: "VariableID:k2/1:2"},          // id not listed: by unique value
		{Prop: "type", Value: "16/24/600", VariableID: "VariableID:k3/1:3"}, // type is never named
		{Prop: "fill", Value: "#000000FF"},                                  // not bound
	}}}
	vars := Variables{
		ByID:    map[string]string{"VariableID:k1/1:1": "Surface/Primary", "VariableID:k3/1:3": "Font/Size/M"},
		ByValue: map[string]string{"Surface/Primary": "#FFFFFFFF", "Text/Inverse": "#FFFFFFFF", "Spacing/S": "8"},
	}
	if n := vars.Name(els); n != 2 {
		t.Errorf("named %d, want 2", n)
	}
	want := []string{"Surface/Primary", "", "Spacing/S", "", ""}
	for i, p := range els[0].Props {
		if p.FigmaName != want[i] {
			t.Errorf("%d %s: name %q, want %q", i, p.Prop, p.FigmaName, want[i])
		}
	}
}
