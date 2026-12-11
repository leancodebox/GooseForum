package sitebundle

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/leancodebox/GooseForum/app/models/forum/fileUsage"
)

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Default     any      `json:"default,omitempty"`
	Options     []Option `json:"options,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	MaxLength   *int     `json:"maxLength,omitempty"`
	MinItems    int      `json:"minItems,omitempty"`
	MaxItems    *int     `json:"maxItems,omitempty"`
	Fields      []Field  `json:"fields,omitempty"`
}

type FieldError struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

func (e *FieldError) Error() string { return e.Path + ": " + e.Code }
func (e *FieldError) Unwrap() error { return ErrInvalid }

var fieldKey = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_]{0,63}$")
var colorValue = regexp.MustCompile("^#[a-fA-F0-9]{6}$")
var imageKey = regexp.MustCompile("^[a-zA-Z0-9_./-]+$")

const maxSettings = 64 << 10

func parseFields(data []byte) ([]Field, bool) {
	var manifest struct {
		Fields jsontext.Value `json:"fields"`
	}
	if jsonv2.Unmarshal(data, &manifest) != nil {
		return nil, false
	}
	if manifest.Fields == nil {
		return nil, true
	}
	var fields []Field
	if jsonv2.Unmarshal(manifest.Fields, &fields, jsonv2.RejectUnknownMembers(true)) != nil || fields == nil {
		return nil, false
	}
	budget := 64
	if !validFields(fields, &budget, false) {
		return nil, false
	}
	return fields, true
}
func validFields(fields []Field, budget *int, child bool) bool {
	*budget -= len(fields)
	if *budget < 0 {
		return false
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if seen[f.Key] || !fieldKey.MatchString(f.Key) || f.Key == "constructor" || f.Key == "prototype" || strings.TrimSpace(f.Label) == "" {
			return false
		}
		seen[f.Key] = true
		if f.Type != "list" && (f.Fields != nil || f.MinItems != 0 || f.MaxItems != nil) ||
			f.Type != "select" && f.Options != nil || f.Type != "number" && (f.Min != nil || f.Max != nil) ||
			f.Type != "text" && f.Type != "textarea" && f.MaxLength != nil {
			return false
		}
		switch f.Type {
		case "text", "textarea":
			if f.MaxLength != nil && *f.MaxLength < 0 {
				return false
			}
		case "switch", "color":
		case "image":
			if f.Default != nil {
				return false
			}
		case "number":
			if f.Min != nil && f.Max != nil && *f.Max < *f.Min {
				return false
			}
		case "select":
			options := map[string]bool{}
			for _, o := range f.Options {
				if o.Value == "" || strings.TrimSpace(o.Label) == "" || options[o.Value] {
					return false
				}
				options[o.Value] = true
			}
			if len(options) == 0 {
				return false
			}
		case "list":
			if child || len(f.Fields) == 0 || f.MinItems < 0 || f.MinItems > 50 || f.MaxItems != nil && (*f.MaxItems > 50 || *f.MaxItems < max(f.MinItems, 1)) || !validFields(f.Fields, budget, true) {
				return false
			}
		default:
			return false
		}
		if f.Default != nil {
			images := map[string]string{}
			if _, err := f.resolve(f.Default, f.Key, images); err != nil || len(images) > 0 {
				return false
			}
		}
	}
	return true
}

type Values = map[string]any

func resolve(fields []Field, values Values, prefix string, images map[string]string) (Values, error) {
	result := Values{}
	remaining := len(values)
	for _, f := range fields {
		path := prefix + f.Key
		val, ok := values[f.Key]
		if !ok {
			val = f.Default
		} else {
			remaining--
		}
		if val == nil {
			if f.Required {
				return nil, &FieldError{path, "required"}
			}
			continue
		}
		v, err := f.resolve(val, path, images)
		if err != nil {
			return nil, err
		}
		result[f.Key] = v
	}
	if remaining != 0 {
		return nil, &FieldError{prefix, "unknown"}
	}
	return result, nil
}
func (f Field) resolve(value any, path string, images map[string]string) (any, error) {
	s, isString := value.(string)
	switch f.Type {
	case "text", "textarea":
		if isString && (f.MaxLength == nil || utf8.RuneCountInString(s) <= *f.MaxLength) && (!f.Required || strings.TrimSpace(s) != "") {
			return s, nil
		}
	case "switch":
		if b, ok := value.(bool); ok {
			return b, nil
		}
	case "number":
		if n, ok := value.(float64); ok && (f.Min == nil || n >= *f.Min) && (f.Max == nil || n <= *f.Max) {
			return n, nil
		}
	case "select":
		for _, opt := range f.Options {
			if opt.Value == s {
				return s, nil
			}
		}
	case "color":
		if colorValue.MatchString(s) {
			return strings.ToLower(s), nil
		}
	case "image":
		if imageKey.MatchString(s) && !strings.Contains(s, "..") && !strings.HasPrefix(s, "/") {
			images[s] = path
			return "/file/img/" + s, nil
		}
	case "list":
		items, ok := value.([]any)
		if !ok || len(items) > 50 || len(items) < f.MinItems || f.Required && len(items) == 0 || f.MaxItems != nil && len(items) > *f.MaxItems {
			break
		}
		rows := make([]Values, len(items))
		for i, item := range items {
			row, ok := item.(Values)
			if !ok {
				return nil, &FieldError{path, "invalid"}
			}
			parsed, err := resolve(f.Fields, row, fmt.Sprintf("%s[%d].", path, i), images)
			if err != nil {
				return nil, err
			}
			rows[i] = parsed
		}
		return rows, nil
	}
	return nil, &FieldError{path, "invalid"}
}

func settings(fields []Field, values Values) (string, error) {
	images := map[string]string{}
	out, err := resolve(fields, values, "", images)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(out)
	if err != nil || len(data) > maxSettings {
		return "", ErrInvalid
	}
	keys := make([]string, 0, len(images))
	for k := range images {
		keys = append(keys, k)
	}
	if ok, err := fileUsage.AllAdminUploads(keys); err != nil {
		return "", err
	} else if !ok {
		return "", &FieldError{images[keys[0]], "image"}
	}
	return string(data), nil
}
