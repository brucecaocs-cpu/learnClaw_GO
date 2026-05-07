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

type OpenMAICTool struct {
	baseURL    string
	accessCode string
	client     *http.Client
}

func NewOpenMAICTool(baseURL, accessCode string) *OpenMAICTool {
	return &OpenMAICTool{
		baseURL:    baseURL,
		accessCode: accessCode,
		client:     &http.Client{Timeout: 90 * time.Second},
	}
}

func (t *OpenMAICTool) GetDefinition() ToolDefinition {
	return ToolDefinition{
		Name:        "generate_classroom",
		Description: "Generate an interactive multi-agent classroom using OpenMAIC. Use this when the user wants an interactive classroom experience.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"topic": map[string]interface{}{
					"type":        "string",
					"description": "The topic for the classroom session",
				},
				"difficulty": map[string]interface{}{
					"type":        "string",
					"description": "Difficulty level: easy, medium, hard",
				},
			},
			"required": []string{"topic"},
		},
	}
}

func (t *OpenMAICTool) Execute(ctx context.Context, args map[string]interface{}) ToolResult {
	if t.accessCode == "" {
		return ToolResult{
			Content: "OpenMAIC is not configured. Please set OPENMAIC_ACCESS_CODE.",
			Error:   true,
		}
	}

	topic, _ := args["topic"].(string)
	difficulty, _ := args["difficulty"].(string)
	if difficulty == "" {
		difficulty = "medium"
	}

	submitBody := map[string]interface{}{
		"topic":      topic,
		"difficulty": difficulty,
	}
	bodyJSON, _ := json.Marshal(submitBody)

	req, _ := http.NewRequest("POST", t.baseURL+"/api/generate-classroom", strings.NewReader(string(bodyJSON)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Access-Code", t.accessCode)

	resp, err := t.client.Do(req)
	if err != nil {
		return ToolResult{Content: fmt.Sprintf("OpenMAIC request failed: %v", err), Error: true}
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	var submitResult map[string]interface{}
	if err := json.Unmarshal(respBody, &submitResult); err != nil {
		return ToolResult{Content: fmt.Sprintf("failed to parse response: %v", err), Error: true}
	}

	jobID, ok := submitResult["jobId"].(string)
	if !ok {
		return ToolResult{Content: "failed to get job ID from OpenMAIC", Error: true}
	}

	for attempt := 0; attempt < 20; attempt++ {
		select {
		case <-ctx.Done():
			return ToolResult{Content: "request cancelled", Error: true}
		default:
		}

		time.Sleep(3 * time.Second)

		statusReq, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/generate-classroom/%s", t.baseURL, jobID), nil)
		statusReq.Header.Set("X-Access-Code", t.accessCode)

		statusResp, err := t.client.Do(statusReq)
		if err != nil {
			continue
		}
		statusBody, _ := io.ReadAll(statusResp.Body)
		statusResp.Body.Close()

		var statusResult map[string]interface{}
		json.Unmarshal(statusBody, &statusResult)

		status, _ := statusResult["status"].(string)
		if status == "completed" {
			classroomJSON, _ := json.Marshal(statusResult["classroom"])
			return ToolResult{
				Content:  string(classroomJSON),
				Metadata: map[string]interface{}{"classroom": statusResult["classroom"]},
			}
		}
		if status == "failed" {
			return ToolResult{Content: "OpenMAIC classroom generation failed", Error: true}
		}
	}

	return ToolResult{Content: "OpenMAIC classroom generation timed out", Error: true}
}
