// Package agent
package agent

import (
	"context"
	"fmt"
	"iter"

	"github.com/synntx/kai/llm"
)

type ToolFunc func(ctx context.Context, args map[string]any) (any, error)

type Hooks struct {
	OnToolCall   func(name string, args map[string]any)
	OnToolResult func(name string, result any, err error)
	OnLog        func(level, msg string)
}

type AgentConfig struct {
	Model           string
	Hooks           Hooks
	MaxTurns        int
	InitialMessages []llm.Message
	Tools           []llm.Tool
	Dynamic         bool
}

type Option func(*AgentConfig)

type Agent struct {
	Client      llm.Provider
	Messages    []llm.Message
	Registry    map[string]llm.Tool // All available tools
	ActiveTools map[string]llm.Tool // currently active tools
	Config      AgentConfig
}

func WithModel(model string) Option {
	return func(c *AgentConfig) {
		c.Model = model
	}
}

func WithHooks(hooks Hooks) Option {
	return func(c *AgentConfig) {
		c.Hooks = hooks
	}
}

func WithTools(tools ...llm.Tool) Option {
	return func(c *AgentConfig) {
		c.Tools = append(c.Tools, tools...)
	}
}

func WithMemory(messages []llm.Message) Option {
	return func(c *AgentConfig) {
		c.InitialMessages = messages
	}
}

func WithDynamic() Option {
	return func(c *AgentConfig) {
		c.Dynamic = true
	}
}

func WithMaxIterations(i int) Option {
	return func(c *AgentConfig) {
		c.MaxTurns = i
	}
}

func defaultAgentConfig() AgentConfig {
	return AgentConfig{
		Model:    "gemini-3-flash-preview",
		MaxTurns: 20,
	}
}

func NewAgent(client llm.Provider, opts ...Option) *Agent {
	config := defaultAgentConfig()

	for _, opt := range opts {
		opt(&config)
	}

	registryTools := make(map[string]llm.Tool)
	activeTools := make(map[string]llm.Tool)

	for _, t := range config.Tools {
		registryTools[t.Name()] = t
		if !config.Dynamic {
			activeTools[t.Name()] = t
		}
	}

	a := &Agent{
		Client:      client,
		Messages:    config.InitialMessages,
		Registry:    registryTools,
		ActiveTools: activeTools,
		Config:      config,
	}

	if config.Dynamic {
		manager := &ToolManager{agent: a}
		a.Registry[manager.Name()] = manager
		a.ActiveTools[manager.Name()] = manager
	}

	a.SyncTools()

	return a
}

func (a *Agent) SyncTools() {
	var tools []llm.Tool

	for _, t := range a.ActiveTools {
		tools = append(tools, t)
	}

	a.Client.SetTools(tools)
}

func (a *Agent) AddTool(name string) error {
	t, ok := a.Registry[name]
	if !ok {
		return fmt.Errorf("tool %s not found in registry", name)
	}

	a.ActiveTools[name] = t
	a.SyncTools()
	return nil
}

func (a *Agent) RemoveTool(name string) error {
	if _, ok := a.ActiveTools[name]; !ok {
		a.log("WARN", fmt.Sprintf("Tried to remove %s but it was not in ActiveTools!", name))
	} else {
		a.log("INFO", fmt.Sprintf("Removed %s from ActiveTools.", name))
	}
	delete(a.ActiveTools, name)
	a.SyncTools()
	return nil
}

func (a *Agent) ListAvailableTools() []string {
	var names []string
	for _, t := range a.Registry {
		names = append(names, t.Name())
	}
	return names
}

func (a *Agent) log(level, msg string) {
	if a.Config.Hooks.OnLog != nil {
		a.Config.Hooks.OnLog(level, msg)
	} else {
		if level == "CRITICAL" || level == "ERROR" {
			fmt.Printf("[%s] %s\n", level, msg)
		}
	}
}

