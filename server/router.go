package server

import (
	"log/slog"
	"net/http"
	"time"
)

func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
		w.Header().Set("Access-Control-Max-Age", "86400")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t0 := time.Now()
		next.ServeHTTP(w, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"duration", time.Since(t0).String(),
		)
	})
}

func SetupRouter(s *Server) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", s.handleRoot)
	mux.HandleFunc("GET /api/users", s.handleListUsers)
	mux.HandleFunc("POST /api/users", s.handleCreateUser)
	mux.HandleFunc("DELETE /api/users/{username}", s.handleDeleteUser)
	mux.HandleFunc("POST /api/chat", s.handleChat)
	mux.HandleFunc("GET /api/memory", s.handleGetMemory)
	mux.HandleFunc("GET /api/skills", s.handleGetSkills)
	mux.HandleFunc("GET /api/skills/{name}", s.handleGetSkillContent)
	mux.HandleFunc("GET /api/config", s.handleGetConfig)
	mux.HandleFunc("POST /api/config", s.handleUpdateConfig)
	mux.HandleFunc("GET /api/files/{username}/{file_path...}", s.handleServeFile)
	mux.HandleFunc("GET /api/sessions/{username}", s.handleListSessions)
	mux.HandleFunc("POST /api/sessions/{username}", s.handleCreateSession)
	mux.HandleFunc("DELETE /api/sessions/{username}/{session_id}", s.handleDeleteSession)
	mux.HandleFunc("GET /api/sessions/{username}/{session_id}/messages", s.handleGetSessionMessages)
	mux.HandleFunc("GET /ws/chat", s.handleWebSocket)

	var handler http.Handler = mux
	handler = CORSMiddleware(handler)
	handler = LoggingMiddleware(handler)

	return handler
}
