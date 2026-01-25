package llm

import "encoding/json"

func NewToolResultMessage(name string, result any) (Message, error) {
	resultData, err := json.Marshal(result)
	if err != nil {
		return Message{}, err
	}

	toolMsg := ToolMessage{
		Type: "tool_result",
		Name: name,
		Data: resultData,
	}

	content, err := json.Marshal(toolMsg)
	if err != nil {
		return Message{}, err
	}

	return Message{
		Role:    RoleTool,
		Content: string(content),
	}, nil
}

func ParseToolMessage(content string) (*ToolMessage, error) {
	var msg ToolMessage
	err := json.Unmarshal([]byte(content), &msg)
	return &msg, err
}
