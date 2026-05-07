package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Session struct {
	Key              string                   `json:"key"`
	Messages         []map[string]interface{} `json:"messages"`
	CreatedAt        time.Time                `json:"created_at"`
	UpdatedAt        time.Time                `json:"updated_at"`
	Metadata         map[string]interface{}   `json:"metadata"`
	LastConsolidated int                      `json:"last_consolidated"`
}

type SessionInfo struct {
	SessionID    string `json:"session_id"`
	Key          string `json:"key"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	MessageCount int    `json:"message_count"`
}

type Manager struct {
	workspace string
	cache     map[string]*Session
}

func NewManager(workspace string) *Manager {
	os.MkdirAll(filepath.Join(workspace, "sessions"), 0755)
	return &Manager{
		workspace: workspace,
		cache:     make(map[string]*Session),
	}
}

func (m *Manager) sessionPath(key string) string {
	safe := strings.ReplaceAll(key, ":", "_")
	safe = strings.ReplaceAll(safe, "/", "_")
	return filepath.Join(m.workspace, "sessions", safe+".jsonl")
}

func (m *Manager) GetOrCreate(key string) *Session {
	if session, ok := m.cache[key]; ok {
		return session
	}

	session, err := m.load(key)
	if err != nil || session == nil {
		session = &Session{
			Key:       key,
			Messages:  []map[string]interface{}{},
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
			Metadata:  make(map[string]interface{}),
		}
		m.cache[key] = session
		m.Save(session)
		return session
	}

	m.cache[key] = session
	return session
}

func (m *Manager) load(key string) (*Session, error) {
	path := m.sessionPath(key)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty session file")
	}

	var metaLine map[string]interface{}
	if err := json.Unmarshal([]byte(lines[0]), &metaLine); err != nil {
		return nil, err
	}

	session := &Session{
		Key:              key,
		Messages:         []map[string]interface{}{},
		Metadata:         make(map[string]interface{}),
		LastConsolidated: 0,
	}

	if t, ok := metaLine["_type"].(string); ok && t == "metadata" {
		if ca, ok := metaLine["created_at"].(string); ok {
			session.CreatedAt, _ = time.Parse(time.RFC3339, ca)
		}
		if ua, ok := metaLine["updated_at"].(string); ok {
			session.UpdatedAt, _ = time.Parse(time.RFC3339, ua)
		}
		if lc, ok := metaLine["last_consolidated"].(float64); ok {
			session.LastConsolidated = int(lc)
		}
	}

	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		var msg map[string]interface{}
		if err := json.Unmarshal([]byte(line), &msg); err == nil {
			session.Messages = append(session.Messages, msg)
		}
	}

	return session, nil
}

func (m *Manager) Save(session *Session) error {
	session.UpdatedAt = time.Now()

	metaLine := map[string]interface{}{
		"_type":             "metadata",
		"created_at":        session.CreatedAt.Format(time.RFC3339),
		"updated_at":        session.UpdatedAt.Format(time.RFC3339),
		"last_consolidated": session.LastConsolidated,
	}

	lines := []string{}
	metaJSON, _ := json.Marshal(metaLine)
	lines = append(lines, string(metaJSON))

	for _, msg := range session.Messages {
		msgJSON, _ := json.Marshal(msg)
		lines = append(lines, string(msgJSON))
	}

	content := strings.Join(lines, "\n") + "\n"

	path := m.sessionPath(session.Key)
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(content), 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func (m *Manager) AddMessage(session *Session, role string, content string, extras map[string]interface{}) {
	msg := map[string]interface{}{
		"role":      role,
		"content":   content,
		"timestamp": time.Now().Format(time.RFC3339),
	}
	for k, v := range extras {
		msg[k] = v
	}
	session.Messages = append(session.Messages, msg)
}

func (m *Manager) GetHistory(session *Session, maxMessages int) []map[string]interface{} {
	msgs := session.Messages
	if session.LastConsolidated > 0 && session.LastConsolidated < len(msgs) {
		msgs = msgs[session.LastConsolidated:]
	}

	startUserIdx := -1
	for i, msg := range msgs {
		if role, _ := msg["role"].(string); role == "user" {
			startUserIdx = i
			break
		}
	}
	if startUserIdx >= 0 {
		msgs = msgs[startUserIdx:]
	}

	if len(msgs) > maxMessages {
		msgs = msgs[len(msgs)-maxMessages:]
	}

	result := make([]map[string]interface{}, 0, len(msgs))
	for _, msg := range msgs {
		clean := map[string]interface{}{
			"role":    msg["role"],
			"content": msg["content"],
		}
		if tc, ok := msg["tool_calls"]; ok {
			clean["tool_calls"] = tc
		}
		if tci, ok := msg["tool_call_id"]; ok {
			clean["tool_call_id"] = tci
		}
		if name, ok := msg["name"]; ok {
			clean["name"] = name
		}
		result = append(result, clean)
	}
	return result
}

func (m *Manager) ListSessions(username string) []SessionInfo {
	pattern := filepath.Join(m.workspace, "sessions", username+"*.jsonl")
	matches, _ := filepath.Glob(pattern)

	infos := make([]SessionInfo, 0, len(matches))
	for _, match := range matches {
		base := filepath.Base(match)
		base = strings.TrimSuffix(base, ".jsonl")
		sessionID := strings.TrimPrefix(base, username+"_")
		if sessionID == base {
			sessionID = "default"
		}

		s, err := m.load(username + ":" + sessionID)
		if err != nil {
			continue
		}

		infos = append(infos, SessionInfo{
			SessionID:    sessionID,
			Key:          s.Key,
			CreatedAt:    s.CreatedAt.Format(time.RFC3339),
			UpdatedAt:    s.UpdatedAt.Format(time.RFC3339),
			MessageCount: len(s.Messages),
		})
	}
	return infos
}

func (m *Manager) CreateSession(username string) (string, error) {
	b := make([]byte, 4)
	rand.Read(b)
	sessionID := hex.EncodeToString(b)
	key := username + ":" + sessionID
	_ = m.GetOrCreate(key)

	path := m.sessionPath(key)
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	metaLine := map[string]interface{}{
		"_type":      "metadata",
		"created_at": time.Now().Format(time.RFC3339),
		"updated_at": time.Now().Format(time.RFC3339),
	}
	metaJSON, _ := json.Marshal(metaLine)
	f.Write(metaJSON)
	f.Write([]byte("\n"))

	return sessionID, nil
}

func (m *Manager) DeleteSession(key string) error {
	path := m.sessionPath(key)
	delete(m.cache, key)
	return os.Remove(path)
}

func (m *Manager) GetDisplayMessages(key string) []map[string]interface{} {
	session := m.GetOrCreate(key)
	msgs := session.Messages

	result := make([]map[string]interface{}, 0)
	for _, msg := range msgs {
		role, _ := msg["role"].(string)

		if role == "user" || role == "assistant" {
			clean := map[string]interface{}{
				"role":    role,
				"content": msg["content"],
			}

			if ts, ok := msg["timestamp"]; ok {
				clean["timestamp"] = ts
			}
			if sr, ok := msg["search_results"]; ok {
				clean["search_results"] = sr
			}
			if ae, ok := msg["agent_events"]; ok {
				clean["agent_events"] = ae
			}
			result = append(result, clean)
		}
	}
	return result
}
