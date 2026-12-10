package ads

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const (
	testDataFlowUUID     = "0b7c1d2e-3f4a-4b5c-8d6e-7f8091a2b3c4"
	testDataFlowsPath    = testWorkspacePath + "/data-flows"
	testDataFlowPath     = testDataFlowsPath + "/" + testDataFlowUUID
	testManifest         = `{"name":"orders","image_ref":"registry.example.com/orders:1","config":{"batch":10,"topic":"orders"}}`
	testUploadURL        = "https://uploads.example.com/grant?signature=abc"
	testTarballManifest  = `{"name":"orders","tarball":{"sha256":"abc123"}}`
	testDataFlowWaitTime = time.Minute
)

func init() {
	dataFlowPollDelay = time.Millisecond
	dataFlowPollInterval = time.Millisecond
}

func dataFlowBody(state string, desired int) map[string]interface{} {
	return map[string]interface{}{
		"uuid":             testDataFlowUUID,
		"name":             "orders",
		"state":            state,
		"workspace":        testWorkspaceUUID,
		"image_ref":        "registry.example.com/orders:1",
		"desired_replicas": desired,
		"max_replicas":     4,
		"spec":             map[string]interface{}{"name": "orders", "server_key": "x"},
		"created_at":       "2026-12-01T00:00:00Z",
		"updated_at":       "2026-12-01T00:00:00Z",
	}
}

// fakeDataFlowAPI serves one data flow. GET answers from queue first, then
// current; a nil current answers 404.
type fakeDataFlowAPI struct {
	t         *testing.T
	mu        sync.Mutex
	current   map[string]interface{}
	queue     []map[string]interface{}
	conflicts int

	createBody map[string]interface{}
	createResp map[string]interface{}
	patchResp  map[string]interface{}
	patches    []map[string]interface{}
	actions    []string
	deleteCode int
}

func newFakeDataFlowAPI(t *testing.T, current map[string]interface{}) (*fakeDataFlowAPI, *http.ServeMux) {
	f := &fakeDataFlowAPI{
		t:          t,
		current:    current,
		createResp: map[string]interface{}{"uuid": testDataFlowUUID, "state": dataFlowStatePending},
		patchResp:  map[string]interface{}{"uuid": testDataFlowUUID},
		deleteCode: http.StatusNoContent,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+testDataFlowsPath, func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if err := json.NewDecoder(r.Body).Decode(&f.createBody); err != nil {
			t.Errorf("error decoding create body: %s", err)
		}
		writeJSON(t, w, http.StatusOK, f.createResp)
	})
	mux.HandleFunc("GET "+testDataFlowPath, func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.queue) > 0 {
			next := f.queue[0]
			f.queue = f.queue[1:]
			writeJSON(t, w, http.StatusOK, next)
			return
		}
		if f.current == nil {
			writeNotFound(t, w)
			return
		}
		writeJSON(t, w, http.StatusOK, f.current)
	})
	mux.HandleFunc("PATCH "+testDataFlowPath, func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.conflicts > 0 {
			f.conflicts--
			writeJSON(t, w, http.StatusConflict, map[string]string{"id": "conflict", "message": "operation in progress, retry"})
			return
		}
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("error decoding patch body: %s", err)
		}
		f.patches = append(f.patches, body)
		// The API keeps the pre-pause count, so only a positive scale or a
		// max change moves the stored replicas.
		if f.current != nil {
			if v, ok := body["desired_replicas"].(float64); ok && v > 0 {
				f.current["desired_replicas"] = v
			}
			if v, ok := body["max_replicas"].(float64); ok {
				f.current["max_replicas"] = v
			}
		}
		writeJSON(t, w, http.StatusOK, f.patchResp)
	})
	for _, action := range []string{"pause", "resume", "restart"} {
		action := action
		mux.HandleFunc("POST "+testDataFlowPath+"/"+action, func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.actions = append(f.actions, action)
			w.WriteHeader(http.StatusNoContent)
		})
	}
	mux.HandleFunc("DELETE "+testDataFlowPath, func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.actions = append(f.actions, "delete")
		if f.deleteCode == http.StatusNotFound {
			writeNotFound(t, w)
			return
		}
		w.WriteHeader(f.deleteCode)
	})
	return f, mux
}

