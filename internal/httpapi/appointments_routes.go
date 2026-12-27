package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"odontoarch/internal/appointments"
)

func (h *Handler) handleAppointmentsList(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		writeError(w, http.StatusBadRequest, "parâmetros 'from' e 'to' são obrigatórios")
		return
	}
	list, err := h.deps.Appointments.List(from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) handleAppointmentGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	appt, err := h.deps.Appointments.Get(id)
	if err != nil {
		if errors.Is(err, appointments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, appt)
}

func (h *Handler) handleAppointmentCreate(w http.ResponseWriter, r *http.Request) {
	var a appointments.Appointment
	if err := decodeJSON(r, &a); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	user := userFromContext(r)
	a.CreatedBy = user.ID
	a.UpdatedBy = user.ID
	created, err := h.deps.Appointments.Create(a)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleAppointmentUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var a appointments.Appointment
	if err := decodeJSON(r, &a); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	a.UpdatedBy = userFromContext(r).ID
	updated, err := h.deps.Appointments.Update(id, a)
	if err != nil {
		if errors.Is(err, appointments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleAppointmentDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	// Se a consulta já estiver sincronizada com o CalDAV, apaga o evento lá
	// também antes de excluir localmente — do contrário ele reapareceria
	// como pendente na sincronização seguinte. Best-effort: uma falha aqui
	// (ex: servidor fora do ar) não pode impedir o usuário de excluir a
	// consulta local.
	if appt, err := h.deps.Appointments.Get(id); err == nil && appt.CalDAVObjectPath != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		if err := h.deps.CalendarSync.DeleteRemoteEvent(ctx, appt.CalDAVObjectPath); err != nil {
			log.Printf("caldav: erro ao excluir evento remoto da consulta %s: %v", id, err)
		}
		cancel()
	}

	if err := h.deps.Appointments.Delete(id); err != nil {
		if errors.Is(err, appointments.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
