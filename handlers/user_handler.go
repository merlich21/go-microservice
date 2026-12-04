package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/gorilla/mux"

	"go-microservice/models"
	"go-microservice/services"
)

type Integration interface {
	Audit(action string, userID int)
	Notify(action string, userID int)
}

type UserHandler struct {
	users       *services.UserService
	integration Integration
}

func NewUserHandler(users *services.UserService, integration Integration) *UserHandler {
	return &UserHandler{users: users, integration: integration}
}

func (h *UserHandler) List(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.users.List())
}

func (h *UserHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	user, err := h.users.Get(id)
	if errors.Is(err, services.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := decodeUser(w, r)
	if !ok {
		return
	}
	savedUser := h.users.Create(user)
	h.integration.Audit("CREATE", savedUser.ID)
	h.integration.Notify("CREATE", savedUser.ID)
	writeJSON(w, http.StatusCreated, savedUser)
}

func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	user, ok := decodeUser(w, r)
	if !ok {
		return
	}
	updatedUser, err := h.users.Update(id, user)
	if errors.Is(err, services.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	h.integration.Audit("UPDATE", id)
	h.integration.Notify("UPDATE", id)
	writeJSON(w, http.StatusOK, updatedUser)
}

func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := h.users.Delete(id); errors.Is(err, services.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	h.integration.Audit("DELETE", id)
	h.integration.Notify("DELETE", id)
	w.WriteHeader(http.StatusNoContent)
}

func parseID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

func decodeUser(w http.ResponseWriter, r *http.Request) (models.User, bool) {
	var user models.User
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&user); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return models.User{}, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request body must contain one JSON object")
		return models.User{}, false
	}

	user.Name = strings.TrimSpace(user.Name)
	user.Email = strings.TrimSpace(user.Email)
	address, err := mail.ParseAddress(user.Email)
	if user.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return models.User{}, false
	}
	if err != nil || address.Address != user.Email {
		writeError(w, http.StatusBadRequest, "invalid email")
		return models.User{}, false
	}
	return user, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		return
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
