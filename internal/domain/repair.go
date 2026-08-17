package domain

import (
	"errors"
	"time"
)

// RepairStatus tracks a damage report through to a generated work order.
type RepairStatus string

const (
	RepairStatusReported RepairStatus = "reported"
	RepairStatusOrdered  RepairStatus = "ordered"
	RepairStatusClosed   RepairStatus = "closed"
)

// RepairRequest is raised when returned equipment is found damaged. A work
// order must be generated from it within RepairOrderSLA.
type RepairRequest struct {
	ID            string
	EquipmentID   string
	RequisitionID string
	ReportedAt    time.Time
	Photos        []string
	Note          string
	Status        RepairStatus
	OrderID       string
}

// RepairOrder is the maintenance work order derived from a repair request.
type RepairOrder struct {
	ID          string
	RequestID   string
	EquipmentID string
	CreatedAt   time.Time
	Status      string
}

var (
	ErrRepairRequestNotFound = errors.New("repair request not found")
	ErrRepairOrderExists     = errors.New("repair order already exists")
)

// RepairOrderSLA is the maximum time after a report to generate a work order.
const RepairOrderSLA = 24 * time.Hour

// ReassignmentSLA is the maximum time to re-dispatch after a delivery failure.
const ReassignmentSLA = 30 * time.Minute
