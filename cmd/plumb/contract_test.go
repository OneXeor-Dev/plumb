package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OneXeor-Dev/plumb/internal/check"
)

const (
	contractFigma = "../../testdata/figma/contract.json"
	contractRepo  = "../../testdata/projects/contract"
	nearestConfig = "../../testdata/contract/nearest.toml"
	errorConfig   = "../../testdata/contract/error.toml"
)

// No config: today's discovery, including the gap of 20 matched to an
// icon-size length of the repository.
func TestContractNoConfigGolden(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"matrix", "--figma-json", contractFigma, "--repo", contractRepo}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	golden(t, "contract.noconfig.matrix.txt", out.Bytes())
}

func TestContractMatrixGolden(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"contract.matrix.txt", nil},
		{"contract.matrix.json", []string{"--json"}},
	} {
		var out, errOut bytes.Buffer
		args := append([]string{"matrix", "--figma-json", contractFigma, "--repo", contractRepo, "--config", nearestConfig}, c.args...)
		if code := run(args, &out, &errOut); code != 0 {
			t.Fatalf("%s: exit %d: %s", c.name, code, errOut.String())
		}
		golden(t, c.name, out.Bytes())
	}
}

// plan runs matrix with a config and anchors the body and the instance to
// the code drawing them.
func plan(t *testing.T, config string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run([]string{"matrix", "--figma-json", contractFigma, "--repo", contractRepo, "--config", config, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var m MatrixOutput
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	for i := range m.Elements {
		if id := m.Elements[i].ID; id == "5:2" || id == "5:5" {
			m.Elements[i].Anchors["android"] = "android/app/src/main/java/app/ui/Consent.kt#Consent"
			m.Elements[i].Anchors["ios"] = "ios/App/ConsentView.swift#ConsentView"
		}
	}
	raw, _ := json.Marshal(m)
	p := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func checkResult(t *testing.T, config string, wantCode int) CheckOutput {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run([]string{"check", "--plan", plan(t, config), "--repo", contractRepo, "--config", config, "--json"}, &out, &errOut); code != wantCode {
		t.Fatalf("exit %d, want %d: %s%s", code, wantCode, out.String(), errOut.String())
	}
	var res CheckOutput
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func state(res CheckOutput, id, prop, platform string) string {
	for _, c := range res.Checks {
		if c.ElementID == id && c.Prop == prop && string(c.Platform) == platform {
			return c.State
		}
	}
	return ""
}

// nearest+warn: the code using the nearest token and calling the mapped
// component is ok.
func TestContractCheckNearestAndMapped(t *testing.T) {
	res := checkResult(t, nearestConfig, 0)
	for _, c := range []struct{ id, prop, platform string }{
		{"5:2", "gap", "android"}, {"5:2", "gap", "ios"},
		{"5:5", "component", "android"}, {"5:5", "component", "ios"},
	} {
		if s := state(res, c.id, c.prop, c.platform); s != check.OK {
			t.Errorf("%+v: %s", c, s)
		}
	}
}

// error: a value no token of the role has fails check.
func TestContractCheckErrorPolicy(t *testing.T) {
	res := checkResult(t, errorConfig, 1)
	var rules []string
	for _, f := range res.Findings {
		if f.Rule == check.OffScale {
			rules = append(rules, f.ElementID+" "+f.Prop+" "+string(f.Platform))
		}
	}
	got := strings.Join(rules, ", ")
	for _, want := range []string{"5:2 gap android", "5:2 gap ios", "5:2 radius android", "5:7 gap ios"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing OFF_SCALE %s in %s", want, got)
		}
	}
}

func TestContractErrors(t *testing.T) {
	dir := t.TempDir()
	lib, _ := filepath.Abs("../../testdata/contract-lib")
	for name, c := range map[string]struct{ body, want string }{
		"missing path": {
			"[roles.android]\nspacing = [\"" + lib + "/android/Spacing.kt\", \"" + lib + "/android/Nope*.kt\"]\n",
			"roles.android.spacing: " + lib + "/android/Nope*.kt matches nothing",
		},
		"missing component": {
			"[components]\n\"Select all\" = { android = \"NoSuchComponent\" }\n",
			`components."Select all": android component NoSuchComponent is not found`,
		},
		"bad policy": {"[policy]\noff_scale = \"round\"\n", "policy.off_scale must be"},
	} {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "-")+".toml")
		if err := os.WriteFile(p, []byte(c.body), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		code := run([]string{"matrix", "--figma-json", contractFigma, "--repo", contractRepo, "--config", p}, &out, &errOut)
		if code != 2 || !strings.Contains(errOut.String(), c.want) {
			t.Errorf("%s: exit %d, stderr %q, want %q", name, code, errOut.String(), c.want)
		}
	}
}

func TestContractFoundAtRepoRoot(t *testing.T) {
	repo := t.TempDir()
	lib, _ := filepath.Abs("../../testdata/contract-lib")
	if err := os.WriteFile(filepath.Join(repo, "plumb.toml"), []byte("[roles.android]\nspacing = [\""+lib+"/android/Spacing.kt\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "Screen.kt"), []byte("object Sizes { val icon = 20.dp }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"matrix", "--figma-json", contractFigma, "--repo", repo, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var m MatrixOutput
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.Contract == "" {
		t.Fatal("plumb.toml at the repository root was not used")
	}
	for _, el := range m.Elements {
		for _, p := range el.Props {
			if r := p.Refs["android"]; r != nil && r.Token == "Sizes.icon" {
				t.Fatalf("%s %s matched the repository's dimension in a strict category", el.ID, p.Prop.Prop)
			}
		}
	}
}
