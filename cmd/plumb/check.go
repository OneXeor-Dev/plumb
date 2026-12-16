package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/OneXeor-Dev/plumb/internal/check"
	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/match"
)

// CheckOutput is the JSON document `plumb check --json` prints: the matrix
// as matched now, plus findings, per-property checks and the summary.
type CheckOutput struct {
	MatrixOutput
	Findings []check.Finding `json:"findings"`
	Checks   []check.Check   `json:"checks"`
	Summary  check.Summary   `json:"summary"`
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	planPath := fs.String("plan", "", "plan file: plumb matrix JSON with anchors filled")
	var repos repoList
	fs.Var(&repos, "repo", "repository whose code is checked; repeat for several (default .)")
	asJSON := fs.Bool("json", false, "print JSON")
	cfgPath := fs.String("config", "", "design-system contract (default: plumb.toml at the root of the first --repo, when present)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *planPath == "" {
		fmt.Fprintln(stderr, "plumb check: --plan is required")
		return 2
	}
	raw, err := os.ReadFile(*planPath)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	var plan MatrixOutput
	if err := json.Unmarshal(raw, &plan); err != nil {
		fmt.Fprintf(stderr, "plumb check: %s is not a plumb matrix: %v\n", *planPath, err)
		return 2
	}
	if len(plan.Elements) == 0 {
		fmt.Fprintf(stderr, "plumb check: %s has no elements; pass the JSON of plumb matrix\n", *planPath)
		return 2
	}
	if !repos.valid("plumb check", stderr) {
		return 2
	}
	rep, err := discover.Repo(repos.roots()...)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	contract, err := applyContract(*cfgPath, repos.roots()[0], rep)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	res, err := check.Run(plan.Elements, rep, repos.roots()...)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	m := res.Matrix
	out := CheckOutput{
		MatrixOutput: MatrixOutput{Schema: 1, Source: plan.Source, Discovery: rep.Summary, Situations: m.Situations,
			Elements: m.Elements, Drift: m.Drift, DSCandidates: m.DSCandidates, Contract: contract, Warnings: m.Warnings},
		Findings: res.Findings, Checks: res.Checks, Summary: res.Summary,
	}
	if out.Situations == nil {
		out.Situations = []match.Situation{}
	}
	code := 0
	if len(res.Findings) > 0 {
		code = 1
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintln(stderr, "plumb:", err)
			return 2
		}
		return code
	}
	printCheck(stdout, out, res.States)
	return code
}

// printCheck prints the element list first and the summary and findings
// last, so a reader that keeps only the tail of the output (a CI log, an
// agent's check row) still sees every finding.
func printCheck(w io.Writer, out CheckOutput, states map[string]string) {
	fmt.Fprintln(w, "elements:")
	for _, el := range out.Elements {
		fmt.Fprintf(w, "  %-11s %s %s", states[el.ID], el.ID, el.Path)
		for _, p := range []discover.Platform{discover.Android, discover.IOS} {
			if a := el.Anchors[p]; a != "" {
				fmt.Fprintf(w, "  %s=%s", p, a)
			}
		}
		fmt.Fprintln(w)
	}
	reasons := map[string]int{}
	for _, c := range out.Checks {
		if c.State == check.NotChecked {
			reasons[string(c.Platform)+": "+c.Reason]++
		}
	}
	if len(reasons) > 0 {
		keys := make([]string, 0, len(reasons))
		for k := range reasons {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		fmt.Fprintln(w, "\nnot checked (property x platform):")
		for _, k := range keys {
			fmt.Fprintf(w, "  %d  %s\n", reasons[k], k)
		}
	}
	if len(out.Findings) > 0 {
		fmt.Fprintln(w, "\nfindings:")
		for _, f := range out.Findings {
			at := ""
			if f.Actual.File != "" {
				at = fmt.Sprintf(" (%s:%d)", f.Actual.File, f.Actual.Line)
			}
			fmt.Fprintf(w, "  %s %s %s %s %s: %s%s\n", f.Rule, f.Path, f.ElementID, f.Prop, f.Platform, f.Message, at)
		}
	}
	s := out.Summary
	fmt.Fprintf(w, "\nelements %d: ok %d, with findings %d, not checked %d\n", s.Elements, s.OK, s.Findings, s.NotChecked)
}
