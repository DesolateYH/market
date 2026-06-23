package marketdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
)

func TestNameResolverResolveName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"QuotationCodeTable":{"Data":[{"Code":"600519","Name":"贵州茅台"}],"Status":0}}`))
	}))
	defer srv.Close()

	r := NameResolver{client: resty.New().SetTimeout(2 * time.Second), baseURL: srv.URL}
	name, err := r.ResolveName(context.Background(), "600519")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "贵州茅台" {
		t.Fatalf("expected 贵州茅台, got %q", name)
	}
}

func TestNameResolverEmptyData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"QuotationCodeTable":{"Data":[],"Status":0}}`))
	}))
	defer srv.Close()

	r := NameResolver{client: resty.New(), baseURL: srv.URL}
	name, err := r.ResolveName(context.Background(), "ZZZ")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "" {
		t.Fatalf("expected empty name, got %q", name)
	}
}

func TestNameResolverEmptyCode(t *testing.T) {
	r := NewNameResolver(2 * time.Second)
	name, err := r.ResolveName(context.Background(), "   ")
	if err != nil {
		t.Fatalf("ResolveName: %v", err)
	}
	if name != "" {
		t.Fatalf("expected empty name for blank code, got %q", name)
	}
}
