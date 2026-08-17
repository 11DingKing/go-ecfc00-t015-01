package app_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
	"forestpatrol/internal/persistence"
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

func newTestService(t *testing.T) (*app.Service, *fakeClock) {
	t.Helper()
	fc := &fakeClock{t: time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)}
	store := persistence.New(fc.now)
	store.Seed([]*domain.Equipment{
		{ID: "cam-1", Name: "Infrared Camera 1", Type: domain.EquipmentTypeInfraredCamera, Status: domain.EquipmentStatusInStock, Station: "hq"},
		{ID: "phone-1", Name: "Satellite Phone 1", Type: domain.EquipmentTypeSatellitePhone, Status: domain.EquipmentStatusInStock, Station: "hq"},
		{ID: "gear-1", Name: "Patrol Gear 1", Type: domain.EquipmentTypeGeneral, Status: domain.EquipmentStatusInStock, Station: "hq"},
	}, []*domain.Vehicle{
		{ID: "veh-1", Name: "Supply Vehicle 1", Status: domain.VehicleStatusAvailable},
		{ID: "veh-2", Name: "Supply Vehicle 2", Status: domain.VehicleStatusAvailable},
	})
	return app.NewService(store, fc.now, seqID()), fc
}

func submitGeneral(svc *app.Service, ctx context.Context, team string) app.RequisitionView {
	r, err := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{
		TeamID: team, LeaderID: "leader-" + team, TargetStation: "north",
		EquipmentType: domain.EquipmentTypeGeneral, Quantity: 1, Urgency: domain.UrgencyRoutine,
	})
	if err != nil {
		panic(err)
	}
	return r
}

