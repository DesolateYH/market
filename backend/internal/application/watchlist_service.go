package application

import (
	"context"
	"errors"
	"fmt"

	"market-backend/internal/domain"
)

var ErrWatchlistNotFound = errors.New("watchlist not found")

type WatchlistRepo interface {
	Create(ctx context.Context, userID string, w domain.Watchlist) (string, error)
	Get(ctx context.Context, userID, id string) (domain.Watchlist, error)
	List(ctx context.Context, userID string) ([]domain.Watchlist, error)
	Update(ctx context.Context, userID string, w domain.Watchlist) error
	Delete(ctx context.Context, userID, id string) error
}

type WatchlistService struct {
	repo WatchlistRepo
}

func NewWatchlistService(repo WatchlistRepo) *WatchlistService {
	return &WatchlistService{repo: repo}
}

type WatchlistCommand struct {
	Name  string
	Items []domain.WatchlistItem
}

func normalizeItems(in []domain.WatchlistItem) ([]domain.WatchlistItem, error) {
	out := make([]domain.WatchlistItem, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, it := range in {
		code := domain.NormalizeCode(it.Code)
		if code == "" {
			return nil, errors.New("watchlist item code is required")
		}
		if seen[code] {
			return nil, fmt.Errorf("duplicate watchlist item code %q", code)
		}
		seen[code] = true
		out = append(out, domain.WatchlistItem{Code: code, Note: it.Note})
	}
	return out, nil
}

func (s *WatchlistService) Create(ctx context.Context, userID string, cmd WatchlistCommand) (string, error) {
	if err := domain.ValidatePortfolioName(cmd.Name); err != nil {
		return "", err
	}
	items, err := normalizeItems(cmd.Items)
	if err != nil {
		return "", err
	}
	return s.repo.Create(ctx, userID, domain.Watchlist{Name: cmd.Name, Items: items})
}

func (s *WatchlistService) Get(ctx context.Context, userID, id string) (domain.Watchlist, error) {
	return s.repo.Get(ctx, userID, id)
}

func (s *WatchlistService) List(ctx context.Context, userID string) ([]domain.Watchlist, error) {
	return s.repo.List(ctx, userID)
}

func (s *WatchlistService) Update(ctx context.Context, userID, id string, cmd WatchlistCommand) error {
	if err := domain.ValidatePortfolioName(cmd.Name); err != nil {
		return err
	}
	items, err := normalizeItems(cmd.Items)
	if err != nil {
		return err
	}
	return s.repo.Update(ctx, userID, domain.Watchlist{ID: id, Name: cmd.Name, Items: items})
}

func (s *WatchlistService) Delete(ctx context.Context, userID, id string) error {
	return s.repo.Delete(ctx, userID, id)
}