// newFakeDataFlowAPIWithQueue answers the first GETs from queue and every
// later GET with current, which models a read that lags behind the API.
func newFakeDataFlowAPIWithQueue(t *testing.T, current map[string]interface{}, queue ...map[string]interface{}) (*fakeDataFlowAPI, *http.ServeMux) {
	f, mux := newFakeDataFlowAPI(t, current)
	f.queue = queue
	return f, mux
}

func dataFlowConfig(extra map[string]interface{}) map[string]interface{} {
	cfg := map[string]interface{}{
		"region":       "mem1",
		"workspace_id": testWorkspaceUUID,
		"manifest":     testManifest,
	}
	for k, v := range extra {
		cfg[k] = v
	}
	return cfg
}

func newDataFlowState(manifest string, desired, maxReplicas string) *terraform.InstanceState {
	return &terraform.InstanceState{
		ID: testDataFlowUUID,
		Attributes: map[string]string{
			"id":               testDataFlowUUID,
			"region":           "mem1",
			"workspace_id":     testWorkspaceUUID,
			"manifest":         manifest,
			"name":             "orders",
			"image_ref":        "registry.example.com/orders:1",
			"desired_replicas": desired,
			"max_replicas":     maxReplicas,
		},
	}
}

func applyDataFlowUpdate(t *testing.T, mux *http.ServeMux, state *terraform.InstanceState, cfg map[string]interface{}) (*terraform.InstanceState, diag.Diagnostics) {
	t.Helper()
	ctx := context.Background()
	meta := newTestMeta(t, mux)
	r := ResourceDigitalOceanADSDataFlow()
	diff, err := r.Diff(ctx, state, terraform.NewResourceConfigRaw(cfg), meta)
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	if diff == nil || diff.Empty() {
		t.Fatal("expected a non-empty plan")
	}
	if diff.RequiresNew() {
		t.Fatalf("expected an in-place update, got %v", diff.Attributes)
	}
	return r.Apply(ctx, state, diff, meta)
}

func planDataFlow(t *testing.T, state *terraform.InstanceState, cfg map[string]interface{}) *terraform.InstanceDiff {
	t.Helper()
	_, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateActive, 2))
	diff, err := ResourceDigitalOceanADSDataFlow().Diff(context.Background(), state, terraform.NewResourceConfigRaw(cfg), newTestMeta(t, mux))
	if err != nil {
		t.Fatalf("error planning: %s", err)
	}
	return diff
}

func newDataFlowStateWithStatus(manifest, desired, maxReplicas string) *terraform.InstanceState {
	s := newDataFlowState(manifest, desired, maxReplicas)
	for k, v := range map[string]string{
		"state":             dataFlowStateActive,
		"desired_state":     "running",
		"last_error":        "",
		"updated_at":        "2026-12-01T00:00:00Z",
		"spec":              `{"name":"orders"}`,
		"tarball_requested": "",
		"tarball_attached":  "",
	} {
		s.Attributes[k] = v
	}
	return s
}

func requireComputed(t *testing.T, diff *terraform.InstanceDiff, want, notWant []string) {
	t.Helper()
	if diff == nil {
		t.Fatal("expected a plan, got none")
	}
	for _, k := range want {
		if a, ok := diff.Attributes[k]; !ok || !a.NewComputed {
			t.Errorf("%s should be known after apply, got %+v", k, diff.Attributes[k])
		}
	}
	for _, k := range notWant {
		if a, ok := diff.Attributes[k]; ok && a.NewComputed {
			t.Errorf("%s should keep its prior value, got known after apply", k)
		}
	}
}

func TestResourceDigitalOceanADSDataFlow_planReplicaChangeMarksStatusUnknown(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		state map[string]interface{}
		from  string
	}{
		"pause":  {state: map[string]interface{}{"desired_replicas": 0}, from: "2"},
		"resume": {state: map[string]interface{}{"desired_replicas": 2}, from: "0"},
		"scale":  {state: map[string]interface{}{"desired_replicas": 3}, from: "2"},
		"max":    {state: map[string]interface{}{"max_replicas": 6}, from: "2"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			diff := planDataFlow(t, newDataFlowStateWithStatus(testManifest, tc.from, "4"), dataFlowConfig(tc.state))
			requireComputed(t, diff,
				[]string{"state", "desired_state", "last_error", "updated_at"},
				[]string{"spec", "tarball_requested", "tarball_attached", "created_at"})
		})
	}
}

