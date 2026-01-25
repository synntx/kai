package agent

import (
	"context"
	"fmt"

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
	command, ok := args["command"].(string)
	if !ok {
		return nil, fmt.Errorf("command is required")
	}

	switch command {
	case "list":
		tools := t.agent.ListAvailableTools()
		return map[string]any{
			"available_tools": tools,
		}, nil
	case "add":
		name, ok := args["tool_name"].(string)
		if !ok || name == "" {
			return nil, fmt.Errorf("tool_name is required for 'add' command")
		}
		if err := t.agent.AddTool(name); err != nil {
			return nil, err
		}
		return map[string]string{"status": "success", "message": fmt.Sprintf("Tool '%s' added", name)}, nil

	case "remove":
		name, ok := args["tool_name"].(string)
		if !ok || name == "" {
			return nil, fmt.Errorf("tool_name is required for 'remove' command")
		}
		if err := t.agent.RemoveTool(name); err != nil {
			return nil, err
		}
		return map[string]string{"status": "success", "message": fmt.Sprintf("Tool '%s' removed", name)}, nil

	default:
		return nil, fmt.Errorf("unknown command: %s", command)
	}
}
