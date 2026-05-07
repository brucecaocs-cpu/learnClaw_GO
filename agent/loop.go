package agent

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"learnClaw_GO/provider"
	"learnClaw_GO/session"
	"learnClaw_GO/tool"
)

var skillPathPattern = regexp.MustCompile(`skills/([^/]+)/SKILL\.md`)

type AgentLoop struct {
	workspace       string
	provider        *provider.AnthropicProvider
	userManager     *UserManager
	skillsLoader    *SkillsLoader
	contextBuilder  *ContextBuilder
	sessionManager  *session.Manager
	toolRegistry    *tool.ToolRegistry
	runner          *AgentRunner
	memoryStore     *MemoryStore

	maxIterations           int
	consolidationThreshold  int
	timezone                string
	skillsDir               string

	readFileTool  *tool.ReadFileTool
	writeFileTool *tool.WriteFileTool
	listDirTool   *tool.ListDirTool
	editFileTool  *tool.EditFileTool
	webSearchTool *tool.WebSearchTool
	openMAICTool  *tool.OpenMAICTool
}

func NewAgentLoop(
	workspace string,
	p *provider.AnthropicProvider,
	rdb *redis.Client,
	maxIterations int,
	contextWindowTokens int,
	maxOutputTokens int,
	timezone string,
	skillsDir string,
	tavilyAPIKey string,
	openmaicBaseURL string,
	openmaicAccessCode string,
) (*AgentLoop, error) {
	usersDir := filepath.Join(workspace, "users")
	os.MkdirAll(usersDir, 0755)

	sessionsDir := filepath.Join(workspace, "sessions")
	os.MkdirAll(sessionsDir, 0755)

	memoryStore := NewMemoryStore(workspace, rdb)
	userManager := NewUserManager(workspace, rdb)
	skillsLoader := NewSkillsLoader(skillsDir)
	contextBuilder := NewContextBuilder(workspace, skillsDir, timezone)
	sessionManager := session.NewManager(workspace)
	toolRegistry := tool.NewToolRegistry()

	loop := &AgentLoop{
		workspace:              workspace,
		provider:               p,
		userManager:            userManager,
		skillsLoader:           skillsLoader,
		contextBuilder:         contextBuilder,
		sessionManager:         sessionManager,
		toolRegistry:           toolRegistry,
		memoryStore:            memoryStore,
		maxIterations:          maxIterations,
		consolidationThreshold: 60,
		timezone:               timezone,
		skillsDir:              skillsDir,
		readFileTool:           &tool.ReadFileTool{},
		writeFileTool:          &tool.WriteFileTool{},
		listDirTool:            &tool.ListDirTool{},
		editFileTool:           &tool.EditFileTool{},
		webSearchTool:          tool.NewWebSearchTool(tavilyAPIKey),
	}

	toolRegistry.Register(loop.readFileTool)
	toolRegistry.Register(loop.writeFileTool)
	toolRegistry.Register(loop.listDirTool)
	toolRegistry.Register(loop.editFileTool)
	toolRegistry.Register(loop.webSearchTool)

	if openmaicAccessCode != "" {
		loop.openMAICTool = tool.NewOpenMAICTool(openmaicBaseURL, openmaicAccessCode)
		toolRegistry.Register(loop.openMAICTool)
	}

	loop.runner = NewAgentRunner(p, toolRegistry, maxIterations, contextWindowTokens, maxOutputTokens)

	return loop, nil
}

func (al *AgentLoop) GetUserManager() *UserManager {
	return al.userManager
}

func (al *AgentLoop) GetSessionManager() *session.Manager {
	return al.sessionManager
}

func (al *AgentLoop) GetSkillsLoader() *SkillsLoader {
	return al.skillsLoader
}

func (al *AgentLoop) GetMemoryStore() *MemoryStore {
	return al.memoryStore
}

func (al *AgentLoop) GetToolRegistry() *tool.ToolRegistry {
	return al.toolRegistry
}

func (al *AgentLoop) GetConfigInfo() map[string]interface{} {
	return map[string]interface{}{
		"workspace": al.workspace,
		"timezone":  al.timezone,
		"skills_dir": al.skillsDir,
	}
}

type ProcessCallbacks struct {
	OnDelta         func(string)
	OnToolCall      func(string, map[string]interface{})
	OnToolResult    func(string, string)
	OnSkillActive   func(string)
	OnToolArgDelta  func(string, string, string)
	OnSearchResults func([]map[string]interface{})
}

