# s01 · Minimum Agent Loop / 最小 Agent 循环

> Scope · 范围: the smallest version of huggingface/mcp-client's Agent loop
> (`Agent.ts` L23-L120). One ChatProvider, a `map[string]func` for tools,
> hard step cap, index-keyed tool-call aggregation.

## Run

```bash
go test -count=1 ./...
go run . -v "list the files in /tmp"
```

Expected: 4-message trace ending in `"I found three files in /tmp: …"`. No
network, no API key — `StubProvider` replays scripted chunks.

## Files

| file | purpose |
|---|---|
| `types.go` | `Message`, `ToolCall`, `ChatChunk`, `ChatProvider` interface. Same names as upstream. |
| `provider_stub.go` | `StubProvider`: replays scripted batches. s05 replaces with HTTP. |
| `loop.go` | `Loop.Run` + `aggregateOneTurn` (index-keyed merge of tool_call deltas). |
| `main.go` | CLI driver with a baked-in `list_files` demo. |
| `loop_test.go` | 5 tests including the multi-chunk tool-call merge. |

## What it teaches

1. **Chat completion is a stream of deltas.** Tool calls aren't atomic — `id`/`name` arrive in chunk 1, arguments are *string-concatenated* across N chunks (keyed by `index`, not `id`). `TestAggregator_MergesToolCallChunks` proves it.
2. **The agent loop terminates on "no more tool calls."** Upstream has no explicit `final_answer` tool — the absence of `tool_calls` in the assistant message *is* the signal. Exit-loop tools (s07) are an optional refinement.
3. **`role: "tool"` is a distinct message role.** Each tool result goes back as its own message keyed by `tool_call_id`. Beginners often try to stash it in `content`; that won't work with OpenAI-shape APIs.

## Deliberately missing
- Real MCP servers / transports → s02
- Tool discovery (listTools) → s03
- Real tool invocation + multi-content result formatter → s04
- HTTP-backed streaming → s05
- System prompt + multi-server orchestration → s06
- Exit-loop sentinel tools → s07
- CLI REPL with AbortSignal → s08

## Upstream reading

This session mirrors:
- `packages/mcp-client/src/Agent.ts` L23-L120 — Agent loop skeleton
- `packages/mcp-client/src/McpClient.ts` L118-L205 — chunk aggregator (also studied deeper in s05)

See `docs/{zh,en}/s01-minimum-loop.md` § 6 for the annotated excerpt.
