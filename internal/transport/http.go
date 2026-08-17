package transport

import (
	"encoding/json"
	"errors"
	"net/http"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
)

// Handler exposes the patrol dispatch service over HTTP.
type Handler struct {
	svc *app.Service
}

// NewHandler wires the handler to a service.
func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

// Routes returns the HTTP handler with all routes registered. Routing uses the
// Go 1.22+ method-and-path ServeMux.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("POST /requisitions", h.submitRequisition)
	mux.HandleFunc("GET /requisitions", h.listRequisitions)
	mux.HandleFunc("GET /requisitions/{id}", h.getRequisition)
	mux.HandleFunc("POST /requisitions/{id}/verify", h.verifyRequisition)
	mux.HandleFunc("POST /requisitions/{id}/outbound", h.registerOutbound)
	mux.HandleFunc("POST /requisitions/{id}/assign", h.assignVehicle)
	mux.HandleFunc("POST /requisitions/{id}/deliver", h.startDelivery)
	mux.HandleFunc("POST /requisitions/{id}/delivered", h.markDelivered)
	mux.HandleFunc("POST /requisitions/{id}/return", h.acceptReturn)
	mux.HandleFunc("POST /requisitions/{id}/cancel", h.cancelRequisition)
	mux.HandleFunc("POST /requisitions/{id}/breakdown", h.reportBreakdown)
	mux.HandleFunc("POST /weather", h.updateWeather)
	mux.HandleFunc("GET /equipment", h.listEquipment)
	mux.HandleFunc("GET /vehicles", h.listVehicles)
	return mux
}

func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) submitRequisition(w http.ResponseWriter, r *http.Request) {
	var in app.SubmitRequisitionInput
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := h.svc.SubmitRequisition(r.Context(), in)
	writeRequisition(w, view, err)
}

func (h *Handler) listRequisitions(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListRequisitions(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) getRequisition(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.GetRequisition(r.Context(), r.PathValue("id"))
	writeRequisition(w, view, err)
}

func (h *Handler) verifyRequisition(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.VerifyRequisition(r.Context(), r.PathValue("id"))
	writeRequisition(w, view, err)
}

func (h *Handler) registerOutbound(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SignatoryID string `json:"signatory_id"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := h.svc.RegisterOutbound(r.Context(), r.PathValue("id"), body.SignatoryID)
	writeRequisition(w, view, err)
}

func (h *Handler) assignVehicle(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VehicleID string `json:"vehicle_id"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := h.svc.AssignVehicle(r.Context(), r.PathValue("id"), body.VehicleID)
	writeRequisition(w, view, err)
}

func (h *Handler) startDelivery(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.StartDelivery(r.Context(), r.PathValue("id"))
	writeRequisition(w, view, err)
}

func (h *Handler) markDelivered(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.MarkDelivered(r.Context(), r.PathValue("id"))
	writeRequisition(w, view, err)
}

func (h *Handler) acceptReturn(w http.ResponseWriter, r *http.Request) {
	var in app.AcceptReturnInput
	if err := decode(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := h.svc.AcceptReturn(r.Context(), r.PathValue("id"), in)
	writeRequisition(w, view, err)
}

func (h *Handler) cancelRequisition(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.CancelRequisition(r.Context(), r.PathValue("id"))
	writeRequisition(w, view, err)
}

func (h *Handler) reportBreakdown(w http.ResponseWriter, r *http.Request) {
	view, err := h.svc.ReportBreakdown(r.Context(), r.PathValue("id"))
	writeRequisition(w, view, err)
}

func (h *Handler) updateWeather(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Condition string `json:"condition"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cond := domain.WeatherCondition(body.Condition)
	view, err := h.svc.UpdateWeather(r.Context(), cond)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) listEquipment(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListEquipment(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) listVehicles(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListVehicles(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// --- helpers --------------------------------------------------------------

func decode(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeRequisition(w http.ResponseWriter, view app.RequisitionView, err error) {
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, app.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, app.ErrInvalidInput):
		return http.StatusBadRequest
	case errors.Is(err, app.ErrValuableSignout):
		return http.StatusForbidden
	case errors.Is(err, app.ErrLostConflict):
		return http.StatusAccepted
	case errors.Is(err, app.ErrInvalidTransition),
		errors.Is(err, app.ErrHazardousWeather),
		errors.Is(err, app.ErrAfterReturnDeadline),
		errors.Is(err, app.ErrNoVehicleAvailable),
		errors.Is(err, app.ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
