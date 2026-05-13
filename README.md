# learn-mcp-client

> 🇨🇳 [中文版](./README.md) · 🇺🇸 [English](./README.en.md)

用 Go 从零渐进式重写 [huggingface.js / packages/mcp-client](https://github.com/huggingface/huggingface.js/tree/main/packages/mcp-client) 的核心机制。一个 MCP 协议客户端 + 流式 ChatCompletion + 多服务器 Agent 循环，全部加起来上游 ~1K LOC TypeScript；我们用 ~2.5K LOC Go 把它分解成 8 节课 + 集成 + 2 附录。

由 Anthropic 的 [`learn-repo-generator`](https://github.com/anthropics/claude-code) skill 生成。

> 上游 SHA: `171d46c` · 上游 LOC: ~1K TS · 章节数: 8 + 集成 + 2 附录

## Quickstart

```bash
git clone https://github.com/Ding-Ye/learn-mcp-client
cd learn-mcp-client/agents/s01-minimum-loop
go test ./...
go run . -v "list the files in /tmp"
```

无需 API key 或 MCP server —— s01 配的是脚本化 `StubProvider` + Go `map` 模拟工具。s05 开始接真 HTTP，s02 起接真 MCP 协议。

## 课程表

| # | 章节 | 教什么 | 状态 |
|---|---|---|---|
| s01 | [最小 Agent 循环](./docs/zh/s01-minimum-loop.md) | stub stream + index-keyed tool_call merge | ✅ |
| s02 | 传输层抽象（stdio/sse/http） | `Transport` interface + ServerConfig sum type | ⏳ |
| s03 | 工具发现与注册 | `listTools` + tool→server 映射 | ⏳ |
| s04 | 工具调用与结果格式化 | `callTool` + `ResultFormatter` 多类型内容 | ⏳ |
| s05 | 流式响应与 tool_call 聚合 | OpenAI-compat stream + abort | ⏳ |
| s06 | 多服务器 Agent 循环 | Agent.ts 等价 | ⏳ |
| s07 | 退出循环工具 | `task_complete` / `ask_question` 哨兵 | ⏳ |
| s08 | CLI REPL + AbortSignal | cli.ts 等价 | ⏳ |
| s_full | 端到端集成 | 跑通 fake MCP + fake LLM 一条完整 user prompt | ⏳ |
| 附录 A | MCP 协议入门 | JSON-RPC over transport / tools.list / tools.call | ⏳ |
| 附录 B | 上游源码导读地图 | 7 个文件阅读顺序 + 4 道练习 | ⏳ |

## 致谢

- [huggingface/huggingface.js](https://github.com/huggingface/huggingface.js) — 上游
- [shareAI-lab/learn-claude-code](https://github.com/shareAI-lab/learn-claude-code) — 教学法蓝本
- Anthropic Claude Code + `learn-repo-generator` skill

## 协议

MIT (与上游一致). 见 [LICENSE](./LICENSE) 和 [NOTICE](./NOTICE).
