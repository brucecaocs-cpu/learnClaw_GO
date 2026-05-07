package provider

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
)

type ToolCallRequest struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

type LLMResponse struct {
	Content      string             `json:"content"`
	ToolCalls    []ToolCallRequest  `json:"tool_calls"`
	FinishReason string             `json:"finish_reason"`
	Usage        map[string]interface{} `json:"usage"`
}

func (r *LLMResponse) HasToolCalls() bool {
	return len(r.ToolCalls) > 0
}

func (r *LLMResponse) ShouldExecuteTools() bool {
	return r.HasToolCalls() && (r.FinishReason == "tool_calls" || r.FinishReason == "tool_use" || r.FinishReason == "stop")
}

func genToolID() string {
	b := make([]byte, 11)
	rand.Read(b)
	return "toolu_" + hex.EncodeToString(b)
}

type AnthropicProvider struct {
	apiKey      string
	baseURL     string
	model       string
	maxTokens   int
	temperature float64
	client      *http.Client
}

func NewAnthropicProvider(apiKey, baseURL, model string, maxTokens int, temperature float64) *AnthropicProvider {
	return &AnthropicProvider{
		apiKey:      apiKey,
		baseURL:     strings.TrimRight(baseURL, "/"),
		model:       model,
		maxTokens:   maxTokens,
		temperature: temperature,
		client:      &http.Client{Timeout: 120 * time.Second},
	}
}

func (p *AnthropicProvider) UpdateConfig(apiKey, baseURL, model string) {
	if apiKey != "" {
		p.apiKey = apiKey
	}
	if baseURL != "" {
		p.baseURL = strings.TrimRight(baseURL, "/")
	}
	if model != "" {
		p.model = model
	}
}

func (p *AnthropicProvider) Chat(messages []map[string]interface{}, tools []map[string]interface{}) (*LLMResponse, error) {
	return p.chatInternal(messages, tools, p.maxTokens, p.temperature)
}

func (p *AnthropicProvider) ChatWithRetry(messages []map[string]interface{}, tools []map[string]interface{}, maxRetries int) (*LLMResponse, error) {
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		resp, err := p.Chat(messages, tools)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if i < maxRetries-1 {
			delay := time.Duration(math.Pow(2, float64(i))) * time.Second
			time.Sleep(delay)
		}
	}
	return nil, lastErr
}

type StreamCallback func(delta string)
type ToolArgDeltaCallback func(toolName, toolID, jsonBuf string)

func (p *AnthropicProvider) ChatStream(
	messages []map[string]interface{},
	tools []map[string]interface{},
	onDelta StreamCallback,
	onToolArgDelta ToolArgDeltaCallback,
) (*LLMResponse, error) {
	systemMsg := ""
	var cleanMessages []map[string]interface{}

	for _, msg := range messages {
		if role, _ := msg["role"].(string); role == "system" {
			if content, ok := msg["content"].(string); ok {
				systemMsg = content
			}
		} else {
			cleanMessages = append(cleanMessages, msg)
		}
	}

	sanitized := p.sanitizeMessages(cleanMessages)

	reqBody := map[string]interface{}{
		"model":       p.model,
		"max_tokens":  p.maxTokens,
		"temperature": p.temperature,
		"messages":    sanitized,
		"stream":      true,
	}

	if systemMsg != "" {
		reqBody["system"] = systemMsg
	}
	if len(tools) > 0 {
		reqBody["tools"] = tools
	}

	bodyJSON, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", p.baseURL+"/v1/messages", bytes.NewReader(bodyJSON))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error (%d): %s", resp.StatusCode, string(respBody))
	}

	return p.parseStreamResponse(resp.Body, onDelta, onToolArgDelta)
}

func (p *AnthropicProvider) chatInternal(messages []map[string]interface{}, tools []map[string]interface{}, maxTokens int, temperature float64) (*LLMResponse, error) {
	systemMsg := ""
	var cleanMessages []map[string]interface{}

	for _, msg := range messages {
		if role, _ := msg["role"].(string); role == "system" {
			if content, ok := msg["content"].(string); ok {
				systemMsg = content
			}
		} else {
			cleanMessages = append(cleanMessages, msg)
		}
	}

	sanitized := p.sanitizeMessages(cleanMessages)

	reqBody := map[string]interface{}{
		"model":       p.model,
		"max_tokens":  maxTokens,
		"temperature": temperature,
		"messages":    sanitized,
	}

	if systemMsg != "" {
		reqBody["system"] = systemMsg
	}
	if len(tools) > 0 {
		reqBody["tools"] = tools
	}

	bodyJSON, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("POST", p.baseURL+"/v1/messages", bytes.NewReader(bodyJSON))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode != 200 {
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("API error (%d): %s", resp.StatusCode, string(respBody))
	}

	return p.parseResponse(respBody)
}

