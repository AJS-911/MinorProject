package inference

import (
	"errors"

	ort "github.com/yalue/onnxruntime_go"
)

type onnxModel struct {
	session *ort.DynamicAdvancedSession
}

func loadONNX(libraryPath, modelPath string, metadata Metadata) (*onnxModel, error) {
	if libraryPath == "" {
		return nil, errors.New("ONNXRUNTIME_LIB_PATH is not set")
	}

	if !ort.IsInitialized() {
		ort.SetSharedLibraryPath(libraryPath)
		if err := ort.InitializeEnvironment(); err != nil {
			return nil, err
		}
	}

	session, err := newSession(modelPath, metadata)
	if err != nil {
		ort.DestroyEnvironment()
		return nil, err
	}
	return &onnxModel{session: session}, nil
}

func newSession(modelPath string, metadata Metadata) (*ort.DynamicAdvancedSession, error) {
	options, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer options.Destroy()

	if err := options.SetIntraOpNumThreads(1); err != nil {
		return nil, err
	}
	return ort.NewDynamicAdvancedSession(modelPath,
		[]string{metadata.InputName}, []string{metadata.OutputName}, options)
}

func (m *onnxModel) score(vector []float32) (float64, error) {
	input, err := ort.NewTensor(ort.NewShape(1, int64(len(vector))), vector)
	if err != nil {
		return 0, err
	}
	defer input.Destroy()

	output, err := ort.NewEmptyTensor[float32](ort.NewShape(1, 2))
	if err != nil {
		return 0, err
	}
	defer output.Destroy()

	if err := m.session.Run([]ort.Value{input}, []ort.Value{output}); err != nil {
		return 0, err
	}
	return float64(output.GetData()[1]), nil
}

func (m *onnxModel) close() {
	m.session.Destroy()
	ort.DestroyEnvironment()
}
