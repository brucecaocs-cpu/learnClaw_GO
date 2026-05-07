package tool

import "context"

type ToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

func (d ToolDefinition) ToAnthropicSchema() map[string]interface{} {
	return map[string]interface{}{
		"name":         d.Name,
		"description":  d.Description,
		"input_schema": d.Parameters,
	}
}

type ToolResult struct {
	Content  string                 `json:"content"`
	Error    bool                   `json:"error"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

func (r ToolResult) ToStr() string {
	if r.Error {
		return "[ERROR] " + r.Content
	}
	return r.Content
}

type Tool interface {
	GetDefinition() ToolDefinition
	Execute(ctx context.Context, args map[string]interface{}) ToolResult
}
