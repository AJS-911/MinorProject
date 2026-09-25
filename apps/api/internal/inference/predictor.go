package inference

import (
	"errors"
	"log/slog"
	"time"

	"mira-stream/api/internal/features"
	"mira-stream/api/internal/metrics"
)

var (
	errNoModel = errors.New("no model is loaded")
	errTimeout = errors.New("inference took too long")
)

type Prediction struct {
	Score        float64
	ModelVersion string
	UsedFallback bool
	LatencyMs    float64
}

type Predictor struct {
	model    *onnxModel
	metadata Metadata
	timeout  time.Duration
}

type scoreResult struct {
	score float64
	err   error
}

func NewPredictor(libraryPath, modelPath, metadataPath string, timeout time.Duration) *Predictor {
	predictor := &Predictor{timeout: timeout}

	metadata, err := LoadMetadata(metadataPath)
	if err != nil {
		slog.Warn("model metadata is unavailable, using the rule-based fallback", "error", err)
		return predictor
	}

	model, err := loadONNX(libraryPath, modelPath, metadata)
	if err != nil {
		slog.Warn("onnx model is unavailable, using the rule-based fallback", "error", err)
		return predictor
	}

	predictor.model = model
	predictor.metadata = metadata
	slog.Info("model loaded", "version", metadata.Version, "algorithm", metadata.Algorithm)
	return predictor
}

func (p *Predictor) Predict(values map[string]float64) Prediction {
	start := time.Now()
	prediction := Prediction{ModelVersion: p.metadata.Version}

	score, err := p.modelScore(values)
	if err == nil {
		prediction.Score = score
	} else {
		if !errors.Is(err, errNoModel) {
			slog.Warn("model prediction failed, using the rule-based fallback", "error", err)
		}
		prediction = Prediction{Score: fallbackScore(values), ModelVersion: FallbackVersion, UsedFallback: true}
		metrics.FallbackPredictions.Add(1)
	}

	prediction.LatencyMs = metrics.Since(start)
	metrics.Predictions.Add(1)
	metrics.InferenceLatency.Add(prediction.LatencyMs)
	return prediction
}

func (p *Predictor) modelScore(values map[string]float64) (float64, error) {
	if p.model == nil {
		return 0, errNoModel
	}

	vector, err := features.Vector(values, p.metadata.FeatureNames)
	if err != nil {
		return 0, err
	}

	results := make(chan scoreResult, 1)
	go func() {
		score, err := p.model.score(vector)
		results <- scoreResult{score: score, err: err}
	}()

	select {
	case result := <-results:
		return result.score, result.err
	case <-time.After(p.timeout):
		return 0, errTimeout
	}
}

func (p *Predictor) LoadedModel() (Metadata, bool) {
	return p.metadata, p.model != nil
}

func (p *Predictor) Status() string {
	if p.model == nil {
		return "fallback"
	}
	return "onnx:" + p.metadata.Version
}

func (p *Predictor) Close() {
	if p.model != nil {
		p.model.close()
	}
}

