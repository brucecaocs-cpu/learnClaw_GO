package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type WebSearchTool struct {
	apiKey string
	client *http.Client
}

func NewWebSearchTool(apiKey string) *WebSearchTool {
	return &WebSearchTool{
		apiKey: apiKey,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

func (t *WebSearchTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "web_search",
		Description: "Search the web for current information.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"query": map[string]interface{}{
					"type":        "string",
					"description": "The search query",
				},
				"max_results": map[string]interface{}{
					"type":        "integer",
					"description": "Maximum number of results (default 5)",
				},
			},
			"required": []string{"query"},
		},
	}
}

func (t *WebSearchTool) Execute(ctx context.Context, args map[string]interface{}) ToolResult {
	query, _ := args["query"].(string)
	if query == "" {
		return ToolResult{Content: "missing query argument", Error: true}
	}

	maxResults := 5
	if mr, ok := args["max_results"].(float64); ok {
		maxResults = int(mr)
	}

	if t.apiKey == "" {
		return ToolResult{
			Content: "Web search is not configured. Please set TAVILY_API_KEY.",
			Error:   true,
		}
	}

	return t.searchWithTavily(query, maxResults)
}

func (t *WebSearchTool) searchWithTavily(query string, maxResults int) ToolResult {
	body := map[string]interface{}{
		"query":       query,
		"max_results": maxResults,
		"search_depth": "basic",
		"topic":       "general",
	}

	bodyJSON, _ := json.Marshal(body)
	req, err := http.NewRequest("POST", "https://api.tavily.com/search", strings.NewReader(string(bodyJSON)))
	if err != nil {
		return ToolResult{Content: fmt.Sprintf("search request failed: %v", err), Error: true}
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", t.apiKey)

	resp, err := t.client.Do(req)
	if err != nil {
		return ToolResult{Content: fmt.Sprintf("search failed: %v", err), Error: true}
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return ToolResult{Content: fmt.Sprintf("failed to parse search results: %v", err), Error: true}
	}

	results, ok := result["results"].([]interface{})
	if !ok {
		return ToolResult{Content: "no search results found", Error: true}
	}

	var out strings.Builder
	searchResultsMeta := make([]map[string]interface{}, 0)

	for i, r := range results {
		item, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		title, _ := item["title"].(string)
		url, _ := item["url"].(string)
		content, _ := item["content"].(string)

		idx := i + 1
		out.WriteString(fmt.Sprintf("[%d] **%s**\n", idx, title))
		out.WriteString(fmt.Sprintf("    URL: %s\n", url))
		out.WriteString(fmt.Sprintf("    %s\n\n", content))

		searchResultsMeta = append(searchResultsMeta, map[string]interface{}{
			"index":   idx,
			"title":   title,
			"url":     url,
			"content": content,
		})
	}

	return ToolResult{
		Content:  out.String(),
		Metadata: map[string]interface{}{"search_results": searchResultsMeta},
	}
}
