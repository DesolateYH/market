package httpapi

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"market-backend/internal/application"
	"market-backend/internal/domain"
	"market-backend/internal/infrastructure/repository"
)

type fakePortfolioMgmt struct {
	archivedID string
	archivedTo bool
	archiveErr error
	created    domain.Portfolio
	getResult  domain.Portfolio
	getErr     error
	listResult []domain.Portfolio
	deleted    string
	updated    domain.Portfolio
	added      domain.Holding
	addErr     error
	createErr  error
	gotUserID  string // userID threaded into Create
}

func (f *fakePortfolioMgmt) AddHolding(_ context.Context, _ string, _ string, holding domain.Holding) error {
	if f.addErr != nil {
		return f.addErr
	}
	f.added = holding
	return nil
}

func (f *fakePortfolioMgmt) Create(_ context.Context, userID string, cmd application.CreatePortfolioCommand) (string, error) {
	if f.createErr != nil {
		return "", f.createErr
	}
	f.gotUserID = userID
	f.created = domain.Portfolio{
		Name:        cmd.Name,
		Description: cmd.Description,
		CashAmount:  cmd.CashAmount,
		RiskProfile: cmd.RiskProfile,
		Holdings:    cmd.Holdings,
	}
	return "new-id", nil
}
func (f *fakePortfolioMgmt) Get(_ context.Context, _ string, id string) (domain.Portfolio, error) {
	if f.getErr != nil {
		return domain.Portfolio{}, f.getErr
	}
	return f.getResult, nil
}
func (f *fakePortfolioMgmt) List(_ context.Context, _ string) ([]domain.Portfolio, error) {
	if f.listResult != nil {
		return f.listResult, nil
	}
	return []domain.Portfolio{{ID: "p1", Name: "P", Holdings: []domain.Holding{{Code: "AAPL", Amount: 1}}}}, nil
}
func (f *fakePortfolioMgmt) Update(_ context.Context, _ string, _ string, cmd application.UpdatePortfolioCommand) error {
	f.updated = domain.Portfolio{
		Name: cmd.Name, Description: cmd.Description, CashAmount: cmd.CashAmount,
		RiskProfile: cmd.RiskProfile, Holdings: cmd.Holdings,
	}
	return nil
}
func (f *fakePortfolioMgmt) Delete(_ context.Context, _ string, id string) error {
	f.deleted = id
	return nil
}

func (f *fakePortfolioMgmt) SetArchived(_ context.Context, _ string, id string, archived bool) error {
	f.archivedID, f.archivedTo = id, archived
	return f.archiveErr
}

type fakeAnalysisUC struct {
	runID string
	err   error
}

func (f *fakeAnalysisUC) RunAndPersist(_ context.Context, _ string, _ string, _ domain.TriggeredBy, onProgress ...func(domain.AnalysisProgress)) (string, error) {
	if len(onProgress) > 0 && onProgress[0] != nil {
		onProgress[0](domain.AnalysisProgress{Stage: domain.StageQuotes, Message: "获取行情 (1/1)", Current: 1, Total: 1})
	}
	return f.runID, f.err
}

type fakeHistory struct {
	summaries  []repository.RunSummary
	quick      []repository.RunSummary
	quickLimit int
	run        domain.AnalysisRun
	getErr     error
}

func (f *fakeHistory) ListQuick(_ context.Context, _ string, limit int) ([]repository.RunSummary, error) {
	f.quickLimit = limit
	return f.quick, nil
}

func (f *fakeHistory) ListByPortfolio(_ context.Context, _ string, _ string, _ int) ([]repository.RunSummary, error) {
	return f.summaries, nil
}
func (f *fakeHistory) Get(_ context.Context, _ string, _ string) (domain.AnalysisRun, error) {
	return f.run, f.getErr
}
func (f *fakeHistory) Delete(_ context.Context, _ string, _ string) error { return nil }

func newPortfolioRouter(t *testing.T, mgmt *fakePortfolioMgmt, an *fakeAnalysisUC, hist *fakeHistory) http.Handler {
	t.Helper()
	return newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(mgmt, an, hist),
		WatchlistHandler: NewWatchlistHandler(&fakeWatchlistUC{}),
		AllowedOrigins:   []string{"*"},
	})
}

