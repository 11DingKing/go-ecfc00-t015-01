package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"forestpatrol/internal/domain"
)

// Work is the unit-of-work handle handed to a transaction. All operations on
// it run under the store's write lock, so a transaction body is atomic.
type Work interface {
	Now() time.Time
	Weather() domain.Weather
	SetWeather(domain.Weather)

	GetEquipment(string) (*domain.Equipment, bool)
	ListEquipmentByType(domain.EquipmentType) []*domain.Equipment
	ListEquipment() []*domain.Equipment
	SaveEquipment(*domain.Equipment)

	GetRequisition(string) (*domain.Requisition, bool)
	GetRequisitionByKey(string) (*domain.Requisition, bool)
	SaveRequisition(*domain.Requisition)
	ListRequisitions() []*domain.Requisition
	ListRequisitionsByStatus(domain.RequisitionStatus) []*domain.Requisition
	ListPendingRequisitions() []*domain.Requisition
	ListOutboundAwaitingVehicle() []*domain.Requisition

	GetVehicle(string) (*domain.Vehicle, bool)
	ListAvailableVehicles() []*domain.Vehicle
	ListVehicles() []*domain.Vehicle
	SaveVehicle(*domain.Vehicle)

	GetRepairRequest(string) (*domain.RepairRequest, bool)
	SaveRepairRequest(*domain.RepairRequest)
	ListRepairRequests() []*domain.RepairRequest
	ListRepairRequestsByStatus(domain.RepairStatus) []*domain.RepairRequest
	SaveRepairOrder(*domain.RepairOrder)
	GetRepairOrder(string) (*domain.RepairOrder, bool)
	GetRepairOrderByRequest(string) (*domain.RepairOrder, bool)
}

// Store is the persistence port the application depends on.
type Store interface {
	Run(context.Context, func(Work) error) error
}

// Clock returns the current time. Inject a fake in tests.
type Clock func() time.Time

// IDGen generates unique identifiers with a type prefix.
type IDGen func(prefix string) string

// Service orchestrates patrol supply use cases.
type Service struct {
	store Store
	clock Clock
	id    IDGen
}

// NewService wires the service with its dependencies.
func NewService(store Store, clock Clock, id IDGen) *Service {
	if clock == nil {
		clock = time.Now
	}
	if id == nil {
		id = defaultID
	}
	return &Service{store: store, clock: clock, id: id}
}

func (s *Service) now() time.Time { return s.clock() }

func defaultID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

// Sentinel errors mapped by the transport layer to HTTP status codes.
var (
	ErrInvalidInput        = errors.New("invalid input")
	ErrNotFound            = errors.New("not found")
	ErrInvalidTransition   = domain.ErrInvalidTransition
	ErrConflict            = errors.New("resource conflict")
	ErrValuableSignout     = errors.New("valuable equipment may only be signed out by the team leader")
	ErrHazardousWeather    = errors.New("dispatch forbidden in hazardous weather")
	ErrAfterReturnDeadline = errors.New("dispatch forbidden after the 16:00 return deadline")
	ErrNoVehicleAvailable  = errors.New("no vehicle available")
	ErrLostConflict        = errors.New("requisition queued after losing a resource conflict")
)

// --- View types -----------------------------------------------------------

type RequisitionView struct {
	ID                string    `json:"id"`
	TeamID            string    `json:"team_id"`
	LeaderID          string    `json:"leader_id"`
	SignatoryID       string    `json:"signatory_id,omitempty"`
	TargetStation     string    `json:"target_station"`
	EquipmentType     string    `json:"equipment_type"`
	EquipmentID       string    `json:"equipment_id,omitempty"`
	Quantity          int       `json:"quantity"`
	Urgency           string    `json:"urgency"`
	Status            string    `json:"status"`
	SubmittedAt       time.Time `json:"submitted_at"`
	VehicleID         string    `json:"vehicle_id,omitempty"`
	LoanDueAt         time.Time `json:"loan_due_at,omitempty"`
	Damaged           bool      `json:"damaged"`
	RolledBackAt      time.Time `json:"rolled_back_at,omitempty"`
	ReassignmentDueAt time.Time `json:"reassignment_due_at,omitempty"`
}

type EquipmentView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Status     string `json:"status"`
	Station    string `json:"station"`
	AssignedTo string `json:"assigned_to,omitempty"`
}

