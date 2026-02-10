// Package agent
package agent

import (
	"context"
	"fmt"
	"iter"
	"time"

	"github.com/synntx/kai/llm"
)

type RetryConfig struct {
	MaxRetries     int           // Max retry attempts (default: 3)
	InitialBackoff time.Duration // Starting delay (default: 1s)
	MaxBackoff     time.Duration // Cap on delay (default: 30s)
	Multiplier     float64       // Backoff multiplier (default: 2.0)
}

type ErrorHandling struct {
	RetryRateLimits   bool                           // Auto-retry on 429 (default: true)
	RetryServerErrors bool                           // Auto-retry on 5xx (default: true)
	RetryConfig       RetryConfig                    // Retry timing configuration
	OnProviderError   func(*llm.ProviderError) error // Custom handler, return nil to continue retry logic
}

func defaultErrorHandling() ErrorHandling {
	return ErrorHandling{
		RetryRateLimits:   true,
		RetryServerErrors: true,
		RetryConfig: RetryConfig{
			MaxRetries:     3,
			InitialBackoff: time.Second,
			MaxBackoff:     30 * time.Second,
			Multiplier:     2.0,
		},
	}
}

func NoRetries() ErrorHandling {
	return ErrorHandling{
		RetryRateLimits:   false,
		RetryServerErrors: false,
	}
}

func RetryWithBackoff(maxRetries int, initialBackoff time.Duration) ErrorHandling {
	eh := defaultErrorHandling()
	eh.RetryConfig.MaxRetries = maxRetries
	eh.RetryConfig.InitialBackoff = initialBackoff
	return eh
}

type ToolFunc func(ctx context.Context, args map[string]any) (any, error)

type Hooks struct {
	OnToolCall   func(name string, args map[string]any)
	OnToolResult func(name string, result any, err error)
	OnLog        func(level, msg string) // Deprecated: use AgentConfig.Logger
	OnRetry      func(attempt int, err *llm.ProviderError, nextBackoff time.Duration) // Called before each retry
}

type AgentConfig struct {
	Model           string
	Hooks           Hooks
	MaxTurns        int
	InitialMessages []llm.Message
	Tools           []llm.Tool
	Dynamic         bool
	ErrorHandling   ErrorHandling
	Logger          Logger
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

func WithErrorHandling(eh ErrorHandling) Option {
	return func(c *AgentConfig) {
		c.ErrorHandling = eh
	}
}

func WithLogger(l Logger) Option {
	return func(c *AgentConfig) {
		c.Logger = l
	}
}

func defaultAgentConfig() AgentConfig {
	return AgentConfig{
		Model:         "gemini-3-flash-preview",
		MaxTurns:      20,
		ErrorHandling: defaultErrorHandling(),
		Logger:        &defaultLogger{},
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

func (a *Agent) log(level string, msg string) {
	a.logWithAttrs(level, msg, nil)
}

func (a *Agent) logWithAttrs(levelStr string, msg string, attrs map[string]any) {
	var level LogLevel
	switch levelStr {
	case "DEBUG":
		level = LevelDebug
	case "INFO":
		level = LevelInfo
	case "WARN":
		level = LevelWarn
	case "ERROR", "CRITICAL":
		level = LevelError
	default:
		level = LevelInfo
	}

	if a.Config.Logger != nil {
		a.Config.Logger.Log(level, msg, attrs)
	}

	if a.Config.Hooks.OnLog != nil {
		a.Config.Hooks.OnLog(levelStr, msg)
	}
}

func (a *Agent) callWithRetry(ctx context.Context, model string) (*llm.Response, error) {
	cfg := a.Config.ErrorHandling
	retries := 0
	backoff := cfg.RetryConfig.InitialBackoff

	for {
		resp, err := a.Client.Chat(model, a.Messages)
		if err == nil {
			return resp, nil
		}

		provErr, ok := err.(*llm.ProviderError)
		if !ok {
			return nil, err
		}

		if cfg.OnProviderError != nil {
			if handlerErr := cfg.OnProviderError(provErr); handlerErr != nil {
				return nil, handlerErr
			}
		}

		shouldRetry := false
		if provErr.Code == llm.ErrRateLimited && cfg.RetryRateLimits {
			shouldRetry = true
			if provErr.RetryAfter > 0 {
				backoff = provErr.RetryAfter
			}
		}
		if provErr.Code == llm.ErrServerError && cfg.RetryServerErrors {
			shouldRetry = true
		}
		if provErr.Code == llm.ErrNetwork && cfg.RetryServerErrors {
			shouldRetry = true
		}

		if !shouldRetry || retries >= cfg.RetryConfig.MaxRetries {
			return nil, provErr
		}

		if a.Config.Hooks.OnRetry != nil {
			a.Config.Hooks.OnRetry(retries+1, provErr, backoff)
		}

		a.logWithAttrs("WARN", "Provider error, retrying", map[string]any{
			"code":    provErr.Code,
			"backoff": backoff,
			"attempt": retries + 1,
			"max":     cfg.RetryConfig.MaxRetries,
		})

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}

		retries++
		backoff = time.Duration(float64(backoff) * cfg.RetryConfig.Multiplier)
		if backoff > cfg.RetryConfig.MaxBackoff {
			backoff = cfg.RetryConfig.MaxBackoff
		}
	}
}

func (a *Agent) processToolCalls(ctx context.Context, toolCalls []llm.ToolCall) error {
	for _, toolCall := range toolCalls {
		if a.Config.Hooks.OnToolCall != nil {
			a.Config.Hooks.OnToolCall(toolCall.Name, toolCall.Arguments)
		}
		a.logWithAttrs("INFO", "Executing tool", map[string]any{
			"tool": toolCall.Name,
			"args": toolCall.Arguments,
		})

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
				toolErr := llm.ErrNotFoundf("tool '%s' not found in registry", toolCall.Name).
					WithHint("Use manage_tools with 'list' command to see available tools")
				errorMsg, _ := llm.NewToolErrorMessage(toolCall.Name, toolErr)
				a.Messages = append(a.Messages, errorMsg)
				if a.Config.Hooks.OnToolResult != nil {
					a.Config.Hooks.OnToolResult(toolCall.Name, nil, toolErr)
				}
				continue
			}
		} else {
			t, ok = a.Registry[toolCall.Name]
			if !ok {
				toolErr := llm.ErrNotFoundf("tool '%s' not found", toolCall.Name).
					WithHint("Check available tools or verify the tool name")
				errorMsg, err := llm.NewToolErrorMessage(toolCall.Name, toolErr)
				if err != nil {
					return fmt.Errorf("failed to create error message: %w", err)
				}
				a.Messages = append(a.Messages, errorMsg)
				if a.Config.Hooks.OnToolResult != nil {
					a.Config.Hooks.OnToolResult(toolCall.Name, nil, toolErr)
				}
				continue
			}
		}

		result, execErr := t.Execute(ctx, toolCall.Arguments)

		if a.Config.Hooks.OnToolResult != nil {
			a.Config.Hooks.OnToolResult(toolCall.Name, result, execErr)
		}

		if execErr != nil {
			errorMsg, err := llm.NewToolErrorMessageFromError(toolCall.Name, execErr)
			if err != nil {
				return fmt.Errorf("failed to create error message: %w", err)
			}
			a.Messages = append(a.Messages, errorMsg)
			continue
		}

		resultMsg, err := llm.NewToolSuccessMessage(toolCall.Name, result)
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
		resp, err := a.callWithRetry(ctx, model)
		if err != nil {
			return nil, fmt.Errorf("chat error: %w", err)
		}

		a.Messages = append(a.Messages, llm.Message{
			Role:      llm.RoleAssistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		})

		if len(resp.ToolCalls) == 0 {
			return resp, nil
		}

		if err := a.processToolCalls(ctx, resp.ToolCalls); err != nil {
			return nil, err
		}

	}
	return nil, fmt.Errorf("reached to the max iterations")
}