func TestResourceDigitalOceanADSDataFlow_planManifestChangeMarksSpecUnknown(t *testing.T) {
	t.Parallel()
	changed := `{"name":"orders","image_ref":"registry.example.com/orders:1","config":{"batch":20,"topic":"orders"}}`
	diff := planDataFlow(t, newDataFlowStateWithStatus(testManifest, "2", "4"), dataFlowConfig(map[string]interface{}{"manifest": changed}))
	requireComputed(t, diff,
		[]string{"state", "desired_state", "last_error", "updated_at", "spec", "tarball_requested", "tarball_attached"},
		[]string{"created_at"})
}

func TestResourceDigitalOceanADSDataFlow_planNoChangeKeepsStatus(t *testing.T) {
	t.Parallel()
	reordered := `{"config":{"topic":"orders","batch":10},"image_ref":"registry.example.com/orders:1","name":"orders"}`
	for name, manifest := range map[string]string{"same": testManifest, "reordered": reordered} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			diff := planDataFlow(t, newDataFlowStateWithStatus(testManifest, "2", "4"), dataFlowConfig(map[string]interface{}{"manifest": manifest, "desired_replicas": 2}))
			if diff != nil && !diff.Empty() {
				t.Errorf("expected no changes, got %v", diff.Attributes)
			}
		})
	}
}

func TestMergePatch(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		old, new, want string
	}{
		"no change":       {`{"a":1,"b":{"c":2}}`, `{"b":{"c":2},"a":1}`, `{}`},
		"changed scalar":  {`{"a":1}`, `{"a":2}`, `{"a":2}`},
		"added key":       {`{"a":1}`, `{"a":1,"b":"x"}`, `{"b":"x"}`},
		"removed key":     {`{"a":1,"b":2}`, `{"a":1}`, `{"b":null}`},
		"nested change":   {`{"c":{"x":1,"y":2}}`, `{"c":{"x":1,"y":3}}`, `{"c":{"y":3}}`},
		"nested removal":  {`{"c":{"x":1,"y":2}}`, `{"c":{"x":1}}`, `{"c":{"y":null}}`},
		"array replaced":  {`{"l":[1,2]}`, `{"l":[1,2,3]}`, `{"l":[1,2,3]}`},
		"object replaced": {`{"c":{"x":1}}`, `{"c":"flat"}`, `{"c":"flat"}`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			oldDoc, _ := parseManifest(tt.old)
			newDoc, _ := parseManifest(tt.new)
			want, _ := parseManifest(tt.want)
			if got := mergePatch(oldDoc, newDoc); !reflect.DeepEqual(got, want) {
				t.Errorf("mergePatch = %v, expected %v", got, want)
			}
		})
	}
}

func TestValidateManifest(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"", "[]", "null", `"s"`, "{"} {
		if _, errs := validateManifest(v, "manifest"); len(errs) == 0 {
			t.Errorf("expected %q to be rejected", v)
		}
	}
	if _, errs := validateManifest(testManifest, "manifest"); len(errs) != 0 {
		t.Errorf("unexpected errors: %v", errs)
	}
}

func TestObservedDesiredReplicas(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		df   godo.ADSDataFlow
		want int
	}{
		"active":          {godo.ADSDataFlow{State: "active", DesiredReplicas: 3}, 3},
		"paused":          {godo.ADSDataFlow{State: "paused", DesiredReplicas: 3}, 0},
		"pausing":         {godo.ADSDataFlow{State: "active", DesiredState: "paused", DesiredReplicas: 3}, 0},
		"resuming":        {godo.ADSDataFlow{State: "paused", DesiredState: "running", DesiredReplicas: 3}, 0},
		"pending default": {godo.ADSDataFlow{State: "pending", DesiredReplicas: 1}, 1},
	}
	for name, tt := range tests {
		if got := observedDesiredReplicas(&tt.df); got != tt.want {
			t.Errorf("%s: got %d, expected %d", name, got, tt.want)
		}
	}
}

