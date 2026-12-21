package contract

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed schema.json
var schemaJSON []byte

type Schema struct {
	defs map[string]any
}

var ignoredKeywords = map[string]bool{
	"description": true,
	"examples":    true,
	"title":       true,
	"$comment":    true,
}

func Load() (*Schema, error) {
	var root map[string]any
	if err := json.Unmarshal(schemaJSON, &root); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	defs, ok := root["$defs"].(map[string]any)
	if !ok {
		return nil, errors.New("schema: no $defs")
	}
	return &Schema{defs: defs}, nil
}

func Document() []byte {
	return bytes.Clone(schemaJSON)
}

func (s *Schema) Definitions() []string {
	names := make([]string, 0, len(s.defs))
	for name := range s.defs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *Schema) Validate(def string, doc []byte) error {
	node, ok := s.defs[def].(map[string]any)
	if !ok {
		return fmt.Errorf("schema has no definition %q", def)
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return fmt.Errorf("document: %w", err)
	}
	var problems []string
	s.check(node, value, def, &problems)
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

func (s *Schema) check(node map[string]any, value any, path string, problems *[]string) {
	fail := func(format string, args ...any) {
		*problems = append(*problems, path+": "+fmt.Sprintf(format, args...))
	}
	keys := make([]string, 0, len(node))
	for k := range node {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, keyword := range keys {
		arg := node[keyword]
		switch keyword {
		case "$ref":
			ref, _ := arg.(string)
			name, found := strings.CutPrefix(ref, "#/$defs/")
			target, ok := s.defs[name].(map[string]any)
			if !found || !ok {
				fail("unresolvable $ref %q", ref)
				continue
			}
			s.check(target, value, path, problems)
		case "type":
			if !hasType(value, arg.(string)) {
				fail("want %s, got %s", arg, describe(value))
			}
		case "required":
			obj, ok := value.(map[string]any)
			if !ok {
				continue
			}
			for _, r := range arg.([]any) {
				if _, present := obj[r.(string)]; !present {
					fail("missing required %q", r)
				}
			}
		case "properties":
			obj, ok := value.(map[string]any)
			if !ok {
				continue
			}
			props := arg.(map[string]any)
			for name, sub := range props {
				if v, present := obj[name]; present {
					s.check(sub.(map[string]any), v, path+"."+name, problems)
				}
			}
		case "additionalProperties":
			allowed, isBool := arg.(bool)
			if !isBool {
				fail("unsupported additionalProperties schema")
				continue
			}
			obj, ok := value.(map[string]any)
			if allowed || !ok {
				continue
			}
			props, _ := node["properties"].(map[string]any)
			for name := range obj {
				if _, known := props[name]; !known {
					fail("unexpected property %q", name)
				}
			}
		case "items":
			arr, ok := value.([]any)
			if !ok {
				continue
			}
			for i, v := range arr {
				s.check(arg.(map[string]any), v, fmt.Sprintf("%s[%d]", path, i), problems)
			}
		case "maxProperties":
			if obj, ok := value.(map[string]any); ok && float64(len(obj)) > arg.(float64) {
				fail("%d properties, more than %v", len(obj), arg)
			}
		case "minItems":
			if arr, ok := value.([]any); ok && float64(len(arr)) < arg.(float64) {
				fail("%d items, fewer than %v", len(arr), arg)
			}
		case "maxItems":
			if arr, ok := value.([]any); ok && float64(len(arr)) > arg.(float64) {
				fail("%d items, more than %v", len(arr), arg)
			}
		case "enum":
			if !inEnum(value, arg.([]any)) {
				fail("%s is not one of %v", describe(value), arg)
			}
		case "const":
			if !equal(value, arg) {
				fail("want %v, got %s", arg, describe(value))
			}
		case "format":
			str, ok := value.(string)
			if !ok {
				continue
			}
			switch arg {
			case "date-time":
				if _, err := time.Parse(time.RFC3339Nano, str); err != nil {
					fail("%q is not a date-time", str)
				}
			case "grouped-token-count":
				if _, err := strconv.ParseUint(strings.ReplaceAll(str, ",", ""), 10, 63); err != nil {
					fail("%q is outside the token count range", str)
				}
			default:
				fail("unsupported format %q", arg)
			}
		case "pattern":
			str, ok := value.(string)
			if !ok {
				continue
			}
			re, err := regexp.Compile(arg.(string))
			if err != nil {
				fail("bad pattern %q: %v", arg, err)
			} else if !re.MatchString(str) {
				fail("%q does not match %s", str, arg)
			}
		case "minimum":
			n, ok := value.(json.Number)
			if !ok {
				continue
			}
			got, _ := n.Float64()
			if got < arg.(float64) {
				fail("%v is below the minimum %v", n, arg)
			}
		case "maximum":
			n, ok := value.(json.Number)
			if !ok {
				continue
			}
			got, _ := n.Float64()
			if got > arg.(float64) {
				fail("%v is above the maximum %v", n, arg)
			}
		case "multipleOf":
			n, ok := value.(json.Number)
			if !ok {
				continue
			}
			got, _ := n.Float64()
			step := arg.(float64)
			if step > 0 && math.Abs(math.Mod(got, step)) > 1e-9 {
				fail("%v is not a multiple of %v", n, arg)
			}
		default:
			if !ignoredKeywords[keyword] {
				fail("schema keyword %q is not supported by this checker", keyword)
			}
		}
	}
}

func hasType(value any, want string) bool {
	switch want {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number":
		_, ok := value.(json.Number)
		return ok
	case "integer":
		n, ok := value.(json.Number)
		if !ok {
			return false
		}
		_, err := n.Int64()
		return err == nil
	case "null":
		return value == nil
	}
	return false
}

func inEnum(value any, options []any) bool {
	for _, o := range options {
		if equal(value, o) {
			return true
		}
	}
	return false
}

func equal(value, want any) bool {
	if n, ok := value.(json.Number); ok {
		f, err := n.Float64()
		w, isNum := want.(float64)
		return err == nil && isNum && f == w
	}
	return value == want
}

func describe(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return fmt.Sprintf("string %q", v)
	case json.Number:
		return "number " + v.String()
	case bool:
		return fmt.Sprintf("boolean %v", v)
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return fmt.Sprintf("%T", value)
}
