package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"

	"learnClaw_GO/agent"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type WSClient struct {
	conn     *websocket.Conn
	server   *Server
	username string
	sessionID string
	mu       sync.Mutex
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("websocket upgrade failed", "error", err)
		return
	}

	client := &WSClient{
		conn:      conn,
		server:    s,
		username:  "default",
		sessionID: "default",
	}

	defer conn.Close()

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			slog.Info("websocket disconnected", "username", client.username)
			break
		}

		var msg map[string]interface{}
		if err := json.Unmarshal(message, &msg); err != nil {
			client.sendEvent("error", map[string]interface{}{"content": "invalid message format"})
			continue
		}

		msgType, _ := msg["type"].(string)

		switch msgType {
		case "set_user":
			username, _ := msg["username"].(string)
			if username != "" {
				client.username = username
				um := client.server.agentLoop.GetUserManager()
				if !um.UserExists(r.Context(), username) {
					um.CreateUser(r.Context(), username)
				}
				sessions := client.server.agentLoop.GetSessionManager().ListSessions(username)
				client.sendEvent("user_changed", map[string]interface{}{
					"username": username,
					"sessions": sessions,
				})
			}

		case "set_session":
			sessionID, _ := msg["session_id"].(string)
			if sessionID != "" {
				client.sessionID = sessionID
				client.sendEvent("session_changed", map[string]interface{}{
					"session_id": sessionID,
				})
			}

		case "new_session":
			sessionID, err := client.server.agentLoop.GetSessionManager().CreateSession(client.username)
			if err != nil {
				client.sendEvent("error", map[string]interface{}{"content": err.Error()})
				continue
			}
			client.sessionID = sessionID
			sessions := client.server.agentLoop.GetSessionManager().ListSessions(client.username)
			client.sendEvent("session_created", map[string]interface{}{
				"session_id": sessionID,
				"sessions":   sessions,
			})

		case "message":
			content, _ := msg["content"].(string)
			if content == "" {
				continue
			}

			client.sendEvent("status", map[string]interface{}{"content": "Thinking..."})
			client.processUserMessage(r, content)

		default:
			client.sendEvent("error", map[string]interface{}{
				"content": "unknown message type: " + msgType,
			})
		}
	}
}

func (c *WSClient) processUserMessage(r *http.Request, message string) {
	callbacks := agent.ProcessCallbacks{
		OnDelta: func(delta string) {
			c.sendEvent("stream", map[string]interface{}{"content": delta})
		},
		OnToolCall: func(toolName string, args map[string]interface{}) {
			c.sendEvent("tool_call", map[string]interface{}{
				"tool": toolName,
				"args": args,
			})
		},
		OnToolResult: func(toolName string, result string) {
			if len(result) > 2000 {
				result = result[:2000] + "..."
			}
			c.sendEvent("tool_result", map[string]interface{}{
				"tool":   toolName,
				"result": result,
			})
		},
		OnSkillActive: func(skillName string) {
			c.sendEvent("skill_active", map[string]interface{}{
				"skill": skillName,
			})
		},
		OnToolArgDelta: func(toolName, toolID, jsonBuf string) {
			if toolName == "write_file" {
				htmlChunk, path := extractPartialHTML(jsonBuf)
				if htmlChunk != "" {
					c.sendEvent("html_preview_delta", map[string]interface{}{
						"html_chunk":    htmlChunk,
						"tool_call_id":  toolID,
						"total_len":     len(jsonBuf),
					})
				}
				if path != "" && htmlChunk != "" {
					c.sendEvent("html_preview_start", map[string]interface{}{
						"path":         path,
						"tool_call_id": toolID,
					})
				}
			}
		},
		OnSearchResults: func(results []map[string]interface{}) {
			c.sendEvent("search_results", map[string]interface{}{
				"results": results,
			})
		},
	}

	ctx := r.Context()
	response, err := c.server.agentLoop.ProcessMessage(ctx, message, c.username, c.sessionID, callbacks)
	if err != nil {
		c.sendEvent("error", map[string]interface{}{"content": err.Error()})
		return
	}

	c.sendEvent("response_done", map[string]interface{}{
		"content": response,
	})
}

func (c *WSClient) sendEvent(eventType string, data map[string]interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	msg := map[string]interface{}{
		"type": eventType,
	}
	for k, v := range data {
		msg[k] = v
	}

	encoded, err := json.Marshal(msg)
	if err != nil {
		slog.Error("failed to encode websocket message", "error", err)
		return
	}

	if err := c.conn.WriteMessage(websocket.TextMessage, encoded); err != nil {
		slog.Error("failed to send websocket message", "error", err)
	}
}

func extractPartialHTML(jsonBuf string) (htmlChunk string, path string) {
	var partial map[string]interface{}
	if err := json.Unmarshal([]byte(jsonBuf), &partial); err != nil {
		return "", ""
	}

	if c, ok := partial["content"].(string); ok {
		htmlChunk = c

		prefixes := []string{"<!DOCTYPE html>", "<html", "<!doctype html>"}
		for _, prefix := range prefixes {
			lower := ""
			for i := 0; i < len(htmlChunk) && i < len(prefix); i++ {
				c := htmlChunk[i]
				if c >= 'A' && c <= 'Z' {
					c += 32
				}
				lower += string(c)
			}
			if lower == prefix {
				if p, ok := partial["path"].(string); ok {
					path = p
				}
				break
			}
		}
	}

	return
}