func (p *AnthropicProvider) parseStreamResponse(body io.Reader, onDelta StreamCallback, onToolArgDelta ToolArgDeltaCallback) (*LLMResponse, error) {
	response := &LLMResponse{}
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	toolUseBlocks := make(map[int]*ToolCallRequest)
	toolJsonBufs := make(map[int]*strings.Builder)
	var contentBuf strings.Builder

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")

		var event map[string]interface{}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}

		eventType, _ := event["type"].(string)

		switch eventType {
		case "message_start":
			if msg, ok := event["message"].(map[string]interface{}); ok {
				if usage, ok := msg["usage"].(map[string]interface{}); ok {
					response.Usage = make(map[string]interface{})
					for k, v := range usage {
						response.Usage[k] = v
					}
				}
			}
		case "content_block_start":
			if cb, ok := event["content_block"].(map[string]interface{}); ok {
				if cbType, _ := cb["type"].(string); cbType == "tool_use" {
					idx := len(toolUseBlocks)
					if rawIdx, ok := event["index"].(float64); ok {
						idx = int(rawIdx)
					}
					tcID, _ := cb["id"].(string)
					if tcID == "" {
						tcID = genToolID()
					}
					toolUseBlocks[idx] = &ToolCallRequest{
						ID:   tcID,
						Name: cb["name"].(string),
					}
					toolJsonBufs[idx] = &strings.Builder{}
				}
			}
		case "content_block_delta":
			if delta, ok := event["delta"].(map[string]interface{}); ok {
				deltaType, _ := delta["type"].(string)
				switch deltaType {
				case "text_delta":
					if text, ok := delta["text"].(string); ok {
						contentBuf.WriteString(text)
						if onDelta != nil {
							onDelta(text)
						}
					}
				case "input_json_delta":
					if jsonDelta, ok := delta["partial_json"].(string); ok {
						if rawIdx, ok := event["index"].(float64); ok {
							idx := int(rawIdx)
							if buf, exists := toolJsonBufs[idx]; exists {
								buf.WriteString(jsonDelta)
								block := toolUseBlocks[idx]
								if onToolArgDelta != nil {
									onToolArgDelta(block.Name, block.ID, buf.String())
								}
							}
						}
					}
				}
			}
		case "content_block_stop":
			if rawIdx, ok := event["index"].(float64); ok {
				idx := int(rawIdx)
				if block, exists := toolUseBlocks[idx]; exists {
					if buf, ok := toolJsonBufs[idx]; ok && buf.Len() > 0 {
						var args map[string]interface{}
						if json.Unmarshal([]byte(buf.String()), &args) == nil {
							block.Arguments = args
						} else {
							block.Arguments = make(map[string]interface{})
						}
					} else {
						block.Arguments = make(map[string]interface{})
					}
					response.ToolCalls = append(response.ToolCalls, *block)
				}
			}
		case "message_delta":
			if delta, ok := event["delta"].(map[string]interface{}); ok {
				if fr, ok := delta["stop_reason"].(string); ok {
					response.FinishReason = fr
				}
			}
		}
	}

	response.Content = contentBuf.String()
	return response, nil
}