type VehicleView struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	AssignedTo string    `json:"assigned_to,omitempty"`
	DepartedAt time.Time `json:"departed_at,omitempty"`
}

type WeatherView struct {
	Condition string    `json:"condition"`
	UpdatedAt time.Time `json:"updated_at"`
}

type RepairRequestView struct {
	ID          string    `json:"id"`
	EquipmentID string    `json:"equipment_id"`
	ReportedAt  time.Time `json:"reported_at"`
	Status      string    `json:"status"`
	OrderID     string    `json:"order_id,omitempty"`
}

type RepairOrderView struct {
	ID          string    `json:"id"`
	RequestID   string    `json:"request_id"`
	EquipmentID string    `json:"equipment_id"`
	CreatedAt   time.Time `json:"created_at"`
	Status      string    `json:"status"`
}

type RepairSLAViolation struct {
	RequestID   string        `json:"request_id"`
	EquipmentID string        `json:"equipment_id"`
	ReportedAt  time.Time     `json:"reported_at"`
	OverdueBy   time.Duration `json:"overdue_by"`
}

type OverdueLoan struct {
	RequisitionID string        `json:"requisition_id"`
	EquipmentID   string        `json:"equipment_id"`
	DueAt         time.Time     `json:"due_at"`
	OverdueBy     time.Duration `json:"overdue_by"`
}

type VehicleReturnViolation struct {
	VehicleID  string    `json:"vehicle_id"`
	AssignedTo string    `json:"assigned_to"`
	Deadline   time.Time `json:"deadline"`
}

type ReassignmentResult struct {
	RequisitionID string    `json:"requisition_id"`
	Reassigned    bool      `json:"reassigned"`
	VehicleID     string    `json:"vehicle_id,omitempty"`
	DueAt         time.Time `json:"due_at"`
	Overdue       bool      `json:"overdue"`
}

// --- Helpers --------------------------------------------------------------

func toRequisitionView(r *domain.Requisition) RequisitionView {
	return RequisitionView{
		ID:                r.ID,
		TeamID:            r.TeamID,
		LeaderID:          r.LeaderID,
		SignatoryID:       r.SignatoryID,
		TargetStation:     r.TargetStation,
		EquipmentType:     string(r.EquipmentType),
		EquipmentID:       r.EquipmentID,
		Quantity:          r.Quantity,
		Urgency:           string(r.Urgency),
		Status:            string(r.Status),
		SubmittedAt:       r.SubmittedAt,
		VehicleID:         r.VehicleID,
		LoanDueAt:         r.LoanDueAt,
		Damaged:           r.Damaged,
		RolledBackAt:      r.RolledBackAt,
		ReassignmentDueAt: r.ReassignmentDueAt,
	}
}

func toEquipmentView(e *domain.Equipment) EquipmentView {
	return EquipmentView{
		ID: e.ID, Name: e.Name, Type: string(e.Type),
		Status: string(e.Status), Station: e.Station, AssignedTo: e.AssignedTo,
	}
}

func toVehicleView(v *domain.Vehicle) VehicleView {
	return VehicleView{
		ID: v.ID, Name: v.Name, Status: string(v.Status),
		AssignedTo: v.AssignedTo, DepartedAt: v.DepartedAt,
	}
}

func toRepairRequestView(rr *domain.RepairRequest) RepairRequestView {
	return RepairRequestView{
		ID: rr.ID, EquipmentID: rr.EquipmentID, ReportedAt: rr.ReportedAt,
		Status: string(rr.Status), OrderID: rr.OrderID,
	}
}

// --- Inputs ---------------------------------------------------------------

type SubmitRequisitionInput struct {
	IdempotencyKey string               `json:"idempotency_key,omitempty"`
	TeamID         string               `json:"team_id"`
	LeaderID       string               `json:"leader_id"`
	TargetStation  string               `json:"target_station"`
	EquipmentType  domain.EquipmentType `json:"equipment_type"`
	Quantity       int                  `json:"quantity"`
	Urgency        domain.Urgency       `json:"urgency"`
}

type AcceptReturnInput struct {
	Damaged      bool     `json:"damaged"`
	DamagePhotos []string `json:"damage_photos"`
	DamageNote   string   `json:"damage_note"`
}

