package gen

import "encoding/json"

type UserProfile struct {
	Username           string `json:"username"`
	CreatedAt          string `json:"created_at"`
	LearningGoal       string `json:"learning_goal"`
	LearningStyle      string `json:"learning_style"`
	DailyTime          string `json:"daily_time"`
	ProgrammingBasis   string `json:"programming_basis"`
	KnowledgeLevelJson string `json:"knowledge_level_json"`
}

func (x *UserProfile) Marshal() ([]byte, error) {
	return json.Marshal(x)
}

func (x *UserProfile) Unmarshal(b []byte) error {
	return json.Unmarshal(b, x)
}
