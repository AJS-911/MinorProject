package inference

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"time"
)

type Calibration struct {
	A float64 `json:"a"`
	B float64 `json:"b"`
}

type Thresholds struct {
	Low    float64 `json:"low"`
	Medium float64 `json:"medium"`
	High   float64 `json:"high"`
}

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
	SiteID            string          `json:"site_id,omitempty"`
	BaseVersion       string          `json:"base_version,omitempty"`
	Calibration       *Calibration    `json:"calibration,omitempty"`
	Thresholds        *Thresholds     `json:"thresholds,omitempty"`
}

func LoadMetadata(path string) (Metadata, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Metadata{}, err
	}
	return ParseMetadata(data)
}

func ParseMetadata(data []byte) (Metadata, error) {
	var metadata Metadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return metadata, err
	}
	if metadata.Version == "" || len(metadata.FeatureNames) == 0 || metadata.InputName == "" || metadata.OutputName == "" {
		return metadata, errors.New("model metadata is missing version, feature names or input/output names")
	}
	if t := metadata.Thresholds; t != nil && !(0 < t.Low && t.Low <= t.Medium && t.Medium <= t.High && t.High < 1) {
		return metadata, errors.New("model thresholds must be ordered: 0 < low <= medium <= high < 1")
	}
	return metadata, nil
}

func (c *Calibration) apply(score float64) float64 {
	if c == nil {
		return score
	}
	clamped := math.Min(math.Max(score, 1e-6), 1-1e-6)
	return 1 / (1 + math.Exp(-(c.A*math.Log(clamped/(1-clamped)) + c.B)))
}
