package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ContextBuilder struct {
	workspace  string
	skillsDir  string
	timezone   *time.Location
	timezoneStr string
}

func NewContextBuilder(workspace, skillsDir, timezoneStr string) *ContextBuilder {
	loc, err := time.LoadLocation(timezoneStr)
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}

	return &ContextBuilder{
		workspace:   workspace,
		skillsDir:   skillsDir,
		timezone:    loc,
		timezoneStr: timezoneStr,
	}
}

func (cb *ContextBuilder) getIdentity(userWorkspace string) string {
	return fmt.Sprintf(`# learnClaw — 个性化学习智能体

你是 learnClaw，一个专注于个性化教育的 AI 学习导师。

## 你的核心能力
- 通过 Memory 系统记住每个用户的学习画像、知识水平和学习目标
- 灵活编排各类 Skill（knowledge_animation、learning_plan、memory、openmaic、quiz、video_recommend）和 Tool（搜索、计算）
- 根据用户的当前水平和认知负荷动态调整教学策略

## 教学原则
1. **引导式教学**：通过提问启发思考，而非直接给出答案
2. **认知负荷管理**：合理拆分知识粒度，避免一次灌输过多信息
3. **个性化适配**：根据用户反馈实时调整难度和节奏
4. **积极反馈**：及时肯定进步，错误时耐心引导而非批评
5. **知行合一**：每个知识点配套实践练习

## 工作空间
- 路径：%s
- 平台：Windows AMD64

## 交互方式
- 当用户提出学习需求时，先了解其水平和目标
- 根据需要选择合适的 Skill 来辅助教学
- 使用 web_search 搜索学习资源和参考材料
- 将重要的学习信息记录到记忆文件中

## 引用规范（必须严格遵守）
- 使用 web_search 搜索后，在回复中**必须**使用 [1]、[2] 等编号标记引用搜索结果中的信息
- 搜索结果的编号在工具返回内容中已标注（如 [1] **标题**），直接使用对应编号
- 引用标记放在引用信息的末尾
- 一条信息引用自同一个来源就只标记一次，不同信息引用不同来源分别标记
- 即使没有逐字引用，只要是参考了搜索结果的信息，都要标注来源`, userWorkspace)
}

func (cb *ContextBuilder) BuildSystemPrompt(ctx context.Context, userWorkspace, username string, memoryStore *MemoryStore, skillsLoader *SkillsLoader) string {
	now := time.Now().In(cb.timezone)
	parts := []string{}

	parts = append(parts, cb.getIdentity(userWorkspace))
	parts = append(parts, "---")

	bootstrapFiles := memoryStore.LoadBootstrapFiles(ctx, userWorkspace, username)

	for _, filename := range []string{"SOUL.md", "USER.md", "TOOLS.md"} {
		if content, ok := bootstrapFiles[filename]; ok && content != "" {
			parts = append(parts, fmt.Sprintf("## %s\n\n%s", filename, content))
		}
	}
	parts = append(parts, "---")

	memoryContext := memoryStore.GetMemoryContext(ctx, username)
	if memoryContext != "" {
		parts = append(parts, "## 长期记忆\n\n"+memoryContext)
	} else {
		userFile := filepath.Join(userWorkspace, "MEMORY.md")
		if data, err := os.ReadFile(userFile); err == nil {
			parts = append(parts, "## 长期记忆\n\n"+string(data))
		}
	}
	parts = append(parts, "---")

	alwaysSkills := skillsLoader.GetAlwaysSkills()
	if len(alwaysSkills) > 0 {
		alwaysContent := skillsLoader.LoadSkillsForContext(alwaysSkills)
		if alwaysContent != "" {
			parts = append(parts, alwaysContent)
			parts = append(parts, "---")
		}
	}

	onDemandSummary := skillsLoader.BuildSkillsSummary()
	if onDemandSummary != "" {
		parts = append(parts, "## 可用的按需 Skill\n\n当你需要使用以下 Skill 时，先用 `read_file` 读取对应的 SKILL.md 文件来了解具体用法：\n\n"+onDemandSummary)
		parts = append(parts, "---")
	}

	recentHistory := memoryStore.GetRecentHistory(ctx, username, 50, 32000)
	if recentHistory != "" {
		parts = append(parts, recentHistory)
	}

	_ = now
	return strings.Join(parts, "\n\n")
}

