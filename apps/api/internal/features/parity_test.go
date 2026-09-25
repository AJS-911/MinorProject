package features

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/sessions"
)

type paritySnapshot struct {
	AfterEvent int                `json:"after_event"`
	Features   map[string]float64 `json:"features"`
}

type paritySession struct {
	SessionID string           `json:"session_id"`
	Events    []events.Event   `json:"events"`
	Snapshots []paritySnapshot `json:"snapshots"`
}

func TestFeaturesMatchPythonImplementation(t *testing.T) {
	data, err := os.ReadFile("../../../../tests/fixtures/feature_parity.json")
	if err != nil {
		t.Fatalf("parity fixture is missing, run `python -m src.parity` in ml/: %v", err)
	}

	var fixture struct {
		Sessions []paritySession `json:"sessions"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Sessions) == 0 {
		t.Fatal("parity fixture has no sessions")
	}

	for _, session := range fixture.Sessions {
		state := sessions.NewState(session.SessionID, "anon_parity")
		for i, event := range session.Events {
			state.Apply(event)
			goValues := Extract(state)

			for name, pythonValue := range session.Snapshots[i].Features {
				if math.Abs(goValues[name]-pythonValue) > 1e-3 {
					t.Errorf("%s after event %d: %s is %v in Go but %v in Python",
						session.SessionID, i, name, goValues[name], pythonValue)
				}
			}
		}
	}
}
