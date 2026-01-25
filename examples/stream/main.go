package main

import (
	"context"
	"fmt"
	"os"

	"github.com/synntx/kai/agent"
	"github.com/synntx/kai/llm"
	"github.com/synntx/kai/providers/gemini"
)

type WeatherTool struct{}

func (w *WeatherTool) Name() string {
	return "get_weather"
}

func (w *WeatherTool) Description() string {
	return "Get the current weather in a given location"
}

func (w *WeatherTool) Parameters() *llm.Schema {
	return &llm.Schema{
		Type: llm.TypeObject,
		Properties: map[string]*llm.Schema{
			"location": {Type: llm.TypeString},
		},
		Required: []string{"location"},
	}
}

func (w *WeatherTool) Execute(ctx context.Context, args map[string]any) (any, error) {
	location, ok := args["location"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid location argument")
	}

	fmt.Printf("   --> [System] WeatherTool executing for: %s\n", location)

	return map[string]string{
		"temperature": "25°C",
		"condition":   "Sunny",
		"location":    location,
	}, nil
}

func main() {
	ctx := context.Background()
	apiKey := os.Getenv("GEMINI_API_KEY")

	if apiKey == "" {
		fmt.Println("Error: GEMINI_API_KEY environment variable not set")
		os.Exit(1)
	}

	weatherTool := &WeatherTool{}

	client, err := gemini.New(ctx, apiKey,
		gemini.WithSystemInstruction("You are a helpful assistant."),
	)
	if err != nil {
		panic(err)
	}

	myAgent := agent.NewAgent(client,
		agent.WithTools(weatherTool),
	)

	fmt.Println("User: What is the weather in Jaipur?")
	fmt.Print("AI: ")

	for resp, err := range myAgent.Stream(ctx, "What is the weather in Jaipur?") {
		if err != nil {
			panic(err)
		}
		if resp != nil {
			fmt.Print(resp.Content)
		}
	}
	fmt.Println()
}
