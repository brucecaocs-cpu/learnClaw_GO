package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"learnClaw_GO/proto/gen"
)

type MemoryStore struct {
	workspace  string
	redis      *redis.Client
	soulFile   string
	toolsFile  string
	maxHistory int
}

func NewMemoryStore(workspace string, rdb *redis.Client) *MemoryStore {
	return &MemoryStore{
		workspace:  workspace,
		redis:      rdb,
		soulFile:   filepath.Join(workspace, "SOUL.md"),
		toolsFile:  filepath.Join(workspace, "TOOLS.md"),
		maxHistory: 1000,
	}
}

func (ms *MemoryStore) hasRedis() bool {
	return ms.redis != nil
}

// ---- file-based helpers ----

func (ms *MemoryStore) userMemoryDir(username string) string {
	dir := filepath.Join(ms.workspace, "users", username, "memory")
	os.MkdirAll(dir, 0755)
	return dir
}

func (ms *MemoryStore) fileReadJSON(username, filename string, v interface{}) error {
	path := filepath.Join(ms.userMemoryDir(username), filename)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func (ms *MemoryStore) fileWriteJSON(username, filename string, v interface{}) error {
	path := filepath.Join(ms.userMemoryDir(username), filename)
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// ---- LongTermMemory ----

func (ms *MemoryStore) ReadMemory(ctx context.Context, username string) (*gen.LongTermMemory, error) {
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:memory", username)
		data, err := ms.redis.Get(ctx, key).Bytes()
		if err != nil {
			if err == redis.Nil {
				return &gen.LongTermMemory{Username: username}, nil
			}
			return nil, err
		}
		mem := &gen.LongTermMemory{}
		if err := mem.Unmarshal(data); err != nil {
			return &gen.LongTermMemory{Username: username}, nil
		}
		return mem, nil
	}

	mem := &gen.LongTermMemory{Username: username}
	if err := ms.fileReadJSON(username, "memory.json", mem); err != nil {
		return &gen.LongTermMemory{Username: username}, nil
	}
	return mem, nil
}

func (ms *MemoryStore) WriteMemory(ctx context.Context, username string, mem *gen.LongTermMemory) error {
	data, err := mem.Marshal()
	if err != nil {
		return err
	}
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:memory", username)
		return ms.redis.Set(ctx, key, data, 0).Err()
	}
	return ms.fileWriteJSON(username, "memory.json", mem)
}

func (ms *MemoryStore) GetMemoryContext(ctx context.Context, username string) string {
	mem, err := ms.ReadMemory(ctx, username)
	if err != nil {
		return ""
	}
	if mem.MemoryMdContent != "" {
		return mem.MemoryMdContent
	}
	return ""
}

func (ms *MemoryStore) ReadSoul() string {
	data, err := os.ReadFile(ms.soulFile)
	if err != nil {
		return ""
	}
	return string(data)
}

func (ms *MemoryStore) ReadTools() string {
	data, err := os.ReadFile(ms.toolsFile)
	if err != nil {
		return ""
	}
	return string(data)
}

// ---- UserProfile ----

func (ms *MemoryStore) ReadUser(ctx context.Context, username string) (*gen.UserProfile, error) {
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:profile", username)
		data, err := ms.redis.Get(ctx, key).Bytes()
		if err != nil {
			if err == redis.Nil {
				return &gen.UserProfile{Username: username}, nil
			}
			return nil, err
		}
		profile := &gen.UserProfile{}
		if err := profile.Unmarshal(data); err != nil {
			return &gen.UserProfile{Username: username}, nil
		}
		return profile, nil
	}

	profile := &gen.UserProfile{Username: username}
	if err := ms.fileReadJSON(username, "profile.json", profile); err != nil {
		return &gen.UserProfile{Username: username}, nil
	}
	return profile, nil
}

