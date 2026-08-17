package persistence

import (
	"context"
	"sort"
	"sync"
	"time"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
)

// Store is an in-memory, concurrency-safe implementation of app.Store. It
// requires no external services and is suitable for tests and single-binary
// deployments. All access is serialised by a single mutex; transactions run
// their entire body under the write lock so composite operations are atomic.
type Store struct {
	mu             sync.Mutex
	clock          func() time.Time
	equipment      map[string]*domain.Equipment
	requisitions   map[string]*domain.Requisition
	byKey          map[string]*domain.Requisition
	vehicles       map[string]*domain.Vehicle
	repairRequests map[string]*domain.RepairRequest
	repairOrders   map[string]*domain.RepairOrder
	weather        domain.Weather
}

// New creates an empty store. If clock is nil, time.Now is used.
func New(clock func() time.Time) *Store {
	if clock == nil {
		clock = time.Now
	}
	return &Store{
		clock:          clock,
		equipment:      make(map[string]*domain.Equipment),
		requisitions:   make(map[string]*domain.Requisition),
		byKey:          make(map[string]*domain.Requisition),
		vehicles:       make(map[string]*domain.Vehicle),
		repairRequests: make(map[string]*domain.RepairRequest),
		repairOrders:   make(map[string]*domain.RepairOrder),
		weather:        domain.Weather{Condition: domain.WeatherClear, UpdatedAt: clock()},
	}
}

// Seed loads initial equipment and vehicles for a fresh deployment.
func (s *Store) Seed(equipment []*domain.Equipment, vehicles []*domain.Vehicle) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range equipment {
		s.equipment[e.ID] = e
	}
	for _, v := range vehicles {
		s.vehicles[v.ID] = v
	}
}

// Run executes fn under the store write lock. The Work handle is only valid
// for the duration of fn, so the whole body is one atomic transaction.
func (s *Store) Run(_ context.Context, fn func(app.Work) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(&work{store: s})
}

// work adapts the locked store to the app.Work interface.
type work struct {
	store *Store
}

func (w *work) Now() time.Time { return w.store.clock() }

func (w *work) Weather() domain.Weather { return w.store.weather }

func (w *work) SetWeather(weather domain.Weather) { w.store.weather = weather }

func (w *work) GetEquipment(id string) (*domain.Equipment, bool) {
	e, ok := w.store.equipment[id]
	return e, ok
}

func (w *work) ListEquipmentByType(t domain.EquipmentType) []*domain.Equipment {
	var out []*domain.Equipment
	for _, e := range w.store.equipment {
		if e.Type == t {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *work) ListEquipment() []*domain.Equipment {
	out := make([]*domain.Equipment, 0, len(w.store.equipment))
	for _, e := range w.store.equipment {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *work) SaveEquipment(e *domain.Equipment) { w.store.equipment[e.ID] = e }

func (w *work) GetRequisition(id string) (*domain.Requisition, bool) {
	r, ok := w.store.requisitions[id]
	return r, ok
}

func (w *work) GetRequisitionByKey(key string) (*domain.Requisition, bool) {
	r, ok := w.store.byKey[key]
	return r, ok
}

func (w *work) SaveRequisition(r *domain.Requisition) {
	w.store.requisitions[r.ID] = r
	if r.IdempotencyKey != "" {
		w.store.byKey[r.IdempotencyKey] = r
	}
}

func (w *work) ListRequisitions() []*domain.Requisition {
	out := make([]*domain.Requisition, 0, len(w.store.requisitions))
	for _, r := range w.store.requisitions {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *work) ListRequisitionsByStatus(st domain.RequisitionStatus) []*domain.Requisition {
	var out []*domain.Requisition
	for _, r := range w.store.requisitions {
		if r.Status == st {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ListPendingRequisitions returns waiting requisitions ordered by conflict
// priority: highest urgency first, then earliest submission time.
func (w *work) ListPendingRequisitions() []*domain.Requisition {
	out := w.ListRequisitionsByStatus(domain.StatusPending)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Beats(out[j]) })
	return out
}

func (w *work) ListOutboundAwaitingVehicle() []*domain.Requisition {
	var out []*domain.Requisition
	for _, r := range w.store.requisitions {
		if r.AwaitingVehicle() {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Beats(out[j]) })
	return out
}

func (w *work) GetVehicle(id string) (*domain.Vehicle, bool) {
	v, ok := w.store.vehicles[id]
	return v, ok
}

func (w *work) ListAvailableVehicles() []*domain.Vehicle {
	var out []*domain.Vehicle
	for _, v := range w.store.vehicles {
		if v.Status == domain.VehicleStatusAvailable {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *work) ListVehicles() []*domain.Vehicle {
	out := make([]*domain.Vehicle, 0, len(w.store.vehicles))
	for _, v := range w.store.vehicles {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *work) SaveVehicle(v *domain.Vehicle) { w.store.vehicles[v.ID] = v }

func (w *work) GetRepairRequest(id string) (*domain.RepairRequest, bool) {
	rr, ok := w.store.repairRequests[id]
	return rr, ok
}

func (w *work) SaveRepairRequest(rr *domain.RepairRequest) {
	w.store.repairRequests[rr.ID] = rr
}

func (w *work) ListRepairRequests() []*domain.RepairRequest {
	out := make([]*domain.RepairRequest, 0, len(w.store.repairRequests))
	for _, rr := range w.store.repairRequests {
		out = append(out, rr)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *work) ListRepairRequestsByStatus(st domain.RepairStatus) []*domain.RepairRequest {
	var out []*domain.RepairRequest
	for _, rr := range w.store.repairRequests {
		if rr.Status == st {
			out = append(out, rr)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *work) SaveRepairOrder(o *domain.RepairOrder) { w.store.repairOrders[o.ID] = o }

func (w *work) GetRepairOrder(id string) (*domain.RepairOrder, bool) {
	o, ok := w.store.repairOrders[id]
	return o, ok
}

func (w *work) GetRepairOrderByRequest(requestID string) (*domain.RepairOrder, bool) {
	for _, o := range w.store.repairOrders {
		if o.RequestID == requestID {
			return o, true
		}
	}
	return nil, false
}
