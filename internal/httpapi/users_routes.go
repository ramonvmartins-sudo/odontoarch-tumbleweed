package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"

	"odontoarch/internal/auth"
)

func (h *Handler) handleUsersList(w http.ResponseWriter, r *http.Request) {
	users, err := h.deps.Auth.ListUsers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (h *Handler) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	user, err := h.deps.Auth.CreateAdditionalUser(req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Best-effort: se o CalDAV estiver habilitado, já cria o calendário do
	// usuário novo. Uma falha aqui (ex: servidor fora do ar) não deve
	// impedir a criação do usuário — só fica sem calendário até o próximo
	// ciclo de sincronização conseguir criar.
	go func() {
		if err := h.deps.CalendarSync.EnsureCalendarForUser(context.Background(), auth.User{ID: user.ID, Username: user.Username}); err != nil {
			log.Printf("caldav: erro ao criar calendário para %s: %v", user.Username, err)
		}
	}()

	writeJSON(w, http.StatusCreated, user)
}

// handleUserUpdateProfile grava os dados profissionais de um usuário
// (especialidade, nome completo, título, CRO, endereço, telefone, email) —
// usados para compor o cabeçalho do receituário/atestado. Não altera
// username nem senha.
func (h *Handler) handleUserUpdateProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("userId")
	var body auth.UserProfile
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}
	user, err := h.deps.Auth.UpdateProfile(id, body)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("userId")
	if id == userFromContext(r).ID {
		writeError(w, http.StatusBadRequest, "não é possível excluir o próprio usuário")
		return
	}
	if err := h.deps.Auth.DeleteUser(id); err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
