package scheduler_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
	"forestpatrol/internal/persistence"
	"forestpatrol/internal/scheduler"
)

type fakeClock struct{ t time.Time }

func (f *fakeClock) now() time.Time          { return f.t }
func (f *fakeClock) advance(d time.Duration) { f.t = f.t.Add(d) }

func seqID() app.IDGen {
	var n int
	return func(prefix string) string {
		n++
		return fmt.Sprintf("%s-%d", prefix, n)
	}
}

func newService(t *testing.T) (*app.Service, *scheduler.Scheduler, *fakeClock) {
	t.Helper()
	fc := &fakeClock{t: time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)}
	store := persistence.New(fc.now)
	store.Seed([]*domain.Equipment{
		{ID: "cam-1", Type: domain.EquipmentTypeInfraredCamera, Status: domain.EquipmentStatusInStock, Station: "hq"},
		{ID: "phone-1", Type: domain.EquipmentTypeSatellitePhone, Status: domain.EquipmentStatusInStock, Station: "hq"},
		{ID: "gear-1", Type: domain.EquipmentTypeGeneral, Status: domain.EquipmentStatusInStock, Station: "hq"},
	}, []*domain.Vehicle{
		{ID: "veh-1", Status: domain.VehicleStatusAvailable},
	})
	svc := app.NewService(store, fc.now, seqID())
	return svc, scheduler.New(svc, time.Hour), fc
}

func dispatchInTransit(svc *app.Service, ctx context.Context, team string, urgency domain.Urgency) app.RequisitionView {
	r, _ := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{
		TeamID: team, LeaderID: "leader-" + team, TargetStation: "north",
		EquipmentType: domain.EquipmentTypeGeneral, Quantity: 1, Urgency: urgency,
	})
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-"+team)
	svc.AssignVehicle(ctx, r.ID, "veh-1")
	svc.StartDelivery(ctx, r.ID)
	return r
}

func TestGenerateDueRepairOrders(t *testing.T) {
	svc, sched, _ := newService(t)
	ctx := context.Background()
	r := dispatchInTransit(svc, ctx, "team-1", domain.UrgencyRoutine)
	svc.MarkDelivered(ctx, r.ID)
	svc.AcceptReturn(ctx, r.ID, app.AcceptReturnInput{
		Damaged: true, DamagePhotos: []string{"p"}, DamageNote: "broken",
	})
	sum, err := sched.Tick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum.RepairOrdersCreated != 1 {
		t.Fatalf("repair orders created=%d want 1", sum.RepairOrdersCreated)
	}
	reqs, _ := svc.ListRepairRequests(ctx)
	if reqs[0].Status != string(domain.RepairStatusOrdered) {
		t.Fatalf("request status=%s want ordered", reqs[0].Status)
	}
	// Idempotent: a second tick creates no new orders.
	sum2, _ := sched.Tick(ctx)
	if sum2.RepairOrdersCreated != 0 {
		t.Fatalf("second tick created=%d want 0", sum2.RepairOrdersCreated)
	}
}

func TestRepairSLAViolation(t *testing.T) {
	svc, _, fc := newService(t)
	ctx := context.Background()
	r := dispatchInTransit(svc, ctx, "team-1", domain.UrgencyRoutine)
	svc.MarkDelivered(ctx, r.ID)
	svc.AcceptReturn(ctx, r.ID, app.AcceptReturnInput{
		Damaged: true, DamagePhotos: []string{"p"}, DamageNote: "broken",
	})
	// Do NOT generate the work order; advance past the 24h SLA.
	fc.advance(25 * time.Hour)
	violations, err := svc.AuditRepairSLA(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 {
		t.Fatalf("want 1 SLA violation, got %d", len(violations))
	}
	if violations[0].OverdueBy <= 0 {
		t.Fatal("overdue duration should be positive")
	}
}

func TestReassignStalledDeliveryOverdue(t *testing.T) {
	svc, sched, fc := newService(t)
	ctx := context.Background()
	r := dispatchInTransit(svc, ctx, "team-1", domain.UrgencyRoutine)
	svc.ReportBreakdown(ctx, r.ID)
	// Only one vehicle, now broken; no spare available for reassignment.
	fc.advance(31 * time.Minute)
	sum, err := sched.Tick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, res := range sum.Reassignments {
		if res.RequisitionID == r.ID {
			if res.Reassigned {
				t.Fatal("expected no reassignment with no spare vehicle")
			}
			if !res.Overdue {
				t.Fatal("expected reassignment to be flagged overdue after 30 minutes")
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("reassignment result for %s not found in %+v", r.ID, sum.Reassignments)
	}
}

func TestOverdueLoanAudit(t *testing.T) {
	svc, sched, fc := newService(t)
	ctx := context.Background()
	r, _ := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{
		TeamID: "team-1", LeaderID: "leader-1", TargetStation: "north",
		EquipmentType: domain.EquipmentTypeSatellitePhone, Quantity: 1, Urgency: domain.UrgencyRoutine,
	})
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	svc.AssignVehicle(ctx, r.ID, "veh-1")
	svc.StartDelivery(ctx, r.ID)
	svc.MarkDelivered(ctx, r.ID)
	// Loan due 48h after outbound; advance 49h.
	fc.advance(49 * time.Hour)
	sum, _ := sched.Tick(ctx)
	if len(sum.OverdueLoans) != 1 {
		t.Fatalf("want 1 overdue loan, got %d", len(sum.OverdueLoans))
	}
}

func TestVehicleReturnAudit(t *testing.T) {
	svc, sched, fc := newService(t)
	ctx := context.Background()
	dispatchInTransit(svc, ctx, "team-1", domain.UrgencyRoutine)
	fc.advance(8 * time.Hour) // 09:00 -> 17:00, past the 16:00 return deadline
	sum, _ := sched.Tick(ctx)
	if len(sum.VehicleReturnViolations) == 0 {
		t.Fatal("want at least one vehicle return violation past 16:00")
	}
}

func TestSchedulerStartStop(t *testing.T) {
	_, sched, _ := newService(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sched.Start(ctx)
	// A quick tick should not panic and Stop should return promptly.
	_, _ = sched.Tick(ctx)
	sched.Stop()
}
