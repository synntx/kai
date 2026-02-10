package gemini_test

import (
	"context"
	"iter"
	"testing"

	"github.com/synntx/kai/llm"
	"github.com/synntx/kai/providers/gemini"
	"google.golang.org/genai"
)

type MockTool struct {
	name        string
	description string
	parameters  *llm.Schema
}

func (m *MockTool) Name() string            { return m.name }
func (m *MockTool) Description() string     { return m.description }
func (m *MockTool) Parameters() *llm.Schema { return m.parameters }
func (m *MockTool) Execute(ctx context.Context, args map[string]any) (any, error) {
	return "mock_execution_result", nil
}

type MockClient struct {
	MockResponse     *genai.GenerateContentResponse
	MockError        error
	CapturedContents []*genai.Content
	CapturedConfig   *genai.GenerateContentConfig
}

func (m *MockClient) GenerateContent(ctx context.Context, model string, contents []*genai.Content, config *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error) {
	m.CapturedContents = contents
	m.CapturedConfig = config
	return m.MockResponse, m.MockError
}

func (m *MockClient) GenerateContentStream(ctx context.Context, model string, contents []*genai.Content, config *genai.GenerateContentConfig) iter.Seq2[*genai.GenerateContentResponse, error] {
	m.CapturedContents = contents
	m.CapturedConfig = config
	return func(yield func(*genai.GenerateContentResponse, error) bool) {
		yield(m.MockResponse, m.MockError)
	}
}

func TestGeminiChat(t *testing.T) {
	mc := &MockClient{
		MockResponse: &genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{
				{
					Content: &genai.Content{
						Parts: []*genai.Part{{Text: "Hey there I'm kai"}},
					},
				},
			},
		},
		MockError: nil,
	}

	g, err := gemini.New(context.Background(), "test-api-key", gemini.WithClient(mc))
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	messages := []llm.Message{{Role: llm.RoleUser, Content: "who are you?"}}

	got, err := g.Chat("test-model", messages)
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}

	if got.Content != "Hey there I'm kai" {
		t.Errorf("Expected 'Hey there I'm kai', got %q", got.Content)
	}
}

func TestGeminiStream(t *testing.T) {
	mc := &MockClient{
		MockResponse: &genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{
				{
					Content: &genai.Content{
						Parts: []*genai.Part{{Text: "Hey there I'm kai"}},
					},
				},
			},
		},
	}

	g, err := gemini.New(context.Background(), "test-api-key", gemini.WithClient(mc))
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	var fullResponse string
	for chunk, err := range g.Stream("test-model", []llm.Message{{Role: llm.RoleUser, Content: "hi"}}) {
		if err != nil {
			t.Fatalf("Stream returned error: %v", err)
		}
		fullResponse += chunk.Content
	}

	if fullResponse != "Hey there I'm kai" {
		t.Errorf("Expected 'Hey there I'm kai', got %q", fullResponse)
	}
}

func TestGeminiImages(t *testing.T) {
	mc := &MockClient{
		MockResponse: &genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{{
				Content: &genai.Content{Parts: []*genai.Part{{Text: "I see a pixel!"}}},
			}},
		},
	}

	g, err := gemini.New(context.Background(), "test-key", gemini.WithClient(mc))
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	fakeImage := []byte{0x89, 0x50, 0x4E, 0x47}
	messages := []llm.Message{
		{
			Role:    llm.RoleUser,
			Content: "Describe the image",
			Images: []llm.Image{
				{Data: fakeImage, MIMEType: "image/png"},
			},
		},
	}

	_, err = g.Chat("model", messages)
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}

	if len(mc.CapturedContents) == 0 {
		t.Fatal("Mock received no contents")
	}

	firstMessage := mc.CapturedContents[0]
	var foundBlob *genai.Blob
	for _, part := range firstMessage.Parts {
		if part.InlineData != nil {
			foundBlob = part.InlineData
			break
		}
	}

	if foundBlob == nil {
		t.Fatal("Expected InlineData (Image), got nil")
	}
	if foundBlob.MIMEType != "image/png" {
		t.Errorf("Expected image/png, got %s", foundBlob.MIMEType)
	}
}

func TestGeminiTools(t *testing.T) {
	weatherTool := &MockTool{
		name:        "get_weather",
		description: "Get the current weather in a given location",
		parameters: &llm.Schema{
			Type: llm.TypeObject,
			Properties: map[string]*llm.Schema{
				"location": {Type: llm.TypeString},
			},
			Required: []string{"location"},
		},
	}

	mc := &MockClient{
		MockResponse: &genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{{
				Content: &genai.Content{
					Parts: []*genai.Part{{
						FunctionCall: &genai.FunctionCall{
							Name: "get_weather",
							Args: map[string]any{"location": "delhi"},
						},
					}},
				},
			}},
		},
	}

	g, err := gemini.New(context.Background(), "testing", gemini.WithClient(mc), gemini.WithTools(weatherTool))
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	resp, err := g.Chat("model", []llm.Message{{Role: llm.RoleUser, Content: "Weather in Delhi?"}})
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}

	if len(resp.ToolCalls) == 0 {
		t.Fatal("Expected a tool call, got none")
	}
	if resp.ToolCalls[0].Name != "get_weather" {
		t.Errorf("Expected get_weather, got %s", resp.ToolCalls[0].Name)
	}
	location := resp.ToolCalls[0].Arguments["location"].(string)
	if location != "delhi" {
		t.Errorf("Expected location 'delhi', got '%s'", location)
	}
}