func (in SubmitRequisitionInput) validate() error {
	if in.TeamID == "" || in.LeaderID == "" || in.TargetStation == "" {
		return fmt.Errorf("%w: team, leader and target station are required", ErrInvalidInput)
	}
	if in.EquipmentType == "" {
		return fmt.Errorf("%w: equipment type is required", ErrInvalidInput)
	}
	if in.Quantity <= 0 {
		return fmt.Errorf("%w: quantity must be positive", ErrInvalidInput)
	}
	if in.Urgency == "" {
		return fmt.Errorf("%w: urgency is required", ErrInvalidInput)
	}
	return nil
}

// --- Use cases ------------------------------------------------------------

// SubmitRequisition records a patrol team leader's equipment request. It is
// idempotent when an IdempotencyKey is supplied: a repeated submit returns the
// original record.
func (s *Service) SubmitRequisition(ctx context.Context, in SubmitRequisitionInput) (RequisitionView, error) {
	if err := in.validate(); err != nil {
		return RequisitionView{}, err
	}
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		if in.IdempotencyKey != "" {
			if existing, ok := w.GetRequisitionByKey(in.IdempotencyKey); ok {
				view = toRequisitionView(existing)
				return nil
			}
		}
		r := &domain.Requisition{
			ID:             s.id("req"),
			IdempotencyKey: in.IdempotencyKey,
			TeamID:         in.TeamID,
			LeaderID:       in.LeaderID,
			TargetStation:  in.TargetStation,
			EquipmentType:  in.EquipmentType,
			Quantity:       in.Quantity,
			Urgency:        in.Urgency,
			Status:         domain.StatusSubmitted,
			SubmittedAt:    s.now(),
			Version:        1,
		}
		w.SaveRequisition(r)
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

// VerifyRequisition allocates equipment against a submitted request. When a
// scarce valuable asset is contended, urgency and submission time decide the
// winner; the loser is placed on the waiting queue.
func (s *Service) VerifyRequisition(ctx context.Context, reqID string) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		if r.Status == domain.StatusVerified {
			view = toRequisitionView(r)
			return nil
		}
		if r.Status != domain.StatusSubmitted && r.Status != domain.StatusPending {
			return fmt.Errorf("%w: cannot verify from %s", ErrInvalidTransition, r.Status)
		}
		s.allocate(w, r)
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

// allocate reserves an available equipment instance for r. For valuable
// individually-tracked types with no free instance, it resolves a dispute
// with the current holder by urgency and submission time; the loser is placed
// back on the waiting queue.
func (s *Service) allocate(w Work, r *domain.Requisition) {
	candidates := w.ListEquipmentByType(r.EquipmentType)
	for _, e := range candidates {
		if e.Status == domain.EquipmentStatusInStock {
			if err := e.Reserve(r.ID); err == nil {
				r.EquipmentID = e.ID
				r.Status = domain.StatusVerified
				r.VerifiedAt = s.now()
				w.SaveEquipment(e)
				w.SaveRequisition(r)
				return
			}
		}
	}
	if r.EquipmentType.IsValuable() {
		for _, e := range candidates {
			if e.AssignedTo == "" || e.AssignedTo == r.ID {
				continue
			}
			holder, ok := w.GetRequisition(e.AssignedTo)
			if !ok || holder.Status != domain.StatusVerified {
				continue // asset already committed to delivery; must wait
			}
			if r.Beats(holder) {
				holder.EquipmentID = ""
				holder.Status = domain.StatusPending
				w.SaveRequisition(holder)
				e.Release()
				_ = e.Reserve(r.ID)
				r.EquipmentID = e.ID
				r.Status = domain.StatusVerified
				r.VerifiedAt = s.now()
				w.SaveEquipment(e)
				w.SaveRequisition(r)
				return
			}
			break // single valuable instance; lost the dispute
		}
	}
	r.Status = domain.StatusPending
	r.EquipmentID = ""
	w.SaveRequisition(r)
}

// RegisterOutbound records warehouse outbound. Valuable equipment may only be
// signed out by the team leader; satellite phones start a 48-hour loan clock.
func (s *Service) RegisterOutbound(ctx context.Context, reqID, signatoryID string) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		if r.Status == domain.StatusOutbound {
			view = toRequisitionView(r)
			return nil
		}
		if err := r.CanTransitionTo(domain.StatusOutbound); err != nil {
			return err
		}
		if r.RequiresLeaderSignout() && signatoryID != r.LeaderID {
			return ErrValuableSignout
		}
		e, ok := w.GetEquipment(r.EquipmentID)
		if !ok {
			return fmt.Errorf("%w: allocated equipment missing", ErrNotFound)
		}
		if err := e.Outbound(); err != nil {
			return err
		}
		r.SignatoryID = signatoryID
		r.Status = domain.StatusOutbound
		r.OutboundAt = s.now()
		if limit, ok := r.EquipmentType.LoanLimit(); ok {
			r.LoanDueAt = r.OutboundAt.Add(limit)
		}
		w.SaveEquipment(e)
		w.SaveRequisition(r)
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

// AssignVehicle attaches a supply vehicle to an outbound requisition. Dispatch
// is forbidden in snow/wind and after the 16:00 return deadline. When the
// requested vehicle is held by another not-yet-departed requisition, urgency
// and submission time decide the winner; the loser keeps waiting.
func (s *Service) AssignVehicle(ctx context.Context, reqID, vehicleID string) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		if r.VehicleID != "" {
			view = toRequisitionView(r)
			return nil
		}
		if r.Status != domain.StatusOutbound {
			return fmt.Errorf("%w: requisition must be outbound before assigning a vehicle", ErrInvalidTransition)
		}
		now := s.now()
		if w.Weather().IsHazardous() {
			return ErrHazardousWeather
		}
		if !domain.BeforeDailyReturnWindow(now) {
			return ErrAfterReturnDeadline
		}
		vehicle, ok := w.GetVehicle(vehicleID)
		if !ok {
			return fmt.Errorf("%w: vehicle %s", ErrNotFound, vehicleID)
		}
		if vehicle.Status == domain.VehicleStatusAvailable {
			if err := vehicle.Assign(reqID, now); err != nil {
				return err
			}
			r.VehicleID = vehicle.ID
			w.SaveVehicle(vehicle)
			w.SaveRequisition(r)
			view = toRequisitionView(r)
			return nil
		}
		if vehicle.Status == domain.VehicleStatusAssigned && vehicle.AssignedTo != reqID {
			holder, ok := w.GetRequisition(vehicle.AssignedTo)
			if ok && holder.Status == domain.StatusOutbound && r.Beats(holder) {
				holder.VehicleID = ""
				holder.Status = domain.StatusOutbound
				w.SaveRequisition(holder)
				vehicle.Release()
				_ = vehicle.Assign(reqID, now)
				r.VehicleID = vehicle.ID
				w.SaveVehicle(vehicle)
				w.SaveRequisition(r)
				view = toRequisitionView(r)
				return nil
			}
			return ErrLostConflict
		}
		return ErrNoVehicleAvailable
	})
	return view, err
}