func TestFlattenDataFlow(t *testing.T) {
	t.Parallel()
	got, err := flattenDataFlow(godo.ADSDataFlow{
		UUID:            testDataFlowUUID,
		Name:            "orders",
		State:           "active",
		DesiredReplicas: 2,
		MaxReplicas:     4,
		Spec:            json.RawMessage(`{ "name": "orders" }`),
		Tarball:         &godo.ADSTarballStatus{Requested: "abc", Attached: "abc"},
	}, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if got["spec"] != `{"name":"orders"}` || got["desired_replicas"] != 2 || got["max_replicas"] != 4 ||
		got["tarball_requested"] != "abc" || got["tarball_attached"] != "abc" {
		t.Errorf("unexpected flatten result: %v", got)
	}
	if _, err := flattenDataFlow(&godo.ADSDataFlow{}, nil, nil); err == nil {
		t.Error("expected an error for a pointer record")
	}
}

func TestResourceDigitalOceanADSDataFlow_schemaIsValid(t *testing.T) {
	t.Parallel()
	if err := ResourceDigitalOceanADSDataFlow().InternalValidate(nil, true); err != nil {
		t.Fatalf("schema is invalid: %s", err)
	}
}

func TestResourceDigitalOceanADSDataFlow_create(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStatePending, 2))
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSDataFlow()
	cfg := terraform.NewResourceConfigRaw(dataFlowConfig(map[string]interface{}{"desired_replicas": 2, "max_replicas": 4}))
	diff, err := r.Diff(ctx, nil, cfg, meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	state, diags := r.Apply(ctx, nil, diff, meta)
	requireNoErrors(t, diags)

	if f.createBody["workspace"] != testWorkspaceUUID || f.createBody["desired_replicas"] != float64(2) || f.createBody["max_replicas"] != float64(4) {
		t.Errorf("unexpected create body: %v", f.createBody)
	}
	manifest, _ := f.createBody["manifest"].(map[string]interface{})
	if manifest["name"] != "orders" {
		t.Errorf("manifest not sent: %v", f.createBody)
	}
	d := r.Data(state)
	if d.Id() != testDataFlowUUID || d.Get("state") != dataFlowStatePending || d.Get("name") != "orders" {
		t.Errorf("unexpected state: id=%s state=%v name=%v", d.Id(), d.Get("state"), d.Get("name"))
	}
	if d.Get("manifest") != testManifest {
		t.Errorf("manifest = %v, expected the configured manifest kept", d.Get("manifest"))
	}

	// Reformatted JSON must not plan a change.
	reformatted := strings.ReplaceAll(testManifest, ",", ", ")
	next, err := r.Diff(ctx, state, terraform.NewResourceConfigRaw(dataFlowConfig(map[string]interface{}{
		"manifest": reformatted, "desired_replicas": 2, "max_replicas": 4,
	})), meta)
	if err != nil {
		t.Fatalf("error planning after apply: %s", err)
	}
	if next != nil && !next.Empty() {
		t.Errorf("expected an empty plan after apply, got %v", next.Attributes)
	}
}

func TestResourceDigitalOceanADSDataFlow_createUploadGrantWarns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStatePending, 1))
	f.createResp["upload"] = map[string]interface{}{"url": testUploadURL, "method": "PUT"}
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSDataFlow()
	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(dataFlowConfig(map[string]interface{}{"manifest": testTarballManifest})), meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	_, diags := r.Apply(ctx, nil, diff, meta)
	requireNoErrors(t, diags)

	var warned bool
	for _, d := range diags {
		if d.Severity == diag.Warning && strings.Contains(d.Summary, "is pending") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("expected a pending warning, got %v", diags)
	}
	requireNoValueInDiags(t, diags, "uploads.example.com")
}

func TestResourceDigitalOceanADSDataFlow_createWaitsForTarball(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateActive, 1))
	f.queue = []map[string]interface{}{dataFlowBody(dataFlowStatePending, 1), dataFlowBody(dataFlowStateProvisioning, 1)}
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSDataFlow()
	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(dataFlowConfig(map[string]interface{}{"manifest": testTarballManifest})), meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	state, diags := r.Apply(ctx, nil, diff, meta)
	requireNoErrors(t, diags)
	if got := r.Data(state).Get("state"); got != dataFlowStateActive {
		t.Errorf("state = %v, expected active", got)
	}
}

// A GET right after the wait can answer with the pre-create state; the state
// the wait observed must be the one recorded.
func TestResourceDigitalOceanADSDataFlow_createIgnoresStaleReadAfterWait(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateProvisioning, 1))
	f.queue = []map[string]interface{}{dataFlowBody(dataFlowStateProvisioning, 1), dataFlowBody(dataFlowStateActive, 1)}
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSDataFlow()
	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(dataFlowConfig(map[string]interface{}{"manifest": testTarballManifest})), meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	state, diags := r.Apply(ctx, nil, diff, meta)
	requireNoErrors(t, diags)
	if got := r.Data(state).Get("state"); got != dataFlowStateActive {
		t.Errorf("state = %v, expected active as observed by the wait", got)
	}
}

