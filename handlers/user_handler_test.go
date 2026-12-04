package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go-microservice/models"
	"go-microservice/services"
)

type integrationStub struct {
	actions []string
	userIDs []int
}

func (s *integrationStub) Audit(action string, userID int) {
	s.actions = append(s.actions, action)
	s.userIDs = append(s.userIDs, userID)
}

func (s *integrationStub) Notify(string, int) {}

func newTestRouter() (*mux.Router, *integrationStub) {
	integration := &integrationStub{}
	handler := NewUserHandler(services.NewUserService(), integration)
	router := mux.NewRouter()
	router.HandleFunc("/api/users", handler.List).Methods(http.MethodGet)
	router.HandleFunc("/api/users", handler.Create).Methods(http.MethodPost)
	router.HandleFunc("/api/users/{id}", handler.Get).Methods(http.MethodGet)
	router.HandleFunc("/api/users/{id}", handler.Update).Methods(http.MethodPut)
	router.HandleFunc("/api/users/{id}", handler.Delete).Methods(http.MethodDelete)
	return router, integration
}

func request(t *testing.T, router http.Handler, method, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	return response
}

func TestUserHandlerCRUD(t *testing.T) {
	router, integration := newTestRouter()

	response := request(t, router, http.MethodPost, "/api/users", []byte(`{"name":"Ivan","email":"ivan@example.com"}`))
	require.Equal(t, http.StatusCreated, response.Code)
	var created models.User
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &created))
	assert.Equal(t, 1, created.ID)
	assert.Equal(t, []int{1}, integration.userIDs)

	response = request(t, router, http.MethodGet, "/api/users/1", nil)
	assert.Equal(t, http.StatusOK, response.Code)

	response = request(t, router, http.MethodPut, "/api/users/1", []byte(`{"name":"Ivan Petrov","email":"petrov@example.com"}`))
	assert.Equal(t, http.StatusOK, response.Code)
	var updated models.User
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &updated))
	assert.Equal(t, "Ivan Petrov", updated.Name)

	response = request(t, router, http.MethodGet, "/api/users", nil)
	assert.Equal(t, http.StatusOK, response.Code)
	var users []models.User
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &users))
	assert.Len(t, users, 1)

	response = request(t, router, http.MethodDelete, "/api/users/1", nil)
	assert.Equal(t, http.StatusNoContent, response.Code)
	response = request(t, router, http.MethodGet, "/api/users/1", nil)
	assert.Equal(t, http.StatusNotFound, response.Code)
	assert.Equal(t, []string{"CREATE", "UPDATE", "DELETE"}, integration.actions)
}

func TestUserHandlerRejectsInvalidData(t *testing.T) {
	router, _ := newTestRouter()
	tests := []struct {
		name string
		body string
	}{
		{name: "malformed JSON", body: `{"name":`},
		{name: "empty name", body: `{"name":" ","email":"ivan@example.com"}`},
		{name: "invalid email", body: `{"name":"Ivan","email":"not-email"}`},
		{name: "unknown field", body: `{"name":"Ivan","email":"ivan@example.com","admin":true}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := request(t, router, http.MethodPost, "/api/users", []byte(test.body))
			assert.Equal(t, http.StatusBadRequest, response.Code)
		})
	}

	response := request(t, router, http.MethodGet, "/api/users/not-a-number", nil)
	assert.Equal(t, http.StatusBadRequest, response.Code)
}