func TestCreatePortfolio(t *testing.T) {
	mgmt := &fakePortfolioMgmt{}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})

	body, _ := json.Marshal(map[string]any{
		"name": "Growth", "description": "x", "cash_amount": 300, "risk_profile": "aggressive",
		"holdings": []map[string]any{{
			"code": "AAPL", "amount": 1000, "cost_amount": 900, "yesterday_gain": 12.5, "holding_gain": 100,
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if mgmt.created.Name != "Growth" || mgmt.created.CashAmount != 300 || mgmt.created.RiskProfile != domain.RiskProfileAggressive {
		t.Fatalf("create not forwarded: %+v", mgmt.created)
	}
	if len(mgmt.created.Holdings) != 1 || mgmt.created.Holdings[0].CostAmount != 900 || mgmt.created.Holdings[0].YesterdayGain != 12.5 || mgmt.created.Holdings[0].HoldingGain != 100 {
		t.Fatalf("holding fields not forwarded: %+v", mgmt.created.Holdings)
	}
	// currentUserID(c) must thread the authenticated user ("u-test") into the use case.
	if mgmt.gotUserID != "u-test" {
		t.Fatalf("userID not threaded to use case: got %q, want u-test", mgmt.gotUserID)
	}
}

func TestGetPortfolioNotFound(t *testing.T) {
	mgmt := &fakePortfolioMgmt{getErr: repository.ErrNotFound}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})

	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/missing", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestAnalyzePortfolioReturnsRunID(t *testing.T) {
	r := newPortfolioRouter(t, &fakePortfolioMgmt{}, &fakeAnalysisUC{runID: "run-123"}, &fakeHistory{})

	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/analyze", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]string
	json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["run_id"] != "run-123" {
		t.Fatalf("expected run_id run-123, got %v", resp)
	}
}

func TestListRuns(t *testing.T) {
	hist := &fakeHistory{summaries: []repository.RunSummary{{ID: "r1", Status: domain.RunStatusCompleted}}}
	r := newPortfolioRouter(t, &fakePortfolioMgmt{}, &fakeAnalysisUC{}, hist)

	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/runs", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	var runs []repository.RunSummary
	json.Unmarshal(rec.Body.Bytes(), &runs)
	if len(runs) != 1 || runs[0].ID != "r1" {
		t.Fatalf("unexpected runs: %+v", runs)
	}
}

func TestListQuickRuns(t *testing.T) {
	hist := &fakeHistory{quick: []repository.RunSummary{{ID: "q1", Status: domain.RunStatusCompleted, HoldingsCount: 2}}}
	r := newPortfolioRouter(t, &fakePortfolioMgmt{}, &fakeAnalysisUC{}, hist)

	req := httptest.NewRequest(http.MethodGet, "/api/analysis-runs?limit=10", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var runs []repository.RunSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(runs) != 1 || runs[0].ID != "q1" {
		t.Fatalf("unexpected runs: %+v", runs)
	}
	if hist.quickLimit != 10 {
		t.Fatalf("limit not forwarded, got %d", hist.quickLimit)
	}
}

func TestExportPortfolioJSON(t *testing.T) {
	mgmt := &fakePortfolioMgmt{getResult: domain.Portfolio{
		ID: "p1", Name: "核心组合", Holdings: []domain.Holding{{Code: "600519", Name: "贵州茅台", Amount: 1000, CostAmount: 900}},
	}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/export", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, ".json") {
		t.Fatalf("expected json attachment disposition, got %q", cd)
	}
	if body := rec.Body.String(); !strings.Contains(body, "600519") || !strings.Contains(body, "核心组合") {
		t.Fatalf("expected holdings in body, got %s", body)
	}
}

func TestExportPortfolioCSV(t *testing.T) {
	mgmt := &fakePortfolioMgmt{getResult: domain.Portfolio{
		ID: "p1", Name: "核心组合", Holdings: []domain.Holding{{Code: "600519", Name: "贵州茅台", Amount: 1000, CostAmount: 900}},
	}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/export?format=csv", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, ".csv") {
		t.Fatalf("expected csv attachment disposition, got %q", cd)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "code,name,amount,cost_amount") {
		t.Fatalf("expected csv header, got %s", body)
	}
	if !strings.Contains(body, "600519,贵州茅台,1000,900") {
		t.Fatalf("expected csv row, got %s", body)
	}
}

func TestExportPortfolioCSVIsExcelReadableWithGainAndWeight(t *testing.T) {
	mgmt := &fakePortfolioMgmt{getResult: domain.Portfolio{
		ID: "p1", Name: "核心组合", Holdings: []domain.Holding{
			{Code: "600519", Name: "贵州茅台", Amount: 1000, CostAmount: 900, HoldingGain: 100},
			{Code: "000001", Name: "平安银行", Amount: 3000, CostAmount: 3200, HoldingGain: -200},
		},
	}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/export?format=csv", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	// Excel only reads a UTF-8 CSV correctly when it starts with a BOM;
	// without it Chinese names come out as mojibake.
	if !strings.HasPrefix(body, "\ufeff") {
		t.Fatalf("expected a UTF-8 BOM, got %q", body[:min(12, len(body))])
	}
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatalf("export is not valid CSV: %v\nbody=%s", err, body)
	}
	want := []string{"code", "name", "amount", "cost_amount", "holding_gain", "weight_pct"}
	if len(records) != 3 || strings.Join(records[0], ",") != strings.Join(want, ",") {
		t.Fatalf("unexpected header/rows: %+v", records)
	}
	if records[1][4] != "100" || records[1][5] != "25.00" {
		t.Fatalf("unexpected gain/weight for 茅台: %+v", records[1])
	}
	if records[2][4] != "-200" || records[2][5] != "75.00" {
		t.Fatalf("unexpected gain/weight for 平安: %+v", records[2])
	}
}

func TestExportPortfolioCSVWeightIsZeroForAnEmptyBook(t *testing.T) {
	mgmt := &fakePortfolioMgmt{getResult: domain.Portfolio{
		ID: "p1", Name: "空组合", Holdings: []domain.Holding{{Code: "X", Name: "零", Amount: 0}},
	}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/export?format=csv", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatalf("export is not valid CSV: %v", err)
	}
	if records[1][5] != "0.00" {
		t.Fatalf("expected a 0.00 weight, not NaN: %q", records[1][5])
	}
}

func TestExportPortfolioCSVEscapesAndNeutralizesFormulas(t *testing.T) {
	mgmt := &fakePortfolioMgmt{getResult: domain.Portfolio{
		ID: "p1", Name: "核心组合", Holdings: []domain.Holding{
			{Code: "600519", Name: "贵州茅台, 白酒\"A\"", Amount: 1000, CostAmount: 900},
			{Code: "=cmd", Name: "@evil", Amount: 5, CostAmount: 5},
		},
	}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/p1/export?format=csv", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	records, err := csv.NewReader(strings.NewReader(rec.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("export is not valid CSV: %v\nbody=%s", err, rec.Body.String())
	}
	if len(records) != 3 {
		t.Fatalf("expected header + 2 rows, got %d records: %+v", len(records), records)
	}
	// A name with comma and quotes must survive as a single, intact field.
	if records[1][1] != "贵州茅台, 白酒\"A\"" {
		t.Fatalf("name with comma/quote corrupted: %q", records[1][1])
	}
	// Formula-prefixed cells must be neutralized with a leading apostrophe.
	if records[2][0] != "'=cmd" {
		t.Fatalf("code formula not neutralized: %q", records[2][0])
	}
	if records[2][1] != "'@evil" {
		t.Fatalf("name formula not neutralized: %q", records[2][1])
	}
}

func TestExportPortfolioNotFound(t *testing.T) {
	r := newPortfolioRouter(t, &fakePortfolioMgmt{getErr: repository.ErrNotFound}, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios/nope/export", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestListPortfoliosIncludesInvestedAmount(t *testing.T) {
	mgmt := &fakePortfolioMgmt{listResult: []domain.Portfolio{
		{ID: "p1", Name: "核心组合", Holdings: []domain.Holding{{Code: "AAPL", Amount: 300}, {Code: "600519", Amount: 700}}},
	}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var items []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if got := items[0]["invested_amount"]; got != float64(1000) {
		t.Fatalf("expected invested_amount 1000, got %v", got)
	}
}

func TestListPortfoliosIncludesHoldingCodesAndAmounts(t *testing.T) {
	mgmt := &fakePortfolioMgmt{listResult: []domain.Portfolio{
		{ID: "p1", Name: "核心组合", Holdings: []domain.Holding{{Code: "AAPL", Name: "苹果", Amount: 300}}},
	}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var items []struct {
		Holdings []struct {
			Code   string  `json:"code"`
			Name   string  `json:"name"`
			Amount float64 `json:"amount"`
		} `json:"holdings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(items) != 1 || len(items[0].Holdings) != 1 {
		t.Fatalf("expected one portfolio with one holding, got %+v", items)
	}
	if items[0].Holdings[0].Code != "AAPL" || items[0].Holdings[0].Amount != 300 {
		t.Fatalf("unexpected holding: %+v", items[0].Holdings[0])
	}
	// The name travels too: quotes for US/A-shares come back with the ticker as
	// their name, so the list is the only place a readable name exists.
	if items[0].Holdings[0].Name != "苹果" {
		t.Fatalf("expected the stored name, got %q", items[0].Holdings[0].Name)
	}
}

func TestListPortfoliosHoldingsIsAlwaysAnArray(t *testing.T) {
	mgmt := &fakePortfolioMgmt{listResult: []domain.Portfolio{{ID: "p1", Name: "空组合"}}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"holdings":[]`) {
		t.Fatalf("expected an empty array, got %s", rec.Body.String())
	}
}

func TestListPortfoliosCarriesArchivedAt(t *testing.T) {
	// Every archive-aware thing the browser does reads this one field off the
	// list: the "显示已归档" toggle, the dimmed card, the account-wide holdings
	// total that leaves archived books out, and the assistant's list of books it
	// may write to. Dropping it from the projection turned all of them off while
	// the archive itself kept working, so a retired book stayed in every total.
	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	mgmt := &fakePortfolioMgmt{listResult: []domain.Portfolio{
		{ID: "p1", Name: "退役组合", ArchivedAt: &at},
		{ID: "p2", Name: "在用组合"},
	}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodGet, "/api/portfolios", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var items []struct {
		ID         string `json:"id"`
		ArchivedAt string `json:"archived_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected two portfolios, got %+v", items)
	}
	// The detail endpoint marshals domain.Portfolio directly, so the list has to
	// agree with it: the browser slices the first ten characters for the date.
	if items[0].ArchivedAt != "2026-03-04T05:06:07Z" {
		t.Fatalf("archived book: archived_at=%q", items[0].ArchivedAt)
	}
	// A live book must have no key at all, not a zero timestamp: the browser
	// treats any present value as "this one is retired".
	if items[1].ArchivedAt != "" {
		t.Fatalf("live book should have no archived_at, got %q", items[1].ArchivedAt)
	}
	if strings.Count(rec.Body.String(), "archived_at") != 1 {
		t.Fatalf("expected archived_at only on the archived book, got %s", rec.Body.String())
	}
}

func TestAttachmentDisposition(t *testing.T) {
	got := attachmentDisposition("核心组合.csv")
	if !strings.Contains(got, "filename*=UTF-8''") {
		t.Fatalf("missing RFC 5987 filename*: %q", got)
	}
	if !strings.Contains(got, url.PathEscape("核心组合.csv")) {
		t.Fatalf("filename* not percent-encoded: %q", got)
	}
	if !strings.Contains(got, `filename="`) {
		t.Fatalf("missing ascii filename fallback: %q", got)
	}
	if empty := attachmentDisposition(""); !strings.Contains(empty, "download") {
		t.Fatalf("empty name should fall back to a default: %q", empty)
	}
}

func TestUpdateAndDeletePortfolioRoutes(t *testing.T) {
	mgmt := &fakePortfolioMgmt{getResult: domain.Portfolio{ID: "p1", Name: "核心组合"}}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})

	body, _ := json.Marshal(map[string]any{
		"name": "改名", "description": "d", "cash_amount": 100, "risk_profile": "conservative",
		"holdings": []map[string]any{{"code": "AAPL", "amount": 1}},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/portfolios/p1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/portfolios/p1", nil))
	if rec.Code != http.StatusNoContent || mgmt.deleted != "p1" {
		t.Fatalf("delete status=%d deleted=%q", rec.Code, mgmt.deleted)
	}
}

func TestGetAndDeleteAnalysisRunRoutes(t *testing.T) {
	hist := &fakeHistory{run: domain.AnalysisRun{ID: "r1", Report: "# 报告"}}
	r := newPortfolioRouter(t, &fakePortfolioMgmt{}, &fakeAnalysisUC{}, hist)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analysis-runs/r1", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "报告") {
		t.Fatalf("get run: status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/analysis-runs/r1", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete run: status=%d", rec.Code)
	}
}

func TestGetAnalysisRunNotFoundIs404(t *testing.T) {
	hist := &fakeHistory{getErr: repository.ErrNotFound}
	r := newPortfolioRouter(t, &fakePortfolioMgmt{}, &fakeAnalysisUC{}, hist)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analysis-runs/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

// The 中文名 input, the CSV importer and the screenshot importer all send
// holdings[].name, and the payload struct had no such field — so a name the
// resolver doesn't know (an obscure fund, a screenshot-only label) was silently
// dropped and the holdings table showed a dash. Worse, 复制组合 and 加入组合
// resend the whole book, so they wiped names that were already stored.
func TestCreatePortfolioKeepsTheHoldingName(t *testing.T) {
	uc := &fakePortfolioMgmt{}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(uc, &fakeAnalysisUC{}, &fakeHistory{}),
		AllowedOrigins:   []string{"*"},
	})

	body, _ := json.Marshal(map[string]any{
		"name": "核心", "description": "", "cash_amount": 0, "risk_profile": "balanced",
		"holdings": []map[string]any{{"code": "110011", "name": "易方达优质精选混合", "amount": 3000}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(uc.created.Holdings) != 1 {
		t.Fatalf("holdings = %+v", uc.created.Holdings)
	}
	if got := uc.created.Holdings[0].Name; got != "易方达优质精选混合" {
		t.Fatalf("name = %q, want the one the client sent", got)
	}
}

func TestUpdatePortfolioKeepsTheHoldingName(t *testing.T) {
	uc := &fakePortfolioMgmt{}
	r := newTestRouter(RouterArgs{
		PortfolioUseCase: settingsTestPortfolioUseCase{},
		SettingsUseCase:  &fakeSettings{},
		PortfolioHandler: NewPortfolioHandler(uc, &fakeAnalysisUC{}, &fakeHistory{}),
		AllowedOrigins:   []string{"*"},
	})

	body, _ := json.Marshal(map[string]any{
		"name": "核心", "description": "", "cash_amount": 0, "risk_profile": "balanced",
		"holdings": []map[string]any{{"code": "600519", "name": "贵州茅台", "amount": 1000}},
	})
	req := httptest.NewRequest(http.MethodPut, "/api/portfolios/p1", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(uc.updated.Holdings) != 1 || uc.updated.Holdings[0].Name != "贵州茅台" {
		t.Fatalf("updated holdings = %+v", uc.updated.Holdings)
	}
}

func TestAddHoldingForwardsTheHoldingAndAnswers201(t *testing.T) {
	mgmt := &fakePortfolioMgmt{}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})

	body, _ := json.Marshal(map[string]any{"code": "600519", "name": "贵州茅台", "amount": 1000, "cost_amount": 900})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/holdings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if mgmt.added.Code != "600519" || mgmt.added.Amount != 1000 || mgmt.added.CostAmount != 900 || mgmt.added.Name != "贵州茅台" {
		t.Fatalf("holding not forwarded: %+v", mgmt.added)
	}
}

func TestAddHoldingDuplicateIsAConflict(t *testing.T) {
	mgmt := &fakePortfolioMgmt{addErr: application.ErrHoldingExists}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})

	body, _ := json.Marshal(map[string]any{"code": "600519", "amount": 1000})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/holdings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for a duplicate, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAddHoldingMissingPortfolioIs404(t *testing.T) {
	mgmt := &fakePortfolioMgmt{addErr: repository.ErrNotFound}
	r := newPortfolioRouter(t, mgmt, &fakeAnalysisUC{}, &fakeHistory{})

	body, _ := json.Marshal(map[string]any{"code": "600519", "amount": 1000})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/missing/holdings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func postArchive(t *testing.T, uc *fakePortfolioMgmt, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := newPortfolioRouter(t, uc, &fakeAnalysisUC{}, &fakeHistory{})
	req := httptest.NewRequest(http.MethodPost, "/api/portfolios/p1/archive", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// A finished book's only exit was Delete, which takes the ledger, the snapshots
// and the analysis history with it — the three things that make a finished book
// worth keeping at all.
func TestPortfolioHandlerArchivesABook(t *testing.T) {
	uc := &fakePortfolioMgmt{}
	rec := postArchive(t, uc, `{"archived":true}`)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.archivedID != "p1" || !uc.archivedTo {
		t.Fatalf("archive did not reach the use case: id=%q to=%v", uc.archivedID, uc.archivedTo)
	}
}

// One route with the state in the body, not /archive + /unarchive: the two
// directions are one column write, and two endpoints is how they drift.
func TestPortfolioHandlerRestoresABook(t *testing.T) {
	uc := &fakePortfolioMgmt{}
	rec := postArchive(t, uc, `{"archived":false}`)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if uc.archivedID != "p1" || uc.archivedTo {
		t.Fatalf("restore did not reach the use case: id=%q to=%v", uc.archivedID, uc.archivedTo)
	}
}

// An absent key must not read as false: a malformed request would then quietly
// un-archive whatever it was aimed at.
func TestPortfolioHandlerRefusesAnArchiveRequestWithNoState(t *testing.T) {
	uc := &fakePortfolioMgmt{}
	rec := postArchive(t, uc, `{}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
	if uc.archivedID != "" {
		t.Fatalf("the use case was called anyway: %q", uc.archivedID)
	}
	if !strings.Contains(rec.Body.String(), "archived") {
		t.Fatalf("the error should name the missing field: %s", rec.Body.String())
	}
}
