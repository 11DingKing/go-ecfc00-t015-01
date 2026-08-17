package domain

import (
	"errors"
	"fmt"
	"time"
)

// Urgency grades how time-critical a requisition is. Higher urgency wins
// scarce-resource disputes, with submission time as the tie-breaker.
type Urgency string

const (
	UrgencyRoutine   Urgency = "routine"
	UrgencyUrgent    Urgency = "urgent"
	UrgencyEmergency Urgency = "emergency"
)

// Weight ranks urgency for conflict resolution (higher wins).
func (u Urgency) Weight() int {
	switch u {
	case UrgencyEmergency:
		return 3
	case UrgencyUrgent:
		return 2
	default:
		return 1
	}
}

// RequisitionStatus is the state of a patrol supply request.
type RequisitionStatus string

const (
	StatusSubmitted RequisitionStatus = "submitted"
	StatusPending   RequisitionStatus = "pending"
	StatusVerified  RequisitionStatus = "verified"
	StatusOutbound  RequisitionStatus = "outbound"
	StatusInTransit RequisitionStatus = "in_transit"
	StatusDelivered RequisitionStatus = "delivered"
	StatusReturned  RequisitionStatus = "returned"
	StatusCancelled RequisitionStatus = "cancelled"
)

// IsTerminal reports whether no further transitions are possible.
func (s RequisitionStatus) IsTerminal() bool {
	return s == StatusReturned || s == StatusCancelled
}

// Requisition is the aggregate tracking a single patrol supply request from
// submission through return.
type Requisition struct {
	ID                string
	IdempotencyKey    string
	TeamID            string
	LeaderID          string
	SignatoryID       string
	TargetStation     string
	EquipmentType     EquipmentType
	EquipmentID       string
	Quantity          int
	Urgency           Urgency
	Status            RequisitionStatus
	SubmittedAt       time.Time
	VerifiedAt        time.Time
	OutboundAt        time.Time
	InTransitAt       time.Time
	DeliveredAt       time.Time
	ReturnedAt        time.Time
	VehicleID         string
	LoanDueAt         time.Time
	Damaged           bool
	DamagePhotos      []string
	DamageNote        string
	RolledBackAt      time.Time
	ReassignmentDueAt time.Time
	Version           int
}

var ErrInvalidTransition = errors.New("invalid requisition transition")

// CanTransitionTo validates a state change. A no-op transition to the current
// state is always allowed, which makes operations idempotent.
func (r *Requisition) CanTransitionTo(to RequisitionStatus) error {
	if r.Status == to {
		return nil
	}
	allowed := map[RequisitionStatus][]RequisitionStatus{
		StatusSubmitted: {StatusVerified, StatusPending, StatusCancelled},
		StatusPending:   {StatusVerified, StatusCancelled},
		StatusVerified:  {StatusOutbound, StatusPending, StatusCancelled},
		StatusOutbound:  {StatusInTransit, StatusVerified, StatusCancelled},
		StatusInTransit: {StatusDelivered, StatusVerified, StatusCancelled},
		StatusDelivered: {StatusReturned, StatusCancelled},
	}
	for _, s := range allowed[r.Status] {
		if s == to {
			return nil
		}
	}
	return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, r.Status, to)
}

// Beats reports whether this requisition should win a scarce-resource dispute
// against other. Higher urgency wins; ties break by earlier submission time.
func (r *Requisition) Beats(other *Requisition) bool {
	if r.Urgency.Weight() != other.Urgency.Weight() {
		return r.Urgency.Weight() > other.Urgency.Weight()
	}
	return r.SubmittedAt.Before(other.SubmittedAt)
}

// RequiresLeaderSignout reports whether only the team leader may sign.
func (r *Requisition) RequiresLeaderSignout() bool { return r.EquipmentType.IsValuable() }

// AwaitingVehicle reports whether the requisition is outbound but still needs
// a vehicle to be assigned.
func (r *Requisition) AwaitingVehicle() bool {
	return r.Status == StatusOutbound && r.VehicleID == ""
}
