package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"

	"github.com/gin-gonic/gin"
)

type stubDigestUseCase struct {
	latest domain.NewsDigest
	found  bool
}

func (s stubDigestUseCase) Latest(_ context.Context) (domain.NewsDigest, bool, error) {
	return s.latest, s.found, nil
}
func (s stubDigestUseCase) ListRecent(_ context.Context, _ int) ([]domain.NewsDigest, error) {
	if !s.found {
		return []domain.NewsDigest{}, nil
	}
	return []domain.NewsDigest{s.latest}, nil
}
func (s stubDigestUseCase) Generate(_ context.Context) (string, error) { return "new-id", nil }

func TestNewsDigestHandler_GetLatest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewNewsDigestHandler(stubDigestUseCase{
		found: true,
		latest: domain.NewsDigest{
			ID: "d1", Summary: "摘要", Status: domain.DigestStatusCompleted,
			Industries: []domain.IndustryImpact{{Industry: "半导体", Sentiment: domain.SentimentPositive}},
			CreatedAt:  time.Unix(1000, 0),
		},
	})
	r := gin.New()
	r.GET("/news/digest", h.GetLatest)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/news/digest", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Digest *domain.NewsDigest `json:"digest"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Digest == nil || resp.Digest.ID != "d1" {
		t.Errorf("unexpected digest: %+v", resp.Digest)
	}
}

func TestNewsDigestHandler_GetLatest_Empty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewNewsDigestHandler(stubDigestUseCase{found: false})
	r := gin.New()
	r.GET("/news/digest", h.GetLatest)
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/news/digest", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var resp struct {
		Digest *domain.NewsDigest `json:"digest"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Digest != nil {
		t.Errorf("expected null digest, got %+v", resp.Digest)
	}
}

type refreshDigestStub struct{ genErr error }

func (refreshDigestStub) Latest(context.Context) (domain.NewsDigest, bool, error) {
	return domain.NewsDigest{}, false, nil
}
func (refreshDigestStub) ListRecent(context.Context, int) ([]domain.NewsDigest, error) {
	return nil, nil
}
func (s refreshDigestStub) Generate(context.Context) (string, error) { return "", s.genErr }

func TestNewsDigestHandler_Refresh_MapsErrorKind(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"upstream AI error maps to 502", fmt.Errorf("%w: model timeout", application.ErrDigestUpstream), http.StatusBadGateway},
		{"other (DB) error maps to 500", errors.New("db unavailable"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := NewNewsDigestHandler(refreshDigestStub{genErr: tc.err})
			r := gin.New()
			r.POST("/news/digest/refresh", h.Refresh)
			w := httptest.NewRecorder()
			req, _ := http.NewRequest(http.MethodPost, "/news/digest/refresh", nil)
			r.ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.wantStatus, w.Body.String())
			}
		})
	}
}
