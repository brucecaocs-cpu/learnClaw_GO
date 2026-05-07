package gen

import "encoding/json"

type LongTermMemory struct {
	Username           string `json:"username"`
	LearningPlanJson   string `json:"learning_plan_json"`
	CompletedItemsJson string `json:"completed_items_json"`
	ProgressJson       string `json:"progress_json"`
	MemoryMdContent    string `json:"memory_md_content"`
}

func (x *LongTermMemory) Marshal() ([]byte, error) {
	return json.Marshal(x)
}

func (x *LongTermMemory) Unmarshal(b []byte) error {
	return json.Unmarshal(b, x)
}