func (a *Agent) streamWithRetry(ctx context.Context, model string, yield func(*llm.Response, error) bool) (*llm.Response, error) {
	cfg := a.Config.ErrorHandling
	retries := 0
	backoff := cfg.RetryConfig.InitialBackoff

	for {
		var fullResponse *llm.Response
		var streamErr error

		nextStream := a.Client.Stream(model, a.Messages)

		for resp, err := range nextStream {
			if err != nil {
				streamErr = err
				break
			}

			if fullResponse == nil {
				fullResponse = resp
			} else {
				fullResponse.Content += resp.Content
				fullResponse.ToolCalls = append(fullResponse.ToolCalls, resp.ToolCalls...)
			}

			if !yield(resp, nil) {
				return fullResponse, nil
			}
		}

		if streamErr == nil {
			return fullResponse, nil
		}

		provErr, ok := streamErr.(*llm.ProviderError)
		if !ok {
			return nil, streamErr
		}

		if cfg.OnProviderError != nil {
			if handlerErr := cfg.OnProviderError(provErr); handlerErr != nil {
				return nil, handlerErr
			}
		}

		shouldRetry := false
		if provErr.Code == llm.ErrRateLimited && cfg.RetryRateLimits {
			shouldRetry = true
			if provErr.RetryAfter > 0 {
				backoff = provErr.RetryAfter
			}
		}
		if provErr.Code == llm.ErrServerError && cfg.RetryServerErrors {
			shouldRetry = true
		}
		if provErr.Code == llm.ErrNetwork && cfg.RetryServerErrors {
			shouldRetry = true
		}

		if !shouldRetry || retries >= cfg.RetryConfig.MaxRetries {
			return nil, provErr
		}

		if a.Config.Hooks.OnRetry != nil {
			a.Config.Hooks.OnRetry(retries+1, provErr, backoff)
		}

		a.logWithAttrs("WARN", "Stream error, retrying", map[string]any{
			"code":    provErr.Code,
			"backoff": backoff,
			"attempt": retries + 1,
			"max":     cfg.RetryConfig.MaxRetries,
		})

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}

		retries++
		backoff = time.Duration(float64(backoff) * cfg.RetryConfig.Multiplier)
		if backoff > cfg.RetryConfig.MaxBackoff {
			backoff = cfg.RetryConfig.MaxBackoff
		}
	}
}

func (a *Agent) Stream(ctx context.Context, userPrompt string, modelOverride ...string) iter.Seq2[*llm.Response, error] {
	return func(yield func(*llm.Response, error) bool) {
		a.Messages = append(a.Messages, llm.Message{Role: llm.RoleUser, Content: userPrompt})

		model := a.Config.Model
		if len(modelOverride) > 0 && modelOverride[0] != "" {
			model = modelOverride[0]
		}

		for i := 1; i <= a.Config.MaxTurns; i++ {
			fullResponse, err := a.streamWithRetry(ctx, model, yield)
			if err != nil {
				yield(nil, fmt.Errorf("stream error: %w", err))
				return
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

		a.Messages = append(a.Messages, llm.Message{
			Role:      llm.RoleAssistant,
			Content:   fullResponse.Content,
			ToolCalls: fullResponse.ToolCalls,
		})

		if len(fullResponse.ToolCalls) == 0 {
			return
			}

			if err := a.processToolCalls(ctx, fullResponse.ToolCalls); err != nil {
				yield(nil, err)
				return
			}
		}

		yield(nil, fmt.Errorf("reached max iterations"))
	}
}
