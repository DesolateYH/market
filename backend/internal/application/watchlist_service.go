package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

var ErrWatchlistNotFound = errors.New("观察名单不存在")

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
	if len(in) > domain.MaxWatchlistItems {
		return nil, fmt.Errorf("%w：一个名单最多 %d 个标的（当前 %d 个）",
			domain.ErrInvalidWatchlist, domain.MaxWatchlistItems, len(in))
	}
	out := make([]domain.WatchlistItem, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, it := range in {
		code := domain.NormalizeCode(it.Code)
		if code == "" {
			return nil, fmt.Errorf("%w：请填写标的代码", domain.ErrInvalidWatchlist)
		}
		if len([]rune(code)) > domain.MaxCodeRunes {
			return nil, fmt.Errorf("%w：代码 %q 超过 %d 个字符", domain.ErrInvalidWatchlist, code, domain.MaxCodeRunes)
		}
		if seen[code] {
			return nil, fmt.Errorf("%w：标的 %q 重复，请合并为一行", domain.ErrInvalidWatchlist, code)
		}
		if tooLongNote(it.Note) {
			return nil, fmt.Errorf("%w：%q 的备注超过 %d 个字符", domain.ErrInvalidWatchlist, code, domain.MaxDescriptionRunes)
		}
		seen[code] = true
		out = append(out, domain.WatchlistItem{Code: code, Note: it.Note})
	}
	return out, nil
}

func tooLongNote(note string) bool {
	return len([]rune(strings.TrimSpace(note))) > domain.MaxDescriptionRunes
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
