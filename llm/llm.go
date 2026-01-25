// Package llm
package llm

import (
	"context"
	"encoding/json"
	"iter"
)

type Provider interface {
	Chat(model string, messages []Message) (*Response, error)
	Stream(model string, messages []Message) iter.Seq2[*Response, error]
	SetTools(tools []Tool)
}

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleSystem    Role = "system"
	RoleTool      Role = "tool"
)

type DataType string

const (
	TypeString  DataType = "string"
	TypeNumber  DataType = "number"
	TypeInteger DataType = "integer"
	TypeBoolean DataType = "boolean"
	TypeArray   DataType = "array"
	TypeObject  DataType = "object"
)

type Image struct {
	Data     []byte `json:"data,omitempty"`
	MIMEType string `json:"mime_type,omitempty"`
}

type Tool interface {
	Name() string
	Description() string
	Execute(ctx context.Context, args map[string]any) (any, error)
	Parameters() *Schema
}

type Schema struct {
	Type        DataType           `json:"type,omitempty"`
	Description string             `json:"description,omitempty"`
	Properties  map[string]*Schema `json:"properties,omitempty"`
	Required    []string           `json:"required,omitempty"`
	Items       *Schema            `json:"items,omitempty"` // For arrays
	Enum        []string           `json:"enum,omitempty"`
}

type ToolCall struct {
	Name             string          `json:"name"`
	Arguments        map[string]any  `json:"arguments"`
	RawArguments     json.RawMessage `json:"raw_arguments,omitempty"`
	ThoughtSignature []byte          `json:"thought_signature,omitempty"` // Required for Gemini 3 models
}

type ToolMessage struct {
	Type             string          `json:"type"` // "tool_invocation" or "tool_result"
	Name             string          `json:"name"`
	Data             json.RawMessage `json:"data"`                        // arguments or result
	ThoughtSignature []byte          `json:"thought_signature,omitempty"` // For Gemini 3 function calls
}

type Message struct {
	Role    Role    `json:"role,omitempty"`
	Content string  `json:"content,omitempty"` // Tool Call data can be in content itself
	Images  []Image `json:"images,omitempty"`
}

type Response struct {
	Content   string     `json:"content,omitempty"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
}
