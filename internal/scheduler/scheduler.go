package scheduler

import (
	"context"
	"sync"
	"time"

	"forestpatrol/internal/app"
)

// Summary records the outcome of one background pass.
type Summary struct {
	RepairOrdersCreated     int
	RepairSLAViolations     []app.RepairSLAViolation
	Reassignments           []app.ReassignmentResult
	OverdueLoans            []app.OverdueLoan
	VehicleReturnViolations []app.VehicleReturnViolation
	VehiclesAssigned        int
}

// Scheduler runs periodic background duties: generating repair work orders,
// retrying stalled deliveries, auditing SLAs, and dispatching freed vehicles.
type Scheduler struct {
	svc    *app.Service
	period time.Duration
	stop   chan struct{}
	wg     sync.WaitGroup
}

// New creates a scheduler that ticks every period. A non-positive period
// defaults to one minute.
func New(svc *app.Service, period time.Duration) *Scheduler {
	if period <= 0 {
		period = time.Minute
	}
	return &Scheduler{svc: svc, period: period, stop: make(chan struct{})}
}

// Start launches the background loop until the context is cancelled or Stop is
// called.
func (s *Scheduler) Start(ctx context.Context) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(s.period)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.stop:
				return
			case <-t.C:
				_, _ = s.Tick(ctx)
			}
		}
	}()
}

// Stop signals the background loop to exit and waits for it.
func (s *Scheduler) Stop() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
	s.wg.Wait()
}

// Tick runs one pass of every background duty and returns a summary. It is
// safe to call directly from tests.
func (s *Scheduler) Tick(ctx context.Context) (Summary, error) {
	var sum Summary
	orders, err := s.svc.GenerateDueRepairOrders(ctx)
	if err != nil {
		return sum, err
	}
	sum.RepairOrdersCreated = orders
	if sum.RepairSLAViolations, err = s.svc.AuditRepairSLA(ctx); err != nil {
		return sum, err
	}
	assigned, err := s.svc.AssignAvailableVehicles(ctx)
	if err != nil {
		return sum, err
	}
	sum.VehiclesAssigned = assigned
	if sum.Reassignments, err = s.svc.ReassignStalledDeliveries(ctx); err != nil {
		return sum, err
	}
	if sum.OverdueLoans, err = s.svc.AuditOverdueLoans(ctx); err != nil {
		return sum, err
	}
	if sum.VehicleReturnViolations, err = s.svc.AuditVehicleReturn(ctx); err != nil {
		return sum, err
	}
	return sum, nil
}
