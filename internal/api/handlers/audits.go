package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/stellar/freighter-backend-v2/internal/api/httperror"
	response "github.com/stellar/freighter-backend-v2/internal/api/httpresponse"
	"github.com/stellar/freighter-backend-v2/internal/logger"
	"github.com/stellar/freighter-backend-v2/internal/services"
	"github.com/stellar/freighter-backend-v2/internal/types"
	"github.com/stellar/freighter-backend-v2/internal/utils"
)

const AuditsContextTimeout = 10 * time.Second

type AuditsHandler struct {
	AuditsService types.AuditsService
}

func NewAuditsHandler(svc types.AuditsService) *AuditsHandler {
	return &AuditsHandler{AuditsService: svc}
}

// GetAudits handles GET /api/v1/audits?contract=C...&network=PUBLIC.
func (h *AuditsHandler) GetAudits(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	network := q.Get("network")
	if !isValidNetwork(network) {
		return httperror.BadRequest("invalid network", errors.New("invalid network"))
	}
	contract := q.Get("contract")
	if !utils.IsValidContractID(contract) {
		return httperror.BadRequest("invalid contract id", errors.New("invalid contract id"))
	}

	ctx, cancel := context.WithTimeout(r.Context(), AuditsContextTimeout)
	defer cancel()

	audits, err := h.AuditsService.GetAudits(ctx, contract, network)
	if err != nil {
		if errors.Is(err, services.ErrContractNotFound) {
			return httperror.NotFound("contract not found", err)
		}
		logger.ErrorWithContext(r.Context(), "getting audits", "error", err)
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return httperror.ServiceUnavailable("audits temporarily unavailable", err)
		}
		return httperror.InternalServerError("Failed to get audits", err)
	}
	return response.OK(w, HttpResponse{Data: audits})
}
