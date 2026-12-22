package core

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// TypedToolMeta describes metadata for a strongly-typed tool registered with RegisterTyped.
type TypedToolMeta struct {
	Name        string
	Description string
	Permission  string
	Domain      string
	Pack        string
	Tier        string
	Annotations *ToolAnnotations
	Available   func() bool
	Version     string
	Deprecated  bool
}

// RegisterTyped registers a tool whose InputSchema is derived directly from Go struct tags on In.
// Supported tags:
//   - json:"fieldName,omitempty" (controls JSON key and omission; "-" skips field)
//   - desc:"human description"
//   - enum:"a,b,c"
//   - min:"0" / max:"50" (numeric bounds)
//   - minLen:"1" / maxLen:"200" (string rune bounds)
//   - minItems:"1" / maxItems:"50" (slice length bounds)
//   - required:"true"
func RegisterTyped[In any](
	reg *Registry,
	meta TypedToolMeta,
	handler func(ctx context.Context, call Call, args In) (Result, error),
) error {
	if handler == nil {
		return fmt.Errorf("tool %q is missing a typed handler", meta.Name)
	}
	schema, err := schemaFromType(reflect.TypeOf((*In)(nil)).Elem())
	if err != nil {
		return fmt.Errorf("tool %q schema: %w", meta.Name, err)
	}
	if schema.Type == "" {
		schema.Type = "object"
	}
	falseVal := false
	schema.AdditionalProperties = &falseVal

	def := ToolDefinition{
		Name:         meta.Name,
		Description:  meta.Description,
		ParamsSchema: schema,
		Permission:   meta.Permission,
		Domain:       meta.Domain,
		Pack:         meta.Pack,
		Tier:         meta.Tier,
		Annotations:  meta.Annotations,
		Available:    meta.Available,
		Version:      meta.Version,
		Deprecated:   meta.Deprecated,
		Handler: func(ctx context.Context, call Call) (Result, error) {
			var args In
			raw := call.Args
			if len(strings.TrimSpace(string(raw))) == 0 || string(raw) == "null" {
				raw = json.RawMessage(`{}`)
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return Result{
					OK: false,
					Error: &ToolError{
						Code:    ErrCodeInvalidArgs,
						Message: err.Error(),
						Hint:    "Check argument types and names against the tool inputSchema.",
					},
				}, nil
			}
			return handler(ctx, call, args)
		},
	}
	return reg.Register(def)
}

// SchemaFromStruct builds a strict JSON Schema subset from a Go struct type.
func SchemaFromStruct[T any]() (Schema, error) {
	return schemaFromType(reflect.TypeOf((*T)(nil)).Elem())
}

func schemaFromType(t reflect.Type) (Schema, error) {
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		props := map[string]Schema{}
		var required []string
		collectStructFields(t, props, &required)
		falseVal := false
		return Schema{
			Type:                 "object",
			Properties:           props,
			Required:             required,
			AdditionalProperties: &falseVal,
		}, nil
	case reflect.String:
		return Schema{Type: "string"}, nil
	case reflect.Bool:
		return Schema{Type: "boolean"}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return Schema{Type: "integer"}, nil
	case reflect.Float32, reflect.Float64:
		return Schema{Type: "number"}, nil
	case reflect.Slice, reflect.Array:
		itemSchema, err := schemaFromType(t.Elem())
		if err != nil {
			return Schema{}, err
		}
		return Schema{Type: "array", Items: &itemSchema}, nil
	default:
		return Schema{}, fmt.Errorf("unsupported schema kind %s", t.Kind())
	}
}

func collectStructFields(t reflect.Type, props map[string]Schema, required *[]string) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		jsonTag := f.Tag.Get("json")
		if jsonTag == "-" {
			continue
		}
		// Flatten anonymous embedded structs unless they carry an explicit json name.
		if f.Anonymous && (jsonTag == "" || strings.HasPrefix(jsonTag, ",")) {
			ft := f.Type
			for ft.Kind() == reflect.Ptr {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				collectStructFields(ft, props, required)
				continue
			}
		}
		name := f.Name
		if jsonTag != "" {
			parts := strings.Split(jsonTag, ",")
			if parts[0] != "" {
				name = parts[0]
			}
		}
		s, err := schemaFromType(f.Type)
		if err != nil {
			continue
		}
		if desc := strings.TrimSpace(f.Tag.Get("desc")); desc != "" {
			s.Description = desc
		}
		if enumTag := strings.TrimSpace(f.Tag.Get("enum")); enumTag != "" {
			vals := strings.Split(enumTag, ",")
			cleaned := make([]string, 0, len(vals))
			for _, v := range vals {
				v = strings.TrimSpace(v)
				if v != "" {
					cleaned = append(cleaned, v)
				}
			}
			s.Enum = cleaned
		}
		if minTag := strings.TrimSpace(f.Tag.Get("min")); minTag != "" {
			if v, err := strconv.ParseFloat(minTag, 64); err == nil {
				s.Minimum = &v
			}
		}
		if maxTag := strings.TrimSpace(f.Tag.Get("max")); maxTag != "" {
			if v, err := strconv.ParseFloat(maxTag, 64); err == nil {
				s.Maximum = &v
			}
		}
		if minLen := strings.TrimSpace(f.Tag.Get("minLen")); minLen != "" {
			if v, err := strconv.Atoi(minLen); err == nil {
				s.MinLength = v
			}
		}
		if maxLen := strings.TrimSpace(f.Tag.Get("maxLen")); maxLen != "" {
			if v, err := strconv.Atoi(maxLen); err == nil {
				s.MaxLength = v
			}
		}
		if minItems := strings.TrimSpace(f.Tag.Get("minItems")); minItems != "" {
			if v, err := strconv.Atoi(minItems); err == nil {
				s.MinItems = v
			}
		}
		if maxItems := strings.TrimSpace(f.Tag.Get("maxItems")); maxItems != "" {
			if v, err := strconv.Atoi(maxItems); err == nil {
				s.MaxItems = v
			}
		}
		props[name] = s
		if strings.EqualFold(strings.TrimSpace(f.Tag.Get("required")), "true") {
			*required = append(*required, name)
		}
	}
}

// ReadAnnotations returns standard MCP annotations for pure read tools.
func ReadAnnotations() *ToolAnnotations {
	return &ToolAnnotations{ReadOnly: true, Destructive: false, Idempotent: true, OpenWorld: false}
}

// WriteAnnotations returns standard MCP annotations for reversible snapshot writes.
func WriteAnnotations() *ToolAnnotations {
	return &ToolAnnotations{ReadOnly: false, Destructive: false, Idempotent: false, OpenWorld: false}
}

// ActionAnnotations returns standard MCP annotations for Tier-2 actions.
func ActionAnnotations(openWorld, idempotent bool) *ToolAnnotations {
	return &ToolAnnotations{ReadOnly: false, Destructive: false, Idempotent: idempotent, OpenWorld: openWorld}
}
