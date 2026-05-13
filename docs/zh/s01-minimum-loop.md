# s01 · 最小 Agent 循环

> 范围: huggingface/mcp-client 的 Agent loop（`Agent.ts` L23-L120）的最小可教学版本。一个 ChatProvider，一个 `map[string]func` 当工具，硬步数上限，按 index 聚合 tool_call。

## 问题

mcp-client 是什么？读 README 你会得到"MCP 客户端 + Agent CLI"。读源码你立刻撞上三个东西：
1. `chatCompletionStream` 流式返回 deltas；
2. `tool_calls[i]` 跨 chunk 拼接（按 `index` 而非 `id`！）；
3. Agent 退出条件是"上一个 assistant 消息没有 tool_calls"——没有 `final_answer` 工具。

这三个机制如果不拆开，会让人一直绕在"为什么模型说了空 content 但程序没退出"的怪问题里。s01 把这三件事浓缩到 ~250 行 Go：一个 `Loop.Run`，一个 `aggregateOneTurn`，没了。

## 解决方案

`ChatProvider` 是一个 `ChatStream(messages) <-chan ChatChunk` 接口。s01 配 `StubProvider`（脚本化），s05 才接 OpenAI 兼容的真实流。

Agent 循环每一步：
1. `aggregateOneTurn`：消费 chunk 流，按 index merge tool_call。
2. 把得到的 assistant message append 到 messages。
3. 如果它没有 tool_calls → 收工，返回 content。
4. 否则把每个 tool call 派发给 `Tools[name]`，append 一条 `role:"tool"` 消息，继续下一步。

## 工作原理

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

`aggregateOneTurn` 的 chunk merge 是这一节的核心：

```go
for chunk := range stream {
    out.Content += chunk.ContentDelta
    for _, d := range chunk.ToolCalls {
        if _, ok := calls[d.Index]; !ok {
            calls[d.Index] = &ToolCall{
                ID:       d.ID,            // 仅第一块有
                Type:     "function",
                Function: ToolCallFunc{Name: d.Name},
            }
        }
        args[d.Index] += d.ArgsDelta       // 字符串拼接，后续 JSON.Unmarshal
    }
    if chunk.Done {
        break
    }
}
```

注意点：
- **key 是 index，不是 id。** `id` 只在第一块出现，后续块的 `tool_calls[i].id` 是空的。如果你按 id 去 group，碰到模型多个并发 tool call 时会丢数据。`TestAggregator_MergesToolCallChunks` 是这条 invariant 的回归测试。
- **arguments 是字符串拼接，不是 JSON 合并。** OpenAI 把 `{"a":"hello","b":"world"}` 拆成 `{"a"`, `:"hello",`, `"b":"world"}` 三段流回来；只有全部到齐后才能 `json.Unmarshal`。这是 OpenAI 的协议约定，所有兼容厂商都遵守。
- **退出靠"没有 tool_calls"，不是 final_answer。** 这跟 smolagents / Anthropic 风格不同——这俩都有显式 `final_answer` 工具。mcp-client 走的是 OpenAI native 风格：assistant 不再叫工具 = 收工。

## 与上一节的变化

s01 是种子，没有 diff。

## 动手试一试

```bash
cd agents/s01-minimum-loop
go test -count=1 ./...
go run . -v "list the files in /tmp"
```

期望:
```
[step 1] assistant.content="" tool_calls=1
[step 1]  tool list_files(map[path:/tmp]) -> (stub) /tmp contains 3 entries: a.txt b.log c.tmp
[step 2] assistant.content="I found three files in /tmp: a.txt, b.log, c.tmp." tool_calls=0

final: I found three files in /tmp: a.txt, b.log, c.tmp.
```

实验：把 stub script 改成永远 emit tool_call、永不 emit final content，观察 MaxSteps fallback。

## 上游源码阅读

完整片段 → `upstream-readings/s01-agent-loop.ts`

对照表：

| s01 (Go) | upstream (TypeScript) |
|---|---|
| `Loop.Run(ctx, userPrompt)` | `Agent.run(input, opts)` — `Agent.ts` L67-L120 |
| `aggregateOneTurn` | `processSingleTurnWithTools` — `McpClient.ts` L118-L205 |
| `out.Content += chunk.ContentDelta` | `message.content += delta.content` — `McpClient.ts` L162 |
| `args[d.Index] += d.ArgsDelta` | `finalToolCalls[i].function.arguments += toolCall.function.arguments` — `McpClient.ts` L176-L178 |
| `len(tool_calls) == 0 → return` | `currentLast.role !== "tool" && nextTurnShouldCallTools → return` — `Agent.ts` L100+ |

阅读笔记：
1. **AsyncGenerator vs Go channel.** 上游用 `async function*` 流式 yield 事件；我们用 `<-chan ChatChunk`。s05 会把单个 `aggregateOneTurn` 替换成"把 chunk 实时转发给上层"的版本，那时这种区别才有意义。
2. **`exitIfFirstChunkNoTool` 不在 s01。** 这是一个性能优化（上一轮的最后一条是 tool 时，期望本轮一定要继续 tool call；如果前两 chunk 没 tool 就立即退出）。s05 会加。
3. **AbortSignal 不在 s01。** 我们传 `context.Context`，但在 chunk 循环里只检查了 `ctx.Err()`。s08 会做完整的信号 propagation。
4. **没有 system prompt。** 上游有一个 DEFAULT_SYSTEM_PROMPT（"You are an agent…"）；s06 加。
5. **没有 multiple servers。** s06 会教 `clientByTool map[string]*Client`，把 tool 名映射到对应 MCP 服务器。
6. **`Symbol.dispose` 跳过。** 上游用 TS 的 dispose protocol；Go 直接 `Close()`。