func (al *AgentLoop) ProcessMessage(
	ctx context.Context,
	userMessage string,
	username string,
	sessionID string,
	callbacks ProcessCallbacks,
) (string, error) {
	userWorkspace := al.userManager.GetUserWorkspace(username)

	ctx = context.WithValue(ctx, "workspace", userWorkspace)
	ctx = context.WithValue(ctx, "skills_dir", al.skillsDir)

	sessionKey := username + ":" + sessionID
	sess := al.sessionManager.GetOrCreate(sessionKey)

	history := al.sessionManager.GetHistory(sess, 120)

	messages := al.contextBuilder.BuildMessages(ctx, history, userMessage, userWorkspace, username, al.memoryStore, al.skillsLoader)

	skillEvents := []map[string]string{}
	wrappedOnToolCall := func(toolName string, args map[string]interface{}) {
		if toolName == "read_file" {
			if path, ok := args["path"].(string); ok {
				matches := skillPathPattern.FindStringSubmatch(path)
				if len(matches) >= 2 {
					skillName := matches[1]
					skillEvents = append(skillEvents, map[string]string{
						"skill": skillName,
						"path":  path,
					})
					if callbacks.OnSkillActive != nil {
						callbacks.OnSkillActive(skillName)
					}
				}
			}
		}
		if callbacks.OnToolCall != nil {
			callbacks.OnToolCall(toolName, args)
		}
	}

	runnerCallbacks := RunnerCallbacks{
		OnDelta:        callbacks.OnDelta,
		OnToolCall:     wrappedOnToolCall,
		OnToolResult:   callbacks.OnToolResult,
		OnToolArgDelta: callbacks.OnToolArgDelta,
	}

	result, err := al.runner.Run(ctx, messages, runnerCallbacks)
	if err != nil {
		return "", err
	}

	al.sessionManager.AddMessage(sess, "user", userMessage, nil)

	if result.Text != "" {
		agentEvents := []map[string]interface{}{}
		for _, evt := range skillEvents {
			agentEvents = append(agentEvents, map[string]interface{}{
				"type":  "skill_active",
				"skill": evt["skill"],
				"path":  evt["path"],
			})
		}

		al.sessionManager.AddMessage(sess, "assistant", result.Text, map[string]interface{}{
			"search_results": result.SearchResults,
			"agent_events":   agentEvents,
		})
	}

	unconsolidated := len(sess.Messages) - sess.LastConsolidated
	if unconsolidated > al.consolidationThreshold {
		al.consolidateSession(sess)
	}

	al.sessionManager.Save(sess)

	al.appendTraceLog(ctx, result.Trace, skillEvents, result.Text, username)

	go al.runDream(ctx, username)

	return result.Text, nil
}

func (al *AgentLoop) appendTraceLog(ctx context.Context, trace *TraceCollector, skillEvents []map[string]string, finalResponse, username string) {
	traceStr := trace.FormatTrace()
	al.contextBuilder.AppendTraceLog(traceStr, skillEvents, finalResponse, username)
}

func (al *AgentLoop) consolidateSession(sess *session.Session) {
	sess.LastConsolidated = len(sess.Messages)
	if sess.LastConsolidated > 0 {
		sess.LastConsolidated--
	}
}

func (al *AgentLoop) runDream(ctx context.Context, username string) {
	memCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	lastCursor := al.memoryStore.GetLastDreamCursor(memCtx, username)
	newEntries, err := al.memoryStore.ReadUnprocessedHistory(memCtx, username, lastCursor)
	if err != nil || len(newEntries) == 0 {
		return
	}

	profile, _ := al.memoryStore.ReadUser(memCtx, username)
	if profile != nil {
		updated := false

		for _, entry := range newEntries {
			entryLower := strings.ToLower(entry)
			if profile.LearningGoal == "" {
				if tag := extractTag(entryLower, "学习目标", []string{"想做", "开发", "学习", "学"}); tag != "" {
					profile.LearningGoal = tag
					updated = true
				}
			}
			if profile.ProgrammingBasis == "" {
				if tag := extractTag(entryLower, "编程基础", []string{"零基础", "学过", "有基础", "熟练"}); tag != "" {
					profile.ProgrammingBasis = tag
					updated = true
				}
			}
			if profile.LearningStyle == "" {
				if tag := extractTag(entryLower, "学习方式", []string{"视频", "看书", "项目", "文字教程"}); tag != "" {
					profile.LearningStyle = tag
					updated = true
				}
			}
			if profile.DailyTime == "" {
				if tag := extractTag(entryLower, "学习时间", []string{"小时", "分钟"}); tag != "" {
					profile.DailyTime = tag
					updated = true
				}
			}
		}

		if updated {
			al.memoryStore.WriteUser(memCtx, username, profile)
			slog.Info("Dream: updated user profile", "username", username)
		}
	}

	mem, _ := al.memoryStore.ReadMemory(memCtx, username)
	if mem != nil {
		newContent := mem.MemoryMdContent
		added := 0
		for _, entry := range newEntries {
			if len(newContent)+len(entry) < 32000 {
				summary := truncateStr(entry, 500)
				if !strings.Contains(newContent, summary) {
					newContent += "\n- " + summary
					added++
				}
			}
		}
		if added > 0 {
			mem.MemoryMdContent = newContent
			al.memoryStore.WriteMemory(memCtx, username, mem)
			slog.Info("Dream: updated memory", "username", username, "entries_added", added)
		}
	}

	cursor := al.memoryStore.GetCursor(memCtx, username)
	al.memoryStore.SetLastDreamCursor(memCtx, username, cursor)
}

func extractTag(entry, field string, keywords []string) string {
	for _, kw := range keywords {
		if strings.Contains(entry, kw) {
			return kw
		}
	}
	return ""
}