func TestResourceDigitalOceanADSDataFlow_createFailed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	failed := dataFlowBody(dataFlowStateFailed, 1)
	failed["last_error"] = "image pull failed"
	_, mux := newFakeDataFlowAPI(t, failed)
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSDataFlow()
	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(dataFlowConfig(map[string]interface{}{"manifest": testTarballManifest})), meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	_, diags := r.Apply(ctx, nil, diff, meta)
	requireErrorContaining(t, diags, "image pull failed")
}

func TestResourceDigitalOceanADSDataFlow_createRejectsZeroReplicas(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f, mux := newFakeDataFlowAPI(t, nil)
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSDataFlow()
	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(dataFlowConfig(map[string]interface{}{"desired_replicas": 0})), meta)
	if err != nil {
		t.Fatalf("error planning create: %s", err)
	}
	diff.RawConfig = testRawConfig(r, map[string]cty.Value{
		"region":           cty.StringVal("mem1"),
		"workspace_id":     cty.StringVal(testWorkspaceUUID),
		"manifest":         cty.StringVal(testManifest),
		"desired_replicas": cty.NumberIntVal(0),
	})
	_, diags := r.Apply(ctx, nil, diff, meta)
	requireErrorContaining(t, diags, "desired_replicas must be at least 1")
	if f.createBody != nil {
		t.Error("expected no create request")
	}
}

func TestResourceDigitalOceanADSDataFlow_updateManifestSendsMergePatch(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateActive, 2))
	f.conflicts = 1

	newManifest := `{"name":"orders","image_ref":"registry.example.com/orders:1","config":{"batch":20}}`
	_, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "2", "4"), dataFlowConfig(map[string]interface{}{"manifest": newManifest}))
	requireNoErrors(t, diags)

	if len(f.patches) != 1 {
		t.Fatalf("expected one patch after the conflict retry, got %d", len(f.patches))
	}
	want := map[string]interface{}{"config": map[string]interface{}{"batch": float64(20), "topic": nil}}
	if !reflect.DeepEqual(f.patches[0]["manifest"], want) {
		t.Errorf("manifest patch = %v, expected %v", f.patches[0]["manifest"], want)
	}
	if _, ok := f.patches[0]["desired_replicas"]; ok {
		t.Error("manifest patch must not carry replica fields")
	}
}

func TestResourceDigitalOceanADSDataFlow_updateManifestUploadGrantWarns(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStatePending, 1))
	f.patchResp["upload"] = map[string]interface{}{"url": testUploadURL, "method": "PUT"}

	newManifest := `{"name":"orders","image_ref":"registry.example.com/orders:1","config":{"batch":10,"topic":"orders"},"tarball":{"sha256":"def456"}}`
	_, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "1", "4"), dataFlowConfig(map[string]interface{}{"manifest": newManifest}))
	requireNoErrors(t, diags)

	if len(f.patches) != 1 {
		t.Fatalf("expected one manifest patch, got %d", len(f.patches))
	}
	var warned bool
	for _, d := range diags {
		if d.Severity == diag.Warning && strings.Contains(d.Summary, "is pending") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("expected a pending warning, got %v", diags)
	}
	requireNoValueInDiags(t, diags, "uploads.example.com")
}

func TestResourceDigitalOceanADSDataFlow_updateManifestAfterImportIsRecordedOnly(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateActive, 2))

	state, diags := applyDataFlowUpdate(t, mux, newDataFlowState("", "2", "4"), dataFlowConfig(nil))
	requireNoErrors(t, diags)
	if len(f.patches) != 0 {
		t.Errorf("expected no patch, got %v", f.patches)
	}
	if state.Attributes["manifest"] != testManifest {
		t.Errorf("manifest = %q, expected the configured manifest recorded", state.Attributes["manifest"])
	}
}

