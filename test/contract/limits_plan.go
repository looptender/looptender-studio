package contract

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
)

//go:embed limits-plan.schema.json
var limitsPlanSchemaJSON []byte

func LoadLimitsPlan() (*Schema, error) {
	var root map[string]any
	if err := json.Unmarshal(limitsPlanSchemaJSON, &root); err != nil {
		return nil, fmt.Errorf("limits plan schema: %w", err)
	}
	defs, ok := root["$defs"].(map[string]any)
	if !ok {
		return nil, errors.New("limits plan schema: no $defs")
	}
	delete(root, "$defs")
	delete(root, "$schema")
	delete(root, "$id")
	defs["limitsPlan"] = root
	return &Schema{defs: defs}, nil
}
