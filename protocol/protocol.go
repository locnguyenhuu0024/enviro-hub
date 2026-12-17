package protocol

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	KindTelemetry = "telemetry"
	KindHeartbeat = "heartbeat"
	KindStatus    = "status"
	KindMetadata  = "metadata"
)

//go:embed schemas/*.json metric_types.json
var assets embed.FS

var compiledSchemas = sync.OnceValues(compileSchemas)

func compileSchemas() (map[string]*jsonschema.Schema, error) {
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	schemas := make(map[string]*jsonschema.Schema)
	for _, kind := range []string{KindTelemetry, KindHeartbeat, KindStatus, KindMetadata} {
		path := "schemas/" + kind + ".v1.json"
		file, err := assets.Open(path)
		if err != nil {
			return nil, err
		}
		document, err := jsonschema.UnmarshalJSON(file)
		file.Close()
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		if err := compiler.AddResource(path, document); err != nil {
			return nil, err
		}
		schema, err := compiler.Compile(path)
		if err != nil {
			return nil, fmt.Errorf("compile %s: %w", path, err)
		}
		schemas[kind] = schema
	}
	return schemas, nil
}

// Validate checks a JSON payload against the embedded schema for kind.
func Validate(kind string, payload []byte) error {
	schemas, err := compiledSchemas()
	if err != nil {
		return err
	}
	schema, ok := schemas[kind]
	if !ok {
		return fmt.Errorf("unknown protocol kind %q", kind)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("decode %s payload: %w", kind, err)
	}
	return schema.Validate(document)
}

// MetricType describes an entry in the metric registry.
type MetricType struct {
	Key           string   `json:"key"`
	DisplayName   string   `json:"display_name"`
	CanonicalUnit string   `json:"canonical_unit"`
	DataType      string   `json:"data_type"`
	MinValue      *float64 `json:"min_value"`
	MaxValue      *float64 `json:"max_value"`
}

// MetricTypes returns the embedded metric registry in file order.
func MetricTypes() ([]MetricType, error) {
	data, err := assets.ReadFile("metric_types.json")
	if err != nil {
		return nil, err
	}
	var metrics []MetricType
	if err := json.Unmarshal(data, &metrics); err != nil {
		return nil, fmt.Errorf("decode metric registry: %w", err)
	}
	return metrics, nil
}
