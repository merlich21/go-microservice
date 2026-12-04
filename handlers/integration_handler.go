package handlers

import (
	"context"
	"net/http"
	"time"

	"go-microservice/services"
)

type IntegrationHandler struct {
	integration *services.IntegrationService
}

func NewIntegrationHandler(integration *services.IntegrationService) *IntegrationHandler {
	return &IntegrationHandler{integration: integration}
}

func (h *IntegrationHandler) ListAudit(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	objects, err := h.integration.ListAudit(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, "cannot read audit objects")
		return
	}
	writeJSON(w, http.StatusOK, objects)
}