func (p *AnthropicProvider) parseResponse(body []byte) (*LLMResponse, error) {
	var resp struct {
		Content      []map[string]interface{} `json:"content"`
		StopReason   string                   `json:"stop_reason"`
		Usage        map[string]interface{}   `json:"usage"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}

	response := &LLMResponse{
		FinishReason: resp.StopReason,
		Usage:        resp.Usage,
	}

	for _, block := range resp.Content {
		blockType, _ := block["type"].(string)
		switch blockType {
		case "text":
			if text, ok := block["text"].(string); ok {
				response.Content += text
			}
		case "tool_use":
			tcID, _ := block["id"].(string)
			if tcID == "" {
				tcID = genToolID()
			}
			tc := ToolCallRequest{
				ID:   tcID,
				Name: block["name"].(string),
			}
			if input, ok := block["input"].(map[string]interface{}); ok {
				tc.Arguments = input
			}
			response.ToolCalls = append(response.ToolCalls, tc)
		}
	}

	return response, nil
}

func (p *AnthropicProvider) sanitizeMessages(messages []map[string]interface{}) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(messages))

	for i := range messages {
		msg := messages[i]
		role, _ := msg["role"].(string)

		switch role {
		case "tool":
			toolCallID, _ := msg["tool_call_id"].(string)
			newMsg := map[string]interface{}{
				"role": "user",
				"content": []map[string]interface{}{
					{
						"type":          "tool_result",
						"tool_use_id":   toolCallID,
						"content":       msg["content"],
					},
				},
			}
			result = append(result, newMsg)

		case "assistant":
			var content []map[string]interface{}
			if text, ok := msg["content"].(string); ok && text != "" {
				content = append(content, map[string]interface{}{
					"type": "text",
					"text": text,
				})
			}
			// Handle tool_calls as []map[string]interface{} or []interface{}
			appendToolCalls := func(calls []map[string]interface{}) {
				for _, tcMap := range calls {
					toolUse := map[string]interface{}{
						"type": "tool_use",
						"id":   tcMap["id"],
						"name": tcMap["name"],
					}
					// arguments may be in "input" (direct) or "function.arguments" (nested)
					if input, ok := tcMap["input"].(map[string]interface{}); ok {
						toolUse["input"] = input
					} else if fn, ok := tcMap["function"].(map[string]interface{}); ok {
						toolUse["name"] = fn["name"]
						if args, ok := fn["arguments"].(string); ok {
							var parsed map[string]interface{}
							if json.Unmarshal([]byte(args), &parsed) == nil {
								toolUse["input"] = parsed
							} else {
								toolUse["input"] = map[string]interface{}{}
							}
						}
					} else {
						toolUse["input"] = map[string]interface{}{}
					}
					content = append(content, toolUse)
				}
			}
			if tcSlice, ok := msg["tool_calls"].([]map[string]interface{}); ok {
				appendToolCalls(tcSlice)
			} else if tcSlice, ok := msg["tool_calls"].([]interface{}); ok {
				converted := make([]map[string]interface{}, 0, len(tcSlice))
				for _, tc := range tcSlice {
					if m, ok := tc.(map[string]interface{}); ok {
						converted = append(converted, m)
					}
				}
				appendToolCalls(converted)
			}
			// Ensure content is never empty/null for assistant messages
			if len(content) == 0 {
				content = append(content, map[string]interface{}{
					"type": "text",
					"text": "",
				})
			}
			newMsg := map[string]interface{}{
				"role":    "assistant",
				"content": content,
			}
			result = append(result, newMsg)

		case "user":
			content, _ := msg["content"].(string)
			result = append(result, map[string]interface{}{
				"role":    "user",
				"content": content,
			})
		}
	}

	return p.enforceRoleAlternation(result)
}

func (p *AnthropicProvider) enforceRoleAlternation(messages []map[string]interface{}) []map[string]interface{} {
	if len(messages) == 0 {
		return messages
	}

	merged := make([]map[string]interface{}, 0, len(messages))
	for _, msg := range messages {
		role, _ := msg["role"].(string)
		content, _ := msg["content"]

		if role == "user" && len(merged) > 0 {
			last := merged[len(merged)-1]
			if lastRole, _ := last["role"].(string); lastRole == "user" {
				if lastContent, ok := last["content"].([]map[string]interface{}); ok {
					if newContent, ok2 := content.([]map[string]interface{}); ok2 {
						last["content"] = append(lastContent, newContent...)
						continue
					}
				} else if lastStr, ok := last["content"].(string); ok {
					if newStr, ok2 := content.(string); ok2 {
						last["content"] = lastStr + "\n\n" + newStr
						continue
					}
				}
			}
		}
		merged = append(merged, msg)
	}

	for len(merged) > 0 {
		last := merged[len(merged)-1]
		if role, _ := last["role"].(string); role == "assistant" {
			if content, ok := last["content"].([]map[string]interface{}); ok && len(content) == 1 {
				if cType, _ := content[0]["type"].(string); cType == "text" && !strings.Contains(fmt.Sprint(content[0]["text"]), "") {
					merged = merged[:len(merged)-1]
					continue
				}
			}
		}
		break
	}

	return merged
}
