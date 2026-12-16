// Command plumb keeps mobile UI code true to a Figma design.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"text/tabwriter"

	"github.com/OneXeor-Dev/plumb/internal/config"
	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
	"github.com/OneXeor-Dev/plumb/internal/match"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `plumb keeps mobile UI code true to a Figma design.

Usage:
  plumb matrix (--figma <file-key>:<node-id>[,<node-id>...] | --figma <url> | --figma-json <file>) [--repo <dir>]... [--expand] [--variables <file>] [--config <file>] [--json] [--refresh]
  plumb check --plan <file> [--repo <dir>]... [--config <file>] [--json]
  plumb discover [--repo <dir>]... [--config <file>] [--json]
  plumb mcp          (MCP server over stdio: plumb_matrix, plumb_check, plumb_discover)
  plumb scaffold --platform compose|swiftui (--figma <ref> | --figma-json <file>) [--expand]
  plumb version

A plan is the JSON of plumb matrix with anchors filled ("path/File.kt#Symbol")
and, optionally, a token chosen per prop and platform ("plan": {"ios": "Spacing.md"}).
check exits 1 when it finds a difference.

--config names a design-system contract (default: plumb.toml at the root of
the first --repo, when present): the files of each design-system role, Figma
components mapped to code components, and the off-scale policy.

FIGMA_TOKEN must hold a Figma personal access token for --figma.
`

