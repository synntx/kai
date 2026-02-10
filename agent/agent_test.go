package agent_test

import (
	"context"
	"fmt"
	"iter"
	"strings"
	"testing"

	"github.com/synntx/kai/agent"
	"github.com/synntx/kai/llm"
)

type MockClient struct {
	MockResponse []*llm.Response
}

type WeatherTool struct {
	NameVal     string
	DescVal     string
	ExecuteFunc func(args map[string]any) (any, error)
	Called      bool
	LastArgs    map[string]any
}

func (m *WeatherTool) Name() string {
	return m.NameVal
}

// Execute(ctx context.Context, args map[string]any) (any, error)
// Parameters() *Schema

func (m *WeatherTool) Description() string {
	return m.DescVal
}

func (t *WeatherTool) Parameters() *llm.Schema {
	return &llm.Schema{
		Type: llm.TypeObject,
		Properties: map[string]*llm.Schema{
			"city": {
				Type: llm.TypeString,
			},
		},
	}
}

func (m *WeatherTool) Execute(ctx context.Context, args map[string]any) (any, error) {
	m.Called = true
	m.LastArgs = args
	return m.ExecuteFunc(args)
}

func (m *MockClient) Chat(model string, messages []llm.Message) (*llm.Response, error) {
	if len(m.MockResponse) == 0 {
		return nil, fmt.Errorf("mock provider: no responses left")
	}
	resp := m.MockResponse[0]
	m.MockResponse = m.MockResponse[1:]

	return resp, nil
}

func (m *MockClient) Stream(model string, messages []llm.Message) iter.Seq2[*llm.Response, error] {
	return func(yield func(*llm.Response, error) bool) {
		if len(m.MockResponse) == 0 {
			yield(nil, fmt.Errorf("mock provider: no responses left"))
			return
		}
		resp := m.MockResponse[0]
		m.MockResponse = m.MockResponse[1:]

		if !yield(resp, nil) {
			return
		}
	}
}

// let it be for now
func (m *MockClient) SetTools(tools []llm.Tool) {
}

func TestAgent_ExecuteTools(t *testing.T) {
	expectedResponse := "The Weather is 25C, Sunny."
	mc := &MockClient{
		MockResponse: []*llm.Response{
			{
				ToolCalls: []llm.ToolCall{
					{
						Name: "weather_tool",
						Arguments: map[string]any{
							"city": "jaipur",
						},
					},
				},
			},
			{
				Content: expectedResponse,
			},
		},
	}

	weatherTool := &WeatherTool{
		NameVal: "weather_tool",
		DescVal: "Get the current weather in given location",
		ExecuteFunc: func(args map[string]any) (any, error) {
			return "The Weather is 25C, Sunny.", nil
		},
	}

	agent := agent.NewAgent(mc, agent.WithTools(weatherTool))

	res, err := agent.Run(t.Context(), "")
	if err != nil {
		t.Fatalf("Failed to run agent: %v", err)
	}

	if !weatherTool.Called {
		t.Error("Expected tool to be called")
	}

	if city, ok := weatherTool.LastArgs["city"]; !ok || city != "jaipur" {
		t.Errorf("Expected tool to be called with city jaipur, got %v", city)
	}

	if res.Content != expectedResponse {
		t.Errorf("Expected response to be %s, got %s", expectedResponse, res.Content)
	}

	// Verify structured messages
	foundInvocation := false
	foundResult := false
	for _, msg := range agent.Messages {
		if msg.Role == llm.RoleAssistant && len(msg.ToolCalls) > 0 {
			if msg.ToolCalls[0].Name == "weather_tool" {
				foundInvocation = true
			}
		}
		if msg.Role == llm.RoleTool && msg.ToolName == "weather_tool" {
			foundResult = true
		}
	}

	if !foundInvocation {
		t.Error("Did not find structured tool invocation in message history")
	}
	if !foundResult {
		t.Error("Did not find structured tool result in message history")
	}
}

