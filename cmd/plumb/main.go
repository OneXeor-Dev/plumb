// Command plumb keeps mobile UI code true to a Figma design.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/OneXeor-Dev/plumb/internal/discover"
	"github.com/OneXeor-Dev/plumb/internal/figma"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `plumb keeps mobile UI code true to a Figma design.

Usage:
  plumb matrix (--figma <file-key>:<node-id>[,<node-id>...] | --figma <url> | --figma-json <file>) [--json] [--refresh]
  plumb discover [--repo <dir>] [--json]
  plumb version

FIGMA_TOKEN must hold a Figma personal access token for --figma.
`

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
	case "discover":
		return runDiscover(args[1:], stdout, stderr)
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
	Schema   int             `json:"schema"`
	Source   Source          `json:"source"`
	Elements []figma.Element `json:"elements"`
}

func runMatrix(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("matrix", flag.ContinueOnError)
	fs.SetOutput(stderr)
	ref := fs.String("figma", "", "<file-key>:<node-id>[,<node-id>...] or a Figma URL")
	file := fs.String("figma-json", "", "saved GET /v1/files/:key/nodes response")
	asJSON := fs.Bool("json", false, "print JSON")
	refresh := fs.Bool("refresh", false, "ignore cached Figma nodes")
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
	elements, err := figma.Elements(resp, ids)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	out := MatrixOutput{Schema: 1, Source: src, Elements: elements}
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
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "element\tid\tkind\tprop\tvalue\tfigma name")
	for _, el := range out.Elements {
		if len(el.Props) == 0 {
			fmt.Fprintf(tw, "%s\t%s\t%s\t\t\t\n", el.Path, el.ID, el.Kind)
			continue
		}
		for i, p := range el.Props {
			path, id, kind := el.Path, el.ID, string(el.Kind)
			if i > 0 {
				path, id, kind = "", "", ""
			}
			name := p.FigmaName
			if name == "" && p.VariableID != "" {
				name = "variable " + p.VariableID + " (name unavailable)"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", path, id, kind, p.Prop, p.Value, name)
		}
	}
	_ = tw.Flush()
}

func runDiscover(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("discover", flag.ContinueOnError)
	fs.SetOutput(stderr)
	repo := fs.String("repo", ".", "repository root")
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if st, err := os.Stat(*repo); err != nil || !st.IsDir() {
		fmt.Fprintf(stderr, "plumb discover: %s is not a directory\n", *repo)
		return 2
	}
	rep, err := discover.Repo(*repo)
	if err != nil {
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
