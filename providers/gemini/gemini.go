// Package gemini
package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"strings"
	"time"

	"github.com/synntx/kai/llm"
	"google.golang.org/genai"
)

// Satisfied!!!
var _ llm.Provider = (*Gemini)(nil)

type Gemini struct {
	apiKey  string
	Client  GenAIClient
	BaseURL string
	Tools   []*genai.Tool

	// Configurations
	Temperature       float32
	MaxOutputTokens   int32
	SystemInstruction string
	Backend           genai.Backend
}

type Option func(*Gemini)

type ToolResponse struct {
	Name    string         `json:"name,omitempty"`
	Content map[string]any `json:"content,omitempty"`
}

type GenAIClient interface {
	GenerateContent(ctx context.Context, model string, contents []*genai.Content, config *genai.GenerateContentConfig) (*genai.GenerateContentResponse, error)
	GenerateContentStream(ctx context.Context, model string, contents []*genai.Content, config *genai.GenerateContentConfig) iter.Seq2[*genai.GenerateContentResponse, error]
}

func classifyError(err error) *llm.ProviderError {
	if err == nil {
		return nil
	}

	msg := err.Error()
	msgLower := strings.ToLower(msg)

	if strings.Contains(msg, "429") || strings.Contains(msgLower, "quota") ||
		strings.Contains(msgLower, "rate limit") || strings.Contains(msgLower, "resource exhausted") {
		return llm.NewProviderError(llm.ErrRateLimited, msg).WithRetryAfter(5 * time.Second)
	}

	if strings.Contains(msg, "401") || strings.Contains(msg, "403") ||
		strings.Contains(msgLower, "api key") || strings.Contains(msgLower, "unauthorized") ||
		strings.Contains(msgLower, "permission denied") {
		return llm.NewProviderError(llm.ErrAuthFailed, msg)
	}

	if strings.Contains(msg, "500") || strings.Contains(msg, "502") ||
		strings.Contains(msg, "503") || strings.Contains(msg, "504") ||
		strings.Contains(msgLower, "internal server error") {
		return llm.NewProviderError(llm.ErrServerError, msg)
	}

	if strings.Contains(msgLower, "timeout") || strings.Contains(msgLower, "connection") ||
		strings.Contains(msgLower, "network") || strings.Contains(msgLower, "dial") {
		return llm.NewProviderError(llm.ErrNetwork, msg)
	}

	return llm.NewProviderError(llm.ErrInvalidReq, msg)
}

func WithTemperature(t float32) Option {
	return func(g *Gemini) {
		g.Temperature = t
	}
}

func WithMaxOutputTokens(tokens int32) Option {
	return func(g *Gemini) {
		g.MaxOutputTokens = tokens
	}
}

func WithSystemInstruction(instruction string) Option {
	return func(g *Gemini) {
		g.SystemInstruction = instruction
	}
}

func WithTools(tools ...llm.Tool) Option {
	return func(g *Gemini) {
		g.Tools = convertToolsToGenAI(tools)
	}
}

func WithClient(client GenAIClient) Option {
	return func(g *Gemini) {
		g.Client = client
	}
}

func WithBaseURL(baseURL string) Option {
	return func(g *Gemini) {
		g.BaseURL = baseURL
	}
}

func WithBackend(backend genai.Backend) Option {
	return func(g *Gemini) {
		g.Backend = backend
	}
}

func New(ctx context.Context, apiKey string, options ...Option) (*Gemini, error) {
	g := &Gemini{
		apiKey: apiKey,
	}

	for _, out := range options {
		out(g)
	}

	if g.Client == nil {
		genaiConfig := &genai.ClientConfig{
			HTTPOptions: genai.HTTPOptions{
				BaseURL: g.BaseURL,
			},
			Backend: g.Backend,
		}

		if g.Backend != genai.BackendVertexAI {
			genaiConfig.APIKey = apiKey
		}

		gclient, err := genai.NewClient(ctx, genaiConfig)
		if err != nil {
			return nil, err
		}
		g.Client = gclient.Models
	}

	return g, nil
}

func (g *Gemini) buildConfig() *genai.GenerateContentConfig {
	config := &genai.GenerateContentConfig{
		Temperature:     &g.Temperature,
		MaxOutputTokens: g.MaxOutputTokens,
		Tools:           g.Tools,
	}

	if g.SystemInstruction != "" {
		config.SystemInstruction = &genai.Content{
			Parts: []*genai.Part{{Text: g.SystemInstruction}},
			Role:  genai.RoleUser,
		}
	}

	return config
}

func (g *Gemini) Chat(model string, messages []llm.Message) (*llm.Response, error) {
	ctx := context.Background()

	contents, err := convertMessagesToGenAiFormat(messages)
	if err != nil {
		return nil, fmt.Errorf("failed to convert messages: %w", err)
	}

	r, err := g.Client.GenerateContent(ctx, model, contents, g.buildConfig())
	if err != nil {
		return nil, classifyError(err)
	}

	response := &llm.Response{}

	for _, v := range r.Candidates[0].Content.Parts {
		if v.FunctionCall != nil {
			var raw json.RawMessage
			var args map[string]any

			if v.FunctionCall.Args != nil {
				argsBytes, err := json.Marshal(v.FunctionCall.Args)
				if err == nil && len(argsBytes) > 0 {
					raw = json.RawMessage(argsBytes)
					_ = json.Unmarshal(raw, &args)
				}
			}

			response.ToolCalls = append(response.ToolCalls, llm.ToolCall{
				Name:             v.FunctionCall.Name,
				Arguments:        args,
				RawArguments:     raw,
				ThoughtSignature: v.ThoughtSignature,
			})
		} else {
			response.Content += v.Text
		}
	}

	return response, nil
}