func (ms *MemoryStore) WriteUser(ctx context.Context, username string, profile *gen.UserProfile) error {
	data, err := profile.Marshal()
	if err != nil {
		return err
	}
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:profile", username)
		return ms.redis.Set(ctx, key, data, 0).Err()
	}
	return ms.fileWriteJSON(username, "profile.json", profile)
}

func (ms *MemoryStore) FormatUserProfile(profile *gen.UserProfile) string {
	var sb strings.Builder
	sb.WriteString("# 用户学习画像\n\n")
	sb.WriteString("以下信息由用户在学习对话中自然透露，由 learnClaw 自动提取和维护。\n\n")
	sb.WriteString("## 基本信息\n\n")
	sb.WriteString(fmt.Sprintf("- 加入时间: %s\n", profile.CreatedAt))
	if profile.LearningGoal != "" {
		sb.WriteString(fmt.Sprintf("- 学习目标: %s\n", profile.LearningGoal))
	}
	sb.WriteString("\n## 学习偏好\n\n")
	if profile.LearningStyle != "" {
		sb.WriteString(fmt.Sprintf("- 偏好学习方式: %s\n", profile.LearningStyle))
	}
	if profile.DailyTime != "" {
		sb.WriteString(fmt.Sprintf("- 每日可用学习时间: %s\n", profile.DailyTime))
	}
	if profile.ProgrammingBasis != "" {
		sb.WriteString(fmt.Sprintf("- 编程基础: %s\n", profile.ProgrammingBasis))
	}
	sb.WriteString("\n## 知识水平\n\n")
	if profile.KnowledgeLevelJson != "" {
		var levels map[string]interface{}
		if json.Unmarshal([]byte(profile.KnowledgeLevelJson), &levels) == nil {
			for k, v := range levels {
				sb.WriteString(fmt.Sprintf("- %s: %v\n", k, v))
			}
		}
	}
	return sb.String()
}

// ---- History ----

type historyEntry struct {
	Score float64 `json:"score"`
	Entry string  `json:"entry"`
}

func (ms *MemoryStore) readHistoryFile(username string) ([]historyEntry, error) {
	path := filepath.Join(ms.userMemoryDir(username), "history.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	entries := make([]historyEntry, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e historyEntry
		if json.Unmarshal([]byte(line), &e) == nil {
			entries = append(entries, e)
		}
	}
	return entries, nil
}

func (ms *MemoryStore) writeHistoryFile(username string, entries []historyEntry) error {
	path := filepath.Join(ms.userMemoryDir(username), "history.jsonl")
	var sb strings.Builder
	for _, e := range entries {
		b, _ := json.Marshal(e)
		sb.Write(b)
		sb.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(sb.String()), 0644)
}

func (ms *MemoryStore) AppendHistory(ctx context.Context, username string, entry string) error {
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:history", username)
		score := float64(time.Now().UnixNano())
		if err := ms.redis.ZAdd(ctx, key, redis.Z{Score: score, Member: entry}).Err(); err != nil {
			return err
		}
		count, _ := ms.redis.ZCard(ctx, key).Result()
		if count > int64(ms.maxHistory) {
			removeCount := count - int64(ms.maxHistory)
			ms.redis.ZRemRangeByRank(ctx, key, 0, removeCount-1)
		}
		cursorKey := fmt.Sprintf("user:%s:cursor", username)
		ms.redis.Incr(ctx, cursorKey)
		return nil
	}

	entries, _ := ms.readHistoryFile(username)
	e := historyEntry{
		Score: float64(time.Now().UnixNano()),
		Entry: entry,
	}
	entries = append(entries, e)

	if len(entries) > ms.maxHistory {
		entries = entries[len(entries)-ms.maxHistory:]
	}

	cursor := ms.fileGetInt(username, "cursor.txt")
	ms.fileSetInt(username, "cursor.txt", cursor+1)

	return ms.writeHistoryFile(username, entries)
}