func init() {
	// `go install` builds carry the module version instead of ldflags.
	if info, ok := debug.ReadBuildInfo(); ok && version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = strings.TrimPrefix(info.Main.Version, "v")
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "matrix":
		return runMatrix(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "discover":
		return runDiscover(args[1:], stdout, stderr)
	case "mcp":
		return runMCP(args[1:], os.Stdin, stdout, stderr)
	case "scaffold":
		return runScaffold(args[1:], stdout, stderr)
	case "version", "--version":
		fmt.Fprintln(stdout, version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "plumb: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// Source describes where the Figma data came from.
type Source struct {
	FigmaKey string   `json:"figma_key,omitempty"`
	Nodes    []string `json:"nodes"`
	Version  string   `json:"version,omitempty"`
	Cache    string   `json:"cache,omitempty"`
}

// MatrixOutput is the JSON document `plumb matrix --json` prints.
type MatrixOutput struct {
	Schema       int                 `json:"schema"`
	Source       Source              `json:"source"`
	Discovery    []discover.Entry    `json:"discovery"`
	Situations   []match.Situation   `json:"situations"`
	Elements     []match.Element     `json:"elements"`
	Drift        []match.Drift       `json:"drift"`
	DSCandidates []match.DSCandidate `json:"ds_candidates"`
	// Contract is the design-system contract file used, Warnings what it
	// reported (nearest tokens, unmapped components, off-scale values).
	Contract string          `json:"contract,omitempty"`
	Warnings []match.Warning `json:"warnings,omitempty"`
}

func runMatrix(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("matrix", flag.ContinueOnError)
	fs.SetOutput(stderr)
	ref := fs.String("figma", "", "<file-key>:<node-id>[,<node-id>...] or a Figma URL")
	file := fs.String("figma-json", "", "saved GET /v1/files/:key/nodes response")
	asJSON := fs.Bool("json", false, "print JSON")
	refresh := fs.Bool("refresh", false, "ignore cached Figma nodes")
	var repos repoList
	fs.Var(&repos, "repo", "repository whose design system the values are matched to; repeat for a design system split across repositories (default .)")
	expand := fs.Bool("expand", false, "also report layers inside component instances")
	varsFile := fs.String("variables", "", "JSON object of Figma variable name -> value (e.g. saved get_variable_defs output); names properties bound to variables")
	cfgPath := fs.String("config", "", "design-system contract (default: plumb.toml at the root of the first --repo, when present)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if (*ref == "") == (*file == "") {
		fmt.Fprintln(stderr, "plumb matrix: pass exactly one of --figma or --figma-json")
		return 2
	}

	resp, ids, src, err := load(*ref, *file, *refresh)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	elements, err := figma.Elements(resp, ids, *expand)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	if *varsFile != "" {
		vars, err := figma.LoadVariables(*varsFile)
		if err != nil {
			fmt.Fprintln(stderr, "plumb:", err)
			return 2
		}
		vars.Name(elements)
	}
	if !repos.valid("plumb matrix", stderr) {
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
	m := match.Build(elements, rep)
	out := MatrixOutput{Schema: 1, Source: src, Discovery: rep.Summary, Situations: m.Situations,
		Elements: m.Elements, Drift: m.Drift, DSCandidates: m.DSCandidates, Contract: contract, Warnings: m.Warnings}
	if out.Situations == nil {
		out.Situations = []match.Situation{}
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintln(stderr, "plumb:", err)
			return 2
		}
		return 0
	}
	printText(stdout, out)
	return 0
}

// applyContract loads the design-system contract (the --config file, else
// plumb.toml at the repository root) and applies it to the discovery
// report. It returns the config path used, "" when there is none.
func applyContract(path, root string, rep *discover.Report) (string, error) {
	if path == "" {
		path = config.Find(root)
	}
	if path == "" {
		return "", nil
	}
	cfg, err := config.Load(path)
	if err != nil {
		return "", err
	}
	ct, err := cfg.Contract(root)
	if err != nil {
		return "", err
	}
	return path, rep.Apply(ct)
}

func load(ref, file string, refresh bool) (*figma.NodesResponse, []string, Source, error) {
	if file != "" {
		resp, err := figma.LoadFile(file)
		if err != nil {
			return nil, nil, Source{}, err
		}
		ids := figma.SortedIDs(resp)
		return resp, ids, Source{Nodes: ids, Version: resp.Version}, nil
	}
	key, ids, err := figma.ParseRef(ref)
	if err != nil {
		return nil, nil, Source{}, err
	}
	client, err := figma.NewClient()
	if err != nil {
		return nil, nil, Source{}, err
	}
	client.Refresh = refresh
	res, err := client.Fetch(context.Background(), key, ids)
	if err != nil {
		return nil, nil, Source{}, err
	}
	return res.Response, ids, Source{FigmaKey: key, Nodes: ids, Version: res.Response.Version, Cache: res.Cache}, nil
}

func printText(w io.Writer, out MatrixOutput) {
	if out.Source.Cache != "" {
		fmt.Fprintf(w, "figma: %s %s (version %s, cache %s)\n", out.Source.FigmaKey, strings.Join(out.Source.Nodes, ","), out.Source.Version, out.Source.Cache)
	}
	platforms := []discover.Platform{}
	seen := map[discover.Platform]bool{}
	byPlatform := map[discover.Platform][]string{}
	for _, s := range out.Situations {
		if !seen[s.Platform] {
			seen[s.Platform] = true
			platforms = append(platforms, s.Platform)
		}
		byPlatform[s.Platform] = append(byPlatform[s.Platform], string(s.Category)+"="+s.Situation)
	}
	if len(platforms) == 0 {
		fmt.Fprintln(w, "situation: no Android or iOS sources in the repo; values only")
	}
	for _, p := range platforms {
		fmt.Fprintf(w, "situation %s: %s\n", p, strings.Join(byPlatform[p], "  "))
	}
	fmt.Fprintln(w)

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	header := "element\tid\tprop\tfigma"
	for _, p := range platforms {
		header += "\t" + string(p)
	}
	fmt.Fprintln(tw, header)
	var questions []string
	for _, el := range out.Elements {
		if len(el.Props) == 0 {
			fmt.Fprintf(tw, "%s\t%s\t(%s)\t%s\n", el.Path, el.ID, el.Kind, strings.Repeat("\t", len(platforms)))
			continue
		}
		for i, p := range el.Props {
			path, id := el.Path, el.ID
			if i > 0 {
				path, id = "", ""
			}
			figmaCell := p.Value
			if p.FigmaName != "" {
				figmaCell = p.FigmaName + " " + p.Value
			} else if p.VariableID != "" {
				figmaCell = p.Value + " (variable name unavailable)"
			}
			line := fmt.Sprintf("%s\t%s\t%s\t%s", path, id, p.Prop.Prop, figmaCell)
			for _, pl := range platforms {
				ref := p.Refs[pl]
				line += "\t" + refCell(ref)
				if ref != nil && (ref.Match == match.OffScale || ref.Match == match.Ambiguous) {
					questions = append(questions, fmt.Sprintf("%s %s %s = %s on %s: %s", el.Path, el.ID, p.Prop.Prop, p.Value, pl, question(ref)))
				}
			}
			fmt.Fprintln(tw, line)
		}
	}
	_ = tw.Flush()

	if len(out.Drift) > 0 {
		fmt.Fprintln(w, "\ndrift (same name, different value):")
		for _, d := range out.Drift {
			fmt.Fprintf(w, "  %s %s figma %s, %s %s = %s (%s:%d)\n", d.Category, d.FigmaName, d.FigmaValue, d.Platform, d.Token, d.CodeValue, d.File, d.Line)
		}
	}
	if len(questions) > 0 {
		fmt.Fprintln(w, "\nquestions:")
		for _, q := range questions {
			fmt.Fprintln(w, "  "+q)
		}
	}
	if len(out.DSCandidates) > 0 {
		fmt.Fprintln(w, "\nrepeated values with no design system (candidates):")
		for _, c := range out.DSCandidates {
			fmt.Fprintf(w, "  %s %s on %s\n", c.Category, c.Value, strings.Join(c.Nodes, ", "))
		}
	}
	if out.Contract != "" {
		printWarnings(w, out.Contract, out.Warnings)
	}
}

// printWarnings prints the contract summary: counts per warning kind, then
// one line per warning (an unmapped component once, with its elements).
func printWarnings(w io.Writer, contract string, warnings []match.Warning) {
	count := map[string]int{}
	var lines []string
	unmapped := map[string][]string{}
	var unmappedOrder []string
	for _, x := range warnings {
		switch x.Kind {
		case match.WarnNearest:
			count[x.Kind]++
			lines = append(lines, fmt.Sprintf("  nearest     %s %s %s = %s on %s: %s %s", x.Path, x.ElementID, x.Prop, x.Value, x.Platform, x.Token, x.CodeValue))
		case match.WarnOffScale:
			count[x.Kind]++
			lines = append(lines, fmt.Sprintf("  off-scale   %s %s %s = %s on %s: no token of the role (policy error)", x.Path, x.ElementID, x.Prop, x.Value, x.Platform))
		case match.WarnNotMapped:
			if _, ok := unmapped[x.Value]; !ok {
				unmappedOrder = append(unmappedOrder, x.Value)
				count[x.Kind]++
			}
			unmapped[x.Value] = append(unmapped[x.Value], x.ElementID)
		}
	}
	for _, name := range unmappedOrder {
		lines = append(lines, fmt.Sprintf("  not mapped: %s (%s)", name, strings.Join(unmapped[name], ", ")))
	}
	fmt.Fprintf(w, "\ncontract %s: nearest %d, not mapped %d, off-scale %d\n", contract,
		count[match.WarnNearest], count[match.WarnNotMapped], count[match.WarnOffScale])
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}

func refCell(ref *match.Ref) string {
	switch {
	case ref == nil:
		return ""
	case ref.Match == match.ByName || ref.Match == match.ByValue || ref.Match == match.Nearest || ref.Match == match.Mapped:
		return ref.Token + " (" + ref.Match + ")"
	default:
		return ref.Match
	}
}

func question(ref *match.Ref) string {
	var c []string
	for _, x := range ref.Candidates {
		c = append(c, strings.TrimSpace(x.Token+" "+x.Value))
	}
	if ref.Match == match.OffScale {
		if len(c) == 0 {
			return "no token has this value"
		}
		return "no token has this value; nearest " + strings.Join(c, " | ")
	}
	if len(c) == 1 {
		return "possible name, confirm it in the plan: " + c[0]
	}
	return "several fit: " + strings.Join(c, " | ")
}

// repoList is a repeatable --repo flag.
type repoList []string

func (r *repoList) String() string { return strings.Join(*r, ",") }

func (r *repoList) Set(v string) error {
	*r = append(*r, v)
	return nil
}

func (r repoList) roots() []string {
	if len(r) == 0 {
		return []string{"."}
	}
	return r
}

func (r repoList) valid(cmd string, stderr io.Writer) bool {
	for _, root := range r.roots() {
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			fmt.Fprintf(stderr, "%s: %s is not a directory\n", cmd, root)
			return false
		}
	}
	return true
}

func runDiscover(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("discover", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var repos repoList
	fs.Var(&repos, "repo", "repository root; repeat for several (default .)")
	asJSON := fs.Bool("json", false, "print JSON")
	cfgPath := fs.String("config", "", "design-system contract (default: plumb.toml at the root of the first --repo, when present)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !repos.valid("plumb discover", stderr) {
		return 2
	}
	rep, err := discover.Repo(repos.roots()...)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	if _, err := applyContract(*cfgPath, repos.roots()[0], rep); err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(struct {
			Schema int `json:"schema"`
			*discover.Report
		}{1, rep}); err != nil {
			fmt.Fprintln(stderr, "plumb:", err)
			return 2
		}
		return 0
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "platform\tcategory\tstatus\tcount\tfiles")
	for _, e := range rep.Summary {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\n", e.Platform, e.Category, e.Status, e.Count, strings.Join(e.Files, ", "))
	}
	_ = tw.Flush()
	fmt.Fprintln(stdout)
	tw = tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "platform\tcategory\ttoken\tvalue\tmode\tat")
	for _, t := range rep.Tokens {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s:%d\n", t.Platform, t.Category, t.Qualified, t.Value, t.Mode, t.File, t.Line)
	}
	_ = tw.Flush()
	if len(rep.Unresolved) > 0 {
		fmt.Fprintln(stdout, "\nnot evaluated:")
		for _, u := range rep.Unresolved {
			fmt.Fprintf(stdout, "  %s %s %s (%s:%d): %s\n", u.Platform, u.Category, u.Name, u.File, u.Line, u.Reason)
		}
	}
	return 0
}
