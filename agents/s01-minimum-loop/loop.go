package main

import (
	"context"
	"encoding/json"
	"fmt"
)

// Loop is the smallest version of mcp-client's Agent loop, mapped onto
// huggingface/mcp-client/src/Agent.ts L23-L120. One provider, a map of
// tool functions (in lieu of real MCP servers), a hard step cap.
type Loop struct {
	Provider ChatProvider
	Tools    map[string]func(args map[string]any) string
	MaxSteps int
	Verbose  bool
}

// Run drives one user prompt to completion. Each step:
//   1. ChatStream over the running messages slice
//   2. Aggregate chunks into one assistant Message (s05 splits this out)
//   3. If no tool calls → loop exits (we've got the final answer)
//   4. For each tool call → dispatch, append `role:"tool"` message
//   5. Repeat
func (l *Loop) Run(ctx context.Context, userPrompt string) (string, []Message, error) {
	if l.MaxSteps <= 0 {
		l.MaxSteps = 10
	}

	messages := []Message{
		{Role: "user", Content: userPrompt},
	}

	for step := 1; step <= l.MaxSteps; step++ {
		assistant, err := l.aggregateOneTurn(ctx, messages)
		if err != nil {
			return "", messages, fmt.Errorf("step %d: %w", step, err)
		}
		messages = append(messages, assistant)

		if l.Verbose {
			fmt.Printf("[step %d] assistant.content=%q tool_calls=%d\n",
				step, truncate(assistant.Content, 80), len(assistant.ToolCalls))
		}

		// No tool calls = final answer reached.
		if len(assistant.ToolCalls) == 0 {
			return assistant.Content, messages, nil
		}

		// Dispatch each tool call serially. mcp-client also runs them
		// serially (`for await` over finalToolCalls); parallel dispatch is
		// an exercise (App. B #1).
		for _, tc := range assistant.ToolCalls {
			args := parseArgs(tc.Function.Arguments)
			toolMsg := Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
			}
			fn, ok := l.Tools[tc.Function.Name]
			if !ok {
				toolMsg.Content = fmt.Sprintf("Error: unknown tool %q", tc.Function.Name)
			} else {
				toolMsg.Content = fn(args)
			}
			messages = append(messages, toolMsg)

			if l.Verbose {
				fmt.Printf("[step %d]  tool %s(%v) -> %s\n",
					step, tc.Function.Name, args, truncate(toolMsg.Content, 80))
			}
		}
	}

	return "", messages, fmt.Errorf("hit MaxSteps=%d without a final answer", l.MaxSteps)
}

// aggregateOneTurn streams one chat completion and assembles a single
// assistant message. s05 expands this into a standalone Aggregator with
// abort-signal support and the exitIfFirstChunkNoTool short-circuit.
func (l *Loop) aggregateOneTurn(ctx context.Context, messages []Message) (Message, error) {
	stream := l.Provider.ChatStream(messages)
	out := Message{Role: "assistant"}
	calls := map[int]*ToolCall{}
	args := map[int]string{}

	for chunk := range stream {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if chunk.Err != nil {
			return out, chunk.Err
		}
		if chunk.Role != "" {
			out.Role = chunk.Role
		}
		out.Content += chunk.ContentDelta

		// Merge tool-call deltas by index. The first chunk for a given
		// index carries id+name; subsequent chunks carry just argsDelta.
		for _, d := range chunk.ToolCalls {
			if _, ok := calls[d.Index]; !ok {
				calls[d.Index] = &ToolCall{
					ID:       d.ID,
					Type:     "function",
					Function: ToolCallFunc{Name: d.Name},
				}
			}
			args[d.Index] += d.ArgsDelta
		}

		if chunk.Done {
			break
		}
	}

	// Finalise tool calls in index order.
	for i := 0; ; i++ {
		tc, ok := calls[i]
		if !ok {
			break
		}
		tc.Function.Arguments = args[i]
		out.ToolCalls = append(out.ToolCalls, *tc)
	}

	return out, nil
}

func parseArgs(s string) map[string]any {
	if s == "" {
		return map[string]any{}
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(s), &m)
	return m
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
