// Source: packages/mcp-client/src/Agent.ts @ 171d46c
// + packages/mcp-client/src/McpClient.ts L118-L205
// Upstream license: MIT (Hugging Face, 2023)
//
// Our s01 mirrors these two pieces. Annotations (// (s01) …) map each
// chunk to the corresponding Go in agents/s01-minimum-loop/.

// ────────────────────────────────────────────────────────────────────
// Agent.ts — the loop. Compare with Loop.Run in loop.go.
// ────────────────────────────────────────────────────────────────────

export class Agent extends McpClient {
    // (s01) — system prompt + max-step cap. s01 omits the system prompt
    // (covered properly in s06); we keep MaxSteps via a CLI flag.
    private readonly messages: ChatCompletionInputMessage[] = [];
    private readonly servers: (ServerConfig | StdioServerParameters)[];

    constructor({ servers, prompt, ...mcpClientOpts }: {
        servers: (ServerConfig | StdioServerParameters)[];
        prompt?: string;
        provider?: InferenceProviderOrPolicy;
        endpointUrl?: string;
        model: string;
        apiKey?: string;
    }) {
        super(mcpClientOpts as any);
        this.servers = servers;
        this.messages.push({
            role: "system",
            content: prompt ?? DEFAULT_SYSTEM_PROMPT,
        });
    }

    async loadTools(): Promise<void> {
        return this.addMcpServers(this.servers);
    }

    // (s01) — this is the loop. Our Loop.Run is structurally the same:
    //   1. processSingleTurnWithTools (s01: aggregateOneTurn)
    //   2. collect the assistant message + tool results
    //   3. if no tool calls, return final content
    //   4. else, append observations and loop
    async *run(
        input: string,
        opts: { abortSignal?: AbortSignal } = {},
    ): AsyncGenerator<ChatCompletionStreamOutput | ChatCompletionInputMessageTool> {
        this.messages.push({ role: "user", content: input });

        let numOfTurns = 0;
        let nextTurnShouldCallTools = true;
        while (true) {
            try {
                // (s01) — equivalent to aggregateOneTurn. Upstream is a
                // generator (AsyncGenerator); our s01 returns the
                // aggregated Message synchronously. s05 will make it
                // streaming via a Go channel.
                yield* this.processSingleTurnWithTools(this.messages, {
                    exitLoopTools: [],
                    exitIfFirstChunkNoTool: numOfTurns > 0 && nextTurnShouldCallTools,
                    abortSignal: opts.abortSignal,
                });
            } catch (err) {
                if (err instanceof Error && err.message === "AbortError") return;
                throw err;
            }
            numOfTurns++;
            const currentLast = this.messages[this.messages.length - 1];
            if (currentLast.role === "tool" && currentLast.name && /* exit-loop tool */ false) {
                return;
            }
            if (currentLast.role !== "tool" && numOfTurns > MAX_NUM_TURNS) return;
            // (s01) — termination condition. Our loop exits when the last
            // assistant message has no tool_calls; upstream uses a
            // similar heuristic via the nextTurnShouldCallTools flag.
            if (currentLast.role !== "tool" && nextTurnShouldCallTools) return;
            if (currentLast.role === "tool") nextTurnShouldCallTools = false;
            else nextTurnShouldCallTools = true;
        }
    }
}


// ────────────────────────────────────────────────────────────────────
// McpClient.ts — chunk aggregation. Compare with aggregateOneTurn in
// loop.go.
// ────────────────────────────────────────────────────────────────────

// (s01) — this is the same algorithm we use in aggregateOneTurn.
// Note: keyed by INDEX, not id. id arrives only on the first chunk; later
// chunks for the same tool call carry only argsDelta.
async *processSingleTurnWithTools(
    messages: ChatCompletionInputMessage[],
    opts: {
        exitLoopTools?: ChatCompletionInputTool[];
        exitIfFirstChunkNoTool?: boolean;
        abortSignal?: AbortSignal;
    } = {},
): AsyncGenerator<ChatCompletionStreamOutput | ChatCompletionInputMessageTool> {
    const stream = this.client.chatCompletionStream({
        provider: this.provider,
        model: this.model,
        messages,
        tools: opts.exitLoopTools ? [...opts.exitLoopTools, ...this.availableTools] : this.availableTools,
        tool_choice: "auto",
    }, { signal: opts.abortSignal });

    const message = { role: "unknown", content: "" };
    const finalToolCalls: Record<number, ChatCompletionStreamOutputDeltaToolCall> = {};
    let numOfChunks = 0;

    for await (const chunk of stream) {
        if (opts.abortSignal?.aborted) throw new Error("AbortError");
        numOfChunks++;
        const delta = chunk.choices[0]?.delta;
        if (!delta) continue;
        if (delta.role) message.role = delta.role;
        if (delta.content) message.content += delta.content;
        for (const toolCall of delta.tool_calls ?? []) {
            // (s01) — first chunk for an index
            if (!finalToolCalls[toolCall.index]) {
                finalToolCalls[toolCall.index] = toolCall;
                if (finalToolCalls[toolCall.index].function.arguments === undefined) {
                    finalToolCalls[toolCall.index].function.arguments = "";
                }
            } else {
                // (s01) — subsequent chunks: concat args string
                if (toolCall.function.arguments) {
                    finalToolCalls[toolCall.index].function.arguments += toolCall.function.arguments;
                }
            }
        }
        // (s01) — exitIfFirstChunkNoTool: omitted in s01 (covered s05)
        if (opts.exitIfFirstChunkNoTool && numOfChunks <= 2 && Object.keys(finalToolCalls).length === 0) return;
        yield chunk;
    }

    // ... (rest omitted; appendTool/exit logic comes in s04 & s07)
}

// Reading map for later sessions:
//   - s02 will read McpClient.ts L60-L92 (transport switch) + types.ts (ServerConfig)
//   - s03 will read McpClient.ts L94-L116 (listTools)
//   - s04 will read ResultFormatter.ts (whole) + McpClient.ts L207-L248
//   - s05 will re-read this chunk-aggregator block more carefully (abort handling)
//   - s06 will read Agent.ts whole-class (system prompt + multi-server)
//   - s07 will read Agent.ts L67-L120 (exit-loop tools)
//   - s08 will read cli.ts (REPL + readline)