func (g *Gemini) Stream(model string, messages []llm.Message) iter.Seq2[*llm.Response, error] {
	ctx := context.Background()

	contents, err := convertMessagesToGenAiFormat(messages)
	if err != nil {
		return func(yield func(*llm.Response, error) bool) {
			yield(nil, fmt.Errorf("failed to convert messages: %w", err))
		}
	}

	respStream := g.Client.GenerateContentStream(ctx, model, contents, g.buildConfig())

	return func(yield func(*llm.Response, error) bool) {
		for resp, err := range respStream {
			if err != nil {
				yield(nil, classifyError(err))
				return
			}

			response := &llm.Response{}

			if len(resp.Candidates) > 0 && resp.Candidates[0].Content != nil {
				for _, part := range resp.Candidates[0].Content.Parts {
					if part.FunctionCall != nil {
						var raw json.RawMessage
						var args map[string]any

						if part.FunctionCall.Args != nil {
							argsBytes, err := json.Marshal(part.FunctionCall.Args)
							if err == nil && len(argsBytes) > 0 {
								raw = json.RawMessage(argsBytes)
								_ = json.Unmarshal(raw, &args)
							}
						}

						response.ToolCalls = append(response.ToolCalls, llm.ToolCall{
							Name:             part.FunctionCall.Name,
							Arguments:        args,
							RawArguments:     raw,
							ThoughtSignature: part.ThoughtSignature,
						})
					} else {
						response.Content += part.Text
					}
				}
			}

			if !yield(response, nil) {
				return
			}
		}
	}
}

func (g *Gemini) SetTools(tools []llm.Tool) {
	g.Tools = convertToolsToGenAI(tools)
}

func convertMessagesToGenAiFormat(messages []llm.Message) ([]*genai.Content, error) {
	messagesChanged := make([]*genai.Content, 0, len(messages))
	for _, msg := range messages {
		parts := make([]*genai.Part, 0)

		for _, img := range msg.Images {
			parts = append(parts, &genai.Part{
				InlineData: &genai.Blob{
					Data:     img.Data,
					MIMEType: img.MIMEType,
				},
			})
		}

		if msg.Content != "" {
			parts = append(parts, &genai.Part{Text: msg.Content})
		}

		var role string
		switch msg.Role {
		case llm.RoleUser:
			role = genai.RoleUser
		case llm.RoleAssistant:
			role = genai.RoleModel
			if msg.Content != "" {
				var toolMsg llm.ToolMessage
				if err := json.Unmarshal([]byte(msg.Content), &toolMsg); err == nil && toolMsg.Type == "tool_invocation" {
					var argsData map[string]any
					if err := json.Unmarshal(toolMsg.Data, &argsData); err != nil {
						argsData = map[string]any{}
					}
					parts = []*genai.Part{{
						FunctionCall: &genai.FunctionCall{
							Name: toolMsg.Name,
							Args: argsData,
						},
						ThoughtSignature: toolMsg.ThoughtSignature,
					}}
					messagesChanged = append(messagesChanged, &genai.Content{
						Role:  role,
						Parts: parts,
					})
					continue
				}
			}
		case llm.RoleTool:
			role = genai.RoleUser
			var toolMsg llm.ToolMessage
			if err := json.Unmarshal([]byte(msg.Content), &toolMsg); err != nil {
				return nil, fmt.Errorf("failed to parse tool message: %w", err)
			}

			if toolMsg.Type == "tool_result" {
				var resultData map[string]any
				if err := json.Unmarshal(toolMsg.Data, &resultData); err != nil {
					resultData = map[string]any{"raw": string(toolMsg.Data)}
				}

				parts = []*genai.Part{{
					FunctionResponse: &genai.FunctionResponse{
						Name:     toolMsg.Name,
						Response: resultData,
					},
				}}
			}
		default:
			return nil, fmt.Errorf("unsupported role: %s", msg.Role)
		}

		if len(parts) > 0 {
			messagesChanged = append(messagesChanged, &genai.Content{
				Role:  role,
				Parts: parts,
			})
		}
	}

	return messagesChanged, nil
}

func convertToolsToGenAI(tools []llm.Tool) []*genai.Tool {
	if len(tools) == 0 {
		return nil
	}

	var genaiTools []*genai.FunctionDeclaration

	for _, t := range tools {
		genaiTools = append(genaiTools, &genai.FunctionDeclaration{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  convertSchemaToGenAI(t.Parameters()),
		})
	}

	return []*genai.Tool{{
		FunctionDeclarations: genaiTools,
	}}
}

func convertSchemaToGenAI(s *llm.Schema) *genai.Schema {
	if s == nil {
		return nil
	}

	var gType genai.Type
	switch s.Type {
	case llm.TypeString:
		gType = genai.TypeString
	case llm.TypeNumber:
		gType = genai.TypeNumber
	case llm.TypeInteger:
		gType = genai.TypeInteger
	case llm.TypeBoolean:
		gType = genai.TypeBoolean
	case llm.TypeArray:
		gType = genai.TypeArray
	case llm.TypeObject:
		gType = genai.TypeObject
	default:
		gType = genai.TypeString
	}

	out := &genai.Schema{
		Type:        gType,
		Description: s.Description,
		Required:    s.Required,
		Enum:        s.Enum,
	}

	if s.Properties != nil {
		out.Properties = make(map[string]*genai.Schema)
		for k, v := range s.Properties {
			out.Properties[k] = convertSchemaToGenAI(v)
		}
	}

	if s.Items != nil {
		out.Items = convertSchemaToGenAI(s.Items)
	}

	return out
}