func (cb *ContextBuilder) BuildMessages(
	ctx context.Context,
	history []map[string]interface{},
	currentMessage string,
	userWorkspace string,
	username string,
	memoryStore *MemoryStore,
	skillsLoader *SkillsLoader,
) []map[string]interface{} {
	systemPrompt := cb.BuildSystemPrompt(ctx, userWorkspace, username, memoryStore, skillsLoader)

	messages := []map[string]interface{}{
		{
			"role":    "system",
			"content": systemPrompt,
		},
	}

	messages = append(messages, history...)

	now := time.Now().In(cb.timezone)
	userMsg := fmt.Sprintf("[%s]\n\n%s", now.Format("2006-01-02 15:04"), currentMessage)

	if len(messages) > 0 {
		last := messages[len(messages)-1]
		if role, _ := last["role"].(string); role == "user" {
			if existing, ok := last["content"].(string); ok {
				last["content"] = existing + "\n\n" + userMsg
				return messages
			}
		}
	}

	messages = append(messages, map[string]interface{}{
		"role":    "user",
		"content": userMsg,
	})

	cb.dumpPromptLog(messages, currentMessage, username)
	return messages
}

func (cb *ContextBuilder) dumpPromptLog(messages []map[string]interface{}, currentMessage, username string) {
	logDir := filepath.Join(cb.workspace, "logs", "prompts", username)
	os.MkdirAll(logDir, 0755)

	timestamp := time.Now().Format("2006-01-02_15-04-05_000")
	logPath := filepath.Join(logDir, timestamp+".md")

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# Prompt Log — %s\n\n", time.Now().Format("2006-01-02 15:04:05")))
	sb.WriteString(fmt.Sprintf("- **User message**: %s\n", currentMessage))
	sb.WriteString(fmt.Sprintf("- **User workspace**: %s\n", filepath.Join(cb.workspace, "users", username)))

	totalChars := 0
	totalMessages := len(messages)
	for _, msg := range messages {
		if content, ok := msg["content"].(string); ok {
			totalChars += len(content)
		}
	}
	sb.WriteString(fmt.Sprintf("- **Messages**: %d total\n", totalMessages))
	sb.WriteString(fmt.Sprintf("- **Total chars**: ~%d\n", totalChars))
	sb.WriteString("\n---\n\n")

	for i, msg := range messages {
		role, _ := msg["role"].(string)
		content, _ := msg["content"].(string)
		sb.WriteString(fmt.Sprintf("## [%d] %s\n\n%s\n\n", i, role, content))
	}

	os.WriteFile(logPath, []byte(sb.String()), 0644)
}

func (cb *ContextBuilder) AppendTraceLog(trace string, skillEvents []map[string]string, finalResponse, username string) {
	logDir := filepath.Join(cb.workspace, "logs", "prompts", username)
	os.MkdirAll(logDir, 0755)

	entries, err := os.ReadDir(logDir)
	if err != nil || len(entries) == 0 {
		return
	}

	latest := entries[len(entries)-1]
	logPath := filepath.Join(logDir, latest.Name())

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()

	f.WriteString("\n---\n\n## Agent Trace\n\n")

	if len(skillEvents) > 0 {
		f.WriteString("### Skill Activations\n\n")
		for _, evt := range skillEvents {
			f.WriteString(fmt.Sprintf("- 🔧 **%s** — read via `%s`\n", evt["skill"], evt["path"]))
		}
		f.WriteString("\n")
	}

	f.WriteString(trace)
	f.WriteString(fmt.Sprintf("\n\n## Final Response\n\n%s\n", truncateStr(finalResponse, 500)))
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
