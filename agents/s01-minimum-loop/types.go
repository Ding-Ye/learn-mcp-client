package main

// Types modelled after huggingface/mcp-client's chat-completion shape
// (which is the OpenAI shape). Subsequent sessions reuse the same names.

// Message — one turn in the conversation. mcp-client uses
// ChatCompletionInputMessage and a custom ChatCompletionInputMessageTool
// for tool responses (role="tool", tool_call_id, content).
type Message struct {
	Role       string     `json:"role"` // "system"|"user"|"assistant"|"tool"
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// ToolCall — assistant's request to invoke a tool. We use a string
// `Arguments` because OpenAI streams JSON-arg fragments and we need to
// concatenate them before parsing (see s05 for the chunk aggregator).
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"` // always "function"
	Function ToolCallFunc `json:"function"`
}

type ToolCallFunc struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ChatChunk — one chunk from a streaming chat-completion endpoint.
// mcp-client iterates over `chunk.choices[0].delta` and merges into a
// running message + a finalToolCalls map. We model this as a flat
// channel-friendly struct.
type ChatChunk struct {
	Role         string
	ContentDelta string
	ToolCalls    []ToolCallDelta // 0 or more per chunk
	Done         bool
	Err          error
}

type ToolCallDelta struct {
	Index     int    // chunk delta keyed by index
	ID        string // present only on first chunk for the tool call
	Name      string // present only on first chunk for the tool call
	ArgsDelta string // appended across chunks
}

// ChatProvider — abstracts the streaming chat-completion endpoint.
// s05 replaces the stub here with an OpenAI-compatible HTTP version.
type ChatProvider interface {
	ChatStream(messages []Message) <-chan ChatChunk
}
