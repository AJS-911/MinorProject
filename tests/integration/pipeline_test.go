package integration

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func shoppingSequence(session testSession) []map[string]any {
	return []map[string]any{
		newEvent(session, "SESSION_START", nil),
		newEvent(session, "PAGE_VIEW", nil),
		newEvent(session, "PRODUCT_VIEW", map[string]any{"product_id": "101", "page": "/product/101"}),
		newEvent(session, "PRODUCT_VIEW", map[string]any{"product_id": "102", "page": "/product/102"}),
		cartEvent(session, "ADD_TO_CART", "102", 1, 2499),
		newEvent(session, "IDLE", map[string]any{"metadata": map[string]any{"idle_seconds": 30}}),
	}
}

func TestModelEventsCreatePredictions(t *testing.T) {
	session := createSession(t)
	sendEvents(t, session, shoppingSequence(session)...)

	waitFor(t, 5*time.Second, "a stored prediction", func() bool {
		return countRows(t, "SELECT count(*) FROM predictions WHERE session_id = $1 AND model_version <> ''", session.ID) > 0
	})
}

func TestNoInterventionWhenThePageCloses(t *testing.T) {
	session := createSession(t)
	batch := append(shoppingSequence(session), newEvent(session, "SESSION_END", nil))
	status, result := sendEvents(t, session, batch...)
	if status != http.StatusOK {
		t.Fatalf("status %d, result %v", status, result)
	}
	if result["intervention"] != nil {
		t.Fatalf("a closing page got an intervention: %v", result["intervention"])
	}

	waitFor(t, 5*time.Second, "a stored prediction", func() bool {
		return countRows(t, "SELECT count(*) FROM predictions WHERE session_id = $1", session.ID) > 0
	})
	if count := countRows(t, "SELECT count(*) FROM interventions WHERE session_id = $1", session.ID); count != 0 {
		t.Fatalf("expected no stored intervention, found %d", count)
	}
}

func TestInterventionOutcomeIsStored(t *testing.T) {
	session := createSession(t)
	leaving := newEvent(session, "EXIT_INTENT", map[string]any{"metadata": map[string]any{"signal": "pointer"}})
	status, result := sendEvents(t, session, append(shoppingSequence(session), leaving)...)
	if status != http.StatusOK {
		t.Fatalf("status %d, result %v", status, result)
	}

	intervention, ok := result["intervention"].(map[string]any)
	if !ok {
		t.Skip("no intervention was returned; start the API in test mode (HOLDOUT_PERCENT=0)")
	}

	metadata := map[string]any{"intervention_id": intervention["intervention_id"], "intervention_type": intervention["type"]}
	sendEvents(t, session,
		newEvent(session, "INTERVENTION_SHOWN", map[string]any{"metadata": metadata}),
		newEvent(session, "INTERVENTION_CLICKED", map[string]any{"metadata": metadata}),
	)

	waitFor(t, 5*time.Second, "stored intervention outcome", func() bool {
		var shown, clicked bool
		err := database.QueryRow(context.Background(),
			"SELECT shown, clicked FROM interventions WHERE intervention_id = $1", intervention["intervention_id"]).
			Scan(&shown, &clicked)
		return err == nil && shown && clicked
	})
}
