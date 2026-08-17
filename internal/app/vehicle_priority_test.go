package app_test

import (
	"context"
	"testing"
	"time"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
	"forestpatrol/internal/persistence"
)

// singleVehicleService builds a service whose station owns exactly one supply
// vehicle and two general gear packs, so two outbound requisitions must compete
// for transport.
func singleVehicleService(t *testing.T) (*app.Service, *fakeClock) {
	t.Helper()
	fc := &fakeClock{t: time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)}
	store := persistence.New(fc.now)
	store.Seed([]*domain.Equipment{
		{ID: "gear-1", Type: domain.EquipmentTypeGeneral, Status: domain.EquipmentStatusInStock, Station: "hq"},
		{ID: "gear-2", Type: domain.EquipmentTypeGeneral, Status: domain.EquipmentStatusInStock, Station: "hq"},
	}, []*domain.Vehicle{
		{ID: "veh-1", Name: "Supply Vehicle 1", Status: domain.VehicleStatusAvailable},
	})
	return app.NewService(store, fc.now, seqID()), fc
}

func outboundReq(t *testing.T, svc *app.Service, ctx context.Context, team string, urgency domain.Urgency) app.RequisitionView {
	t.Helper()
	r, err := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{
		TeamID: team, LeaderID: "leader-" + team, TargetStation: "north",
		EquipmentType: domain.EquipmentTypeGeneral, Quantity: 1, Urgency: urgency,
	})
	if err != nil {
		t.Fatalf("submit %s: %v", team, err)
	}
	if _, err := svc.VerifyRequisition(ctx, r.ID); err != nil {
		t.Fatalf("verify %s: %v", team, err)
	}
	v, err := svc.RegisterOutbound(ctx, r.ID, "leader-"+team)
	if err != nil {
		t.Fatalf("outbound %s: %v", team, err)
	}
	if v.VehicleID != "" {
		t.Fatalf("%s should still be waiting for transport, got vehicle %s", team, v.VehicleID)
	}
	return r
}

// TestFreeVehicleGoesToHighestPriorityRequisition leaves the station with one
// free vehicle and two outbound requisitions waiting for transport. The single
// vehicle must go to the more urgent request, and on equal urgency to the one
// submitted first.
func TestFreeVehicleGoesToHighestPriorityRequisition(t *testing.T) {
	t.Run("urgency decides", func(t *testing.T) {
		svc, fc := singleVehicleService(t)
		ctx := context.Background()

		routine := outboundReq(t, svc, ctx, "team-routine", domain.UrgencyRoutine)
		fc.advance(time.Minute)
		emergency := outboundReq(t, svc, ctx, "team-emergency", domain.UrgencyEmergency)

		n, err := svc.AssignAvailableVehicles(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("vehicles assigned = %d, want 1 (only one vehicle is free)", n)
		}
		gotEmergency, _ := svc.GetRequisition(ctx, emergency.ID)
		gotRoutine, _ := svc.GetRequisition(ctx, routine.ID)
		if gotEmergency.VehicleID != "veh-1" {
			t.Fatalf("emergency requisition got vehicle %q, want veh-1", gotEmergency.VehicleID)
		}
		if gotRoutine.VehicleID != "" {
			t.Fatalf("routine requisition got vehicle %q, want none", gotRoutine.VehicleID)
		}
	})

	t.Run("earlier submission wins on equal urgency", func(t *testing.T) {
		svc, fc := singleVehicleService(t)
		ctx := context.Background()

		first := outboundReq(t, svc, ctx, "team-first", domain.UrgencyUrgent)
		fc.advance(time.Minute)
		second := outboundReq(t, svc, ctx, "team-second", domain.UrgencyUrgent)

		if _, err := svc.AssignAvailableVehicles(ctx); err != nil {
			t.Fatal(err)
		}
		gotFirst, _ := svc.GetRequisition(ctx, first.ID)
		gotSecond, _ := svc.GetRequisition(ctx, second.ID)
		if gotFirst.VehicleID != "veh-1" {
			t.Fatalf("earlier requisition got vehicle %q, want veh-1", gotFirst.VehicleID)
		}
		if gotSecond.VehicleID != "" {
			t.Fatalf("later requisition got vehicle %q, want none", gotSecond.VehicleID)
		}
	})
}