func TestResourceDigitalOceanADSDataFlow_updatePause(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStatePaused, 2))
	f.queue = []map[string]interface{}{dataFlowBody(dataFlowStateActive, 2)}

	state, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "2", "4"), dataFlowConfig(map[string]interface{}{"desired_replicas": 0}))
	requireNoErrors(t, diags)

	if len(f.patches) != 1 || !reflect.DeepEqual(f.patches[0], map[string]interface{}{
		"id": testDataFlowUUID, "workspace": testWorkspaceUUID, "desired_replicas": float64(0),
	}) {
		t.Errorf("expected a lone desired_replicas=0 patch, got %v", f.patches)
	}
	if state.Attributes["desired_replicas"] != "0" {
		t.Errorf("desired_replicas = %s, expected 0 while paused", state.Attributes["desired_replicas"])
	}
}

// A GET right after the pause wait can answer with the pre-pause state; the
// recorded state must stay paused with desired_replicas 0.
func TestResourceDigitalOceanADSDataFlow_updatePauseIgnoresStaleReadAfterWait(t *testing.T) {
	t.Parallel()
	pausedBody := dataFlowBody(dataFlowStatePaused, 2)
	pausedBody["desired_state"] = dataFlowDesiredPaused
	_, mux := newFakeDataFlowAPIWithQueue(t, dataFlowBody(dataFlowStateActive, 2), pausedBody)

	state, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "2", "4"), dataFlowConfig(map[string]interface{}{"desired_replicas": 0}))
	requireNoErrors(t, diags)

	if state.Attributes["state"] != dataFlowStatePaused {
		t.Errorf("state = %q, expected paused as observed by the wait", state.Attributes["state"])
	}
	if state.Attributes["desired_replicas"] != "0" {
		t.Errorf("desired_replicas = %s, expected 0 while paused", state.Attributes["desired_replicas"])
	}
}

// A GET right after the resume wait can answer with the pre-resume state; the
// recorded state must be active with the stored replica count.
func TestResourceDigitalOceanADSDataFlow_updateResumeIgnoresStaleReadAfterWait(t *testing.T) {
	t.Parallel()
	_, mux := newFakeDataFlowAPIWithQueue(t, dataFlowBody(dataFlowStatePaused, 2), dataFlowBody(dataFlowStateActive, 2))

	state, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "0", "4"), dataFlowConfig(map[string]interface{}{"desired_replicas": 2}))
	requireNoErrors(t, diags)

	if state.Attributes["state"] != dataFlowStateActive {
		t.Errorf("state = %q, expected active as observed by the wait", state.Attributes["state"])
	}
	if state.Attributes["desired_replicas"] != "2" {
		t.Errorf("desired_replicas = %s, expected 2", state.Attributes["desired_replicas"])
	}
}

// After resume and scale, a stale GET can still report the pre-scale count;
// the update must wait for the new count instead of recording the old one.
func TestResourceDigitalOceanADSDataFlow_updateResumeThenScaleWaitsForReplicas(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPIWithQueue(t, dataFlowBody(dataFlowStateActive, 2),
		dataFlowBody(dataFlowStateActive, 2), // resume wait: active at the stored count
		dataFlowBody(dataFlowStateActive, 2), // stale read after the scale
	)

	state, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "0", "4"), dataFlowConfig(map[string]interface{}{"desired_replicas": 3}))
	requireNoErrors(t, diags)

	if len(f.patches) != 1 || f.patches[0]["desired_replicas"] != float64(3) {
		t.Errorf("expected one scale to 3, got %v", f.patches)
	}
	if state.Attributes["state"] != dataFlowStateActive || state.Attributes["desired_replicas"] != "3" {
		t.Errorf("state=%q desired_replicas=%s, expected active and 3", state.Attributes["state"], state.Attributes["desired_replicas"])
	}
}

func TestResourceDigitalOceanADSDataFlow_updateResume(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateActive, 2))
	f.queue = []map[string]interface{}{dataFlowBody(dataFlowStatePaused, 2)}

	_, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "0", "4"), dataFlowConfig(map[string]interface{}{"desired_replicas": 3}))
	requireNoErrors(t, diags)

	if !reflect.DeepEqual(f.actions, []string{"resume"}) {
		t.Errorf("actions = %v, expected resume", f.actions)
	}
	if len(f.patches) != 1 || f.patches[0]["desired_replicas"] != float64(3) {
		t.Errorf("expected a scale to 3 after resume, got %v", f.patches)
	}
}

