package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"radiosonde-release-service/internal/domain"
	"radiosonde-release-service/internal/service"
)

// Handler HTTP 处理器
type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/radiosondes", h.handleRadiosondes)
	mux.HandleFunc("/radiosondes/available", h.handleAvailableRadiosondes)
	mux.HandleFunc("/calibrations", h.handleCalibrations)
	mux.HandleFunc("/tasks", h.handleTasks)
	mux.HandleFunc("/tasks/", h.handleTaskSubresource)
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if data != nil {
		_ = json.NewEncoder(w).Encode(data)
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (h *Handler) handleRadiosondes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var rs domain.Radiosonde
		if err := json.NewDecoder(r.Body).Decode(&rs); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := h.svc.RegisterRadiosonde(rs); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, rs)
	default:
		writeError(w, http.StatusMethodNotAllowed, domain.ErrInvalidTaskState) // placeholder
	}
}

func (h *Handler) handleAvailableRadiosondes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, domain.ErrInvalidTaskState)
		return
	}
	list, err := h.svc.ListAvailableRadiosondes()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleCalibrations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, domain.ErrInvalidTaskState)
		return
	}
	var c domain.Calibration
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := h.svc.RegisterCalibration(c); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (h *Handler) handleTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, domain.ErrInvalidTaskState)
		return
	}
	var t domain.MissionTask
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := h.svc.CreateMissionTask(t); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handler) handleTaskSubresource(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/tasks/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		writeError(w, http.StatusNotFound, domain.ErrTaskNotFound)
		return
	}
	taskID := parts[0]
	sub := parts[1]

	switch sub {
	case "assemble":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, domain.ErrInvalidTaskState)
			return
		}
		var req struct {
			RadiosondeID string `json:"radiosonde_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := h.svc.AssembleRadiosonde(taskID, req.RadiosondeID); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "assembled"})

	case "assembly":
		if r.Method != http.MethodDelete {
			writeError(w, http.StatusMethodNotAllowed, domain.ErrInvalidTaskState)
			return
		}
		if err := h.svc.CancelAssembly(taskID); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled"})

	case "release":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, domain.ErrInvalidTaskState)
			return
		}
		var req struct {
			ReleaseTime time.Time `json:"release_time"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := h.svc.ReleaseTask(taskID, req.ReleaseTime); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "released"})

	case "recover":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, domain.ErrInvalidTaskState)
			return
		}
		var rec domain.RecoveryResult
		if err := json.NewDecoder(r.Body).Decode(&rec); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := h.svc.RecoverTask(taskID, rec); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "completed"})

	default:
		writeError(w, http.StatusNotFound, domain.ErrTaskNotFound)
	}
}
