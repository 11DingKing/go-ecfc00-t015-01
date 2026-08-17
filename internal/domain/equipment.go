package domain

import (
	"errors"
	"fmt"
	"time"
)

// EquipmentType categorises patrol gear. Valuable types are tracked
// individually and may only be signed out by the team leader in person.
type EquipmentType string

const (
	EquipmentTypeInfraredCamera EquipmentType = "infrared_camera"
	EquipmentTypeSatellitePhone EquipmentType = "satellite_phone"
	EquipmentTypeGeneral        EquipmentType = "general"
)

// IsValuable reports whether the type is individually tracked and may only be
// signed out by the team leader (e.g. infrared cameras).
func (t EquipmentType) IsValuable() bool { return t == EquipmentTypeInfraredCamera }

// LoanLimit returns the maximum continuous loan duration for the type and
// whether a limit applies. Satellite phones are capped at 48 hours.
func (t EquipmentType) LoanLimit() (time.Duration, bool) {
	if t == EquipmentTypeSatellitePhone {
		return 48 * time.Hour, true
	}
	return 0, false
}

// EquipmentStatus is the lifecycle state of a single asset.
type EquipmentStatus string

const (
	EquipmentStatusInStock     EquipmentStatus = "in_stock"
	EquipmentStatusReserved    EquipmentStatus = "reserved"
	EquipmentStatusOutbound    EquipmentStatus = "outbound"
	EquipmentStatusDeployed    EquipmentStatus = "deployed"
	EquipmentStatusUnderRepair EquipmentStatus = "under_repair"
	EquipmentStatusRetired     EquipmentStatus = "retired"
)

// Equipment is a uniquely identified patrol asset held by the warehouse.
type Equipment struct {
	ID         string
	Name       string
	Type       EquipmentType
	Status     EquipmentStatus
	Station    string
	AssignedTo string
}

var (
	ErrEquipmentNotInStock  = errors.New("equipment not in stock")
	ErrEquipmentNotReserved = errors.New("equipment not reserved")
)

// Reserve marks the equipment as allocated to a requisition.
func (e *Equipment) Reserve(reqID string) error {
	if e.Status != EquipmentStatusInStock {
		return fmt.Errorf("%w: %s is %s", ErrEquipmentNotInStock, e.ID, e.Status)
	}
	e.Status = EquipmentStatusReserved
	e.AssignedTo = reqID
	return nil
}

// Release returns reserved or outbound equipment to the shelf.
func (e *Equipment) Release() {
	e.Status = EquipmentStatusInStock
	e.AssignedTo = ""
}

// Outbound moves reserved equipment out of the warehouse.
func (e *Equipment) Outbound() error {
	if e.Status != EquipmentStatusReserved {
		return fmt.Errorf("%w: %s is %s", ErrEquipmentNotReserved, e.ID, e.Status)
	}
	e.Status = EquipmentStatusOutbound
	return nil
}

// RecallToReserved returns outbound equipment to the reserved state while
// keeping it allocated to its requisition (used when a delivery is rolled back).
func (e *Equipment) RecallToReserved() {
	e.Status = EquipmentStatusReserved
}

// Deploy marks equipment as in active use at a patrol station.
func (e *Equipment) Deploy() { e.Status = EquipmentStatusDeployed }

// MarkUnderRepair takes the asset out of service pending repair.
func (e *Equipment) MarkUnderRepair() { e.Status = EquipmentStatusUnderRepair }

// ReturnToStock places serviceable equipment back on the shelf.
func (e *Equipment) ReturnToStock() {
	e.Status = EquipmentStatusInStock
	e.AssignedTo = ""
}