func TestGeminiToolResult(t *testing.T) {
	weatherTool := &MockTool{
		name:        "get_weather",
		description: "Get weather",
		parameters: &llm.Schema{
			Type:       llm.TypeObject,
			Properties: map[string]*llm.Schema{"location": {Type: llm.TypeString}},
			Required:   []string{"location"},
		},
	}

	mc := &MockClient{
		MockResponse: &genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{{
				Content: &genai.Content{
					Parts: []*genai.Part{{Text: "The weather is sunny!"}},
				},
			}},
		},
	}

	g, err := gemini.New(context.Background(), "testing", gemini.WithClient(mc), gemini.WithTools(weatherTool))
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	toolResult := map[string]string{"temperature": "25°C", "condition": "Sunny"}
	resultMsg, _ := llm.NewToolResultMessage("get_weather", "", toolResult)

	messages := []llm.Message{
		{Role: llm.RoleUser, Content: "What's the weather?"},
		resultMsg,
	}

	_, err = g.Chat("model", messages)
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}

	var foundFunctionResponse *genai.FunctionResponse
	for _, content := range mc.CapturedContents {
		if content.Role == genai.RoleUser {
			for _, part := range content.Parts {
				if part.FunctionResponse != nil {
					foundFunctionResponse = part.FunctionResponse
					break
				}
			}
		}
	}

	if foundFunctionResponse == nil {
		t.Fatal("Expected FunctionResponse in captured contents")
	}
	if foundFunctionResponse.Name != "get_weather" {
		t.Errorf("Expected 'get_weather', got '%s'", foundFunctionResponse.Name)
	}
}

func TestGeminiToolConversion(t *testing.T) {
	tools := []llm.Tool{
		&MockTool{
			name:        "get_weather",
			description: "Get weather",
			parameters: &llm.Schema{
				Type: llm.TypeObject,
				Properties: map[string]*llm.Schema{
					"location": {Type: llm.TypeString},
					"units":    {Type: llm.TypeString},
				},
				Required: []string{"location"},
			},
		},
		&MockTool{
			name:        "search",
			description: "Search the web",
			parameters: &llm.Schema{
				Type:       llm.TypeObject,
				Properties: map[string]*llm.Schema{"query": {Type: llm.TypeString}},
				Required:   []string{"query"},
			},
		},
	}

	mc := &MockClient{
		MockResponse: &genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{{
				Content: &genai.Content{Parts: []*genai.Part{{Text: "Hello"}}},
			}},
		},
	}

	g, err := gemini.New(context.Background(), "testing", gemini.WithClient(mc), gemini.WithTools(tools...))
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	g.Chat("model", []llm.Message{{Role: llm.RoleUser, Content: "test"}})

	if mc.CapturedConfig == nil || len(mc.CapturedConfig.Tools) == 0 {
		t.Fatal("Expected tools in captured config")
	}

	declarations := mc.CapturedConfig.Tools[0].FunctionDeclarations
	if len(declarations) != 2 {
		t.Errorf("Expected 2 function declarations, got %d", len(declarations))
	}

	var weatherFunc *genai.FunctionDeclaration
	for _, f := range declarations {
		if f.Name == "get_weather" {
			weatherFunc = f
			break
		}
	}

	if weatherFunc == nil {
		t.Fatal("Could not find get_weather function declaration")
	}
	if len(weatherFunc.Parameters.Properties) != 2 {
		t.Errorf("Expected 2 properties for get_weather, got %d", len(weatherFunc.Parameters.Properties))
	}
}

func TestGeminiMultipleToolCalls(t *testing.T) {
	weatherTool := &MockTool{
		name:        "get_weather",
		description: "Get weather",
		parameters: &llm.Schema{
			Type:       llm.TypeObject,
			Properties: map[string]*llm.Schema{"location": {Type: llm.TypeString}},
			Required:   []string{"location"},
		},
	}

	mc := &MockClient{
		MockResponse: &genai.GenerateContentResponse{
			Candidates: []*genai.Candidate{{
				Content: &genai.Content{
					Parts: []*genai.Part{
						{
							FunctionCall: &genai.FunctionCall{
								Name: "get_weather",
								Args: map[string]any{"location": "delhi"},
							},
						},
						{
							FunctionCall: &genai.FunctionCall{
								Name: "get_weather",
								Args: map[string]any{"location": "jaipur"},
							},
						},
					},
				},
			}},
		},
	}

	g, err := gemini.New(context.Background(), "testing", gemini.WithClient(mc), gemini.WithTools(weatherTool))
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	resp, err := g.Chat("model", []llm.Message{{Role: llm.RoleUser, Content: "Weather in Delhi and Jaipur?"}})
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}

	if len(resp.ToolCalls) != 2 {
		t.Fatalf("Expected 2 tool calls, got %d", len(resp.ToolCalls))
	}

	if resp.ToolCalls[0].Arguments["location"] != "delhi" {
		t.Errorf("Expected first location 'delhi', got '%v'", resp.ToolCalls[0].Arguments["location"])
	}
	if resp.ToolCalls[1].Arguments["location"] != "jaipur" {
		t.Errorf("Expected second location 'jaipur', got '%v'", resp.ToolCalls[1].Arguments["location"])
	}
}

func TestStructuredToolMessage(t *testing.T) {
	result := map[string]string{
		"temperature": "25°C",
		"condition":   "Sunny",
	}

	msg, err := llm.NewToolResultMessage("get_weather", "call_123", result)
	if err != nil {
		t.Fatalf("Failed to create message: %v", err)
	}

	if msg.Role != llm.RoleTool {
		t.Errorf("Expected role 'tool', got '%s'", msg.Role)
	}
	if msg.ToolName != "get_weather" {
		t.Errorf("Expected tool name 'get_weather', got '%s'", msg.ToolName)
	}
	if msg.ToolCallID != "call_123" {
		t.Errorf("Expected call ID 'call_123', got '%s'", msg.ToolCallID)
	}
}