// StartDelivery sends the assigned vehicle en route to the target station.
func (s *Service) StartDelivery(ctx context.Context, reqID string) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		if r.Status == domain.StatusInTransit {
			view = toRequisitionView(r)
			return nil
		}
		if err := r.CanTransitionTo(domain.StatusInTransit); err != nil {
			return err
		}
		now := s.now()
		if w.Weather().IsHazardous() {
			return ErrHazardousWeather
		}
		if !domain.BeforeDailyReturnWindow(now) {
			return ErrAfterReturnDeadline
		}
		v, ok := w.GetVehicle(r.VehicleID)
		if !ok {
			return fmt.Errorf("%w: assigned vehicle missing", ErrNotFound)
		}
		v.Depart(now)
		r.Status = domain.StatusInTransit
		r.InTransitAt = now
		w.SaveVehicle(v)
		w.SaveRequisition(r)
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

// MarkDelivered records arrival at the target station. The equipment is
// deployed and the vehicle returns to the available pool.
func (s *Service) MarkDelivered(ctx context.Context, reqID string) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		if r.Status == domain.StatusDelivered {
			view = toRequisitionView(r)
			return nil
		}
		if err := r.CanTransitionTo(domain.StatusDelivered); err != nil {
			return err
		}
		e, ok := w.GetEquipment(r.EquipmentID)
		if !ok {
			return fmt.Errorf("%w: equipment missing", ErrNotFound)
		}
		e.Deploy()
		r.Status = domain.StatusDelivered
		r.DeliveredAt = s.now()
		if v, ok := w.GetVehicle(r.VehicleID); ok && v.AssignedTo == r.ID {
			v.Release()
			w.SaveVehicle(v)
		}
		w.SaveEquipment(e)
		w.SaveRequisition(r)
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

