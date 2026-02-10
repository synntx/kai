package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
)

type structTool struct {
	name        string
	description string
	schema      *Schema
	fn          reflect.Value
}

func (t *structTool) Name() string        { return t.name }
func (t *structTool) Description() string { return t.description }
func (t *structTool) Parameters() *Schema { return t.schema }

func (t *structTool) Execute(ctx context.Context, args map[string]any) (any, error) {
	argType := t.fn.Type().In(1)
	isPtr := argType.Kind() == reflect.Ptr
	if isPtr {
		argType = argType.Elem()
	}

	newArg := reflect.New(argType)

	// Use JSON for easy conversion from map to struct
	data, err := json.Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal args: %w", err)
	}

	if err := json.Unmarshal(data, newArg.Interface()); err != nil {
		return nil, ErrInvalidArgsf("failed to unmarshal args into struct: %v", err)
	}

	var valToPass reflect.Value
	if isPtr {
		valToPass = newArg
	} else {
		valToPass = newArg.Elem()
	}

	results := t.fn.Call([]reflect.Value{
		reflect.ValueOf(ctx),
		valToPass,
	})

	errResult := results[1].Interface()
	if errResult != nil {
		return nil, errResult.(error)
	}

	return results[0].Interface(), nil
}

// NewTool creates a new Tool from a function.
// The function must have the signature: func(context.Context, T) (R, error)
// where T is a struct or a pointer to a struct.
func NewTool(name, description string, fn any) Tool {
	v := reflect.ValueOf(fn)
	t := v.Type()

	if t.Kind() != reflect.Func {
		panic("fn must be a function")
	}

	if t.NumIn() != 2 {
		panic("fn must have 2 input arguments: (context.Context, struct)")
	}

	if t.NumOut() != 2 {
		panic("fn must have 2 output arguments: (result, error)")
	}

	if !t.In(0).Implements(reflect.TypeOf((*context.Context)(nil)).Elem()) {
		panic("first argument must be context.Context")
	}

	if !t.Out(1).Implements(reflect.TypeOf((*error)(nil)).Elem()) {
		panic("second return value must be error")
	}

	argType := t.In(1)
	if argType.Kind() == reflect.Ptr {
		argType = argType.Elem()
	}
	if argType.Kind() != reflect.Struct {
		panic("second argument must be a struct or pointer to struct")
	}

	schema := SchemaFromStruct(reflect.New(argType).Interface())

	return &structTool{
		name:        name,
		description: description,
		schema:      schema,
		fn:          v,
	}
}
