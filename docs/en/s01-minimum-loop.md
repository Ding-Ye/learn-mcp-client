# s01 · Minimum Agent Loop

> Scope: the smallest teachable version of huggingface/mcp-client's Agent loop (`Agent.ts` L23-L120). One ChatProvider, a `map[string]func` for tools, hard step cap, index-keyed tool_call aggregation.

## Problem

What *is* mcp-client? The README says "MCP client + Agent CLI." The source throws three things at you immediately:
1. `chatCompletionStream` returns deltas, not full messages.
2. `tool_calls[i]` is split across chunks — keyed by **`index`**, not `id`.
3. The agent's exit condition is "previous assistant message has no tool_calls" — there is no `final_answer` tool.

Without untangling these, you'll spin on "why didn't my program exit when the assistant said an empty content?" s01 distills the three to ~250 lines of Go: one `Loop.Run`, one `aggregateOneTurn`, done.

## Solution

`ChatProvider` is a `ChatStream(messages) <-chan ChatChunk` interface. s01 wires a `StubProvider` (scripted batches); s05 introduces a real OpenAI-compatible streaming HTTP backend.

Each agent step:
1. `aggregateOneTurn`: drain the chunk channel, merge tool_call deltas by `index`.
2. Append the resulting assistant message.
3. If it has no tool_calls → return its `content` as the final answer.
4. Otherwise dispatch each tool call to `Tools[name]`, append a `role:"tool"` message, loop.

## How It Works

```
                 ┌─────────────────────────────────┐
                 │  Loop.Run(ctx, userPrompt)      │
                 └────────────────┬────────────────┘
                                  │
                ┌─────────────────▼────────────────┐
                │ messages := [{role:user, ...}]    │
                │ for step := 1..MaxSteps           │
                └──┬────────────────────────────────┘
                   │
                   ▼
        ┌──────────────────────────┐
        │ aggregateOneTurn(msgs)   │  → assistant Message (content + tool_calls)
        └──┬───────────────────────┘
           │
   ┌───────▼─────────────────┐
   │ assistant.tool_calls empty? │
   └─┬───────────────────────┬───┘
     │yes                    │no
     ▼                       ▼
  return content    for each tool_call:
                       dispatch → append role:"tool" msg
                       continue loop
```

The chunk-merge logic is the heart of this session:

```go
for chunk := range stream {
    out.Content += chunk.ContentDelta
    for _, d := range chunk.ToolCalls {
        if _, ok := calls[d.Index]; !ok {
            calls[d.Index] = &ToolCall{
                ID:       d.ID,            // only on first chunk
                Type:     "function",
                Function: ToolCallFunc{Name: d.Name},
            }
        }
        args[d.Index] += d.ArgsDelta       // string concat; parse later
    }
    if chunk.Done {
        break
    }
}
```

Things to notice:
- **The key is `index`, not `id`.** `id` arrives only on the first chunk for a given tool call; later chunks have an empty id. If you group by id you lose data with parallel tool calls. `TestAggregator_MergesToolCallChunks` regresses this.
- **`arguments` is string-concatenated, not JSON-merged.** OpenAI streams `{"a":"hello","b":"world"}` as e.g. `{"a"`, `:"hello",`, `"b":"world"}` — three chunks. Only after the stream is complete can you `json.Unmarshal`. Every OpenAI-compatible provider honours this.
- **Exit-on-no-tool-calls.** Unlike smolagents / Anthropic, mcp-client has no explicit `final_answer` tool. "Assistant didn't ask for a tool" *is* the signal.

## What Changed

s01 is the seed — no diff.

## Try It

```bash
cd agents/s01-minimum-loop
go test -count=1 ./...
go run . -v "list the files in /tmp"
```

Expected:
```
[step 1] assistant.content="" tool_calls=1
[step 1]  tool list_files(map[path:/tmp]) -> (stub) /tmp contains 3 entries: a.txt b.log c.tmp
[step 2] assistant.content="I found three files in /tmp: a.txt, b.log, c.tmp." tool_calls=0

final: I found three files in /tmp: a.txt, b.log, c.tmp.
```

Experiment: change the stub to always emit tool_calls (never plain content) — watch the MaxSteps fallback fire.

## Upstream Source Reading

Full annotated excerpt → `upstream-readings/s01-agent-loop.ts`

Mapping:

| s01 (Go) | Upstream (TypeScript) |
|---|---|
| `Loop.Run(ctx, userPrompt)` | `Agent.run(input, opts)` — `Agent.ts` L67-L120 |
| `aggregateOneTurn` | `processSingleTurnWithTools` — `McpClient.ts` L118-L205 |
| `out.Content += chunk.ContentDelta` | `message.content += delta.content` — `McpClient.ts` L162 |
| `args[d.Index] += d.ArgsDelta` | `finalToolCalls[i].function.arguments += toolCall.function.arguments` — `McpClient.ts` L176-L178 |
| `len(tool_calls) == 0 → return` | `currentLast.role !== "tool" && nextTurnShouldCallTools → return` — `Agent.ts` L100+ |

Reading notes:
1. **AsyncGenerator vs Go channel.** Upstream yields events via `async function*`; we use `<-chan ChatChunk`. s05 will switch from "aggregate to a single Message" to "forward chunks to the caller" — that's when the model difference matters.
2. **`exitIfFirstChunkNoTool` is not in s01.** It's a perf hint (if last message was a tool result, the next turn *must* call a tool; bail early if chunks 1-2 don't show one). s05 adds it.
3. **AbortSignal is light in s01.** We pass `context.Context` and check `ctx.Err()` in the chunk loop. s08 does full signal propagation.
4. **No system prompt yet.** Upstream has `DEFAULT_SYSTEM_PROMPT` ("You are an agent…"); s06 adds it.
5. **Single server only.** s03 introduces `clientByTool map[string]*Client` for multi-server routing.
6. **`Symbol.dispose` skipped.** Upstream uses TS's dispose protocol; Go just calls `Close()`.
