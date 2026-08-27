package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"

	"github.com/gin-gonic/gin"
)

// AssistantUseCase is the chat drawer's two operations (application.AssistantService).
type AssistantUseCase interface {
	Turn(ctx context.Context, userID string, cmd application.AssistantTurnCommand) (application.AssistantTurnResult, error)
	TurnWithImage(ctx context.Context, userID string, cmd application.AssistantTurnImageCommand) (application.AssistantTurnResult, error)
	Apply(ctx context.Context, userID string, p domain.Proposal) (application.AssistantApplyResult, error)
}

// assistantTurnStreamUseCase is the optional streaming half of AssistantUseCase,
// asserted for the same reason askStreamUseCase is: a non-streaming build, and an
// older client, both have to keep working.
type assistantTurnStreamUseCase interface {
	TurnStream(ctx context.Context, userID string, cmd application.AssistantTurnCommand,
		onDelta func(string)) (application.AssistantTurnResult, error)
}

type AssistantHandler struct {
	assistant AssistantUseCase
}

func NewAssistantHandler(a AssistantUseCase) AssistantHandler {
	return AssistantHandler{assistant: a}
}

// Turn classifies one message and answers with whatever it proposes.
func (h AssistantHandler) Turn(c *gin.Context) {
	if h.assistant == nil {
		writeError(c, http.StatusServiceUnavailable, "UNAVAILABLE", "本服务未启用 AI 助手")
		return
	}
	// A picture arrives as multipart; everything else is JSON. One route rather than
	// two, because to the drawer it is the same act — send what I have.
	if strings.HasPrefix(c.ContentType(), "multipart/form-data") {
		h.turnWithImage(c)
		return
	}
	var cmd application.AssistantTurnCommand
	if err := c.ShouldBindJSON(&cmd); err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "请求格式不正确")
		return
	}
	streamer, ok := h.assistant.(assistantTurnStreamUseCase)
	if !ok {
		result, err := h.assistant.Turn(c.Request.Context(), currentUserID(c), cmd)
		if err != nil {
			writeAssistantError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
		return
	}

	stream := newNDJSONStream(c)
	result, err := streamer.TurnStream(c.Request.Context(), currentUserID(c), cmd, stream.Delta)
	if err != nil {
		// Before the first word the status code is still ours; after it, the only
		// channel left is the stream itself.
		if !stream.Started() {
			writeAssistantError(c, err)
			return
		}
		stream.Fail("INTERNAL_ERROR", "回答中断了，请重试")
		return
	}
	stream.Done(result)
}

// turnWithImage is the same turn with a picture attached.
func (h AssistantHandler) turnWithImage(c *gin.Context) {
	image, ok := readUploadedImage(c)
	if !ok {
		return
	}
	var history []application.AssistantTurnMessage
	if raw := strings.TrimSpace(c.PostForm("history")); raw != "" {
		if err := json.Unmarshal([]byte(raw), &history); err != nil {
			writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "对话历史格式不正确")
			return
		}
	}
	result, err := h.assistant.TurnWithImage(c.Request.Context(), currentUserID(c), application.AssistantTurnImageCommand{
		Message:            c.PostForm("message"),
		CurrentPortfolioID: c.PostForm("portfolio_id"),
		Intent:             c.PostForm("intent"),
		History:            history,
		Image:              image,
	})
	if err != nil {
		writeAssistantError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// assistantApplyBody wraps the echoed proposal.
type assistantApplyBody struct {
	Proposal domain.Proposal `json:"proposal"`
}

// Apply performs one confirmed proposal.
//
// Problems come back as a 200: nothing was written, but that is a normal answer to a
// proposal the user edited into an invalid state, not a failed request.
func (h AssistantHandler) Apply(c *gin.Context) {
	if h.assistant == nil {
		writeError(c, http.StatusServiceUnavailable, "UNAVAILABLE", "本服务未启用 AI 助手")
		return
	}
	var body assistantApplyBody
	if err := c.ShouldBindJSON(&body); err != nil {
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", "请求格式不正确")
		return
	}
	result, err := h.assistant.Apply(c.Request.Context(), currentUserID(c), body.Proposal)
	if err != nil {
		writeAssistantError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// writeAssistantError keeps 「你的输入有问题」 apart from 「上游挂了」, which is the
// distinction the whole failure taxonomy rests on.
func writeAssistantError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "NOT_FOUND", "组合不存在")
	case errors.Is(err, domain.ErrInvalidPortfolio), errors.Is(err, domain.ErrInvalidAIConfig),
		errors.Is(err, domain.ErrInvalidTrade), errors.Is(err, domain.ErrInvalidAlert):
		writeError(c, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
	default:
		writeInternalError(c, err)
	}
}
