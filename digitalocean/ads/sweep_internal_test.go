package ads

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/digitalocean/terraform-provider-digitalocean/digitalocean/sweep"
)

func TestSweepADSWorkspaces_ignoresAlreadyDeleted(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+testWorkspacesPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusOK, map[string]interface{}{"workspaces": []interface{}{
			map[string]interface{}{"uuid": testWorkspaceUUID, "name": sweep.TestNamePrefix + "gone", "region": "mem1"},
		}})
	})
	var deletes int
	mux.HandleFunc("DELETE "+testWorkspacePath, func(w http.ResponseWriter, r *http.Request) {
		deletes++
		writeNotFound(t, w)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	t.Setenv("DIGITALOCEAN_TOKEN", "test-token")
	t.Setenv("DIGITALOCEAN_API_URL", server.URL)

	if err := sweepADSWorkspaces("mem1"); err != nil {
		t.Fatalf("expected a 404 on delete to be ignored, got %s", err)
	}
	if deletes != 1 {
		t.Errorf("expected one delete, got %d", deletes)
	}
}
