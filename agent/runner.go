package agent

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"learnClaw_GO/provider"
	"learnClaw_GO/tool"
)

const charsPerToken = 2.5

var compactableTools = map[string]bool{
	"read_file":  true,
	"list_dir":   true,
	"web_search": true,
}

type IterationRecord struct {
	Index       int
	Assistant   map[string]interface{}
	ToolResults []map[string]interface{}
}

type TraceCollector struct {
	Iterations []IterationRecord
	Messages   []map[string]interface{}
}

func NewTraceCollector() *TraceCollector {
	return &TraceCollector{
		Iterations: []IterationRecord{},
		Messages:   []map[string]interface{}{},
	}
}

func (tc *TraceCollector) AddIteration(index int) {
	tc.Iterations = append(tc.Iterations, IterationRecord{
		Index:       index,
		ToolResults: []map[string]interface{}{},
	})
}

func (tc *TraceCollector) AddToolCall(toolName string, args map[string]interface{}) {
	if len(tc.Iterations) == 0 {
		return
	}
	last := &tc.Iterations[len(tc.Iterations)-1]
	if last.Assistant == nil {
		last.Assistant = map[string]interface{}{}
	}
	last.Assistant["tool_calls"] = append(
		getSlice(last.Assistant, "tool_calls"),
		map[string]interface{}{"name": toolName, "args": args},
	)
}

func (tc *TraceCollector) AddToolResult(toolName string, result string, isError bool) {
	if len(tc.Iterations) == 0 {
		return
	}
	last := &tc.Iterations[len(tc.Iterations)-1]
	last.ToolResults = append(last.ToolResults, map[string]interface{}{
		"tool":  toolName,
		"result": truncateStr(result, 2000),
		"error":  isError,
	})
}

func (tc *TraceCollector) AddAssistantText(text string) {
	if len(tc.Iterations) == 0 {
		return
	}
	last := &tc.Iterations[len(tc.Iterations)-1]
	if last.Assistant == nil {
		last.Assistant = map[string]interface{}{}
	}
	last.Assistant["text"] = text
}

func (tc *TraceCollector) RecordMessage(msg map[string]interface{}) {
	tc.Messages = append(tc.Messages, msg)
}

