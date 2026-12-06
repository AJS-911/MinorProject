package inference

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Models struct {
	base        *Predictor
	libraryPath string
	timeout     time.Duration
	mu          sync.RWMutex
	stored      map[string]*Predictor
}

func NewModels(base *Predictor, libraryPath string, timeout time.Duration) *Models {
	return &Models{base: base, libraryPath: libraryPath, timeout: timeout, stored: map[string]*Predictor{}}
}

func (m *Models) LoadStored(ctx context.Context, db *pgxpool.Pool) error {
	rows, err := db.Query(ctx, "SELECT details::text, onnx FROM model_versions WHERE site_id IS NOT NULL AND onnx IS NOT NULL")
	if err != nil {
		return err
	}
	var details string
	var onnxData []byte
	_, err = pgx.ForEachRow(rows, []any{&details, &onnxData}, func() error {
		metadata, err := ParseMetadata([]byte(details))
		if err == nil {
			err = m.Add(metadata, onnxData)
		}
		if err != nil {
			slog.Warn("could not load a stored site model", "error", err)
		}
		return nil
	})
	return err
}

func (m *Models) Check(metadata Metadata, onnxData []byte) (*Predictor, error) {
	return NewPredictorFromBytes(m.libraryPath, onnxData, metadata, m.timeout)
}

func (m *Models) Add(metadata Metadata, onnxData []byte) error {
	predictor, err := m.Check(metadata, onnxData)
	if err != nil {
		return err
	}
	m.Put(predictor)
	return nil
}

func (m *Models) Put(predictor *Predictor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stored[predictor.metadata.Version] = predictor
}

func (m *Models) For(version string) *Predictor {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if predictor, ok := m.stored[version]; ok {
		return predictor
	}
	return m.base
}

func (m *Models) SiteOf(version string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	predictor, ok := m.stored[version]
	if !ok {
		return "", false
	}
	return predictor.metadata.SiteID, true
}

func (m *Models) Base() *Predictor {
	return m.base
}

func (m *Models) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, predictor := range m.stored {
		predictor.Close()
	}
	m.base.Close()
	Shutdown()
}
