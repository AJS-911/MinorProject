package inference

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

func RegisterModel(ctx context.Context, db *pgxpool.Pool, predictor *Predictor) error {
	metadata, loaded := predictor.LoadedModel()
	if !loaded {
		_, err := db.Exec(ctx, "UPDATE model_versions SET is_active = false")
		return err
	}

	_, err := db.Exec(ctx, `
		INSERT INTO model_versions (version, algorithm, feature_names, metrics, trained_at, training_rows)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (version) DO UPDATE SET
			algorithm = EXCLUDED.algorithm,
			feature_names = EXCLUDED.feature_names,
			metrics = EXCLUDED.metrics,
			trained_at = EXCLUDED.trained_at,
			training_rows = EXCLUDED.training_rows`,
		metadata.Version, metadata.Algorithm, metadata.FeatureNames, metricsOf(metadata), metadata.TrainedAt, metadata.TrainingRows)
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, "UPDATE model_versions SET is_active = (version = $1) WHERE site_id IS NULL", metadata.Version)
	return err
}

func SaveSiteModel(ctx context.Context, db *pgxpool.Pool, metadata Metadata, details []byte, onnxData []byte) error {
	_, err := db.Exec(ctx, `
		INSERT INTO model_versions (version, algorithm, feature_names, metrics, trained_at, training_rows, site_id, onnx, details)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		metadata.Version, metadata.Algorithm, metadata.FeatureNames, metricsOf(metadata), metadata.TrainedAt,
		metadata.TrainingRows, metadata.SiteID, onnxData, details)
	return err
}

func metricsOf(metadata Metadata) map[string]json.RawMessage {
	return map[string]json.RawMessage{
		"test":               metadata.Metrics,
		"candidates":         metadata.Candidates,
		"feature_importance": metadata.FeatureImportance,
	}
}
