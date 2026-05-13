package main

import (
	"context"
	"strings"
	"testing"
)

func TestRun_NoToolCalls_Terminates(t *testing.T) {
	stub := &StubProvider{Scripts: [][]ChatChunk{
		{
			{Role: "assistant", ContentDelta: "hi there"},
			{Done: true},
		},
	}}
	l := &Loop{Provider: stub, MaxSteps: 3}
	ans, msgs, err := l.Run(context.Background(), "hi")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if ans != "hi there" {
		t.Fatalf("want %q, got %q", "hi there", ans)
	}
	if len(msgs) != 2 {
		t.Fatalf("want 2 messages (user + assistant), got %d", len(msgs))
	}
}

func TestRun_ToolCallThenFinal(t *testing.T) {
	stub := &StubProvider{Scripts: [][]ChatChunk{
		{
			{Role: "assistant", ToolCalls: []ToolCallDelta{{Index: 0, ID: "c1", Name: "echo", ArgsDelta: `{"msg":"hi"}`}}},
			{Done: true},
		},
		{
			{Role: "assistant", ContentDelta: "got: hi"},
			{Done: true},
		},
	}}
	l := &Loop{
		Provider: stub,
		Tools: map[string]func(map[string]any) string{
			"echo": func(a map[string]any) string { return "(stub) echoed " + a["msg"].(string) },
		},
		MaxSteps: 5,
	}
	ans, msgs, err := l.Run(context.Background(), "echo hi")
	if err != nil {
		t.Fatal(err)
	}
	if ans != "got: hi" {
		t.Fatalf("want got: hi, got %q", ans)
	}
	// Expect: user, assistant(toolcall), tool, assistant(final) = 4 messages.
	if len(msgs) != 4 {
		t.Fatalf("want 4 messages, got %d", len(msgs))
	}
	if msgs[2].Role != "tool" {
		t.Fatalf("message[2].Role = %q, want tool", msgs[2].Role)
	}
}

func TestRun_UnknownTool_LogsErrorObservation(t *testing.T) {
	stub := &StubProvider{Scripts: [][]ChatChunk{
		{
			{Role: "assistant", ToolCalls: []ToolCallDelta{{Index: 0, ID: "c1", Name: "ghost", ArgsDelta: `{}`}}},
			{Done: true},
		},
		{
			{Role: "assistant", ContentDelta: "sorry, tool failed"},
			{Done: true},
		},
	}}
	l := &Loop{Provider: stub, Tools: map[string]func(map[string]any) string{}, MaxSteps: 5}
	_, msgs, err := l.Run(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msgs[2].Content, "unknown tool") {
		t.Fatalf("expected unknown-tool error in observation, got %q", msgs[2].Content)
	}
}

func TestRun_MaxStepsFallback(t *testing.T) {
	// Provider always asks for a tool call, never produces a final.
	scripts := [][]ChatChunk{}
	for i := 0; i < 4; i++ {
		scripts = append(scripts, []ChatChunk{
			{Role: "assistant", ToolCalls: []ToolCallDelta{{Index: 0, ID: "c", Name: "noop", ArgsDelta: `{}`}}},
			{Done: true},
		})
	}
	l := &Loop{
		Provider: &StubProvider{Scripts: scripts},
		Tools:    map[string]func(map[string]any) string{"noop": func(map[string]any) string { return "" }},
		MaxSteps: 3,
	}
	_, _, err := l.Run(context.Background(), "loop")
	if err == nil || !strings.Contains(err.Error(), "MaxSteps=3") {
		t.Fatalf("expected MaxSteps=3 error, got %v", err)
	}
}

func TestAggregator_MergesToolCallChunks(t *testing.T) {
	// Single tool call delivered across 3 chunks (id+name on first; args
	// split across all three). Verifies the index-keyed aggregator.
	stub := &StubProvider{Scripts: [][]ChatChunk{
		{
			{ToolCalls: []ToolCallDelta{{Index: 0, ID: "c1", Name: "concat", ArgsDelta: `{"a"`}}},
			{ToolCalls: []ToolCallDelta{{Index: 0, ArgsDelta: `:"hello",`}}},
			{ToolCalls: []ToolCallDelta{{Index: 0, ArgsDelta: `"b":"world"}`}}},
			{Done: true},
		},
		{
			{Role: "assistant", ContentDelta: "done"},
			{Done: true},
		},
	}}
	captured := map[string]any{}
	l := &Loop{
		Provider: stub,
		Tools: map[string]func(map[string]any) string{
			"concat": func(a map[string]any) string {
				captured = a
				return "ok"
			},
		},
		MaxSteps: 3,
	}
	_, _, err := l.Run(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if captured["a"] != "hello" || captured["b"] != "world" {
		t.Fatalf("args merged incorrectly: %v", captured)
	}
}