func TestResourceDigitalOceanADSDataFlow_updateResumeToStoredCount(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateActive, 2))

	_, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "0", "4"), dataFlowConfig(map[string]interface{}{"desired_replicas": 2}))
	requireNoErrors(t, diags)
	if len(f.patches) != 0 {
		t.Errorf("expected no scale when resuming to the stored count, got %v", f.patches)
	}
}

func TestResourceDigitalOceanADSDataFlow_updateScale(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateActive, 3))

	_, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "2", "4"), dataFlowConfig(map[string]interface{}{"desired_replicas": 3, "max_replicas": 6}))
	requireNoErrors(t, diags)
	if len(f.patches) != 1 || f.patches[0]["desired_replicas"] != float64(3) || f.patches[0]["max_replicas"] != float64(6) {
		t.Errorf("unexpected scale patch: %v", f.patches)
	}
	if len(f.actions) != 0 {
		t.Errorf("unexpected actions: %v", f.actions)
	}
}

func dataFlowRawConfig(attrs map[string]cty.Value) cty.Value {
	values := map[string]cty.Value{
		"region":       cty.StringVal("mem1"),
		"workspace_id": cty.StringVal(testWorkspaceUUID),
		"manifest":     cty.StringVal(testManifest),
	}
	for k, v := range attrs {
		values[k] = v
	}
	return testRawConfig(ResourceDigitalOceanADSDataFlow(), values)
}

// The API keeps its stored max and rejects a count above it, so an
// unconfigured max below the new count is raised to the count.
func TestResourceDigitalOceanADSDataFlow_updateScaleRaisesUnconfiguredMax(t *testing.T) {
	t.Parallel()
	for name, from := range map[string]string{"scale": "1", "resume then scale": "0"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			current := dataFlowBody(dataFlowStateActive, 1)
			current["max_replicas"] = 1
			f, mux := newFakeDataFlowAPI(t, current)
			prior := newDataFlowState(testManifest, from, "1")
			prior.RawConfig = dataFlowRawConfig(map[string]cty.Value{"desired_replicas": cty.NumberIntVal(3)})

			state, diags := applyDataFlowUpdate(t, mux, prior, dataFlowConfig(map[string]interface{}{"desired_replicas": 3}))
			requireNoErrors(t, diags)

			if len(f.patches) != 1 || f.patches[0]["desired_replicas"] != float64(3) || f.patches[0]["max_replicas"] != float64(3) {
				t.Fatalf("expected one scale to desired 3, max 3, got %v", f.patches)
			}
			if state.Attributes["max_replicas"] != "3" {
				t.Errorf("max_replicas = %s, expected 3", state.Attributes["max_replicas"])
			}
		})
	}
}

// max_replicas is left out when the new count fits under the current max, or
// when the user set max_replicas and did not change it.
func TestResourceDigitalOceanADSDataFlow_updateScaleKeepsMax(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		from, oldMax string
		to           int
		raw          map[string]cty.Value
		cfg          map[string]interface{}
	}{
		"unconfigured, within max": {
			from: "2", to: 3, oldMax: "4",
			raw: map[string]cty.Value{"desired_replicas": cty.NumberIntVal(3)},
			cfg: map[string]interface{}{"desired_replicas": 3},
		},
		"unconfigured, scale down": {
			from: "3", to: 1, oldMax: "3",
			raw: map[string]cty.Value{"desired_replicas": cty.NumberIntVal(1)},
			cfg: map[string]interface{}{"desired_replicas": 1},
		},
		"configured and unchanged": {
			from: "1", to: 3, oldMax: "2",
			raw: map[string]cty.Value{"desired_replicas": cty.NumberIntVal(3), "max_replicas": cty.NumberIntVal(2)},
			cfg: map[string]interface{}{"desired_replicas": 3, "max_replicas": 2},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStateActive, 1))
			prior := newDataFlowState(testManifest, tc.from, tc.oldMax)
			prior.RawConfig = dataFlowRawConfig(tc.raw)

			_, diags := applyDataFlowUpdate(t, mux, prior, dataFlowConfig(tc.cfg))
			requireNoErrors(t, diags)

			if len(f.patches) != 1 || f.patches[0]["desired_replicas"] != float64(tc.to) {
				t.Fatalf("expected one scale to %d, got %v", tc.to, f.patches)
			}
			if v, ok := f.patches[0]["max_replicas"]; ok {
				t.Errorf("max_replicas = %v sent, expected it omitted", v)
			}
		})
	}
}

