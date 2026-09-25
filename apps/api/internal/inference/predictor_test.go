package inference

import (
	"os"
	"testing"
	"time"

	"mira-stream/api/internal/features"
	"mira-stream/api/internal/sessions"
)

const (
	testModelPath    = "../../../../ml/models/mira_risk_model.onnx"
	testMetadataPath = "../../../../ml/models/model_metadata.json"
)

func sampleFeatures() map[string]float64 {
	return features.Extract(sessions.NewState("sess_1", "anon_1"))
}

func TestPredictorWithoutModelUsesFallback(t *testing.T) {
	predictor := NewPredictor("", testModelPath, testMetadataPath, 50*time.Millisecond)

	prediction := predictor.Predict(sampleFeatures())

	if !prediction.UsedFallback || prediction.ModelVersion != FallbackVersion {
		t.Fatalf("expected the fallback model, got %+v", prediction)
	}
	if predictor.Status() != "fallback" {
		t.Fatalf("status should be fallback, got %s", predictor.Status())
	}
}

func TestPredictorWithMissingMetadataUsesFallback(t *testing.T) {
	predictor := NewPredictor("/does/not/exist.so", testModelPath, "missing.json", 50*time.Millisecond)

	if _, loaded := predictor.LoadedModel(); loaded {
		t.Fatal("no model should be loaded without metadata")
	}
}

func BenchmarkPredict(b *testing.B) {
	predictor := NewPredictor(os.Getenv("ONNXRUNTIME_LIB_PATH"), testModelPath, testMetadataPath, time.Second)
	defer predictor.Close()
	values := sampleFeatures()

	b.Run(predictor.Status(), func(b *testing.B) {
		for b.Loop() {
			predictor.Predict(values)
		}
	})
}

func TestPredictorWithRealModel(t *testing.T) {
	libraryPath := os.Getenv("ONNXRUNTIME_LIB_PATH")
	if libraryPath == "" {
		t.Skip("ONNXRUNTIME_LIB_PATH is not set, skipping the real onnx model test")
	}

	predictor := NewPredictor(libraryPath, testModelPath, testMetadataPath, time.Second)
	defer predictor.Close()

	metadata, loaded := predictor.LoadedModel()
	if !loaded {
		t.Fatal("expected the onnx model to load")
	}

	prediction := predictor.Predict(sampleFeatures())
	if prediction.UsedFallback || prediction.ModelVersion != metadata.Version {
		t.Fatalf("expected an onnx prediction, got %+v", prediction)
	}
	if prediction.Score < 0 || prediction.Score > 1 {
		t.Fatalf("risk score %v is outside [0, 1]", prediction.Score)
	}
}
