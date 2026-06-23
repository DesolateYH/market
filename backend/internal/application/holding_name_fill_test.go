package application

import (
	"context"
	"errors"
	"testing"

	"market-backend/internal/domain"
)

type fakeNameResolver struct {
	names map[string]string
	err   error
}

func (f fakeNameResolver) ResolveName(_ context.Context, code string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.names[code], nil
}

func TestFillMissingHoldingNames_FillsEmptyKeepsExisting(t *testing.T) {
	resolver := fakeNameResolver{names: map[string]string{"600519": "贵州茅台", "AAPL": "苹果"}}
	in := []domain.Holding{
		{Code: "600519", Amount: 1, Name: ""},
		{Code: "AAPL", Amount: 1, Name: "我的苹果"}, // user edited, must be kept
	}
	out := fillMissingHoldingNames(context.Background(), resolver, in)
	if out[0].Name != "贵州茅台" {
		t.Fatalf("expected filled 贵州茅台, got %q", out[0].Name)
	}
	if out[1].Name != "我的苹果" {
		t.Fatalf("expected existing name kept, got %q", out[1].Name)
	}
}

func TestFillMissingHoldingNames_ResolverErrorDoesNotBlock(t *testing.T) {
	resolver := fakeNameResolver{err: errors.New("boom")}
	in := []domain.Holding{{Code: "600519", Amount: 1, Name: ""}}
	out := fillMissingHoldingNames(context.Background(), resolver, in)
	if out[0].Name != "" {
		t.Fatalf("expected name left empty on resolver error, got %q", out[0].Name)
	}
}

func TestFillMissingHoldingNames_NilResolverNoop(t *testing.T) {
	in := []domain.Holding{{Code: "600519", Amount: 1, Name: ""}}
	out := fillMissingHoldingNames(context.Background(), nil, in)
	if out[0].Name != "" {
		t.Fatalf("expected no-op for nil resolver, got %q", out[0].Name)
	}
}
