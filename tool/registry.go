package tool

import (
	"context"
	"fmt"
)

type ToolRegistry struct {
	tools map[string]Tool
}

func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{tools: make(map[string]Tool)}
}

func (r *ToolRegistry) Register(t Tool) {
	r.tools[t.GetDefinition().Name] = t
}

func (r *ToolRegistry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

func (r *ToolRegistry) ListTools() []Tool {
	result := make([]Tool, 0, len(r.tools))
	for _, t := range r.tools {
		result = append(result, t)
	}
	return result
}

func (r *ToolRegistry) GetDefinitions() []map[string]interface{} {
	defs := make([]map[string]interface{}, 0, len(r.tools))
	for _, t := range r.tools {
		defs = append(defs, t.GetDefinition().ToAnthropicSchema())
	}
	return defs
}

func (r *ToolRegistry) Execute(ctx context.Context, toolName string, arguments map[string]interface{}) ToolResult {
	t, ok := r.Get(toolName)
	if !ok {
		return ToolResult{
			Content: fmt.Sprintf("unknown tool: %s", toolName),
			Error:   true,
		}
	}

	def := t.GetDefinition()

	if def.Parameters != nil {
		props, _ := def.Parameters["properties"].(map[string]interface{})
		requiredList, _ := def.Parameters["required"].([]interface{})
		required := make(map[string]bool)
		for _, r := range requiredList {
			if s, ok := r.(string); ok {
				required[s] = true
			}
		}

		for paramName := range required {
			if _, ok := props[paramName]; ok {
				if _, exists := arguments[paramName]; !exists {
					return ToolResult{
						Content: fmt.Sprintf("missing required parameter: %s", paramName),
						Error:   true,
					}
				}
			}
		}
	}

	return t.Execute(ctx, arguments)
}