func (ms *MemoryStore) ReadUnprocessedHistory(ctx context.Context, username string, sinceCursor int64) ([]string, error) {
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:history", username)
		members, err := ms.redis.ZRangeByScore(ctx, key, &redis.ZRangeBy{
			Min: strconv.FormatInt(sinceCursor, 10),
			Max: "+inf",
		}).Result()
		if err != nil {
			return nil, err
		}
		return members, nil
	}

	entries, err := ms.readHistoryFile(username)
	if err != nil {
		return nil, nil
	}
	result := make([]string, 0)
	for _, e := range entries {
		if int64(e.Score) > sinceCursor {
			result = append(result, e.Entry)
		}
	}
	return result, nil
}

func (ms *MemoryStore) GetRecentHistory(ctx context.Context, username string, maxEntries int, maxChars int) string {
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:history", username)
		entries, err := ms.redis.ZRevRange(ctx, key, 0, int64(maxEntries-1)).Result()
		if err != nil || len(entries) == 0 {
			return ""
		}

		var sb strings.Builder
		sb.WriteString("## 最近交互历史\n\n")
		for i := len(entries) - 1; i >= 0; i-- {
			line := entries[i]
			if sb.Len()-len("## 最近交互历史\n\n") > maxChars {
				break
			}
			sb.WriteString(line)
			sb.WriteString("\n")
		}
		return sb.String()
	}

	entries, err := ms.readHistoryFile(username)
	if err != nil || len(entries) == 0 {
		return ""
	}

	// sort by score descending, take last maxEntries
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Score > entries[j].Score
	})
	if len(entries) > maxEntries {
		entries = entries[:maxEntries]
	}
	// reverse to chronological
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Score < entries[j].Score
	})

	var sb strings.Builder
	sb.WriteString("## 最近交互历史\n\n")
	for _, e := range entries {
		if sb.Len()-len("## 最近交互历史\n\n") > maxChars {
			break
		}
		sb.WriteString(e.Entry)
		sb.WriteString("\n")
	}
	return sb.String()
}

// ---- Cursors ----

func (ms *MemoryStore) fileGetInt(username, filename string) int64 {
	path := filepath.Join(ms.userMemoryDir(username), filename)
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	val, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0
	}
	return val
}

func (ms *MemoryStore) fileSetInt(username, filename string, val int64) error {
	path := filepath.Join(ms.userMemoryDir(username), filename)
	return os.WriteFile(path, []byte(strconv.FormatInt(val, 10)), 0644)
}

func (ms *MemoryStore) GetLastDreamCursor(ctx context.Context, username string) int64 {
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:dream_cursor", username)
		val, err := ms.redis.Get(ctx, key).Int64()
		if err != nil {
			return 0
		}
		return val
	}
	return ms.fileGetInt(username, "dream_cursor.txt")
}

func (ms *MemoryStore) SetLastDreamCursor(ctx context.Context, username string, cursor int64) error {
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:dream_cursor", username)
		return ms.redis.Set(ctx, key, cursor, 0).Err()
	}
	return ms.fileSetInt(username, "dream_cursor.txt", cursor)
}

func (ms *MemoryStore) GetCursor(ctx context.Context, username string) int64 {
	if ms.hasRedis() {
		key := fmt.Sprintf("user:%s:cursor", username)
		val, err := ms.redis.Get(ctx, key).Int64()
		if err != nil {
			return 0
		}
		return val
	}
	return ms.fileGetInt(username, "cursor.txt")
}

func (ms *MemoryStore) LoadBootstrapFiles(ctx context.Context, userWorkspace string, username string) map[string]string {
	result := make(map[string]string)

	if content := ms.ReadSoul(); content != "" {
		result["SOUL.md"] = content
	}
	if content := ms.ReadTools(); content != "" {
		result["TOOLS.md"] = content
	}

	userFile := filepath.Join(userWorkspace, "USER.md")
	if data, err := os.ReadFile(userFile); err == nil {
		result["USER.md"] = string(data)
	} else {
		profile, _ := ms.ReadUser(ctx, username)
		if profile != nil {
			result["USER.md"] = ms.FormatUserProfile(profile)
		}
	}

	return result
}