// AcceptReturn performs on-the-spot acceptance and accounting. Damaged returns
// require photos and a note, and raise a repair request.
func (s *Service) AcceptReturn(ctx context.Context, reqID string, in AcceptReturnInput) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		if r.Status == domain.StatusReturned {
			view = toRequisitionView(r)
			return nil
		}
		if err := r.CanTransitionTo(domain.StatusReturned); err != nil {
			return err
		}
		if in.Damaged && (len(in.DamagePhotos) == 0 || in.DamageNote == "") {
			return fmt.Errorf("%w: damaged returns require photos and a note", ErrInvalidInput)
		}
		e, ok := w.GetEquipment(r.EquipmentID)
		if !ok {
			return fmt.Errorf("%w: equipment missing", ErrNotFound)
		}
		now := s.now()
		if in.Damaged {
			r.Damaged = true
			r.DamagePhotos = in.DamagePhotos
			r.DamageNote = in.DamageNote
			e.MarkUnderRepair()
			rr := &domain.RepairRequest{
				ID:            s.id("rep"),
				EquipmentID:   e.ID,
				RequisitionID: r.ID,
				ReportedAt:    now,
				Photos:        in.DamagePhotos,
				Note:          in.DamageNote,
				Status:        domain.RepairStatusReported,
			}
			w.SaveRepairRequest(rr)
		} else {
			e.ReturnToStock()
		}
		r.Status = domain.StatusReturned
		r.ReturnedAt = now
		w.SaveEquipment(e)
		w.SaveRequisition(r)
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

// CancelRequisition releases any held equipment and vehicle and marks the
// request cancelled.
func (s *Service) CancelRequisition(ctx context.Context, reqID string) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		if r.Status == domain.StatusCancelled {
			view = toRequisitionView(r)
			return nil
		}
		if err := r.CanTransitionTo(domain.StatusCancelled); err != nil {
			return err
		}
		if r.EquipmentID != "" {
			if e, ok := w.GetEquipment(r.EquipmentID); ok {
				switch e.Status {
				case domain.EquipmentStatusReserved, domain.EquipmentStatusOutbound:
					e.Release()
					w.SaveEquipment(e)
				}
			}
		}
		releaseVehicle(w, r)
		r.Status = domain.StatusCancelled
		w.SaveRequisition(r)
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

// ReportBreakdown handles a vehicle failure mid-delivery: the vehicle is taken
// out of service, the undelivered requisition is rolled back to verified, and a
// replacement vehicle is sought immediately so accounts stay consistent.
func (s *Service) ReportBreakdown(ctx context.Context, reqID string) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		if r.Status != domain.StatusInTransit {
			return fmt.Errorf("%w: only in-transit requisitions can break down", ErrInvalidTransition)
		}
		now := s.now()
		v, ok := w.GetVehicle(r.VehicleID)
		if !ok {
			return fmt.Errorf("%w: vehicle missing", ErrNotFound)
		}
		v.MarkBroken()
		w.SaveVehicle(v)
		if e, ok := w.GetEquipment(r.EquipmentID); ok {
			e.RecallToReserved()
			w.SaveEquipment(e)
		}
		r.VehicleID = ""
		r.Status = domain.StatusVerified
		r.RolledBackAt = now
		r.ReassignmentDueAt = now.Add(domain.ReassignmentSLA)
		w.SaveRequisition(r)
		s.tryReassign(w, r)
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

