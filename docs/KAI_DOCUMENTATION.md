# Kai Package Documentation

A Go package for building AI agents with tool-calling capabilities. Currently supports Google's Gemini models.

## Table of Contents

1. [Installation](#installation)
2. [Quick Start](#quick-start)
3. [Core Concepts](#core-concepts)
4. [Creating Tools](#creating-tools)
5. [Agent Configuration](#agent-configuration)
6. [Streaming Responses](#streaming-responses)
7. [Dynamic Tools](#dynamic-tools)
8. [Error Handling](#error-handling)
9. [Hooks & Observability](#hooks--observability)
10. [Provider Configuration](#provider-configuration)
11. [Complete API Reference](#complete-api-reference)

---

## Installation

```bash
go get github.com/synntx/kai
```

Required environment variable for Gemini:
```bash
export GEMINI_API_KEY="your-api-key"
```

---

## Quick Start

```go
package main

import (
    "context"
    "fmt"
    "os"

    "github.com/synntx/kai/agent"
    "github.com/synntx/kai/llm"
    "github.com/synntx/kai/providers/gemini"
)

// Define a tool
type WeatherTool struct{}

func (w *WeatherTool) Name() string        { return "get_weather" }
func (w *WeatherTool) Description() string { return "Get weather for a location" }
func (w *WeatherTool) Parameters() *llm.Schema {
    return &llm.Schema{
        Type: llm.TypeObject,
        Properties: map[string]*llm.Schema{
            "location": {Type: llm.TypeString, Description: "City name"},
        },
        Required: []string{"location"},
    }
}
func (w *WeatherTool) Execute(ctx context.Context, args map[string]any) (any, error) {
    location := args["location"].(string)
    return map[string]string{"temp": "25°C", "location": location}, nil
}

func main() {
    ctx := context.Background()

    // Create provider
    client, _ := gemini.New(ctx, os.Getenv("GEMINI_API_KEY"))

    // Create agent with tools
    myAgent := agent.NewAgent(client, agent.WithTools(&WeatherTool{}))

    // Run the agent
    resp, _ := myAgent.Run(ctx, "What's the weather in Tokyo?")
    fmt.Println(resp.Content)
}
```

---

## Core Concepts

### Architecture

```
┌─────────────────────────────────────────────────────────┐
│                        Agent                            │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────┐ │
│  │   Tools     │  │  Messages   │  │  Configuration  │ │
│  │  Registry   │  │   History   │  │  (Hooks, etc.)  │ │
│  └─────────────┘  └─────────────┘  └─────────────────┘ │
└─────────────────────────┬───────────────────────────────┘
                          │
                          ▼
┌─────────────────────────────────────────────────────────┐
│                      Provider                           │
│              (Gemini, future: OpenAI, etc.)            │
└─────────────────────────────────────────────────────────┘
```

### Provider Interface

The `Provider` interface abstracts LLM communication:

```go
type Provider interface {
    Chat(model string, messages []Message) (*Response, error)
    Stream(model string, messages []Message) iter.Seq2[*Response, error]
    SetTools(tools []Tool)
}
```

### Tool Interface

Tools extend agent capabilities:

```go
type Tool interface {
    Name() string
    Description() string
    Parameters() *Schema
    Execute(ctx context.Context, args map[string]any) (any, error)
}
```

### Message Types

```go
type Role string

const (
    RoleUser      Role = "user"
    RoleAssistant Role = "assistant"
    RoleSystem    Role = "system"
    RoleTool      Role = "tool"
)

type Message struct {
    Role    Role
    Content string
    Images  []Image  // For multimodal inputs
}

type Response struct {
    Content   string
    ToolCalls []ToolCall
}
```

---

## Creating Tools

### Basic Tool Structure

```go
type MyTool struct {
    // Add any dependencies your tool needs
    db *sql.DB
}

func (t *MyTool) Name() string {
    return "my_tool"  // Unique identifier
}

func (t *MyTool) Description() string {
    return "Describe what this tool does for the LLM"
}

func (t *MyTool) Parameters() *llm.Schema {
    return &llm.Schema{
        Type: llm.TypeObject,
        Properties: map[string]*llm.Schema{
            "param1": {
                Type:        llm.TypeString,
                Description: "Description of param1",
            },
            "param2": {
                Type:        llm.TypeInteger,
                Description: "Description of param2",
            },
            "optional_param": {
                Type:        llm.TypeBoolean,
                Description: "This one is optional",
            },
        },
        Required: []string{"param1", "param2"},  // Only required params
    }
}

func (t *MyTool) Execute(ctx context.Context, args map[string]any) (any, error) {
    a := llm.Args(args)

    // Extract required arguments (returns error if missing/wrong type)
    param1, err := a.String("param1")
    if err != nil {
        return nil, err
    }

    param2, err := a.Int("param2")
    if err != nil {
        return nil, err
    }

    // Extract optional argument with default
    optionalParam := a.BoolOr("optional_param", false)

    // Do the work
    result, err := t.doSomething(param1, param2, optionalParam)
    if err != nil {
        return nil, llm.ErrInternalf("failed: %v", err)
    }

    return llm.SuccessWithData(result), nil
}
```

### Argument Extraction Helpers

The `llm.Args` wrapper provides type-safe argument extraction:

```go
a := llm.Args(args)

// Required arguments (return error if missing or wrong type)
name, err := a.String("name")           // string
count, err := a.Int("count")            // int (handles JSON float64)
price, err := a.Float("price")          // float64
enabled, err := a.Bool("enabled")       // bool
items, err := a.StringSlice("items")    // []string
config, err := a.Map("config")          // nested Args

// Optional arguments with defaults
name := a.StringOr("name", "default")
count := a.IntOr("count", 10)
price := a.FloatOr("price", 0.0)
enabled := a.BoolOr("enabled", false)
items := a.StringSliceOr("items", []string{})
config := a.MapOr("config")             // returns empty Args if missing

// Check if key exists
if a.Has("optional_field") {
    // ...
}

// Nested objects
config, err := a.Map("config")
if err != nil {
    return nil, err
}
timeout := config.IntOr("timeout", 30)
```

### Schema Types

```go
const (
    TypeString  DataType = "string"
    TypeNumber  DataType = "number"   // float64
    TypeInteger DataType = "integer"  // int
    TypeBoolean DataType = "boolean"
    TypeArray   DataType = "array"
    TypeObject  DataType = "object"
)
```

### Complex Schema Examples

**Array parameter:**
```go
&llm.Schema{
    Type: llm.TypeObject,
    Properties: map[string]*llm.Schema{
        "items": {
            Type:        llm.TypeArray,
            Description: "List of items",
            Items:       &llm.Schema{Type: llm.TypeString},
        },
    },
}
```

**Nested object:**
```go
&llm.Schema{
    Type: llm.TypeObject,
    Properties: map[string]*llm.Schema{
        "config": {
            Type: llm.TypeObject,
            Properties: map[string]*llm.Schema{
                "enabled": {Type: llm.TypeBoolean},
                "timeout": {Type: llm.TypeInteger},
            },
        },
    },
}
```

**Enum values:**
```go
&llm.Schema{
    Type: llm.TypeObject,
    Properties: map[string]*llm.Schema{
        "format": {
            Type: llm.TypeString,
            Enum: []string{"json", "xml", "csv"},
        },
    },
}
```

### Success Response Helpers

Instead of manually creating maps for success responses:

```go
// Old way - verbose and inconsistent
return map[string]string{"status": "success", "message": "Tool added"}, nil
return map[string]any{"data": result}, nil
```

Use the built-in helpers:

```go
// Simple success message
return llm.Success("Operation completed"), nil

// Success with formatted message
return llm.Successf("Tool '%s' added", name), nil

// Success with data
return llm.SuccessWithData(myData), nil

// Success with both message and data
return llm.SuccessWithDataAndMessage("Found results", results), nil
```

### Tool with Rich Error Handling

```go
func (t *FileTool) Execute(ctx context.Context, args map[string]any) (any, error) {
    path, ok := args["path"].(string)
    if !ok {
        return nil, llm.ErrInvalidArgsf("path is required").
            WithHint("Provide a valid file path string")
    }

    data, err := os.ReadFile(path)
    if os.IsNotExist(err) {
        return nil, llm.ErrNotFoundf("file not found: %s", path).
            WithHint("Check if the path exists or list the directory first")
    }
    if os.IsPermission(err) {
        return nil, llm.ErrPermissionDeniedf("cannot read %s: permission denied", path)
    }
    if err != nil {
        return nil, llm.ErrInternalf("read failed: %v", err)
    }

    return llm.SuccessWithData(map[string]any{
        "content": string(data),
        "size":    len(data),
    }), nil
}
```

---

## Agent Configuration

### All Configuration Options

```go
myAgent := agent.NewAgent(client,
    // Add tools
    agent.WithTools(tool1, tool2, tool3),

    // Set model (default: "gemini-3-flash-preview")
    agent.WithModel("gemini-2.0-flash"),

    // Set max iterations/turns (default: 20)
    agent.WithMaxIterations(10),

    // Enable dynamic tool management
    agent.WithDynamic(),

    // Preload conversation history
    agent.WithMemory([]llm.Message{
        {Role: llm.RoleUser, Content: "Previous question"},
        {Role: llm.RoleAssistant, Content: "Previous answer"},
    }),

    // Configure error handling
    agent.WithErrorHandling(agent.ErrorHandling{
        RetryRateLimits:   true,
        RetryServerErrors: true,
        RetryConfig: agent.RetryConfig{
            MaxRetries:     5,
            InitialBackoff: 2 * time.Second,
            MaxBackoff:     60 * time.Second,
            Multiplier:     2.0,
        },
    }),

    // Add hooks for observability
    agent.WithHooks(agent.Hooks{
        OnToolCall:   func(name string, args map[string]any) { /* ... */ },
        OnToolResult: func(name string, result any, err error) { /* ... */ },
        OnLog:        func(level, msg string) { /* ... */ },
        OnRetry:      func(attempt int, err *llm.ProviderError, backoff time.Duration) { /* ... */ },
    }),
)
```

### Running the Agent

**Basic run:**
```go
resp, err := myAgent.Run(ctx, "User's question")
if err != nil {
    log.Fatal(err)
}
fmt.Println(resp.Content)
```

**With model override:**
```go
resp, err := myAgent.Run(ctx, "Question", "gemini-2.0-flash-lite")
```

**Access conversation history:**
```go
for _, msg := range myAgent.Messages {
    fmt.Printf("[%s] %s\n", msg.Role, msg.Content)
}
```

---

## Streaming Responses

```go
for resp, err := range myAgent.Stream(ctx, "Tell me a story") {
    if err != nil {
        log.Fatal(err)
    }
    // Print tokens as they arrive
    fmt.Print(resp.Content)
}
fmt.Println()
```

### Handling Tool Calls During Streaming

The agent automatically handles tool calls during streaming. You'll receive content tokens, then the agent will pause to execute tools, then continue streaming.

```go
for resp, err := range myAgent.Stream(ctx, "What's the weather in Paris?") {
    if err != nil {
        log.Fatal(err)
    }

    // Content comes in chunks
    if resp.Content != "" {
        fmt.Print(resp.Content)
    }

    // Tool calls are also visible if needed
    for _, tc := range resp.ToolCalls {
        fmt.Printf("\n[Calling tool: %s]\n", tc.Name)
    }
}
```

---

## Dynamic Tools

Dynamic mode allows the LLM to manage its own toolset at runtime:

```go
myAgent := agent.NewAgent(client,
    agent.WithTools(tool1, tool2, tool3),  // Register tools
    agent.WithDynamic(),                    // Enable dynamic mode
)
```

In dynamic mode:
- Tools are registered but not initially active
- A `manage_tools` tool is automatically added
- The LLM can use `manage_tools` to:
  - `list`: See all available tools in the registry
  - `add`: Activate a tool from the registry
  - `remove`: Deactivate an active tool

### manage_tools Usage by LLM

```json
// List available tools
{"command": "list"}

// Add a tool
{"command": "add", "tool_name": "weather_tool"}

// Remove a tool
{"command": "remove", "tool_name": "weather_tool"}
```

### Manual Tool Management

```go
// Add a tool programmatically
err := myAgent.AddTool("tool_name")

// Remove a tool
err := myAgent.RemoveTool("tool_name")

// List all registered tools
tools := myAgent.ListAvailableTools()

// Access registries directly
myAgent.Registry     // All registered tools
myAgent.ActiveTools  // Currently active tools
```

---

## Error Handling

### Tool Error Types

```go
// Error codes
const (
    ErrInvalidArgs      ErrorCode = "INVALID_ARGS"      // Bad input from LLM
    ErrNotFound         ErrorCode = "NOT_FOUND"         // Resource doesn't exist
    ErrPermissionDenied ErrorCode = "PERMISSION_DENIED" // Access denied
    ErrTransient        ErrorCode = "TRANSIENT"         // Temporary, retry may help
    ErrPrecondition     ErrorCode = "PRECONDITION"      // Something must happen first
    ErrInternal         ErrorCode = "INTERNAL"          // Unexpected failure
)
```

### Creating Tool Errors

```go
// Simple errors
return nil, llm.ErrInvalidArgsf("name is required")
return nil, llm.ErrNotFoundf("user %s not found", userID)
return nil, llm.ErrPermissionDeniedf("cannot access %s", resource)
return nil, llm.ErrTransientf("service temporarily unavailable")
return nil, llm.ErrPreconditionf("must authenticate first")
return nil, llm.ErrInternalf("unexpected error: %v", err)

// With hints for LLM recovery
return nil, llm.ErrNotFoundf("file not found: %s", path).
    WithHint("Try listing the directory first to see available files")

// Override retryable flag
return nil, llm.ErrTransientf("rate limited").WithRetryable(true)
```

### What the LLM Sees

When a tool returns an error, the LLM receives:

```json
{
    "success": false,
    "error": "file not found: /path/to/file.txt",
    "code": "NOT_FOUND",
    "retryable": false,
    "hint": "Try listing the directory first to see available files"
}
```

On success:
```json
{
    "success": true,
    "data": { "temperature": "25°C", "condition": "Sunny" }
}
```

### Provider Error Types

```go
const (
    ErrRateLimited ProviderErrorCode = "RATE_LIMITED"    // 429
    ErrAuthFailed  ProviderErrorCode = "AUTH_FAILED"     // 401/403
    ErrServerError ProviderErrorCode = "SERVER_ERROR"    // 5xx
    ErrNetwork     ProviderErrorCode = "NETWORK"         // Connection issues
    ErrInvalidReq  ProviderErrorCode = "INVALID_REQUEST" // 400
)
```

### Configuring Retry Behavior

```go
// Use defaults (retry rate limits and server errors, 3 attempts)
myAgent := agent.NewAgent(client, agent.WithTools(tools...))

// Disable all retries
myAgent := agent.NewAgent(client,
    agent.WithTools(tools...),
    agent.WithErrorHandling(agent.NoRetries()),
)

// Custom retry configuration
myAgent := agent.NewAgent(client,
    agent.WithTools(tools...),
    agent.WithErrorHandling(agent.RetryWithBackoff(5, 2*time.Second)),
)

// Full control
myAgent := agent.NewAgent(client,
    agent.WithTools(tools...),
    agent.WithErrorHandling(agent.ErrorHandling{
        RetryRateLimits:   true,
        RetryServerErrors: false,  // Don't retry 5xx
        RetryConfig: agent.RetryConfig{
            MaxRetries:     10,
            InitialBackoff: 1 * time.Second,
            MaxBackoff:     2 * time.Minute,
            Multiplier:     1.5,
        },
        OnProviderError: func(err *llm.ProviderError) error {
            if err.Code == llm.ErrAuthFailed {
                return fmt.Errorf("invalid API key")  // Stop immediately
            }
            log.Printf("Provider error: %s", err.Code)
            return nil  // Continue with retry logic
        },
    }),
)
```

---

## Hooks & Observability

### Available Hooks

```go
agent.WithHooks(agent.Hooks{
    // Called when LLM requests a tool
    OnToolCall: func(name string, args map[string]any) {
        log.Printf("Tool called: %s with args: %+v", name, args)
    },

    // Called after tool execution
    OnToolResult: func(name string, result any, err error) {
        if err != nil {
            log.Printf("Tool %s failed: %v", name, err)
        } else {
            log.Printf("Tool %s returned: %+v", name, result)
        }
    },

    // Called for agent logs
    OnLog: func(level, msg string) {
        // level: "INFO", "WARN", "ERROR", "CRITICAL"
        log.Printf("[%s] %s", level, msg)
    },

    // Called before retry attempts
    OnRetry: func(attempt int, err *llm.ProviderError, backoff time.Duration) {
        log.Printf("Retry attempt %d after %s error, waiting %v",
            attempt, err.Code, backoff)
    },
})
```

### Logging Example

```go
myAgent := agent.NewAgent(client,
    agent.WithTools(tools...),
    agent.WithHooks(agent.Hooks{
        OnLog: func(level, msg string) {
            switch level {
            case "ERROR", "CRITICAL":
                log.Error().Msg(msg)
            case "WARN":
                log.Warn().Msg(msg)
            default:
                log.Info().Msg(msg)
            }
        },
    }),
)
```

---

## Provider Configuration

### Gemini Provider Options

```go
client, err := gemini.New(ctx, apiKey,
    // System instruction
    gemini.WithSystemInstruction("You are a helpful coding assistant."),

    // Temperature (0.0 - 2.0)
    gemini.WithTemperature(0.7),

    // Max output tokens
    gemini.WithMaxOutputTokens(4096),

    // Custom base URL (for proxies)
    gemini.WithBaseURL("https://your-proxy.com"),

    // Use Vertex AI backend
    gemini.WithBackend(genai.BackendVertexAI),

    // Pre-register tools at provider level
    gemini.WithTools(tool1, tool2),
)
```

### Available Gemini Models

```go
// Flash models (fast, cheap)
"gemini-2.0-flash"
"gemini-2.0-flash-lite"
"gemini-1.5-flash"

// Pro models (more capable)
"gemini-1.5-pro"
"gemini-2.0-pro"

// Preview/experimental
"gemini-3-flash-preview"  // Default
```

---

## Complete API Reference

### Package: `llm`

#### Types

```go
// Message represents a conversation message
type Message struct {
    Role    Role
    Content string
    Images  []Image
}

// Response from the LLM
type Response struct {
    Content   string
    ToolCalls []ToolCall
}

// ToolCall represents a tool invocation request
type ToolCall struct {
    Name             string
    Arguments        map[string]any
    RawArguments     json.RawMessage
    ThoughtSignature []byte  // Gemini 3 specific
}

// Schema defines tool parameter structure
type Schema struct {
    Type        DataType
    Description string
    Properties  map[string]*Schema
    Required    []string
    Items       *Schema  // For arrays
    Enum        []string
}

// Image for multimodal input
type Image struct {
    Data     []byte
    MIMEType string
}
```

#### Tool Error Functions

```go
func ErrInvalidArgsf(format string, args ...any) *ToolError
func ErrNotFoundf(format string, args ...any) *ToolError
func ErrPermissionDeniedf(format string, args ...any) *ToolError
func ErrTransientf(format string, args ...any) *ToolError
func ErrPreconditionf(format string, args ...any) *ToolError
func ErrInternalf(format string, args ...any) *ToolError

func NewToolError(code ErrorCode, message string) *ToolError
func (e *ToolError) WithHint(hint string) *ToolError
func (e *ToolError) WithRetryable(retryable bool) *ToolError
```

#### Success Response Functions

```go
// ToolResult struct for consistent success responses
type ToolResult struct {
    Status  string `json:"status"`
    Message string `json:"message,omitempty"`
    Data    any    `json:"data,omitempty"`
}

func Success(message string) ToolResult
func Successf(format string, args ...any) ToolResult
func SuccessWithData(data any) ToolResult
func SuccessWithDataAndMessage(message string, data any) ToolResult
```

#### Argument Extraction (Args)

```go
// Args wraps tool arguments for type-safe extraction
type Args map[string]any

// Required (return error if missing/wrong type)
func (a Args) String(key string) (string, error)
func (a Args) Int(key string) (int, error)
func (a Args) Float(key string) (float64, error)
func (a Args) Bool(key string) (bool, error)
func (a Args) StringSlice(key string) ([]string, error)
func (a Args) Map(key string) (Args, error)

// Optional with defaults
func (a Args) StringOr(key string, defaultVal string) string
func (a Args) IntOr(key string, defaultVal int) int
func (a Args) FloatOr(key string, defaultVal float64) float64
func (a Args) BoolOr(key string, defaultVal bool) bool
func (a Args) StringSliceOr(key string, defaultVal []string) []string
func (a Args) MapOr(key string) Args

// Utility
func (a Args) Has(key string) bool
```

#### Helper Functions

```go
func NewToolResultMessage(name string, result any) (Message, error)
func NewToolErrorMessage(name string, toolErr *ToolError) (Message, error)
func NewToolErrorMessageFromError(name string, err error) (Message, error)
func NewToolSuccessMessage(name string, data any) (Message, error)
func NewToolInvocationMessage(name string, args map[string]any, sig []byte) (Message, error)
func ParseToolMessage(content string) (*ToolMessage, error)
```

### Package: `agent`

#### Types

```go
type Agent struct {
    Client      llm.Provider
    Messages    []llm.Message
    Registry    map[string]llm.Tool  // All registered tools
    ActiveTools map[string]llm.Tool  // Currently active tools
    Config      AgentConfig
}

type AgentConfig struct {
    Model           string
    Hooks           Hooks
    MaxTurns        int
    InitialMessages []llm.Message
    Tools           []llm.Tool
    Dynamic         bool
    ErrorHandling   ErrorHandling
}

type Hooks struct {
    OnToolCall   func(name string, args map[string]any)
    OnToolResult func(name string, result any, err error)
    OnLog        func(level, msg string)
    OnRetry      func(attempt int, err *llm.ProviderError, nextBackoff time.Duration)
}

type ErrorHandling struct {
    RetryRateLimits   bool
    RetryServerErrors bool
    RetryConfig       RetryConfig
    OnProviderError   func(*llm.ProviderError) error
}

type RetryConfig struct {
    MaxRetries     int
    InitialBackoff time.Duration
    MaxBackoff     time.Duration
    Multiplier     float64
}
```

#### Functions

```go
// Constructor
func NewAgent(client llm.Provider, opts ...Option) *Agent

// Options
func WithModel(model string) Option
func WithTools(tools ...llm.Tool) Option
func WithHooks(hooks Hooks) Option
func WithMemory(messages []llm.Message) Option
func WithDynamic() Option
func WithMaxIterations(i int) Option
func WithErrorHandling(eh ErrorHandling) Option

// Error handling helpers
func NoRetries() ErrorHandling
func RetryWithBackoff(maxRetries int, initialBackoff time.Duration) ErrorHandling

// Agent methods
func (a *Agent) Run(ctx context.Context, userPrompt string, modelOverride ...string) (*llm.Response, error)
func (a *Agent) Stream(ctx context.Context, userPrompt string, modelOverride ...string) iter.Seq2[*llm.Response, error]
func (a *Agent) AddTool(name string) error
func (a *Agent) RemoveTool(name string) error
func (a *Agent) ListAvailableTools() []string
func (a *Agent) SyncTools()
```

### Package: `providers/gemini`

#### Functions

```go
func New(ctx context.Context, apiKey string, options ...Option) (*Gemini, error)

// Options
func WithTemperature(t float32) Option
func WithMaxOutputTokens(tokens int32) Option
func WithSystemInstruction(instruction string) Option
func WithTools(tools ...llm.Tool) Option
func WithBaseURL(baseURL string) Option
func WithBackend(backend genai.Backend) Option
func WithClient(client GenAIClient) Option  // For testing
```

---

## Complete Example

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "time"

    "github.com/synntx/kai/agent"
    "github.com/synntx/kai/llm"
    "github.com/synntx/kai/providers/gemini"
)

// Calculator tool
type Calculator struct{}

func (c *Calculator) Name() string        { return "calculate" }
func (c *Calculator) Description() string { return "Perform mathematical calculations" }
func (c *Calculator) Parameters() *llm.Schema {
    return &llm.Schema{
        Type: llm.TypeObject,
        Properties: map[string]*llm.Schema{
            "expression": {
                Type:        llm.TypeString,
                Description: "Mathematical expression to evaluate",
            },
        },
        Required: []string{"expression"},
    }
}
func (c *Calculator) Execute(ctx context.Context, args map[string]any) (any, error) {
    expr, ok := args["expression"].(string)
    if !ok {
        return nil, llm.ErrInvalidArgsf("expression must be a string").
            WithHint("Provide a valid mathematical expression")
    }
    // Simplified - in reality you'd parse and evaluate
    return llm.SuccessWithData(map[string]any{"result": "42", "expression": expr}), nil
}

// File reader tool
type FileReader struct{}

func (f *FileReader) Name() string        { return "read_file" }
func (f *FileReader) Description() string { return "Read contents of a file" }
func (f *FileReader) Parameters() *llm.Schema {
    return &llm.Schema{
        Type: llm.TypeObject,
        Properties: map[string]*llm.Schema{
            "path": {Type: llm.TypeString, Description: "File path to read"},
        },
        Required: []string{"path"},
    }
}
func (f *FileReader) Execute(ctx context.Context, args map[string]any) (any, error) {
    path, _ := args["path"].(string)

    data, err := os.ReadFile(path)
    if os.IsNotExist(err) {
        return nil, llm.ErrNotFoundf("file not found: %s", path).
            WithHint("Check the path or list directory contents first")
    }
    if err != nil {
        return nil, llm.ErrInternalf("failed to read file: %v", err)
    }

    return llm.SuccessWithData(map[string]any{
        "content": string(data),
        "size":    len(data),
    }), nil
}

func main() {
    ctx := context.Background()
    apiKey := os.Getenv("GEMINI_API_KEY")

    // Create provider
    client, err := gemini.New(ctx, apiKey,
        gemini.WithSystemInstruction("You are a helpful assistant with access to tools."),
        gemini.WithTemperature(0.7),
    )
    if err != nil {
        log.Fatal(err)
    }

    // Create agent
    myAgent := agent.NewAgent(client,
        agent.WithTools(&Calculator{}, &FileReader{}),
        agent.WithMaxIterations(10),
        agent.WithErrorHandling(agent.RetryWithBackoff(3, time.Second)),
        agent.WithHooks(agent.Hooks{
            OnToolCall: func(name string, args map[string]any) {
                log.Printf("Calling tool: %s", name)
            },
            OnToolResult: func(name string, result any, err error) {
                if err != nil {
                    log.Printf("Tool %s error: %v", name, err)
                }
            },
            OnRetry: func(attempt int, err *llm.ProviderError, backoff time.Duration) {
                log.Printf("Retry %d: %s (waiting %v)", attempt, err.Code, backoff)
            },
        }),
    )

    // Run with streaming
    fmt.Print("Assistant: ")
    for resp, err := range myAgent.Stream(ctx, "What is 25 * 4?") {
        if err != nil {
            log.Fatal(err)
        }
        fmt.Print(resp.Content)
    }
    fmt.Println()
}
```

---

## Troubleshooting

### Common Issues

**"API key not set"**
```bash
export GEMINI_API_KEY="your-key-here"
```

**Rate limiting**
- The agent auto-retries by default
- Use `WithErrorHandling(RetryWithBackoff(5, 2*time.Second))` for more retries

**Tool not being called**
- Check tool description is clear about when to use it
- Ensure parameters schema is correct
- The LLM decides when to call tools based on context

**"reached max iterations"**
- Increase with `WithMaxIterations(30)`
- Check if tools are returning useful results
- The LLM may be stuck in a loop

### Debug Mode

```go
agent.WithHooks(agent.Hooks{
    OnToolCall: func(name string, args map[string]any) {
        fmt.Printf("[DEBUG] Tool call: %s(%+v)\n", name, args)
    },
    OnToolResult: func(name string, result any, err error) {
        fmt.Printf("[DEBUG] Tool result: %s -> %+v (err: %v)\n", name, result, err)
    },
    OnLog: func(level, msg string) {
        fmt.Printf("[%s] %s\n", level, msg)
    },
})
```
