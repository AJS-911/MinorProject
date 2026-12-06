package integration

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

func modelUpload(t *testing.T, siteID, version string, change func(metadata map[string]any)) map[string]any {
	t.Helper()
	onnx, err := os.ReadFile("../../ml/models/mira_risk_model.onnx")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../ml/models/model_metadata.json")
	if err != nil {
		t.Fatal(err)
	}
	metadata := map[string]any{}
	if err := json.Unmarshal(raw, &metadata); err != nil {
		t.Fatal(err)
	}
	metadata["version"] = version
	metadata["site_id"] = siteID
	metadata["thresholds"] = map[string]any{"low": 0.05, "medium": 0.5, "high": 0.9}
	if change != nil {
		change(metadata)
	}
	return map[string]any{"site_id": siteID, "metadata": metadata, "onnx": base64.StdEncoding.EncodeToString(onnx)}
}

func TestSiteModelUploadAssignAndServe(t *testing.T) {
	token := adminToken(t)
	name := fmt.Sprintf("IT Models %d", time.Now().UnixNano()%1000000)
	status, site := postJSON(t, "/api/v1/admin/sites", token, map[string]any{"name": name, "allowed_origins": []string{}})
	if status != http.StatusCreated {
		t.Fatalf("create site: status %d, %v", status, site)
	}
	siteID, siteKey := site["site_id"].(string), site["site_key"].(string)
	t.Cleanup(func() { deleteSite(t, siteID) })
	version := siteID + "-it-model"

	if status, result := postJSON(t, "/api/v1/admin/models", token, modelUpload(t, siteID, version, nil)); status != http.StatusCreated {
		t.Fatalf("upload: status %d, %v", status, result)
	}
	if status, _ := postJSON(t, "/api/v1/admin/models", token, modelUpload(t, siteID, version, nil)); status != http.StatusConflict {
		t.Fatalf("duplicate upload: status %d, want 409", status)
	}
	unknownFeature := modelUpload(t, siteID, version+"-x", func(metadata map[string]any) {
		metadata["feature_names"] = []string{"not_a_feature"}
	})
	if status, _ := postJSON(t, "/api/v1/admin/models", token, unknownFeature); status != http.StatusBadRequest {
		t.Fatalf("unknown feature: status %d, want 400", status)
	}
	if status, _ := sendJSON(t, http.MethodPut, "/api/v1/admin/sites/demo/models", token, map[string]any{"active": version}); status != http.StatusBadRequest {
		t.Fatalf("another site's model: status %d, want 400", status)
	}
	if status, result := sendJSON(t, http.MethodPut, "/api/v1/admin/sites/"+siteID+"/models", token, map[string]any{"active": version}); status != http.StatusOK {
		t.Fatalf("assign: status %d, %v", status, result)
	}

	session := createSiteSession(t, siteKey, nil)
	sendEvents(t, session,
		newEvent(session, "SESSION_START", nil),
		newEvent(session, "PAGE_VIEW", nil),
		newEvent(session, "PRODUCT_VIEW", map[string]any{"product_id": "b1", "page": "/product/b1"}),
	)
	waitFor(t, 5*time.Second, "a prediction from the site model", func() bool {
		return countRows(t, "SELECT count(*) FROM predictions WHERE session_id = $1 AND model_version = $2", session.ID, version) > 0
	})

	var assigned string
	if err := database.QueryRow(context.Background(), "SELECT model_version FROM sessions WHERE session_id = $1", session.ID).Scan(&assigned); err != nil || assigned != version {
		t.Fatalf("the session should be assigned to %s, got %q (%v)", version, assigned, err)
	}

	status, data := request(t, http.MethodGet, "/api/v1/admin/model?site="+siteID, token, nil, nil)
	var info struct {
		Serving struct {
			Active string `json:"active"`
		} `json:"serving"`
	}
	decode(t, data, &info)
	if status != http.StatusOK || info.Serving.Active != version {
		t.Fatalf("model info: status %d, %s", status, data)
	}
}
