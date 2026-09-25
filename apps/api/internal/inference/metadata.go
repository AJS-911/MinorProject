package inference

import (
	"encoding/json"
	"errors"
	"os"
	"time"
)

type Metadata struct {
	Version           string          `json:"version"`
	Algorithm         string          `json:"algorithm"`
	FeatureNames      []string        `json:"feature_names"`
	InputName         string          `json:"input_name"`
	OutputName        string          `json:"output_name"`
	TrainedAt         time.Time       `json:"trained_at"`
	TrainingRows      int             `json:"training_rows"`
	Metrics           json.RawMessage `json:"metrics"`
	Candidates        json.RawMessage `json:"candidates"`
	FeatureImportance json.RawMessage `json:"feature_importance"`
}

func LoadMetadata(path string) (Metadata, error) {
	var metadata Metadata

	data, err := os.ReadFile(path)
	if err != nil {
		return metadata, err
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		return metadata, err
	}

	if metadata.Version == "" || len(metadata.FeatureNames) == 0 || metadata.InputName == "" || metadata.OutputName == "" {
		return metadata, errors.New("model metadata is missing version, feature names or input/output names")
	}
	return metadata, nil
}