func TestAgent_ExecuteToolsWithDynamicTools(t *testing.T) {
	weatherTool := &WeatherTool{
		NameVal: "weather_tool",
		DescVal: "Get the current weather in given location",
		ExecuteFunc: func(args map[string]any) (any, error) {
			return "25C, Sunny", nil
		},
	}

	mc := &MockClient{
		MockResponse: []*llm.Response{
			{
				ToolCalls: []llm.ToolCall{
					{
						Name: "manage_tools",
						Arguments: map[string]any{
							"command":   "add",
							"tool_name": "weather_tool",
						},
					},
					{
						Name: "weather_tool",
						Arguments: map[string]any{
							"city": "jaipur",
						},
					},
				},
			},
			// {
			// 	ToolCalls: []llm.ToolCall{
			// 		{
			// 			Name: "weather_tool",
			// 			Arguments: map[string]any{
			// 				"city": "jaipur",
			// 			},
			// 		},
			// 	},
			// },
			{
				Content: "The Weather is 25C, Sunny.",
			},
		},
	}

	logger := func(level, msg string) {
		fmt.Printf("[%s] %s\n", level, msg)
	}

	agent := agent.NewAgent(mc,
		agent.WithTools(weatherTool),
		agent.WithDynamic(),
		agent.WithHooks(agent.Hooks{OnLog: logger}),
	)

	if _, ok := agent.Registry["manage_tools"]; !ok {
		t.Errorf("Expected manage_tools to be added")
	}

	if _, ok := agent.ActiveTools["weather_tool"]; ok {
		t.Errorf("Expected tool to not be added")
	}

	res, err := agent.Run(t.Context(), "")
	if err != nil {
		t.Fatalf("Failed to run agent: %v", err)
	}

	if _, ok := agent.ActiveTools["weather_tool"]; !ok {
		t.Error("FAIL: weather_tool should be in ActiveTools list now")
	}

	if !weatherTool.Called {
		t.Error("FAIL: The weather_tool was never executed!")
	}

	if city, ok := weatherTool.LastArgs["city"]; !ok || city != "jaipur" {
		t.Errorf("FAIL: Expected city 'jaipur', got %v", city)
	}

	expected := "The Weather is 25C, Sunny."
	if res.Content != expected {
		t.Errorf("Expected final answer '%s', got '%s'", expected, res.Content)
	}
}

// what if we provide the wrong tool name?
func TestAgent_ExecuteToolsWithDynamicToolsWrongToolName(t *testing.T) {
	weatherTool := &WeatherTool{
		NameVal: "weather_tool",
		DescVal: "Get the current weather in given location",
		ExecuteFunc: func(args map[string]any) (any, error) {
			return "25C, Sunny", nil
		},
	}

	mc := &MockClient{
		MockResponse: []*llm.Response{
			{
				ToolCalls: []llm.ToolCall{
					{
						Name: "wrong_tool",
						Arguments: map[string]any{
							"city": "jaipur",
						},
					},
				},
			},
			{
				Content: "The Weather is 25C, Sunny.",
			},
		},
	}

	logger := func(level, msg string) {
		fmt.Printf("[%s] %s\n", level, msg)
	}

	agent := agent.NewAgent(mc,
		agent.WithTools(weatherTool),
		agent.WithDynamic(),
		agent.WithHooks(agent.Hooks{OnLog: logger}),
	)

	if _, ok := agent.Registry["manage_tools"]; !ok {
		t.Errorf("Expected manage_tools to be added")
	}

	_, err := agent.Run(t.Context(), "")
	if err != nil {
		t.Fatalf("Failed to run agent: %v", err)
	}

	foundWrongTool := false
	for _, msg := range agent.Messages {
		if msg.Role == llm.RoleTool && strings.Contains(msg.Content, "tool 'wrong_tool' not found in registry") {
			t.Log(msg.Content)
			foundWrongTool = true
		}
	}

	if !foundWrongTool {
		t.Error("Expected wrong tool to be in history")
	}
}

func TestAgent_Stream(t *testing.T) {
	expectedResponse := "The Weather is 25C, Sunny."
	mc := &MockClient{
		MockResponse: []*llm.Response{
			{
				ToolCalls: []llm.ToolCall{
					{
						Name: "weather_tool",
						Arguments: map[string]any{
							"city": "jaipur",
						},
					},
				},
			},
			{
				Content: expectedResponse,
			},
		},
	}

	weatherTool := &WeatherTool{
		NameVal: "weather_tool",
		DescVal: "Get the current weather in given location",
		ExecuteFunc: func(args map[string]any) (any, error) {
			return "The Weather is 25C, Sunny.", nil
		},
	}

	agent := agent.NewAgent(mc, agent.WithTools(weatherTool))

	var fullContent string
	for resp, err := range agent.Stream(t.Context(), "") {
		if err != nil {
			t.Fatalf("Stream returned error: %v", err)
		}
		if resp != nil {
			fullContent += resp.Content
		}
	}

	if !weatherTool.Called {
		t.Error("Expected tool to be called")
	}

	if city, ok := weatherTool.LastArgs["city"]; !ok || city != "jaipur" {
		t.Errorf("Expected tool to be called with city jaipur, got %v", city)
	}

	if fullContent != expectedResponse {
		t.Errorf("Expected response to be %s, got %s", expectedResponse, fullContent)
	}
}
