package transport_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
	"forestpatrol/internal/persistence"
	"forestpatrol/internal/transport"
)

type fakeClock struct{ t time.Time }

func (f *fakeClock) now() time.Time { return f.t }

func seqID() app.IDGen {
	var n int
	return func(prefix string) string {
		n++
		return fmt.Sprintf("%s-%d", prefix, n)
	}
}

func newHandler(t *testing.T) (*transport.Handler, *app.Service, *fakeClock) {
	t.Helper()
	fc := &fakeClock{t: time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)}
	store := persistence.New(fc.now)
	store.Seed([]*domain.Equipment{
		{ID: "cam-1", Name: "Infrared Camera 1", Type: domain.EquipmentTypeInfraredCamera, Status: domain.EquipmentStatusInStock, Station: "hq"},
		{ID: "gear-1", Name: "Patrol Gear 1", Type: domain.EquipmentTypeGeneral, Status: domain.EquipmentStatusInStock, Station: "hq"},
	}, []*domain.Vehicle{
		{ID: "veh-1", Name: "Supply Vehicle 1", Status: domain.VehicleStatusAvailable},
	})
	svc := app.NewService(store, fc.now, seqID())
	return transport.NewHandler(svc), svc, fc
}

func do(t *testing.T, mux http.Handler, method, path string, body any) *http.Response {
	t.Helper()
	var r *http.Request
	if body != nil {
		buf, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, bytes.NewReader(buf))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w.Result()
}

func TestHTTPSubmitAndGetRequisition(t *testing.T) {
	h, _, _ := newHandler(t)
	mux := h.Routes()
	resp := do(t, mux, "POST", "/requisitions", map[string]any{
		"team_id": "team-1", "leader_id": "leader-1", "target_station": "north",
		"equipment_type": "general", "quantity": 1, "urgency": "routine",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("submit status=%d", resp.StatusCode)
	}
	var created app.RequisitionView
	json.NewDecoder(resp.Body).Decode(&created)
	if created.Status != string(domain.StatusSubmitted) {
		t.Fatalf("status=%s", created.Status)
	}
	get := do(t, mux, "GET", "/requisitions/"+created.ID, nil)
	if get.StatusCode != http.StatusOK {
		t.Fatalf("get status=%d", get.StatusCode)
	}
	miss := do(t, mux, "GET", "/requisitions/nope", nil)
	if miss.StatusCode != http.StatusNotFound {
		t.Fatalf("missing status=%d want 404", miss.StatusCode)
	}
}

func TestHTTPValuableOutboundLeaderEnforced(t *testing.T) {
	h, _, _ := newHandler(t)
	mux := h.Routes()
	submit := do(t, mux, "POST", "/requisitions", map[string]any{
		"team_id": "team-1", "leader_id": "leader-1", "target_station": "north",
		"equipment_type": "infrared_camera", "quantity": 1, "urgency": "routine",
	})
	var r app.RequisitionView
	json.NewDecoder(submit.Body).Decode(&r)
	do(t, mux, "POST", "/requisitions/"+r.ID+"/verify", nil)
	bad := do(t, mux, "POST", "/requisitions/"+r.ID+"/outbound", map[string]any{"signatory_id": "intruder"})
	if bad.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong signatory status=%d want 403", bad.StatusCode)
	}
	ok := do(t, mux, "POST", "/requisitions/"+r.ID+"/outbound", map[string]any{"signatory_id": "leader-1"})
	if ok.StatusCode != http.StatusOK {
		t.Fatalf("leader outbound status=%d want 200", ok.StatusCode)
	}
}

func TestHTTPFullDeliveryFlow(t *testing.T) {
	h, _, _ := newHandler(t)
	mux := h.Routes()
	submit := do(t, mux, "POST", "/requisitions", map[string]any{
		"team_id": "team-1", "leader_id": "leader-1", "target_station": "north",
		"equipment_type": "general", "quantity": 1, "urgency": "routine",
	})
	var r app.RequisitionView
	json.NewDecoder(submit.Body).Decode(&r)
	do(t, mux, "POST", "/requisitions/"+r.ID+"/verify", nil)
	do(t, mux, "POST", "/requisitions/"+r.ID+"/outbound", map[string]any{"signatory_id": "leader-1"})
	do(t, mux, "POST", "/requisitions/"+r.ID+"/assign", map[string]any{"vehicle_id": "veh-1"})
	do(t, mux, "POST", "/requisitions/"+r.ID+"/deliver", nil)
	do(t, mux, "POST", "/requisitions/"+r.ID+"/delivered", nil)
	ret := do(t, mux, "POST", "/requisitions/"+r.ID+"/return", map[string]any{"damaged": false})
	if ret.StatusCode != http.StatusOK {
		t.Fatalf("return status=%d", ret.StatusCode)
	}
	var got app.RequisitionView
	json.NewDecoder(ret.Body).Decode(&got)
	if got.Status != string(domain.StatusReturned) {
		t.Fatalf("status=%s want returned", got.Status)
	}
}

func TestHTTPHealthz(t *testing.T) {
	h, _, _ := newHandler(t)
	mux := h.Routes()
	resp := do(t, mux, "GET", "/healthz", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status=%d", resp.StatusCode)
	}
}