// UpdateWeather records a new ambient condition. A shift to hazardous weather
// rolls back every in-transit requisition: vehicles return to the station and
// equipment returns to the reserved state, keeping the warehouse consistent.
func (s *Service) UpdateWeather(ctx context.Context, cond domain.WeatherCondition) (WeatherView, error) {
	var view WeatherView
	err := s.store.Run(ctx, func(w Work) error {
		now := s.now()
		w.SetWeather(domain.Weather{Condition: cond, UpdatedAt: now})
		view = WeatherView{Condition: string(cond), UpdatedAt: now}
		if !cond.IsHazardous() {
			return nil
		}
		for _, r := range w.ListRequisitionsByStatus(domain.StatusInTransit) {
			if v, ok := w.GetVehicle(r.VehicleID); ok && v.AssignedTo == r.ID {
				v.Release()
				w.SaveVehicle(v)
			}
			if e, ok := w.GetEquipment(r.EquipmentID); ok {
				e.RecallToReserved()
				w.SaveEquipment(e)
			}
			r.VehicleID = ""
			r.Status = domain.StatusVerified
			r.RolledBackAt = now
			r.ReassignmentDueAt = now.Add(domain.ReassignmentSLA)
			w.SaveRequisition(r)
		}
		return nil
	})
	return view, err
}

// tryReassign attempts to attach an available vehicle to a rolled-back
// requisition when weather and the daily return window permit.
func (s *Service) tryReassign(w Work, r *domain.Requisition) bool {
	if r.Status != domain.StatusVerified || r.ReassignmentDueAt.IsZero() {
		return false
	}
	if w.Weather().IsHazardous() {
		return false
	}
	now := s.now()
	if !domain.BeforeDailyReturnWindow(now) {
		return false
	}
	vehicles := w.ListAvailableVehicles()
	if len(vehicles) == 0 {
		return false
	}
	v := vehicles[0]
	if err := v.Assign(r.ID, now); err != nil {
		return false
	}
	r.VehicleID = v.ID
	r.Status = domain.StatusOutbound
	r.RolledBackAt = time.Time{}
	r.ReassignmentDueAt = time.Time{}
	w.SaveVehicle(v)
	w.SaveRequisition(r)
	return true
}

func releaseVehicle(w Work, r *domain.Requisition) {
	if r.VehicleID == "" {
		return
	}
	if v, ok := w.GetVehicle(r.VehicleID); ok && v.AssignedTo == r.ID {
		v.Release()
		w.SaveVehicle(v)
	}
}

// --- Read methods ---------------------------------------------------------

func (s *Service) GetRequisition(ctx context.Context, reqID string) (RequisitionView, error) {
	var view RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		r, ok := w.GetRequisition(reqID)
		if !ok {
			return ErrNotFound
		}
		view = toRequisitionView(r)
		return nil
	})
	return view, err
}

func (s *Service) ListRequisitions(ctx context.Context) ([]RequisitionView, error) {
	var out []RequisitionView
	err := s.store.Run(ctx, func(w Work) error {
		for _, r := range w.ListRequisitions() {
			out = append(out, toRequisitionView(r))
		}
		return nil
	})
	return out, err
}

func (s *Service) ListEquipment(ctx context.Context) ([]EquipmentView, error) {
	var out []EquipmentView
	err := s.store.Run(ctx, func(w Work) error {
		for _, e := range w.ListEquipment() {
			out = append(out, toEquipmentView(e))
		}
		return nil
	})
	return out, err
}

func (s *Service) ListVehicles(ctx context.Context) ([]VehicleView, error) {
	var out []VehicleView
	err := s.store.Run(ctx, func(w Work) error {
		for _, v := range w.ListVehicles() {
			out = append(out, toVehicleView(v))
		}
		return nil
	})
	return out, err
}

func (s *Service) ListRepairRequests(ctx context.Context) ([]RepairRequestView, error) {
	var out []RepairRequestView
	err := s.store.Run(ctx, func(w Work) error {
		for _, rr := range w.ListRepairRequests() {
			out = append(out, toRepairRequestView(rr))
		}
		return nil
	})
	return out, err
}

// --- Background duties ----------------------------------------------------

// GenerateDueRepairOrders turns every reported repair request into a work
// order, satisfying the 24-hour SLA. It is idempotent: already-ordered
// requests are skipped.
func (s *Service) GenerateDueRepairOrders(ctx context.Context) (int, error) {
	var n int
	err := s.store.Run(ctx, func(w Work) error {
		for _, rr := range w.ListRepairRequestsByStatus(domain.RepairStatusReported) {
			order := &domain.RepairOrder{
				ID:          s.id("wo"),
				RequestID:   rr.ID,
				EquipmentID: rr.EquipmentID,
				CreatedAt:   s.now(),
				Status:      "open",
			}
			w.SaveRepairOrder(order)
			rr.Status = domain.RepairStatusOrdered
			rr.OrderID = order.ID
			w.SaveRepairRequest(rr)
			n++
		}
		return nil
	})
	return n, err
}

