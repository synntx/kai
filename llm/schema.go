package llm

import (
	"reflect"
	"strings"
)

// SchemaFromStruct generates an llm.Schema from a Go struct using reflection.
func SchemaFromStruct(s any) *Schema {
	t := reflect.TypeOf(s)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	if t.Kind() != reflect.Struct {
		return nil
	}

	properties := make(map[string]*Schema)
	var required []string

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		jsonTag := field.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}

		name := strings.Split(jsonTag, ",")[0]
		if name == "" {
			name = field.Name
		}

		desc := field.Tag.Get("description")
		enumStr := field.Tag.Get("enum")

		var enum []string
		if enumStr != "" {
			enum = strings.Split(enumStr, ",")
		}

		schema := schemaFromType(field.Type)
		if schema != nil {
			schema.Description = desc
			schema.Enum = enum
			properties[name] = schema

			if !strings.Contains(jsonTag, "omitempty") {
				required = append(required, name)
			}
		}
	}

	return &Schema{
		Type:       TypeObject,
		Properties: properties,
		Required:   required,
	}
}

func schemaFromType(t reflect.Type) *Schema {
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}

	switch t.Kind() {
	case reflect.String:
		return &Schema{Type: TypeString}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return &Schema{Type: TypeInteger}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return &Schema{Type: TypeInteger}
	case reflect.Float32, reflect.Float64:
		return &Schema{Type: TypeNumber}
	case reflect.Bool:
		return &Schema{Type: TypeBoolean}
	case reflect.Slice, reflect.Array:
		items := schemaFromType(t.Elem())
		if items != nil {
			return &Schema{
				Type:  TypeArray,
				Items: items,
			}
		}
	case reflect.Struct:
		// Recursive call for nested structs
		return SchemaFromStruct(reflect.New(t).Interface())
	case reflect.Map:
		if t.Key().Kind() == reflect.String {
			// Maps are treated as objects with no predefined properties in basic schema
			// But for simplicity we'll just return TypeObject
			return &Schema{Type: TypeObject}
		}
	}

	return nil
}
