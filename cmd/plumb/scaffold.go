package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/OneXeor-Dev/plumb/internal/figma"
	"github.com/OneXeor-Dev/plumb/internal/scaffold"
)

func runScaffold(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("scaffold", flag.ContinueOnError)
	fs.SetOutput(stderr)
	platform := fs.String("platform", "", "compose or swiftui")
	ref := fs.String("figma", "", "<file-key>:<node-id>[,<node-id>...] or a Figma URL")
	file := fs.String("figma-json", "", "saved GET /v1/files/:key/nodes response")
	refresh := fs.Bool("refresh", false, "ignore cached Figma nodes")
	expand := fs.Bool("expand", false, "also read styles inside component instances")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *platform != scaffold.Compose && *platform != scaffold.SwiftUI {
		fmt.Fprintln(stderr, "plumb scaffold: --platform must be compose or swiftui")
		return 2
	}
	if (*ref == "") == (*file == "") {
		fmt.Fprintln(stderr, "plumb scaffold: pass exactly one of --figma or --figma-json")
		return 2
	}
	resp, ids, _, err := load(*ref, *file, *refresh)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	els, err := figma.Elements(resp, ids, *expand)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	conflicts, err := scaffold.Write(stdout, *platform, els)
	if err != nil {
		fmt.Fprintln(stderr, "plumb:", err)
		return 2
	}
	for _, c := range conflicts {
		fmt.Fprintf(stderr, "plumb scaffold: %s left out, styles with different values share the name: %s\n", c.Ident, strings.Join(c.Styles, "; "))
	}
	return 0
}
