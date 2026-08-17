package domain_test

import (
	"testing"
	"time"

	"forestpatrol/internal/domain"
)

func TestUrgencyWeightOrdersBySeverity(t *testing.T) {
	if domain.UrgencyRoutine.Weight() >= domain.UrgencyUrgent.Weight() {
		t.Fatal("routine must rank below urgent")
	}
	if domain.UrgencyUrgent.Weight() >= domain.UrgencyEmergency.Weight() {
		t.Fatal("urgent must rank below emergency")
	}
}

func TestRequisitionTransitionAllowed(t *testing.T) {
	cases := []struct{ from, to domain.RequisitionStatus }{
		{domain.StatusSubmitted, domain.StatusVerified},
		{domain.StatusVerified, domain.StatusOutbound},
		{domain.StatusOutbound, domain.StatusInTransit},
		{domain.StatusInTransit, domain.StatusDelivered},
		{domain.StatusInTransit, domain.StatusVerified}, // rollback
		{domain.StatusDelivered, domain.StatusReturned},
	}
	for _, c := range cases {
		r := &domain.Requisition{Status: c.from}
		if err := r.CanTransitionTo(c.to); err != nil {
			t.Fatalf("%s -> %s: unexpected error %v", c.from, c.to, err)
		}
	}
}

func TestRequisitionTransitionForbidden(t *testing.T) {
	r := &domain.Requisition{Status: domain.StatusDelivered}
	if err := r.CanTransitionTo(domain.StatusInTransit); err == nil {
		t.Fatal("delivered -> in_transit must be forbidden")
	}
	r2 := &domain.Requisition{Status: domain.StatusReturned}
	if err := r2.CanTransitionTo(domain.StatusOutbound); err == nil {
		t.Fatal("terminal returned state must not transition")
	}
}

func TestRequisitionSameStatusIsIdempotent(t *testing.T) {
	r := &domain.Requisition{Status: domain.StatusVerified}
	if err := r.CanTransitionTo(domain.StatusVerified); err != nil {
		t.Fatalf("transition to current status should be allowed: %v", err)
	}
}

func TestEquipmentReserveReleaseOutbound(t *testing.T) {
	e := &domain.Equipment{ID: "e1", Status: domain.EquipmentStatusInStock}
	if err := e.Reserve("r1"); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if e.Status != domain.EquipmentStatusReserved || e.AssignedTo != "r1" {
		t.Fatalf("unexpected state %+v", e)
	}
	if err := e.Reserve("r2"); err == nil {
		t.Fatal("double reserve must fail")
	}
	if err := e.Outbound(); err != nil {
		t.Fatalf("outbound: %v", err)
	}
	e.RecallToReserved()
	if e.Status != domain.EquipmentStatusReserved {
		t.Fatalf("recall: %s", e.Status)
	}
	e.ReturnToStock()
	if e.Status != domain.EquipmentStatusInStock || e.AssignedTo != "" {
		t.Fatalf("return to stock: %+v", e)
	}
}

func TestWeatherAndReturnDeadline(t *testing.T) {
	if !(domain.Weather{Condition: domain.WeatherSnow}).IsHazardous() {
		t.Fatal("snow must be hazardous")
	}
	if !(domain.Weather{Condition: domain.WeatherWind}).IsHazardous() {
		t.Fatal("wind must be hazardous")
	}
	if (domain.Weather{Condition: domain.WeatherClear}).IsHazardous() {
		t.Fatal("clear must not be hazardous")
	}
	noon := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	if !domain.BeforeDailyReturnWindow(noon) {
		t.Fatal("noon must be within the dispatch window")
	}
	late := time.Date(2026, 3, 15, 16, 30, 0, 0, time.UTC)
	if domain.BeforeDailyReturnWindow(late) {
		t.Fatal("16:30 must be outside the dispatch window")
	}
}

func TestBeatsUrgencyAndSubmissionTime(t *testing.T) {
	early := time.Now()
	later := early.Add(time.Hour)
	routine := &domain.Requisition{Urgency: domain.UrgencyRoutine, SubmittedAt: early}
	emergency := &domain.Requisition{Urgency: domain.UrgencyEmergency, SubmittedAt: later}
	if !emergency.Beats(routine) {
		t.Fatal("emergency must beat routine regardless of time")
	}
	a := &domain.Requisition{Urgency: domain.UrgencyUrgent, SubmittedAt: early}
	b := &domain.Requisition{Urgency: domain.UrgencyUrgent, SubmittedAt: later}
	if !a.Beats(b) {
		t.Fatal("earlier submission must win on equal urgency")
	}
	if b.Beats(a) {
		t.Fatal("later submission must not win on equal urgency")
	}
}

func TestEquipmentTypeValuableAndLoanLimit(t *testing.T) {
	if !domain.EquipmentTypeInfraredCamera.IsValuable() {
		t.Fatal("infrared camera must be valuable")
	}
	if domain.EquipmentTypeSatellitePhone.IsValuable() {
		t.Fatal("satellite phone is not valuable in the leader-signout sense")
	}
	if limit, ok := domain.EquipmentTypeSatellitePhone.LoanLimit(); !ok || limit != 48*time.Hour {
		t.Fatalf("satellite phone loan limit = %v ok=%v", limit, ok)
	}
	if _, ok := domain.EquipmentTypeGeneral.LoanLimit(); ok {
		t.Fatal("general equipment must have no loan limit")
	}
}
