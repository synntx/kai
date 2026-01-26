package agent

import (
	"context"

	"github.com/synntx/kai/llm"
)

type ToolManager struct {
	agent *Agent
}

func (t *ToolManager) Name() string {
	return "manage_tools"
}

func (t *ToolManager) Description() string {
	return "Add or remove tools from your active toolbox. Use 'list' to see all available tools in the registry. To use a new tool: 1. Check registry. 2. Add tool. 3. Call tool."
}

func (t *ToolManager) Parameters() *llm.Schema {
	return &llm.Schema{
		Type: llm.TypeObject,
		Properties: map[string]*llm.Schema{
			"command": {
				Type: llm.TypeString,
				Enum: []string{"add", "remove", "list"},
			},
			"tool_name": {
				Type: llm.TypeString,
			},
		},
		Required: []string{"command"},
	}
}

func (t *ToolManager) Execute(ctx context.Context, args map[string]any) (any, error) {
	a := llm.Args(args)

	command, err := a.String("command")
	if err != nil {
		return nil, err
	}

	switch command {
	case "list":
		tools := t.agent.ListAvailableTools()
		return llm.SuccessWithData(map[string]any{"available_tools": tools}), nil

	case "add":
		name, err := a.String("tool_name")
		if err != nil {
			return nil, err.(*llm.ToolError).WithHint("Provide the name of a tool from the registry")
		}
		if _, exists := t.agent.Registry[name]; !exists {
			return nil, llm.ErrNotFoundf("tool '%s' not in registry", name).
				WithHint("Use 'list' command to see available tools")
		}
		if err := t.agent.AddTool(name); err != nil {
			return nil, llm.ErrInternalf("failed to add tool: %v", err)
		}
		return llm.Successf("Tool '%s' added", name), nil

	case "remove":
		name, err := a.String("tool_name")
		if err != nil {
			return nil, err.(*llm.ToolError).WithHint("Provide the name of an active tool to remove")
		}
		if err := t.agent.RemoveTool(name); err != nil {
			return nil, llm.ErrInternalf("failed to remove tool: %v", err)
		}
		return llm.Successf("Tool '%s' removed", name), nil

	default:
		return nil, llm.ErrInvalidArgsf("unknown command: %s", command).
			WithHint("Valid commands are: add, remove, list")
	}
}
