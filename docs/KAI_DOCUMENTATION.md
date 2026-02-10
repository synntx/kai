# Kai Package Documentation

A Go package for building AI agents with tool-calling capabilities. Currently supports Google's Gemini models.

## Table of Contents

1. [Installation](#installation)
2. [Quick Start](#quick-start)
3. [Core Concepts](#core-concepts)
4. [Creating Tools](#creating-tools)
    - [Type-Safe Tools (Recommended)](#type-safe-tools-recommended)
    - [Manual Tool Structure](#manual-tool-structure)
5. [Agent Configuration](#agent-configuration)
6. [Streaming Responses](#streaming-responses)
7. [Dynamic Tools](#dynamic-tools)
8. [Error Handling](#error-handling)
9. [Hooks & Observability](#hooks--observability)
10. [Logging](#logging)
11. [Provider Configuration](#provider-configuration)
12. [Complete API Reference](#complete-api-reference)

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

// Define arguments struct for the tool
type WeatherArgs struct {
    Location string `json:"location" description:"City name"`
}

// Define the tool function
func GetWeather(ctx context.Context, args *WeatherArgs) (any, error) {
    return map[string]string{"temp": "25°C", "location": args.Location}, nil
}

func main() {
    ctx := context.Background()

    // Create provider
    client, _ := gemini.New(ctx, os.Getenv("GEMINI_API_KEY"))

    // Create tool using the type-safe helper
    weatherTool := llm.NewTool("get_weather", "Get weather for a location", GetWeather)

    // Create agent with tools
    myAgent := agent.NewAgent(client, agent.WithTools(weatherTool))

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
    Role       Role       `json:"role,omitempty"`
    Content    string     `json:"content,omitempty"`
    Images     []Image    `json:"images,omitempty"`
    ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
    ToolCallID string     `json:"tool_call_id,omitempty"`
    ToolName   string     `json:"tool_name,omitempty"`
}

type Response struct {
    Content   string
    ToolCalls []ToolCall
}
```

---

## Creating Tools

### Type-Safe Tools (Recommended)

The easiest way to create tools is using `llm.NewTool`. It uses reflection to automatically generate the JSON Schema and handles argument conversion.

```go
type SearchArgs struct {
    Query    string `json:"query" description:"The search query"`
    MaxResults int    `json:"max_results,omitempty" description:"Optional max results"`
    Category string `json:"category,omitempty" enum:"web,images,news"`
}

func Search(ctx context.Context, args *SearchArgs) (any, error) {
    // args is already populated and type-safe
    return fmt.Sprintf("Searching for %s in %s", args.Query, args.Category), nil
}

// Create the tool
tool := llm.NewTool("search", "Search the web", Search)
```

### Manual Tool Structure

For full control, you can implement the `llm.Tool` interface manually:

```go
type MyTool struct {
    db *sql.DB
}

func (t *MyTool) Name() string { return "my_tool" }
func (t *MyTool) Description() string { return "Does something" }
func (t *MyTool) Parameters() *llm.Schema {
    return &llm.Schema{
        Type: llm.TypeObject,
        Properties: map[string]*llm.Schema{
            "param1": {Type: llm.TypeString},
        },
        Required: []string{"param1"},
    }
}

func (t *MyTool) Execute(ctx context.Context, args map[string]any) (any, error) {
    a := llm.Args(args)
    param1, err := a.String("param1")
    if err != nil {
        return nil, err
    }
    // ...
    return llm.Success("Done"), nil
}
```

### Argument Extraction Helpers (for Manual Tools)

The `llm.Args` wrapper provides type-safe argument extraction from `map[string]any`:

```go
a := llm.Args(args)

name, err := a.String("name")
count := a.IntOr("count", 10)
enabled := a.BoolOr("enabled", false)
```

---

## Agent Configuration

### All Configuration Options

```go
myAgent := agent.NewAgent(client,
    agent.WithTools(tool1, tool2),
    agent.WithModel("gemini-2.0-flash"),
    agent.WithMaxIterations(10),
    agent.WithDynamic(),
    agent.WithMemory(history),
    agent.WithErrorHandling(agent.RetryWithBackoff(5, time.Second)),
    agent.WithLogger(myCustomLogger), // New structured logger
)
```

---

## Logging

Kai now supports structured logging. By default, it uses a standard output logger.

### Custom Logger

Implement the `agent.Logger` interface:

```go
type Logger interface {
    Log(level LogLevel, msg string, attrs map[string]any)
}
```

### Example with custom logger:

```go
myAgent := agent.NewAgent(client,
    agent.WithLogger(&MyStructuredLogger{}),
)
```

---

## Hooks & Observability

Hooks allow you to react to specific events:

```go
agent.WithHooks(agent.Hooks{
    OnToolCall: func(name string, args map[string]any) {
        log.Printf("Tool called: %s", name)
    },
    OnToolResult: func(name string, result any, err error) {
        // ...
    },
    OnRetry: func(attempt int, err *llm.ProviderError, backoff time.Duration) {
        // ...
    },
})
```

---

## Complete API Reference

### Package: `llm`

#### `Message` Struct
Now supports structured tool calls and results.
```go
type Message struct {
    Role       Role
    Content    string     // Text or JSON result
    Images     []Image
    ToolCalls  []ToolCall
    ToolCallID string     // ID to match result to call
    ToolName   string     // Name of the tool (used by Gemini)
}
```

#### `NewTool` Function
Creates a type-safe tool from a function.
```go
func NewTool(name, description string, fn any) Tool
```
*Function signature must be:* `func(context.Context, T) (R, error)` where `T` is a struct or pointer to struct.

---

## Troubleshooting

### Debug Mode
Use the default logger which prints structured logs to stdout, or provide a custom one to see detailed execution flow.

```go
agent.NewAgent(client, agent.WithLogger(agent.DefaultLogger()))
```