func TestResourceDigitalOceanADSDataFlow_planReplicaChangeMarksUnconfiguredMaxUnknown(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		cfg         map[string]interface{}
		raw         map[string]cty.Value
		wantUnknown bool
	}{
		"max unset": {
			cfg:         map[string]interface{}{"desired_replicas": 3},
			raw:         map[string]cty.Value{"desired_replicas": cty.NumberIntVal(3)},
			wantUnknown: true,
		},
		"max set": {
			cfg: map[string]interface{}{"desired_replicas": 3, "max_replicas": 6},
			raw: map[string]cty.Value{"desired_replicas": cty.NumberIntVal(3), "max_replicas": cty.NumberIntVal(6)},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			prior := newDataFlowStateWithStatus(testManifest, "1", "1")
			prior.RawConfig = dataFlowRawConfig(tc.raw)
			diff := planDataFlow(t, prior, dataFlowConfig(tc.cfg))
			if tc.wantUnknown {
				requireComputed(t, diff, []string{"max_replicas"}, nil)
			} else {
				requireComputed(t, diff, nil, []string{"max_replicas"})
			}
		})
	}
}

func TestResourceDigitalOceanADSDataFlow_updateMaxWhilePaused(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, dataFlowBody(dataFlowStatePaused, 2))

	_, diags := applyDataFlowUpdate(t, mux, newDataFlowState(testManifest, "0", "4"), dataFlowConfig(map[string]interface{}{"desired_replicas": 0, "max_replicas": 6}))
	requireErrorContaining(t, diags, "max_replicas cannot change while the data flow is paused")
	if len(f.patches) != 0 {
		t.Errorf("unexpected patches: %v", f.patches)
	}
}

func TestResourceDigitalOceanADSDataFlow_readNotFound(t *testing.T) {
	t.Parallel()
	_, mux := newFakeDataFlowAPI(t, nil)
	meta := newTestMeta(t, mux)

	state, diags := ResourceDigitalOceanADSDataFlow().RefreshWithoutUpgrade(context.Background(), newDataFlowState(testManifest, "2", "4"), meta)
	requireNoErrors(t, diags)
	if state != nil && state.ID != "" {
		t.Errorf("expected the data flow to be removed from state, got ID %q", state.ID)
	}
}

func TestResourceDigitalOceanADSDataFlow_deleteWaitsUntilGone(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, nil)
	f.queue = []map[string]interface{}{dataFlowBody("deleting", 2), dataFlowBody("deleting", 2)}
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSDataFlow()
	d := r.Data(newDataFlowState(testManifest, "2", "4"))
	requireNoErrors(t, r.DeleteContext(context.Background(), d, meta))
	if len(f.queue) != 0 {
		t.Errorf("expected delete to poll until 404, %d responses left", len(f.queue))
	}
}

func TestResourceDigitalOceanADSDataFlow_deleteAlreadyGone(t *testing.T) {
	t.Parallel()
	f, mux := newFakeDataFlowAPI(t, nil)
	f.deleteCode = http.StatusNotFound
	meta := newTestMeta(t, mux)

	r := ResourceDigitalOceanADSDataFlow()
	requireNoErrors(t, r.DeleteContext(context.Background(), r.Data(newDataFlowState(testManifest, "2", "4")), meta))
}

func TestResourceDigitalOceanADSDataFlow_import(t *testing.T) {
	t.Parallel()
	r := ResourceDigitalOceanADSDataFlow()
	d := r.Data(nil)
	d.SetId("mem1," + testWorkspaceUUID + "," + testDataFlowUUID)
	out, err := r.Importer.StateContext(context.Background(), d, nil)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	got := out[0]
	if got.Id() != testDataFlowUUID || got.Get("region") != "mem1" || got.Get("workspace_id") != testWorkspaceUUID {
		t.Errorf("import set id=%s region=%v workspace_id=%v", got.Id(), got.Get("region"), got.Get("workspace_id"))
	}

	for _, id := range []string{testDataFlowUUID, "mem1," + testDataFlowUUID, ",," + testDataFlowUUID} {
		d := r.Data(nil)
		d.SetId(id)
		if _, err := r.Importer.StateContext(context.Background(), d, nil); err == nil {
			t.Errorf("expected an error for import ID %q", id)
		}
	}
}
