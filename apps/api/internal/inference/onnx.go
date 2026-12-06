package inference

import (
	"errors"

	ort "github.com/yalue/onnxruntime_go"
)

type onnxModel struct {
	session *ort.DynamicAdvancedSession
}

func loadONNX(libraryPath, modelPath string, onnxData []byte, metadata Metadata) (*onnxModel, error) {
	if libraryPath == "" {
		return nil, errors.New("ONNXRUNTIME_LIB_PATH is not set")
	}

	if !ort.IsInitialized() {
		ort.SetSharedLibraryPath(libraryPath)
		if err := ort.InitializeEnvironment(); err != nil {
			return nil, err
		}
	}

	options, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer options.Destroy()
	if err := options.SetIntraOpNumThreads(1); err != nil {
		return nil, err
	}

	inputs, outputs := []string{metadata.InputName}, []string{metadata.OutputName}
	var session *ort.DynamicAdvancedSession
	if onnxData != nil {
		session, err = ort.NewDynamicAdvancedSessionWithONNXData(onnxData, inputs, outputs, options)
	} else {
		session, err = ort.NewDynamicAdvancedSession(modelPath, inputs, outputs, options)
	}
	if err != nil {
		return nil, err
	}
	return &onnxModel{session: session}, nil
}

func Shutdown() {
	if ort.IsInitialized() {
		ort.DestroyEnvironment()
	}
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
}
