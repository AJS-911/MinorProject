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

	metrics := map[string]json.RawMessage{
		"test":               metadata.Metrics,
		"candidates":         metadata.Candidates,
		"feature_importance": metadata.FeatureImportance,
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
		metadata.Version, metadata.Algorithm, metadata.FeatureNames, metrics, metadata.TrainedAt, metadata.TrainingRows)
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, "UPDATE model_versions SET is_active = (version = $1)", metadata.Version)
	return err
}
