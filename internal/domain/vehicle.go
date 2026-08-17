package domain

import (
	"errors"
	"fmt"
	"time"
)

// VehicleStatus is the operational state of a supply vehicle.
type VehicleStatus string

const (
	VehicleStatusAvailable VehicleStatus = "available"
	VehicleStatusAssigned  VehicleStatus = "assigned"
	VehicleStatusInTransit VehicleStatus = "in_transit"
	VehicleStatusBroken    VehicleStatus = "broken"
)

// Vehicle delivers equipment between the warehouse and patrol stations.
type Vehicle struct {
	ID         string
	Name       string
	Status     VehicleStatus
	AssignedTo string
	AssignedAt time.Time
	DepartedAt time.Time
}

var ErrVehicleUnavailable = errors.New("vehicle unavailable")

// Assign reserves the vehicle for a requisition at the given time.
func (v *Vehicle) Assign(reqID string, at time.Time) error {
	if v.Status != VehicleStatusAvailable {
		return fmt.Errorf("%w: %s is %s", ErrVehicleUnavailable, v.ID, v.Status)
	}
	v.Status = VehicleStatusAssigned
	v.AssignedTo = reqID
	v.AssignedAt = at
	return nil
}

// Depart marks the vehicle as en route.
func (v *Vehicle) Depart(at time.Time) {
	v.Status = VehicleStatusInTransit
	v.DepartedAt = at
}

// Release returns the vehicle to the available pool.
func (v *Vehicle) Release() {
	v.Status = VehicleStatusAvailable
	v.AssignedTo = ""
	v.AssignedAt = time.Time{}
	v.DepartedAt = time.Time{}
}

// MarkBroken takes the vehicle out of service.
func (v *Vehicle) MarkBroken() { v.Status = VehicleStatusBroken }

// WeatherCondition describes the ambient conditions affecting dispatch.
type WeatherCondition string

const (
	WeatherClear WeatherCondition = "clear"
	WeatherSnow  WeatherCondition = "snow"
	WeatherWind  WeatherCondition = "wind"
)

// IsHazardous reports whether a condition forbids vehicle dispatch.
func (c WeatherCondition) IsHazardous() bool {
	return c == WeatherSnow || c == WeatherWind
}

// Weather is the current ambient condition recorded at the station.
type Weather struct {
	Condition WeatherCondition
	UpdatedAt time.Time
}

// IsHazardous reports whether vehicles must not operate.
func (w Weather) IsHazardous() bool { return w.Condition.IsHazardous() }

// DailyReturnDeadline returns 16:00 on the day of t, the latest a vehicle may
// be away from the station before it must have returned.
func DailyReturnDeadline(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 16, 0, 0, 0, t.Location())
}

// BeforeDailyReturnWindow reports whether a vehicle may still be dispatched on
// the day of t, i.e. before the 16:00 return deadline.
func BeforeDailyReturnWindow(t time.Time) bool {
	return t.Before(DailyReturnDeadline(t))
}