func TestSubmitRejectsInvalidInput(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	_, err := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{
		TeamID: "t", LeaderID: "l", TargetStation: "n",
		EquipmentType: domain.EquipmentTypeGeneral, Quantity: 0, Urgency: domain.UrgencyRoutine,
	})
	if !errors.Is(err, app.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func TestSubmitAndVerifyAllocatesEquipment(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	if r.Status != string(domain.StatusSubmitted) {
		t.Fatalf("status=%s want submitted", r.Status)
	}
	v, err := svc.VerifyRequisition(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != string(domain.StatusVerified) || v.EquipmentID != "gear-1" {
		t.Fatalf("unexpected verified view %+v", v)
	}
}

func TestIdempotentSubmitByKey(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	in := app.SubmitRequisitionInput{
		IdempotencyKey: "key-1", TeamID: "t", LeaderID: "l", TargetStation: "n",
		EquipmentType: domain.EquipmentTypeGeneral, Quantity: 1, Urgency: domain.UrgencyRoutine,
	}
	a, err := svc.SubmitRequisition(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.SubmitRequisition(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID {
		t.Fatalf("idempotent submit returned different ids: %s vs %s", a.ID, b.ID)
	}
}

func TestValuableEquipmentRequiresLeaderSignout(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r, _ := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{
		TeamID: "team-1", LeaderID: "leader-1", TargetStation: "north",
		EquipmentType: domain.EquipmentTypeInfraredCamera, Quantity: 1, Urgency: domain.UrgencyRoutine,
	})
	if _, err := svc.VerifyRequisition(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	_, err := svc.RegisterOutbound(ctx, r.ID, "ranger-99")
	if !errors.Is(err, app.ErrValuableSignout) {
		t.Fatalf("want ErrValuableSignout, got %v", err)
	}
	v, err := svc.RegisterOutbound(ctx, r.ID, "leader-1")
	if err != nil {
		t.Fatal(err)
	}
	if v.SignatoryID != "leader-1" {
		t.Fatalf("signatory=%s want leader-1", v.SignatoryID)
	}
}

func TestSatellitePhoneLoanDueAtFortyEightHours(t *testing.T) {
	svc, fc := newTestService(t)
	ctx := context.Background()
	r, _ := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{
		TeamID: "team-1", LeaderID: "leader-1", TargetStation: "north",
		EquipmentType: domain.EquipmentTypeSatellitePhone, Quantity: 1, Urgency: domain.UrgencyRoutine,
	})
	svc.VerifyRequisition(ctx, r.ID)
	v, _ := svc.RegisterOutbound(ctx, r.ID, "leader-1")
	want := fc.now().Add(48 * time.Hour)
	if !v.LoanDueAt.Equal(want) {
		t.Fatalf("loan due=%v want %v", v.LoanDueAt, want)
	}
}

func TestConflictResolutionUrgencyWins(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	a, _ := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{TeamID: "team-a", LeaderID: "la", TargetStation: "n", EquipmentType: domain.EquipmentTypeInfraredCamera, Quantity: 1, Urgency: domain.UrgencyRoutine})
	b, _ := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{TeamID: "team-b", LeaderID: "lb", TargetStation: "n", EquipmentType: domain.EquipmentTypeInfraredCamera, Quantity: 1, Urgency: domain.UrgencyEmergency})
	if _, err := svc.VerifyRequisition(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	vb, err := svc.VerifyRequisition(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if vb.Status != string(domain.StatusVerified) || vb.EquipmentID != "cam-1" {
		t.Fatalf("emergency team b should have won the camera: %+v", vb)
	}
	va, _ := svc.GetRequisition(ctx, a.ID)
	if va.Status != string(domain.StatusPending) {
		t.Fatalf("routine team a should be queued: %s", va.Status)
	}
}

func TestConflictResolutionSubmissionTimeTiebreak(t *testing.T) {
	svc, fc := newTestService(t)
	ctx := context.Background()
	a, _ := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{TeamID: "team-a", LeaderID: "la", TargetStation: "n", EquipmentType: domain.EquipmentTypeInfraredCamera, Quantity: 1, Urgency: domain.UrgencyUrgent})
	fc.advance(time.Second)
	b, _ := svc.SubmitRequisition(ctx, app.SubmitRequisitionInput{TeamID: "team-b", LeaderID: "lb", TargetStation: "n", EquipmentType: domain.EquipmentTypeInfraredCamera, Quantity: 1, Urgency: domain.UrgencyUrgent})
	// Verify the later submission first so it initially holds the camera.
	svc.VerifyRequisition(ctx, b.ID)
	svc.VerifyRequisition(ctx, a.ID)
	va, _ := svc.GetRequisition(ctx, a.ID)
	vb, _ := svc.GetRequisition(ctx, b.ID)
	if va.Status != string(domain.StatusVerified) || va.EquipmentID != "cam-1" {
		t.Fatalf("earlier submission a should hold camera: %+v", va)
	}
	if vb.Status != string(domain.StatusPending) {
		t.Fatalf("later submission b should be queued: %s", vb.Status)
	}
}

func TestWeatherHazardousBlocksDispatch(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	if _, err := svc.UpdateWeather(ctx, domain.WeatherSnow); err != nil {
		t.Fatal(err)
	}
	_, err := svc.AssignVehicle(ctx, r.ID, "veh-1")
	if !errors.Is(err, app.ErrHazardousWeather) {
		t.Fatalf("want ErrHazardousWeather, got %v", err)
	}
}

func TestDispatchAfterReturnDeadlineBlocked(t *testing.T) {
	svc, fc := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	fc.advance(7*time.Hour + 30*time.Minute) // 09:00 -> 16:30
	_, err := svc.AssignVehicle(ctx, r.ID, "veh-1")
	if !errors.Is(err, app.ErrAfterReturnDeadline) {
		t.Fatalf("want ErrAfterReturnDeadline, got %v", err)
	}
}

func TestFullHappyPathDeliveryAndReturn(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	if _, err := svc.AssignVehicle(ctx, r.ID, "veh-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartDelivery(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MarkDelivered(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	v, err := svc.AcceptReturn(ctx, r.ID, app.AcceptReturnInput{Damaged: false})
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != string(domain.StatusReturned) {
		t.Fatalf("status=%s want returned", v.Status)
	}
	// Vehicle must be back in the pool.
	vehicles, _ := svc.ListVehicles(ctx)
	for _, vh := range vehicles {
		if vh.ID == "veh-1" && vh.Status != string(domain.VehicleStatusAvailable) {
			t.Fatalf("vehicle not released after return: %s", vh.Status)
		}
	}
}

func TestAcceptReturnDamagedCreatesRepairRequest(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	svc.AssignVehicle(ctx, r.ID, "veh-1")
	svc.StartDelivery(ctx, r.ID)
	svc.MarkDelivered(ctx, r.ID)
	v, err := svc.AcceptReturn(ctx, r.ID, app.AcceptReturnInput{
		Damaged: true, DamagePhotos: []string{"pic1", "pic2"}, DamageNote: "cracked housing",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !v.Damaged || v.Status != string(domain.StatusReturned) {
		t.Fatalf("unexpected return view %+v", v)
	}
	reqs, _ := svc.ListRepairRequests(ctx)
	if len(reqs) != 1 {
		t.Fatalf("want 1 repair request, got %d", len(reqs))
	}
	if reqs[0].Status != string(domain.RepairStatusReported) {
		t.Fatalf("repair status=%s", reqs[0].Status)
	}
}

func TestAcceptReturnDamagedRequiresPhotosAndNote(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	svc.AssignVehicle(ctx, r.ID, "veh-1")
	svc.StartDelivery(ctx, r.ID)
	svc.MarkDelivered(ctx, r.ID)
	_, err := svc.AcceptReturn(ctx, r.ID, app.AcceptReturnInput{Damaged: true})
	if !errors.Is(err, app.ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for damaged return without photos/note, got %v", err)
	}
}

func TestBreakdownRollsBackAndReassigns(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	svc.AssignVehicle(ctx, r.ID, "veh-1")
	svc.StartDelivery(ctx, r.ID)
	v, err := svc.ReportBreakdown(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A spare vehicle exists, so immediate reassignment to veh-2 should occur.
	if v.Status != string(domain.StatusOutbound) || v.VehicleID != "veh-2" {
		t.Fatalf("expected reassignment to veh-2, got %+v", v)
	}
	if !v.ReassignmentDueAt.IsZero() {
		t.Fatal("reassignment deadline should be cleared after success")
	}
}

func TestWeatherChangeRollsBackInTransit(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	svc.AssignVehicle(ctx, r.ID, "veh-1")
	svc.StartDelivery(ctx, r.ID)
	if _, err := svc.UpdateWeather(ctx, domain.WeatherWind); err != nil {
		t.Fatal(err)
	}
	v, _ := svc.GetRequisition(ctx, r.ID)
	if v.Status != string(domain.StatusVerified) {
		t.Fatalf("status=%s want verified after rollback", v.Status)
	}
	if v.VehicleID != "" {
		t.Fatalf("vehicle should be released, got %s", v.VehicleID)
	}
	if v.ReassignmentDueAt.IsZero() {
		t.Fatal("reassignment SLA should be set after weather rollback")
	}
}

func TestCancelRequisitionReleasesResources(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	svc.VerifyRequisition(ctx, r.ID)
	svc.RegisterOutbound(ctx, r.ID, "leader-1")
	svc.AssignVehicle(ctx, r.ID, "veh-1")
	v, err := svc.CancelRequisition(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != string(domain.StatusCancelled) {
		t.Fatalf("status=%s", v.Status)
	}
	equip, _ := svc.ListEquipment(ctx)
	for _, e := range equip {
		if e.ID == "gear-1" && e.Status != string(domain.EquipmentStatusInStock) {
			t.Fatalf("equipment not released: %s", e.Status)
		}
	}
}

func TestIdempotentVerifyAndOutbound(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	v1, _ := svc.VerifyRequisition(ctx, r.ID)
	v2, _ := svc.VerifyRequisition(ctx, r.ID)
	if v1.EquipmentID != v2.EquipmentID || v2.Status != string(domain.StatusVerified) {
		t.Fatal("repeated verify should be idempotent")
	}
	o1, _ := svc.RegisterOutbound(ctx, r.ID, "leader-1")
	o2, _ := svc.RegisterOutbound(ctx, r.ID, "leader-1")
	if o1.Status != o2.Status {
		t.Fatal("repeated outbound should be idempotent")
	}
}

func TestInvalidTransitionError(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	r := submitGeneral(svc, ctx, "team-1")
	// Cannot deliver a requisition that has not been dispatched.
	_, err := svc.StartDelivery(ctx, r.ID)
	if !errors.Is(err, app.ErrInvalidTransition) {
		t.Fatalf("want ErrInvalidTransition, got %v", err)
	}
}
