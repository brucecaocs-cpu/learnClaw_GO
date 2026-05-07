package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"learnClaw_GO/proto/gen"
)

var usernameRE = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)

type UserInfo struct {
	Username  string `json:"username"`
	Created   string `json:"created"`
	CreatedAt time.Time
}

type UserManager struct {
	workspace string
	redis     *redis.Client
}

func NewUserManager(workspace string, rdb *redis.Client) *UserManager {
	usersDir := filepath.Join(workspace, "users")
	os.MkdirAll(usersDir, 0755)
	return &UserManager{workspace: workspace, redis: rdb}
}

func (um *UserManager) hasRedis() bool {
	return um.redis != nil
}

// ---- file-based helpers ----

func (um *UserManager) fileSaveProfile(username string, profile *gen.UserProfile) error {
	data, _ := profile.Marshal()
	dir := filepath.Join(um.workspace, "users", username, "memory")
	os.MkdirAll(dir, 0755)
	return os.WriteFile(filepath.Join(dir, "profile.json"), data, 0644)
}

func (um *UserManager) fileLoadProfile(username string) (*gen.UserProfile, error) {
	path := filepath.Join(um.workspace, "users", username, "memory", "profile.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	profile := &gen.UserProfile{}
	if err := profile.Unmarshal(data); err != nil {
		return nil, err
	}
	return profile, nil
}

func (um *UserManager) fileDeleteUserData(username string) {
	dir := filepath.Join(um.workspace, "users", username, "memory")
	os.RemoveAll(dir)
}

func (um *UserManager) fileSaveMemory(username string, memory *gen.LongTermMemory) error {
	data, _ := memory.Marshal()
	dir := filepath.Join(um.workspace, "users", username, "memory")
	os.MkdirAll(dir, 0755)
	return os.WriteFile(filepath.Join(dir, "memory.json"), data, 0644)
}

// ---- UserManager methods ----

func (um *UserManager) ListUsers(ctx context.Context) ([]UserInfo, error) {
	if um.hasRedis() {
		keys, err := um.redis.Keys(ctx, "user:*:profile").Result()
		if err != nil {
			return nil, err
		}

		users := make([]UserInfo, 0, len(keys))
		for _, key := range keys {
			username := key[5 : len(key)-8]
			data, err := um.redis.Get(ctx, key).Bytes()
			if err != nil {
				continue
			}
			profile := &gen.UserProfile{}
			if err := profile.Unmarshal(data); err != nil {
				continue
			}
			users = append(users, UserInfo{
				Username: username,
				Created:  profile.CreatedAt,
			})
		}
		return users, nil
	}

	// file-based: scan users directory
	usersDir := filepath.Join(um.workspace, "users")
	entries, err := os.ReadDir(usersDir)
	if err != nil {
		return nil, nil
	}
	users := make([]UserInfo, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		username := entry.Name()
		if strings.HasPrefix(username, ".") || username == "sessions" {
			continue
		}
		profile, err := um.fileLoadProfile(username)
		if err != nil {
			continue
		}
		createdAt, _ := time.Parse(time.RFC3339, profile.CreatedAt)
		users = append(users, UserInfo{
			Username:  username,
			Created:   profile.CreatedAt,
			CreatedAt: createdAt,
		})
	}
	return users, nil
}

func (um *UserManager) UserExists(ctx context.Context, username string) bool {
	if um.hasRedis() {
		key := fmt.Sprintf("user:%s:profile", username)
		n, err := um.redis.Exists(ctx, key).Result()
		return err == nil && n > 0
	}
	_, err := um.fileLoadProfile(username)
	return err == nil
}

func (um *UserManager) GetUserWorkspace(username string) string {
	userDir := filepath.Join(um.workspace, "users", username)
	os.MkdirAll(userDir, 0755)
	os.MkdirAll(filepath.Join(userDir, "memory"), 0755)
	os.MkdirAll(filepath.Join(userDir, "sessions"), 0755)
	os.MkdirAll(filepath.Join(userDir, "learning_plans"), 0755)
	os.MkdirAll(filepath.Join(userDir, "animations"), 0755)
	return userDir
}

func (um *UserManager) CreateUser(ctx context.Context, username string) (*UserInfo, error) {
	if !usernameRE.MatchString(username) {
		return nil, fmt.Errorf("invalid username: %s", username)
	}
	if strings.HasPrefix(username, "_") {
		return nil, fmt.Errorf("username cannot start with underscore")
	}

	if um.UserExists(ctx, username) {
		return nil, fmt.Errorf("user already exists: %s", username)
	}

	now := time.Now().Format(time.RFC3339)
	profile := &gen.UserProfile{
		Username:           username,
		CreatedAt:          now,
		LearningGoal:       "",
		LearningStyle:      "",
		DailyTime:          "",
		ProgrammingBasis:   "",
		KnowledgeLevelJson: "{}",
	}

	memory := &gen.LongTermMemory{
		Username:           username,
		LearningPlanJson:   "{}",
		CompletedItemsJson: "[]",
		ProgressJson:       "{}",
		MemoryMdContent:    "# 长期记忆\n\n## 学习记录\n\n暂无记录。\n",
	}

	if um.hasRedis() {
		data, err := profile.Marshal()
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("user:%s:profile", username)
		if err := um.redis.Set(ctx, key, data, 0).Err(); err != nil {
			return nil, err
		}
		memData, _ := memory.Marshal()
		memKey := fmt.Sprintf("user:%s:memory", username)
		um.redis.Set(ctx, memKey, memData, 0)
	} else {
		um.fileSaveProfile(username, profile)
		um.fileSaveMemory(username, memory)
	}

	um.GetUserWorkspace(username)

	createdAt, _ := time.Parse(time.RFC3339, now)
	return &UserInfo{
		Username:  username,
		Created:   now,
		CreatedAt: createdAt,
	}, nil
}

func (um *UserManager) DeleteUser(ctx context.Context, username string) error {
	users, _ := um.ListUsers(ctx)
	if len(users) <= 1 {
		return fmt.Errorf("cannot delete the last user")
	}

	if um.hasRedis() {
		profileKey := fmt.Sprintf("user:%s:profile", username)
		memoryKey := fmt.Sprintf("user:%s:memory", username)
		cursorKey := fmt.Sprintf("user:%s:dream_cursor", username)
		historyKey := fmt.Sprintf("user:%s:history", username)
		um.redis.Del(ctx, profileKey, memoryKey, cursorKey, historyKey)
	} else {
		um.fileDeleteUserData(username)
	}

	userDir := filepath.Join(um.workspace, "users", username)
	os.RemoveAll(userDir)

	return nil
}

func (um *UserManager) GetUserProfile(ctx context.Context, username string) (*gen.UserProfile, error) {
	if um.hasRedis() {
		key := fmt.Sprintf("user:%s:profile", username)
		data, err := um.redis.Get(ctx, key).Bytes()
		if err != nil {
			return nil, err
		}
		profile := &gen.UserProfile{}
		if err := profile.Unmarshal(data); err != nil {
			return nil, err
		}
		return profile, nil
	}
	return um.fileLoadProfile(username)
}

func (um *UserManager) UpdateUserProfile(ctx context.Context, username string, profile *gen.UserProfile) error {
	if um.hasRedis() {
		key := fmt.Sprintf("user:%s:profile", username)
		data, err := profile.Marshal()
		if err != nil {
			return err
		}
		return um.redis.Set(ctx, key, data, 0).Err()
	}
	return um.fileSaveProfile(username, profile)
}
