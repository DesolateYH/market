package httpapi

import (
	"context"
	"net/http"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

// AccountUseCase 由 application.AccountService 实现。
type AccountUseCase interface {
	List(ctx context.Context) ([]domain.User, error)
	Create(ctx context.Context, in application.CreateAccountInput) (domain.User, error)
	Update(ctx context.Context, id string, in application.UpdateAccountInput) error
	Delete(ctx context.Context, id string) error
}

type AccountHandler struct {
	useCase AccountUseCase
}

func NewAccountHandler(useCase AccountUseCase) AccountHandler {
	return AccountHandler{useCase: useCase}
}

func (h AccountHandler) List(c *gin.Context) {
	accounts, err := h.useCase.List(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	out := make([]accountResponse, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, toAccountResponse(a))
	}
	c.JSON(http.StatusOK, gin.H{"accounts": out})
}

type createAccountRequest struct {
	Name       string `json:"name"`
	Role       string `json:"role"`
	Passphrase string `json:"passphrase"`
}

func (h AccountHandler) Create(c *gin.Context) {
	var req createAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	acc, err := h.useCase.Create(c.Request.Context(), application.CreateAccountInput{
		Name:       req.Name,
		Role:       domain.Role(req.Role).Normalized(),
		Passphrase: req.Passphrase,
	})
	if err != nil {
		writeAuthError(c, err)
		return
	}
	c.JSON(http.StatusOK, toAccountResponse(acc))
}

type updateAccountRequest struct {
	Name       *string `json:"name"`
	Role       *string `json:"role"`
	Passphrase *string `json:"passphrase"`
}

func (h AccountHandler) Update(c *gin.Context) {
	var req updateAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	in := application.UpdateAccountInput{Name: req.Name, Passphrase: req.Passphrase}
	if req.Role != nil {
		r := domain.Role(*req.Role).Normalized()
		in.Role = &r
	}
	if err := h.useCase.Update(c.Request.Context(), c.Param("id"), in); err != nil {
		writeAuthError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h AccountHandler) Delete(c *gin.Context) {
	if err := h.useCase.Delete(c.Request.Context(), c.Param("id")); err != nil {
		writeAuthError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
