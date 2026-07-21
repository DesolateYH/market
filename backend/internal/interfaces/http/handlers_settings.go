package httpapi

import (
	"context"
	"errors"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type SettingsUseCase interface {
	View(ctx context.Context) (application.SettingsView, error)
	UpdateSourceConfig(ctx context.Context, cfg domain.SourceConfig) error
	UpdateOCRConfig(ctx context.Context, patch application.OCRConfigUpdate) error
	UpdateDigestAIConfig(ctx context.Context, patch application.AIConfigUpdate) error
	GetAIConfig(ctx context.Context, userID string) (domain.AIConfig, error)
	GetSourceConfig(ctx context.Context) (domain.SourceConfig, error)
}

type ACPProber interface {
	ProbeOptions(ctx context.Context, config domain.AIConfig) ([]domain.ACPProbedOption, error)
}

type SettingsHandler struct {
	useCase SettingsUseCase
	prober  ACPProber
}

type myAIModelResponse struct {
	Provider   string `json:"provider"`
	ModelLabel string `json:"model_label"`
	Ready      bool   `json:"ready"`
}

// MyAIModel returns the current user's effective model label + readiness, for the
// read-only badge and the analyze-page gating (regular users can't read /settings).
func (h SettingsHandler) MyAIModel(c *gin.Context) {
	cfg, err := h.useCase.GetAIConfig(c.Request.Context(), currentUserID(c))
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, myAIModelResponse{
		Provider:   string(cfg.NormalizedProvider()),
		ModelLabel: cfg.ModelLabel(),
		Ready:      cfg.Validate() == nil,
	})
}

func (h SettingsHandler) Get(c *gin.Context) {
	view, err := h.useCase.View(c.Request.Context())
	if err != nil {
		writeInternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

type updateSettingsRequest struct {
	SourceConfig   *domain.SourceConfig         `json:"source_config,omitempty"`
	OCRConfig      *application.OCRConfigUpdate `json:"ocr_config,omitempty"`
	DigestAIConfig *application.AIConfigUpdate  `json:"digest_ai_config,omitempty"`
}

func (h SettingsHandler) Put(c *gin.Context) {
	var req updateSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	ctx := c.Request.Context()
	if req.SourceConfig != nil {
		if err := h.useCase.UpdateSourceConfig(ctx, *req.SourceConfig); err != nil {
			writeSettingsError(c, err)
			return
		}
	}
	if req.OCRConfig != nil {
		if err := h.useCase.UpdateOCRConfig(ctx, *req.OCRConfig); err != nil {
			writeSettingsError(c, err)
			return
		}
	}
	if req.DigestAIConfig != nil {
		if err := h.useCase.UpdateDigestAIConfig(ctx, *req.DigestAIConfig); err != nil {
			writeSettingsError(c, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

// writeSettingsError maps settings update errors to HTTP statuses. Validation
// errors from the domain layer become 400; storage/marshal errors become 500.
// Unlike writeMappedError, it does NOT default to 502 (which would imply the
// failure came from an upstream service, not local persistence).
func writeSettingsError(c *gin.Context, err error) {
	if errors.Is(err, domain.ErrInvalidAIConfig) ||
		errors.Is(err, domain.ErrInvalidSourceConfig) ||
		errors.Is(err, domain.ErrInvalidOCRConfig) {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	writeInternalError(c, err)
}

type probeACPRequest struct {
	Agent   string   `json:"agent"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Cwd     string   `json:"cwd"`
}

type probeACPResponse struct {
	Options []domain.ACPProbedOption `json:"options"`
}

func (h SettingsHandler) ProbeACP(c *gin.Context) {
	var req probeACPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	cfg := domain.AIConfig{
		Provider: domain.AIProviderACP,
		ACPConfig: domain.ACPConfig{
			Agent:   domain.AIACPAgent(req.Agent),
			Command: req.Command,
			Args:    req.Args,
			Cwd:     req.Cwd,
		},
	}
	opts, err := h.prober.ProbeOptions(c.Request.Context(), cfg)
	if err != nil {
		writeError(c, http.StatusBadGateway, "ACP_PROBE_FAILED", err.Error())
		return
	}
	filtered := make([]domain.ACPProbedOption, 0, len(opts))
	for _, o := range opts {
		if o.Category == "model" || o.Category == "thought_level" {
			filtered = append(filtered, o)
		}
	}
	c.JSON(http.StatusOK, probeACPResponse{Options: filtered})
}
