package tool

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func SafeResolve(userPath string, workspace string) (string, error) {
	clean := filepath.Clean(userPath)
	abs, err := filepath.Abs(filepath.Join(workspace, clean))
	if err != nil {
		return "", err
	}
	workspaceAbs, _ := filepath.Abs(workspace)
	if !strings.HasPrefix(abs, workspaceAbs) {
		return "", fmt.Errorf("path traversal detected: %s", userPath)
	}
	return abs, nil
}

type ReadFileTool struct{}

func (t *ReadFileTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "read_file",
		Description: "Read the contents of a file. Files are relative to the user's workspace.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "Path to the file to read",
				},
			},
			"required": []string{"path"},
		},
	}
}

func resolvePath(path string, workspace string) (string, error) {
	// For skills/ paths, resolve relative to project root (parent of workspace/users/username)
	if strings.HasPrefix(path, "skills/") || strings.HasPrefix(path, "skills\\") {
		// workspace is like .../workspace/users/username, go up 3 levels to project root
		rootDir := filepath.Join(workspace, "..", "..", "..")
		rootAbs, _ := filepath.Abs(rootDir)
		return filepath.Join(rootAbs, path), nil
	}
	return SafeResolve(path, workspace)
}

func (t *ReadFileTool) Execute(ctx context.Context, args map[string]interface{}) ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		return ToolResult{Content: "missing path argument", Error: true}
	}

	workspace, _ := ctx.Value("workspace").(string)

	resolved, err := resolvePath(path, workspace)
	if err != nil {
		return ToolResult{Content: err.Error(), Error: true}
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		return ToolResult{Content: fmt.Sprintf("file not found: %s", path), Error: true}
	}

	return ToolResult{Content: string(data)}
}

type WriteFileTool struct{}

func (t *WriteFileTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "write_file",
		Description: "Write content to a file. Creates parent directories if needed.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "Path to the file to write",
				},
				"content": map[string]interface{}{
					"type":        "string",
					"description": "Content to write to the file",
				},
			},
			"required": []string{"path", "content"},
		},
	}
}

func (t *WriteFileTool) Execute(ctx context.Context, args map[string]interface{}) ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		return ToolResult{Content: "missing path argument", Error: true}
	}
	content, ok := args["content"].(string)
	if !ok {
		return ToolResult{Content: "missing content argument", Error: true}
	}

	workspace, _ := ctx.Value("workspace").(string)

	resolved, err := SafeResolve(path, workspace)
	if err != nil {
		return ToolResult{Content: err.Error(), Error: true}
	}

	dir := filepath.Dir(resolved)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return ToolResult{Content: fmt.Sprintf("failed to create directory: %v", err), Error: true}
	}

	if err := os.WriteFile(resolved, []byte(content), 0644); err != nil {
		return ToolResult{Content: fmt.Sprintf("failed to write file: %v", err), Error: true}
	}

	return ToolResult{Content: fmt.Sprintf("File written: %s (%d bytes)", path, len(content))}
}

type ListDirTool struct{}

func (t *ListDirTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "list_dir",
		Description: "List files and directories in a given directory.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "Path to the directory to list",
				},
			},
			"required": []string{"path"},
		},
	}
}

func (t *ListDirTool) Execute(ctx context.Context, args map[string]interface{}) ToolResult {
	path, ok := args["path"].(string)
	if !ok {
		path = "."
	}

	workspace, _ := ctx.Value("workspace").(string)

	resolved, err := SafeResolve(path, workspace)
	if err != nil {
		return ToolResult{Content: err.Error(), Error: true}
	}

	entries, err := os.ReadDir(resolved)
	if err != nil {
		return ToolResult{Content: fmt.Sprintf("directory not found: %s", path), Error: true}
	}

	if len(entries) == 0 {
		return ToolResult{Content: "Directory is empty"}
	}

	lines := []string{}
	for _, entry := range entries {
		prefix := "  "
		if entry.IsDir() {
			prefix = "📁 "
		} else {
			prefix = "📄 "
		}
		info, _ := entry.Info()
		size := ""
		if info != nil && !entry.IsDir() {
			size = fmt.Sprintf(" (%d B)", info.Size())
		}
		lines = append(lines, fmt.Sprintf("%s%s%s", prefix, entry.Name(), size))
	}

	return ToolResult{Content: strings.Join(lines, "\n")}
}

type EditFileTool struct{}

func (t *EditFileTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "edit_file",
		Description: "Edit a file by replacing old content with new content. Only replaces the first occurrence.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path": map[string]interface{}{
					"type":        "string",
					"description": "Path to the file to edit",
				},
				"old_content": map[string]interface{}{
					"type":        "string",
					"description": "Exact text to find and replace",
				},
				"new_content": map[string]interface{}{
					"type":        "string",
					"description": "Text to replace with",
				},
			},
			"required": []string{"path", "old_content", "new_content"},
		},
	}
}

func (t *EditFileTool) Execute(ctx context.Context, args map[string]interface{}) ToolResult {
	path, _ := args["path"].(string)
	oldContent, _ := args["old_content"].(string)
	newContent, _ := args["new_content"].(string)

	workspace, _ := ctx.Value("workspace").(string)

	resolved, err := SafeResolve(path, workspace)
	if err != nil {
		return ToolResult{Content: err.Error(), Error: true}
	}

	data, err := os.ReadFile(resolved)
	if err != nil {
		return ToolResult{Content: fmt.Sprintf("file not found: %s", path), Error: true}
	}

	text := string(data)
	if !strings.Contains(text, oldContent) {
		return ToolResult{Content: "old_content not found in file", Error: true}
	}

	newText := strings.Replace(text, oldContent, newContent, 1)
	if err := os.WriteFile(resolved, []byte(newText), 0644); err != nil {
		return ToolResult{Content: fmt.Sprintf("failed to write file: %v", err), Error: true}
	}

	return ToolResult{Content: fmt.Sprintf("File edited: %s", path)}
}
