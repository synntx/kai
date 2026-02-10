package llm_test

import (
	"context"
	"testing"

	"github.com/synntx/kai/llm"
)

type WeatherArgs struct {
	Location string `json:"location" description:"The city name"`
	Unit     string `json:"unit,omitempty" enum:"celsius,fahrenheit" description:"Temperature unit"`
}

func GetWeather(ctx context.Context, args *WeatherArgs) (any, error) {
	unit := args.Unit
	if unit == "" {
		unit = "celsius"
	}
	return map[string]string{
		"location":    args.Location,
		"temperature": "25",
		"unit":        unit,
	}, nil
}

func TestNewTool(t *testing.T) {
	tool := llm.NewTool("get_weather", "Get weather information", GetWeather)

	if tool.Name() != "get_weather" {
		t.Errorf("Expected name 'get_weather', got '%s'", tool.Name())
	}

	schema := tool.Parameters()
	if schema.Type != llm.TypeObject {
		t.Errorf("Expected type 'object', got '%s'", schema.Type)
	}

	if _, ok := schema.Properties["location"]; !ok {
		t.Error("Expected property 'location' to exist")
	}

	locSchema := schema.Properties["location"]
	if locSchema.Description != "The city name" {
		t.Errorf("Expected description 'The city name', got '%s'", locSchema.Description)
	}

	unitSchema := schema.Properties["unit"]
	if len(unitSchema.Enum) != 2 {
		t.Errorf("Expected 2 enum values, got %d", len(unitSchema.Enum))
	}

	// Test execution
	ctx := context.Background()
	args := map[string]any{
		"location": "London",
		"unit":     "fahrenheit",
	}

	result, err := tool.Execute(ctx, args)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	resMap := result.(map[string]string)
	if resMap["location"] != "London" {
		t.Errorf("Expected location 'London', got '%s'", resMap["location"])
	}
	if resMap["unit"] != "fahrenheit" {
		t.Errorf("Expected unit 'fahrenheit', got '%s'", resMap["unit"])
	}
}

type NestedArgs struct {
	Query string `json:"query"`
	Filter struct {
		Category string `json:"category"`
	} `json:"filter"`
}

func Search(ctx context.Context, args NestedArgs) (any, error) {
	return "ok", nil
}

func TestNestedSchema(t *testing.T) {
	tool := llm.NewTool("search", "Search something", Search)
	schema := tool.Parameters()

	filter, ok := schema.Properties["filter"]
	if !ok {
		t.Fatal("Expected 'filter' property")
	}

	if filter.Type != llm.TypeObject {
		t.Errorf("Expected 'filter' to be object, got %s", filter.Type)
	}

	if _, ok := filter.Properties["category"]; !ok {
		t.Error("Expected 'category' in filter properties")
	}
}