// AuditRepairSLA reports repair requests still unconverted past the 24-hour SLA.
func (s *Service) AuditRepairSLA(ctx context.Context) ([]RepairSLAViolation, error) {
	var out []RepairSLAViolation
	err := s.store.Run(ctx, func(w Work) error {
		now := s.now()
		for _, rr := range w.ListRepairRequests() {
			if rr.Status == domain.RepairStatusReported && now.Sub(rr.ReportedAt) > domain.RepairOrderSLA {
				out = append(out, RepairSLAViolation{
					RequestID:   rr.ID,
					EquipmentID: rr.EquipmentID,
					ReportedAt:  rr.ReportedAt,
					OverdueBy:   now.Sub(rr.ReportedAt) - domain.RepairOrderSLA,
				})
			}
		}
		return nil
	})
	return out, err
}

// AuditOverdueLoans reports non-returned satellite-phone loans past 48 hours.
func (s *Service) AuditOverdueLoans(ctx context.Context) ([]OverdueLoan, error) {
	var out []OverdueLoan
	err := s.store.Run(ctx, func(w Work) error {
		now := s.now()
		for _, r := range w.ListRequisitions() {
			if r.LoanDueAt.IsZero() || r.Status.IsTerminal() {
				continue
			}
			if now.After(r.LoanDueAt) {
				out = append(out, OverdueLoan{
					RequisitionID: r.ID,
					EquipmentID:   r.EquipmentID,
					DueAt:         r.LoanDueAt,
					OverdueBy:     now.Sub(r.LoanDueAt),
				})
			}
		}
		return nil
	})
	return out, err
}

// AuditVehicleReturn reports vehicles still away from the station past 16:00.
func (s *Service) AuditVehicleReturn(ctx context.Context) ([]VehicleReturnViolation, error) {
	var out []VehicleReturnViolation
	err := s.store.Run(ctx, func(w Work) error {
		now := s.now()
		deadline := domain.DailyReturnDeadline(now)
		if !now.After(deadline) {
			return nil
		}
		for _, v := range w.ListVehicles() {
			if v.Status == domain.VehicleStatusAssigned || v.Status == domain.VehicleStatusInTransit {
				out = append(out, VehicleReturnViolation{
					VehicleID: v.ID, AssignedTo: v.AssignedTo, Deadline: deadline,
				})
			}
		}
		return nil
	})
	return out, err
}

// ReassignStalledDeliveries retries vehicle assignment for rolled-back
// requisitions and flags any that exceed the 30-minute reassignment SLA.
func (s *Service) ReassignStalledDeliveries(ctx context.Context) ([]ReassignmentResult, error) {
	var out []ReassignmentResult
	err := s.store.Run(ctx, func(w Work) error {
		now := s.now()
		for _, r := range w.ListRequisitionsByStatus(domain.StatusVerified) {
			if r.ReassignmentDueAt.IsZero() {
				continue
			}
			due := r.ReassignmentDueAt
			reassigned := s.tryReassign(w, r)
			out = append(out, ReassignmentResult{
				RequisitionID: r.ID,
				Reassigned:    reassigned,
				VehicleID:     r.VehicleID,
				DueAt:         due,
				Overdue:       !reassigned && now.After(due),
			})
		}
		return nil
	})
	return out, err
}

// AssignAvailableVehicles dispatches free vehicles to the highest-priority
// outbound requisitions still waiting for transport.
func (s *Service) AssignAvailableVehicles(ctx context.Context) (int, error) {
	var n int
	err := s.store.Run(ctx, func(w Work) error {
		if w.Weather().IsHazardous() || !domain.BeforeDailyReturnWindow(s.now()) {
			return nil
		}
		awaiting := w.ListOutboundAwaitingVehicle()
		for _, r := range awaiting {
			vehicles := w.ListAvailableVehicles()
			if len(vehicles) == 0 {
				break
			}
			v := vehicles[0]
			if err := v.Assign(r.ID, s.now()); err != nil {
				continue
			}
			r.VehicleID = v.ID
			w.SaveVehicle(v)
			w.SaveRequisition(r)
			n++
		}
		return nil
	})
	return n, err
}
