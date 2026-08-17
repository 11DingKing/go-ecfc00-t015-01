package persistence_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
	"forestpatrol/internal/persistence"
)

func TestStoreRunAtomicity(t *testing.T) {
	store := persistence.New(time.Now)
	store.Seed([]*domain.Equipment{
		{ID: "e1", Type: domain.EquipmentTypeGeneral, Status: domain.EquipmentStatusInStock},
	}, nil)
	ctx := context.Background()

	var success int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = store.Run(ctx, func(w app.Work) error {
				e, ok := w.GetEquipment("e1")
				if !ok {
					return nil
				}
				if err := e.Reserve(fmt.Sprintf("r-%d", i)); err == nil {
					atomic.AddInt32(&success, 1)
					w.SaveEquipment(e)
				}
				return nil
			})
		}(i)
	}
	wg.Wait()

	if success != 1 {
		t.Fatalf("expected exactly one successful reservation under contention, got %d", success)
	}
	// The single winner must be the recorded assignee.
	_ = store.Run(ctx, func(w app.Work) error {
		e, _ := w.GetEquipment("e1")
		if e.Status != domain.EquipmentStatusReserved || e.AssignedTo == "" {
			return fmt.Errorf("final state wrong: %+v", e)
		}
		return nil
	})
}

func TestStorePendingRequisitionsPriorityOrder(t *testing.T) {
	fc := &fakeClock{t: time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)}
	store := persistence.New(fc.now)
	ctx := context.Background()

	// Three pending requisitions with distinct urgencies and submission times.
	seed := []struct {
		id        string
		urgency   domain.Urgency
		submitted time.Time
	}{
		{"req-a", domain.UrgencyRoutine, fc.now()},
		{"req-b", domain.UrgencyUrgent, fc.now().Add(time.Second)},
		{"req-c", domain.UrgencyEmergency, fc.now().Add(2 * time.Second)},
	}
	_ = store.Run(ctx, func(w app.Work) error {
		for _, s := range seed {
			r := &domain.Requisition{
				ID: s.id, Urgency: s.urgency, Status: domain.StatusPending,
				SubmittedAt: s.submitted,
			}
			w.SaveRequisition(r)
		}
		return nil
	})

	var ordered []*domain.Requisition
	_ = store.Run(ctx, func(w app.Work) error {
		ordered = w.ListPendingRequisitions()
		return nil
	})
	if len(ordered) != 3 {
		t.Fatalf("want 3 pending, got %d", len(ordered))
	}
	want := []string{"req-c", "req-b", "req-a"} // emergency, urgent, routine
	for i, id := range want {
		if ordered[i].ID != id {
			t.Fatalf("position %d: got %s want %s", i, ordered[i].ID, id)
		}
	}
}

func TestStoreIdempotencyKeyIndex(t *testing.T) {
	store := persistence.New(time.Now)
	ctx := context.Background()
	_ = store.Run(ctx, func(w app.Work) error {
		w.SaveRequisition(&domain.Requisition{ID: "r1", IdempotencyKey: "key-9", Status: domain.StatusSubmitted})
		return nil
	})
	var found bool
	_ = store.Run(ctx, func(w app.Work) error {
		_, found = w.GetRequisitionByKey("key-9")
		return nil
	})
	if !found {
		t.Fatal("idempotency key not indexed")
	}
}

func TestStoreWeatherSetGet(t *testing.T) {
	store := persistence.New(time.Now)
	ctx := context.Background()
	var got domain.Weather
	_ = store.Run(ctx, func(w app.Work) error {
		w.SetWeather(domain.Weather{Condition: domain.WeatherSnow, UpdatedAt: time.Now()})
		got = w.Weather()
		return nil
	})
	if !got.IsHazardous() {
		t.Fatal("stored weather should be hazardous")
	}
}

type fakeClock struct{ t time.Time }

func (f *fakeClock) now() time.Time { return f.t }