func (a *Agent) processToolCalls(ctx context.Context, toolCalls []llm.ToolCall) error {
	for _, toolCall := range toolCalls {
		if a.Config.Hooks.OnToolCall != nil {
			a.Config.Hooks.OnToolCall(toolCall.Name, toolCall.Arguments)
		} else {
			fmt.Printf("   --> [Agent] LLM requested tool: %s | Args: %+v\n", toolCall.Name, toolCall.Arguments)
		}

		var t llm.Tool
		var ok bool

		if a.Config.Dynamic {
			t, ok = a.ActiveTools[toolCall.Name]
			if !ok {
				if regTool, exists := a.Registry[toolCall.Name]; exists {
					a.log("INFO", fmt.Sprintf("Auto-activating tool: %s", toolCall.Name))
					a.AddTool(toolCall.Name)
					t = regTool
					ok = true
				}
			}

			if !ok {
				a.log("WARN", fmt.Sprintf("REJECTED: Tool '%s' is not active.", toolCall.Name))
				errorMsg, _ := llm.NewToolResultMessage(toolCall.Name, map[string]string{
					"error": fmt.Sprintf("Tool '%s' is not found in registry.", toolCall.Name),
				})
				a.Messages = append(a.Messages, errorMsg)
				if a.Config.Hooks.OnToolResult != nil {
					a.Config.Hooks.OnToolResult(toolCall.Name, nil, fmt.Errorf("tool not active"))
				}
				continue
			}
		} else {
			t, ok = a.Registry[toolCall.Name]
			if !ok {
				errorMsg, err := llm.NewToolResultMessage(toolCall.Name, map[string]string{
					"error": fmt.Sprintf("Tool '%s' not found", toolCall.Name),
				})
				if err != nil {
					return fmt.Errorf("failed to create error message: %w", err)
				}
				a.Messages = append(a.Messages, errorMsg)
				if a.Config.Hooks.OnToolResult != nil {
					a.Config.Hooks.OnToolResult(toolCall.Name, nil, fmt.Errorf("tool not found"))
				}
				continue
			}
		}

		result, err := t.Execute(ctx, toolCall.Arguments)

		if a.Config.Hooks.OnToolResult != nil {
			a.Config.Hooks.OnToolResult(toolCall.Name, result, err)
		}

		if err != nil {
			errorMsg, err := llm.NewToolResultMessage(toolCall.Name, map[string]string{
				"error": err.Error(),
			})
			if err != nil {
				return fmt.Errorf("failed to create error message: %w", err)
			}
			a.Messages = append(a.Messages, errorMsg)
			continue
		}

		resultMsg, err := llm.NewToolResultMessage(toolCall.Name, result)
		if err != nil {
			return fmt.Errorf("failed to create tool result message: %w", err)
		}
		a.Messages = append(a.Messages, resultMsg)
	}
	return nil
}

func (a *Agent) Run(ctx context.Context, userPrompt string, modelOverride ...string) (*llm.Response, error) {
	a.Messages = append(a.Messages, llm.Message{Role: llm.RoleUser, Content: userPrompt})

	model := a.Config.Model
	if len(modelOverride) > 0 && modelOverride[0] != "" {
		model = modelOverride[0]
	}

	for i := 1; i <= a.Config.MaxTurns; i++ {

		resp, err := a.Client.Chat(model, a.Messages)
		if err != nil {
			return nil, fmt.Errorf("chat error: %w", err)
		}

		if len(resp.ToolCalls) == 0 {
			if resp.Content != "" {
				a.Messages = append(a.Messages, llm.Message{
					Role:    llm.RoleAssistant,
					Content: resp.Content,
				})
			}
			return resp, nil
		}

		for _, tc := range resp.ToolCalls {
			invocationMsg, err := llm.NewToolInvocationMessage(tc.Name, tc.Arguments, tc.ThoughtSignature)
			if err != nil {
				return nil, fmt.Errorf("failed to create tool invocation message: %w", err)
			}
			a.Messages = append(a.Messages, invocationMsg)
		}

		if err := a.processToolCalls(ctx, resp.ToolCalls); err != nil {
			return nil, err
		}

	}
	return nil, fmt.Errorf("reached to the max iterations")
}

func (a *Agent) Stream(ctx context.Context, userPrompt string, modelOverride ...string) iter.Seq2[*llm.Response, error] {
	return func(yield func(*llm.Response, error) bool) {
		a.Messages = append(a.Messages, llm.Message{Role: llm.RoleUser, Content: userPrompt})

		model := a.Config.Model
		if len(modelOverride) > 0 && modelOverride[0] != "" {
			model = modelOverride[0]
		}

		for i := 1; i <= a.Config.MaxTurns; i++ {
			var fullResponse *llm.Response

			nextStream := a.Client.Stream(model, a.Messages)

			for resp, err := range nextStream {
				if err != nil {
					yield(nil, fmt.Errorf("stream error: %w", err))
					return
				}

				if fullResponse == nil {
					fullResponse = resp
				} else {
					fullResponse.Content += resp.Content
					fullResponse.ToolCalls = append(fullResponse.ToolCalls, resp.ToolCalls...)
				}

				if !yield(resp, nil) {
					return
				}
			}

			if fullResponse == nil || len(fullResponse.ToolCalls) == 0 {
				if fullResponse != nil && fullResponse.Content != "" {
					a.Messages = append(a.Messages, llm.Message{
						Role:    llm.RoleAssistant,
						Content: fullResponse.Content,
					})
				}
				return
			}

			for _, tc := range fullResponse.ToolCalls {
				invocationMsg, err := llm.NewToolInvocationMessage(tc.Name, tc.Arguments, tc.ThoughtSignature)
				if err != nil {
					yield(nil, fmt.Errorf("failed to create tool invocation message: %w", err))
					return
				}
				a.Messages = append(a.Messages, invocationMsg)
			}

			if err := a.processToolCalls(ctx, fullResponse.ToolCalls); err != nil {
				yield(nil, err)
				return
			}
		}

		yield(nil, fmt.Errorf("reached max iterations"))
	}
}
