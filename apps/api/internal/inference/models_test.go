package inference

import (
	"math"
	"os"
	"testing"
	"time"
)

func TestCalibrationApply(t *testing.T) {
	var none *Calibration
	if none.apply(0.3) != 0.3 {
		t.Fatal("no calibration must keep the score")
	}
	identity := &Calibration{A: 1, B: 0}
	if math.Abs(identity.apply(0.3)-0.3) > 1e-9 {
		t.Fatal("a=1, b=0 is the identity")
	}
	shifted := &Calibration{A: 1, B: math.Log(3)}
	if math.Abs(shifted.apply(0.5)-0.75) > 1e-9 {
		t.Fatalf("logit 0 plus log 3 should give 0.75, got %v", shifted.apply(0.5))
	}
}

func TestParseMetadataChecksThresholds(t *testing.T) {
	valid := `{"version":"demo-v1","feature_names":["cart_value"],"input_name":"input","output_name":"probabilities",
		"thresholds":{"low":0.5,"medium":0.6,"high":0.8}}`
	if _, err := ParseMetadata([]byte(valid)); err != nil {
		t.Fatalf("valid metadata rejected: %v", err)
	}
	unordered := `{"version":"demo-v1","feature_names":["cart_value"],"input_name":"input","output_name":"probabilities",
		"thresholds":{"low":0.9,"medium":0.6,"high":0.8}}`
	if _, err := ParseMetadata([]byte(unordered)); err == nil {
		t.Fatal("unordered thresholds must be rejected")
	}
	if _, err := ParseMetadata([]byte(`{"version":"demo-v1"}`)); err == nil {
		t.Fatal("metadata without features must be rejected")
	}
}

func TestSiteModelsLoadFromBytesAndFallBackToBase(t *testing.T) {
	libraryPath := os.Getenv("ONNXRUNTIME_LIB_PATH")
	if libraryPath == "" {
		t.Skip("ONNXRUNTIME_LIB_PATH is not set, skipping the site model test")
	}
	base := NewPredictor(libraryPath, testModelPath, testMetadataPath, time.Second)
	models := NewModels(base, libraryPath, time.Second)
	defer models.Close()

	onnxData, err := os.ReadFile(testModelPath)
	if err != nil {
		t.Fatal(err)
	}
	metadata, _ := base.LoadedModel()
	metadata.Version = "demo-test-model"
	metadata.SiteID = "demo"
	metadata.Calibration = &Calibration{A: 1, B: math.Log(3)}
	metadata.Thresholds = &Thresholds{Low: 0.5, Medium: 0.6, High: 0.7}

	if _, err := models.Check(metadata, []byte("not a model")); err == nil {
		t.Fatal("a broken model file must be rejected")
	}
	if err := models.Add(metadata, onnxData); err != nil {
		t.Fatalf("the model should load from bytes: %v", err)
	}

	if site, ok := models.SiteOf("demo-test-model"); !ok || site != "demo" {
		t.Fatalf("SiteOf: got %q %v", site, ok)
	}
	if models.For("unknown") != base || models.For("") != base {
		t.Fatal("unknown versions must use the base model")
	}

	values := sampleFeatures()
	raw := base.Predict(values).Score
	calibrated := models.For("demo-test-model").Predict(values)
	if calibrated.ModelVersion != "demo-test-model" || calibrated.UsedFallback {
		t.Fatalf("expected the site model, got %+v", calibrated)
	}
	if math.Abs(calibrated.Score-metadata.Calibration.apply(raw)) > 1e-6 || calibrated.Score <= raw {
		t.Fatalf("calibration should raise %v, got %v", raw, calibrated.Score)
	}
	if thresholds := models.For("demo-test-model").Thresholds(); thresholds == nil || thresholds.High != 0.7 {
		t.Fatalf("the site model should carry its thresholds, got %+v", thresholds)
	}
}
