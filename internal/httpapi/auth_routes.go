package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"odontoarch/internal/auth"
)

type credentialsRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func decodeJSON(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

// handleAuthStatus é pública: o frontend usa para saber se deve mostrar a
// tela de "criar conta" (primeiro acesso) ou a de "entrar".
func (h *Handler) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	hasUser, err := h.deps.Auth.HasAnyUser()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"hasUser": hasUser})
}

func (h *Handler) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	hasUser, err := h.deps.Auth.HasAnyUser()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if hasUser {
		writeError(w, http.StatusConflict, "já existe um usuário cadastrado")
		return
	}

	var req credentialsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}

	user, token, err := h.deps.Auth.CreateUser(req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	setSessionCookie(w, token)
	writeJSON(w, http.StatusCreated, map[string]string{"username": user.Username})
}

func (h *Handler) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "corpo da requisição inválido")
		return
	}

	user, token, err := h.deps.Auth.Authenticate(req.Username, req.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "usuário ou senha inválidos")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]string{"username": user.Username})
}

func (h *Handler) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		_ = h.deps.Auth.Logout(cookie.Value)
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r)
	writeJSON(w, http.StatusOK, map[string]string{"username": user.Username})
}