func (tc *TraceCollector) FormatTrace() string {
	var sb strings.Builder
	for _, iter := range tc.Iterations {
		sb.WriteString(fmt.Sprintf("### Iteration %d\n\n", iter.Index))

		if iter.Assistant != nil {
			if text, ok := iter.Assistant["text"].(string); ok {
				sb.WriteString(fmt.Sprintf("- **Assistant**: %s\n\n", truncateStr(text, 200)))
			}
			if toolCalls, ok := iter.Assistant["tool_calls"].([]map[string]interface{}); ok {
				for i, tc := range toolCalls {
					name, _ := tc["name"].(string)
					sb.WriteString(fmt.Sprintf("- `%s` → `%v`\n", name, tc["args"]))
					if i < len(iter.ToolResults) {
						result := iter.ToolResults[i]
						status := "OK"
						if isErr, _ := result["error"].(bool); isErr {
							status = "ERROR"
						}
						sb.WriteString(fmt.Sprintf("  - Result (%s): %s\n", status, truncateStr(fmt.Sprint(result["result"]), 300)))
					}
				}
			}
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func (tc *TraceCollector) FormatIterationMessages() string {
	var sb strings.Builder
	for _, iter := range tc.Iterations {
		if iter.Assistant != nil {
			sb.WriteString("### Assistant Message\n\n")
			sb.WriteString(fmt.Sprint(iter.Assistant))
			sb.WriteString("\n\n")
		}
		for _, tr := range iter.ToolResults {
			sb.WriteString("### Tool Result\n\n")
			sb.WriteString(fmt.Sprint(tr))
			sb.WriteString("\n\n")
		}
	}
	return sb.String()
}

type AgentRunner struct {
	provider          *provider.AnthropicProvider
	toolRegistry      *tool.ToolRegistry
	maxIterations     int
	maxConsecutiveErrors int
	maxWebSearchPerTurn int
	contextWindowTokens int
	maxOutputTokens   int
}

func NewAgentRunner(
	p *provider.AnthropicProvider,
	registry *tool.ToolRegistry,
	maxIterations int,
	contextWindowTokens int,
	maxOutputTokens int,
) *AgentRunner {
	return &AgentRunner{
		provider:            p,
		toolRegistry:        registry,
		maxIterations:       maxIterations,
		maxConsecutiveErrors: 5,
		maxWebSearchPerTurn: 2,
		contextWindowTokens: contextWindowTokens,
		maxOutputTokens:     maxOutputTokens,
	}
}

func (r *AgentRunner) inputTokenBudget() int {
	return r.contextWindowTokens - r.maxOutputTokens - 1024
}

type RunnerCallbacks struct {
	OnDelta         func(string)
	OnToolCall      func(string, map[string]interface{})
	OnToolResult    func(string, string)
	OnToolArgDelta  func(string, string, string)
}

type RunResult struct {
	Text           string
	Messages       []map[string]interface{}
	Trace          *TraceCollector
	SearchResults  []map[string]interface{}
}

func (r *AgentRunner) Run(
	ctx context.Context,
	messages []map[string]interface{},
	callbacks RunnerCallbacks,
) (*RunResult, error) {
	trace := NewTraceCollector()
	searchResults := []map[string]interface{}{}
	searchCount := 0
	consecutiveErrors := 0
	lastErrorSignature := ""

	workingMessages := make([]map[string]interface{}, len(messages))
	copy(workingMessages, messages)

	for iteration := 0; iteration < r.maxIterations; iteration++ {
		trace.AddIteration(iteration)

		workingMessages = r.governContext(workingMessages)

		var llmResp *provider.LLMResponse
		var err error

		if callbacks.OnDelta != nil {
			llmResp, err = r.provider.ChatStream(workingMessages, r.toolRegistry.GetDefinitions(), callbacks.OnDelta, callbacks.OnToolArgDelta)
		} else {
			llmResp, err = r.provider.ChatWithRetry(workingMessages, r.toolRegistry.GetDefinitions(), 3)
		}

		if err != nil {
			slog.Error("LLM call failed", "error", err)
			return nil, err
		}

		assistantMsg := r.buildAssistantMessage(llmResp)
		workingMessages = append(workingMessages, assistantMsg)

		if !llmResp.ShouldExecuteTools() {
			trace.AddAssistantText(llmResp.Content)
			return &RunResult{
				Text:          llmResp.Content,
				Messages:      workingMessages,
				Trace:         trace,
				SearchResults: searchResults,
			}, nil
		}

		for _, tc := range llmResp.ToolCalls {
			trace.AddToolCall(tc.Name, tc.Arguments)

			if callbacks.OnToolCall != nil {
				callbacks.OnToolCall(tc.Name, tc.Arguments)
			}

			if tc.Name == "web_search" {
				searchCount++
				if searchCount > r.maxWebSearchPerTurn {
					result := tool.ToolResult{
						Content: "too many web_search calls in this turn",
						Error:   true,
					}
					processToolResult(trace, tc, result, callbacks)
					attachToolResult(&workingMessages, tc.ID, result)
					continue
				}
			}

			toolResult := r.toolRegistry.Execute(ctx, tc.Name, tc.Arguments)

			if toolResult.Error {
				errSig := tc.Name + ":" + toolResult.Content
				if errSig == lastErrorSignature {
					consecutiveErrors++
				} else {
					consecutiveErrors = 1
					lastErrorSignature = errSig
				}
				if consecutiveErrors > r.maxConsecutiveErrors {
					slog.Error("too many consecutive errors", "count", consecutiveErrors)
					return &RunResult{
						Text:          "Encountered too many errors. Please try again.",
						Messages:      workingMessages,
						Trace:         trace,
						SearchResults: searchResults,
					}, nil
				}
			} else {
				consecutiveErrors = 0
				lastErrorSignature = ""
			}

			if toolResult.Metadata != nil {
				if sr, ok := toolResult.Metadata["search_results"].([]map[string]interface{}); ok {
					searchResults = append(searchResults, sr...)
				}
			}

			processToolResult(trace, tc, toolResult, callbacks)
			attachToolResult(&workingMessages, tc.ID, toolResult)
		}
	}

	return &RunResult{
		Text:          "Maximum iterations reached.",
		Messages:      workingMessages,
		Trace:         trace,
		SearchResults: searchResults,
	}, nil
}

func (r *AgentRunner) governContext(messages []map[string]interface{}) []map[string]interface{} {
	messages = r.microCompact(messages, 10)
	messages = r.snipHistory(messages)
	return messages
}

func (r *AgentRunner) microCompact(messages []map[string]interface{}, keepRecent int) []map[string]interface{} {
	if len(messages) <= keepRecent {
		return messages
	}

	compacted := make([]map[string]interface{}, 0, len(messages))
	compactStart := len(messages) - keepRecent
	if compactStart < 1 {
		compactStart = 1
	}

	compacted = append(compacted, messages[0])

	for i := 1; i < compactStart; i++ {
		msg := messages[i]
		role, _ := msg["role"].(string)
		if role != "tool" && role != "user" {
			compacted = append(compacted, msg)
			continue
		}
		if role == "tool" {
			name, _ := msg["name"].(string)
			if compactableTools[name] {
				content, _ := msg["content"].(string)
				preview := truncateStr(content, 80)
				compacted = append(compacted, map[string]interface{}{
					"role":    "user",
					"content": fmt.Sprintf("[compacted] tool result for %s: %s", name, preview),
				})
				continue
			}
		}
		compacted = append(compacted, msg)
	}

	for i := compactStart; i < len(messages); i++ {
		compacted = append(compacted, messages[i])
	}

	return compacted
}

func (r *AgentRunner) snipHistory(messages []map[string]interface{}) []map[string]interface{} {
	if len(messages) <= 2 {
		return messages
	}

	budget := r.inputTokenBudget()
	currentTokens := estimateMessagesTokens(messages)

	if currentTokens <= budget {
		return messages
	}

	snipped := []map[string]interface{}{messages[0]}

	remaining := messages[1:]
	for len(remaining) > 1 {
		frontTokens := estimateMessagesTokens([]map[string]interface{}{remaining[0]})
		if currentTokens-frontTokens > budget && len(remaining) > 2 {
			remaining = remaining[1:]
			currentTokens -= frontTokens
		} else {
			break
		}
	}

	snipped = append(snipped, remaining...)
	return snipped
}

func (r *AgentRunner) buildAssistantMessage(resp *provider.LLMResponse) map[string]interface{} {
	msg := map[string]interface{}{
		"role": "assistant",
	}

	if resp.Content != "" {
		msg["content"] = resp.Content
	} else {
		msg["content"] = ""
	}

	if len(resp.ToolCalls) > 0 {
		toolCalls := make([]map[string]interface{}, len(resp.ToolCalls))
		for i, tc := range resp.ToolCalls {
			toolCalls[i] = map[string]interface{}{
				"id":   tc.ID,
				"type": "function",
				"function": map[string]interface{}{
					"name":      tc.Name,
					"arguments": tc.Arguments,
				},
			}
		}
		msg["tool_calls"] = toolCalls
	}

	return msg
}

func processToolResult(trace *TraceCollector, tc provider.ToolCallRequest, result tool.ToolResult, callbacks RunnerCallbacks) {
	trace.AddToolResult(tc.Name, result.Content, result.Error)

	if callbacks.OnToolResult != nil {
		preview := truncateStr(result.Content, 2000)
		callbacks.OnToolResult(tc.Name, preview)
	}
}

func attachToolResult(messages *[]map[string]interface{}, toolCallID string, result tool.ToolResult) {
	msg := map[string]interface{}{
		"role":         "tool",
		"tool_call_id": toolCallID,
		"content":      result.Content,
	}
	*messages = append(*messages, msg)
}

func estimateTokens(text string) int {
	return int(float64(len([]rune(text))) / charsPerToken)
}

func estimateMessagesTokens(messages []map[string]interface{}) int {
	total := 0
	for _, msg := range messages {
		if content, ok := msg["content"].(string); ok {
			total += estimateTokens(content)
		}
	}
	return total
}

func getSlice(m map[string]interface{}, key string) []map[string]interface{} {
	if v, ok := m[key].([]map[string]interface{}); ok {
		return v
	}
	return []map[string]interface{}{}
}
