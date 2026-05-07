package agent

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var stripFrontmatterRE = regexp.MustCompile(`(?s)^---\s*\r?\n(.*?)\r?\n---\s*\r?\n?`)

type SkillEntry struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Description string   `json:"description"`
	Files       []string `json:"files"`
}

type SkillsLoader struct {
	skillsDir string
}

func NewSkillsLoader(skillsDir string) *SkillsLoader {
	return &SkillsLoader{skillsDir: skillsDir}
}

func (sl *SkillsLoader) skillEntries() []SkillEntry {
	entries := []SkillEntry{}
	dirs, err := os.ReadDir(sl.skillsDir)
	if err != nil {
		return entries
	}

	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		skillFile := filepath.Join(sl.skillsDir, dir.Name(), "SKILL.md")
		if _, err := os.Stat(skillFile); err == nil {
			extraFiles := []string{}
			skillDir := filepath.Join(sl.skillsDir, dir.Name())
			filepath.Walk(skillDir, func(path string, info os.FileInfo, err error) error {
				if err != nil {
					return nil
				}
				if info.IsDir() {
					return nil
				}
				if strings.EqualFold(info.Name(), "SKILL.MD") {
					return nil
				}
				if strings.HasPrefix(info.Name(), ".") {
					return nil
				}
				rel, _ := filepath.Rel(skillDir, path)
				extraFiles = append(extraFiles, filepath.ToSlash(rel))
				return nil
			})

			entries = append(entries, SkillEntry{
				Name:  dir.Name(),
				Path:  skillFile,
				Files: extraFiles,
			})
		}
	}
	return entries
}

func (sl *SkillsLoader) ListSkills() []SkillEntry {
	skills := []SkillEntry{}
	for _, entry := range sl.skillEntries() {
		meta := sl.GetSkillMetadata(entry.Name)
		if meta != nil {
			if desc, ok := meta["description"].(string); ok {
				entry.Description = desc
			} else {
				entry.Description = entry.Name
			}
		} else {
			entry.Description = entry.Name
		}
		skills = append(skills, entry)
	}
	return skills
}

func (sl *SkillsLoader) LoadSkill(name string) (string, error) {
	path := filepath.Join(sl.skillsDir, name, "SKILL.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (sl *SkillsLoader) LoadSkillsForContext(skillNames []string) string {
	parts := []string{}
	for _, name := range skillNames {
		content, err := sl.LoadSkill(name)
		if err != nil {
			continue
		}
		stripped := stripFrontmatter(content)
		parts = append(parts, "### Skill: "+name+"\n\n"+stripped)
	}
	return strings.Join(parts, "\n\n---\n\n")
}

func (sl *SkillsLoader) BuildSkillsSummary() string {
	skills := sl.ListSkills()
	if len(skills) == 0 {
		return ""
	}
	lines := []string{}
	for _, skill := range skills {
		lines = append(lines, "- **"+skill.Name+"** — "+skill.Description+"  `skills/"+skill.Name+"/SKILL.md`")
	}
	return strings.Join(lines, "\n")
}

func (sl *SkillsLoader) BuildSkillsSummaryText() string {
	skills := sl.ListSkills()
	if len(skills) == 0 {
		return ""
	}
	names := []string{}
	for _, s := range skills {
		names = append(names, s.Name)
	}
	if len(names) == 1 {
		return names[0]
	}
	if len(names) == 2 {
		return names[0] + " 和 " + names[1]
	}
	return strings.Join(names[:len(names)-1], "、") + "、" + names[len(names)-1]
}

func (sl *SkillsLoader) GetAlwaysSkills() []string {
	result := []string{}
	for _, entry := range sl.skillEntries() {
		meta := sl.GetSkillMetadata(entry.Name)
		if meta != nil {
			if always, ok := meta["always"].(bool); ok && always {
				result = append(result, entry.Name)
			}
		}
	}
	return result
}

func (sl *SkillsLoader) GetSkillMetadata(name string) map[string]interface{} {
	content, err := sl.LoadSkill(name)
	if err != nil || !strings.HasPrefix(content, "---") {
		return nil
	}
	matches := stripFrontmatterRE.FindStringSubmatch(content)
	if len(matches) < 2 {
		return nil
	}
	var parsed map[string]interface{}
	if err := yaml.Unmarshal([]byte(matches[1]), &parsed); err != nil {
		return nil
	}
	return parsed
}

func (sl *SkillsLoader) GetSkillTriggers() map[string][]string {
	result := make(map[string][]string)
	for _, entry := range sl.skillEntries() {
		meta := sl.GetSkillMetadata(entry.Name)
		triggers := []string{}
		if meta != nil {
			if t, ok := meta["triggers"].([]interface{}); ok {
				for _, item := range t {
					if s, ok := item.(string); ok {
						triggers = append(triggers, s)
					}
				}
			}
		}
		result[entry.Name] = triggers
	}
	return result
}

func (sl *SkillsLoader) ListSkillFiles(name string) []string {
	skillDir := filepath.Join(sl.skillsDir, name)
	if stat, err := os.Stat(skillDir); err != nil || !stat.IsDir() {
		return nil
	}
	files := []string{}
	filepath.Walk(skillDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if strings.EqualFold(info.Name(), "SKILL.MD") || strings.HasPrefix(info.Name(), ".") {
			return nil
		}
		rel, _ := filepath.Rel(skillDir, path)
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files
}

func stripFrontmatter(content string) string {
	if !strings.HasPrefix(content, "---") {
		return content
	}
	result := stripFrontmatterRE.ReplaceAllString(content, "")
	return strings.TrimSpace(result)
}
