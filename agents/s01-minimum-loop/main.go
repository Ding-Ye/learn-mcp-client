package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
)

func main() {
	verbose := flag.Bool("v", false, "print per-step trace")
	maxSteps := flag.Int("max-steps", 5, "hard cap on agent steps")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(),
			"usage: s01 [-v] [-max-steps N] \"<prompt>\"\n\n"+
				"  s01 is a teaching toy: no real LLM, no real MCP server.\n"+
				"  A scripted provider emits chunks that mimic OpenAI's stream;\n"+
				"  a Go map plays the role of MCP tools.\n\n"+
				"  Try:  s01 -v \"list the files in /tmp\"\n")
	}
	flag.Parse()

	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	prompt := strings.Join(flag.Args(), " ")

	// Scripted scenario: model asks for `list_files(path:/tmp)`, sees the
	// observation, then issues a final reply.
	stub := &StubProvider{Scripts: [][]ChatChunk{
		{
			{Role: "assistant", ToolCalls: []ToolCallDelta{{Index: 0, ID: "call_1", Name: "list_files", ArgsDelta: `{"path":"/tmp"}`}}},
			{Done: true},
		},
		{
			{Role: "assistant", ContentDelta: "I found three files in /tmp: a.txt, b.log, c.tmp."},
			{Done: true},
		},
	}}

	tools := map[string]func(args map[string]any) string{
		"list_files": func(args map[string]any) string {
			path := fmt.Sprintf("%v", args["path"])
			return fmt.Sprintf("(stub) %s contains 3 entries: a.txt b.log c.tmp", path)
		},
	}

	loop := &Loop{
		Provider: stub,
		Tools:    tools,
		MaxSteps: *maxSteps,
		Verbose:  *verbose,
	}

	final, msgs, err := loop.Run(context.Background(), prompt)
	if err != nil {
		log.Fatalf("loop: %v", err)
	}

	if !*verbose {
		fmt.Println(final)
		return
	}

	fmt.Printf("\nfinal: %s\nmessages:\n", final)
	for i, m := range msgs {
		fmt.Printf("  [%d] role=%-9s content=%q tools=%d\n",
			i, m.Role, truncate(m.Content, 60), len(m.ToolCalls))
	}
}
