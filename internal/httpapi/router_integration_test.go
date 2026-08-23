package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"task171-tracecut/internal/model"
	"task171-tracecut/internal/service"
	"task171-tracecut/internal/store"
)

func TestBatchRoutesPreserveTenantBoundary(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/tracecut.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	h := NewServer(service.New(st)).Handler()
	body := bytes.NewBufferString(`{"name":"incident-window","description":"checkout trace sample"}`)
	create := httptest.NewRequest(http.MethodPost, "/api/batches", body)
	create.Header.Set("Content-Type", "application/json")
	create.Header.Set("X-Tenant-ID", "tenant-a")
	created := httptest.NewRecorder()
	h.ServeHTTP(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("create batch status=%d body=%s", created.Code, created.Body.String())
	}

	var batch model.Batch
	if err := json.NewDecoder(created.Body).Decode(&batch); err != nil {
		t.Fatalf("decode created batch: %v", err)
	}
	if batch.TenantID != "tenant-a" || batch.Status != model.BatchIngesting {
		t.Fatalf("unexpected created batch: %+v", batch)
	}

	get := httptest.NewRequest(http.MethodGet, "/api/batches/"+batch.ID, nil)
	get.Header.Set("X-Tenant-ID", "tenant-a")
	got := httptest.NewRecorder()
	h.ServeHTTP(got, get)
	if got.Code != http.StatusOK {
		t.Fatalf("get own batch status=%d body=%s", got.Code, got.Body.String())
	}

	crossTenant := httptest.NewRequest(http.MethodGet, "/api/batches/"+batch.ID, nil)
	crossTenant.Header.Set("X-Tenant-ID", "tenant-b")
	denied := httptest.NewRecorder()
	h.ServeHTTP(denied, crossTenant)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant read status=%d body=%s", denied.Code, denied.Body.String())
	}
}
