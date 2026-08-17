package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
	"forestpatrol/internal/persistence"
	"forestpatrol/internal/scheduler"
	"forestpatrol/internal/transport"
)

const defaultAddr = ":50375"

func main() {
	addr := os.Getenv("FOREST_PATROL_ADDR")
	if addr == "" {
		addr = defaultAddr
	}

	store := persistence.New(time.Now)
	seed(store)

	svc := app.NewService(store, time.Now, nil)
	handler := transport.NewHandler(svc)
	sched := scheduler.New(svc, 30*time.Second)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	sched.Start(ctx)

	server := &http.Server{
		Addr:              addr,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("forest patrol service listening on %s", addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutdown signal received")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sched.Stop()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

// seed loads the station's starting inventory and vehicle fleet.
func seed(store *persistence.Store) {
	store.Seed([]*domain.Equipment{
		{ID: "cam-1", Name: "Infrared Camera 1", Type: domain.EquipmentTypeInfraredCamera, Status: domain.EquipmentStatusInStock, Station: "station-hq"},
		{ID: "phone-1", Name: "Satellite Phone 1", Type: domain.EquipmentTypeSatellitePhone, Status: domain.EquipmentStatusInStock, Station: "station-hq"},
		{ID: "phone-2", Name: "Satellite Phone 2", Type: domain.EquipmentTypeSatellitePhone, Status: domain.EquipmentStatusInStock, Station: "station-hq"},
		{ID: "gear-1", Name: "Patrol Gear Pack 1", Type: domain.EquipmentTypeGeneral, Status: domain.EquipmentStatusInStock, Station: "station-hq"},
		{ID: "gear-2", Name: "Patrol Gear Pack 2", Type: domain.EquipmentTypeGeneral, Status: domain.EquipmentStatusInStock, Station: "station-hq"},
	}, []*domain.Vehicle{
		{ID: "veh-1", Name: "Supply Vehicle 1", Status: domain.VehicleStatusAvailable},
		{ID: "veh-2", Name: "Supply Vehicle 2", Status: domain.VehicleStatusAvailable},
	})
}
