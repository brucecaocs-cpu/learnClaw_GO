package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"learnClaw_GO/agent"
)

type Server struct {
	agentLoop  *agent.AgentLoop
	config     interface{}
}

func NewServer(loop *agent.AgentLoop, cfg interface{}) *Server {
	return &Server{
		agentLoop: loop,
		config:    cfg,
	}
}

func writeJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"detail": msg,
	})
}

func decodeBody(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	indexPath := filepath.Join("web", "index.html")
	if _, err := os.Stat(indexPath); err == nil {
		http.ServeFile(w, r, indexPath)
		return
	}
	writeJSON(w, map[string]string{
		"name":    "learnClaw_GO",
		"version": "0.1.0",
	})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.agentLoop.GetUserManager().ListUsers(r.Context())
	if err != nil {
		writeError(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]interface{}{"users": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, "invalid request body", 400)
		return
	}

	user, err := s.agentLoop.GetUserManager().CreateUser(r.Context(), req.Username)
	if err != nil {
		writeJSON(w, map[string]interface{}{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}

	writeJSON(w, map[string]interface{}{
		"ok":   true,
		"user": user,
	})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	if err := s.agentLoop.GetUserManager().DeleteUser(r.Context(), username); err != nil {
		writeJSON(w, map[string]interface{}{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true})
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message  string `json:"message"`
		Username string `json:"username"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, "invalid request body", 400)
		return
	}
	if req.Username == "" {
		req.Username = "default"
	}

	ctx := r.Context()
	response, err := s.agentLoop.ProcessMessage(ctx, req.Message, req.Username, "default", agent.ProcessCallbacks{})
	if err != nil {
		writeError(w, err.Error(), 500)
		return
	}

	writeJSON(w, map[string]interface{}{"response": response})
}

func (s *Server) handleGetMemory(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	if username == "" {
		username = "default"
	}

	store := s.agentLoop.GetMemoryStore()
	mem, _ := store.ReadMemory(r.Context(), username)
	profile, _ := store.ReadUser(r.Context(), username)

	userInfo := ""
	if profile != nil {
		userInfo = store.FormatUserProfile(profile)
	}

	memoryContent := ""
	if mem != nil {
		memoryContent = mem.MemoryMdContent
	}

	writeJSON(w, map[string]interface{}{
		"memory": memoryContent,
		"user":   userInfo,
		"soul":   store.ReadSoul(),
	})
}

func (s *Server) handleGetSkills(w http.ResponseWriter, r *http.Request) {
	skills := s.agentLoop.GetSkillsLoader().ListSkills()
	writeJSON(w, map[string]interface{}{"skills": skills})
}

func (s *Server) handleGetSkillContent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	content, err := s.agentLoop.GetSkillsLoader().LoadSkill(name)
	if err != nil {
		writeError(w, "skill not found", 404)
		return
	}

	files := s.agentLoop.GetSkillsLoader().ListSkillFiles(name)
	writeJSON(w, map[string]interface{}{
		"name":    name,
		"content": content,
		"files":   files,
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.agentLoop.GetConfigInfo()
	writeJSON(w, cfg)
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BaseURL *string `json:"base_url"`
		APIKey  *string `json:"api_key"`
		Model   *string `json:"model"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, "invalid request body", 400)
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true})
}

func (s *Server) handleServeFile(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	filePath := r.PathValue("file_path")

	workspace := s.agentLoop.GetUserManager().GetUserWorkspace(username)
	fullPath := filepath.Join(workspace, filePath)

	cleanFull, _ := filepath.Abs(fullPath)
	cleanWorkspace, _ := filepath.Abs(workspace)
	if !strings.HasPrefix(cleanFull, cleanWorkspace) {
		writeError(w, "path not allowed", 403)
		return
	}

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		writeError(w, "file not found", 404)
		return
	}

	http.ServeFile(w, r, fullPath)
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	sessions := s.agentLoop.GetSessionManager().ListSessions(username)
	writeJSON(w, map[string]interface{}{"sessions": sessions})
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	sessionID, err := s.agentLoop.GetSessionManager().CreateSession(username)
	if err != nil {
		writeError(w, err.Error(), 500)
		return
	}
	writeJSON(w, map[string]interface{}{
		"ok":         true,
		"session_id": sessionID,
	})
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	sessionID := r.PathValue("session_id")
	key := fmt.Sprintf("%s:%s", username, sessionID)
	s.agentLoop.GetSessionManager().DeleteSession(key)
	writeJSON(w, map[string]interface{}{"ok": true})
}

func (s *Server) handleGetSessionMessages(w http.ResponseWriter, r *http.Request) {
	username := r.PathValue("username")
	sessionID := r.PathValue("session_id")
	key := fmt.Sprintf("%s:%s", username, sessionID)
	messages := s.agentLoop.GetSessionManager().GetDisplayMessages(key)
	writeJSON(w, map[string]interface{}{"messages": messages})
}

