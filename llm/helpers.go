package llm

import "encoding/json"

type ToolErrorResponse struct {
	Success   bool      `json:"success"`
	Error     string    `json:"error"`
	Code      ErrorCode `json:"code"`
	Retryable bool      `json:"retryable"`
	Hint      string    `json:"hint,omitempty"`
}

type ToolSuccessResponse struct {
	Success bool `json:"success"`
	Data    any  `json:"data"`
}

func NewToolErrorMessage(name string, toolErr *ToolError) (Message, error) {
	resp := ToolErrorResponse{
		Success:   false,
		Error:     toolErr.Message,
		Code:      toolErr.Code,
		Retryable: toolErr.Retryable,
		Hint:      toolErr.Hint,
	}
	return NewToolResultMessage(name, resp)
}

func NewToolErrorMessageFromError(name string, err error) (Message, error) {
	if toolErr, ok := err.(*ToolError); ok {
		return NewToolErrorMessage(name, toolErr)
	}
	return NewToolErrorMessage(name, &ToolError{
		Code:      ErrInternal,
		Message:   err.Error(),
		Retryable: false,
	})
}

func NewToolSuccessMessage(name string, data any) (Message, error) {
	resp := ToolSuccessResponse{
		Success: true,
		Data:    data,
	}
	return NewToolResultMessage(name, resp)
}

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

func NewToolInvocationMessage(name string, args map[string]any, thoughtSignature []byte) (Message, error) {
	argsData, err := json.Marshal(args)
	if err != nil {
		return Message{}, err
	}

	toolMsg := ToolMessage{
		Type:             "tool_invocation",
		Name:             name,
		Data:             argsData,
		ThoughtSignature: thoughtSignature,
	}

	content, err := json.Marshal(toolMsg)
	if err != nil {
		return Message{}, err
	}

	return Message{
		Role:    RoleAssistant,
		Content: string(content),
	}, nil
}
