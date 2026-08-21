package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"market-backend/internal/domain"
)

type stubQueue struct {
	taskID   string
	importID string
	err      error
	calls    int
	gotImage ImportImage
}

func (s *stubQueue) QueueScreenshot(_ string, image ImportImage) (string, string, error) {
	s.calls++
	s.gotImage = image
	return s.taskID, s.importID, s.err
}

type stubVision struct {
	trades []domain.TradeProposal
	err    error
	calls  int
	gotReq AssistantImageRequest
}

func (s *stubVision) TradesFromImage(
	_ context.Context, req AssistantImageRequest, _ domain.AIConfig,
) ([]domain.TradeProposal, error) {
	s.calls++
	s.gotReq = req
	return s.trades, s.err
}

func screenshot() ImportImage {
	return ImportImage{Filename: "a.png", ContentType: "image/png", Bytes: []byte("x")}
}

// 带图而文字沉默：一律当持仓截图（远比交易记录常见），并且说清楚这是个假设。
func TestTurnWithImageDefaultsToAHoldingsScreenshot(t *testing.T) {
	queue := &stubQueue{taskID: "t1", importID: "i1"}
	router := &stubRouter{}
	svc := imageService(t, router, queue, &stubVision{})

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{Image: screenshot()})
	if err != nil {
		t.Fatalf("TurnWithImage: %v", err)
	}
	if result.TaskID != "t1" || result.ImportID != "i1" {
		t.Fatalf("task=%q import=%q", result.TaskID, result.ImportID)
	}
	// 识别在任务中心跑，助手不新建异步机制，所以这一轮不带提案。
	if len(result.Proposals) != 0 {
		t.Fatalf("proposals = %+v, want none until recognition finishes", result.Proposals)
	}
	if !strings.Contains(result.Reply, "持仓截图") {
		t.Fatalf("reply does not state the assumption: %q", result.Reply)
	}
	// 文字沉默时连路由都不必调：省一次调用，也没有可路由的东西。
	if router.calls != 0 {
		t.Fatalf("routed %d times for a message with no text", router.calls)
	}
}

// 「这是交易记录」那个切换：客户端指定意图，不再问路由。
func TestTurnWithImageHonoursTheExplicitTradeSwitch(t *testing.T) {
	vision := &stubVision{trades: []domain.TradeProposal{
		{Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-20", Amount: 1000},
		{Code: "005827", Side: domain.TradeSideSell, TradeDate: "2026-08-20", Amount: 2000},
	}}
	router := &stubRouter{}
	queue := &stubQueue{taskID: "t1", importID: "i1"}
	svc := imageService(t, router, queue, vision)

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Image: screenshot(), Intent: string(IntentAddTrade), CurrentPortfolioID: "p1",
	})
	if err != nil {
		t.Fatalf("TurnWithImage: %v", err)
	}
	if router.calls != 0 || queue.calls != 0 {
		t.Fatalf("router=%d queue=%d, want neither for an explicit switch", router.calls, queue.calls)
	}
	if len(result.Proposals) != 2 {
		t.Fatalf("got %d proposals, want one per row", len(result.Proposals))
	}
	for _, proposal := range result.Proposals {
		if proposal.Kind != domain.ProposalAddTrade || proposal.PortfolioID != "p1" {
			t.Fatalf("proposal = %+v", proposal)
		}
		if !strings.Contains(proposal.Summary, "记一笔流水") {
			t.Fatalf("summary = %q", proposal.Summary)
		}
	}
	// 模型不许自己猜今天几号。
	if svcTodayMissing(vision.gotReq.Today) {
		t.Fatalf("today = %q", vision.gotReq.Today)
	}
}

// 提案照样过 domain 校验：一笔金额为 0 的要带上 domain 自己那句话。
func TestTurnWithImageValidatesWhatItRead(t *testing.T) {
	vision := &stubVision{trades: []domain.TradeProposal{
		{Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-20", Amount: 0},
	}}
	svc := imageService(t, &stubRouter{}, &stubQueue{}, vision)

	result, _ := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Image: screenshot(), Intent: string(IntentAddTrade), CurrentPortfolioID: "p1",
	})
	if len(result.Proposals) != 1 || len(result.Proposals[0].Problems) == 0 {
		t.Fatalf("proposal = %+v", result.Proposals)
	}
}

// 有文字时路由说话，说的是别的意图就别动那张图——但要说一声图没用上。
func TestTurnWithImageSaysWhenThePictureWasNotUsed(t *testing.T) {
	router := &stubRouter{route: AssistantRoute{Intent: IntentWatchlistAdd, PortfolioID: "p1"}}
	extractors := &stubExtractors{watchlist: domain.WatchlistProposal{
		Name: "候选池", Items: []domain.WatchlistItem{{Code: "600519"}},
	}}
	queue := &stubQueue{}
	vision := &stubVision{}
	svc := imageService(t, router, queue, vision)
	svc.extractors = extractors

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Message: "把 600519 加进候选池", Image: screenshot(),
	})
	if err != nil {
		t.Fatalf("TurnWithImage: %v", err)
	}
	if queue.calls != 0 || vision.calls != 0 {
		t.Fatalf("queue=%d vision=%d", queue.calls, vision.calls)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Kind != domain.ProposalWatchlistAdd {
		t.Fatalf("proposals = %+v", result.Proposals)
	}
	if !strings.Contains(result.Reply, "这张图") {
		t.Fatalf("reply does not mention the unused picture: %q", result.Reply)
	}
}

// 排不进队列就是没排上：不能回一个假的 task_id 让前端等一个不存在的任务。
func TestTurnWithImageReportsAFailedEnqueue(t *testing.T) {
	svc := imageService(t, &stubRouter{}, &stubQueue{err: errors.New("queue full")}, &stubVision{})
	if _, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{Image: screenshot()}); err == nil {
		t.Fatal("want an error when the recognition could not be queued")
	}
}

// 视觉调用失败要说「这张图读不出成交」，不能说成「没听懂你说什么」。
func TestTurnWithImageSaysTheRecognitionFailedNotThatItMisunderstood(t *testing.T) {
	svc := imageService(t, &stubRouter{}, &stubQueue{}, &stubVision{err: errors.New("upstream down")})

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Image: screenshot(), Intent: string(IntentAddTrade), CurrentPortfolioID: "p1",
	})
	if err != nil {
		t.Fatalf("a failed recognition is a normal answer, got err=%v", err)
	}
	if len(result.Proposals) != 0 {
		t.Fatalf("proposals = %+v", result.Proposals)
	}
	if !strings.Contains(result.Reply, "读不出") {
		t.Fatalf("reply = %q", result.Reply)
	}
}

func imageService(t *testing.T, router *stubRouter, queue *stubQueue, vision *stubVision) *AssistantService {
	t.Helper()
	svc := turnService(router, &stubExtractors{}, nil, mainBook())
	svc.screenshots = queue
	svc.vision = vision
	return svc
}

// svcTodayMissing keeps the date assertion in one place: a blank date means the
// model was left to guess what day it is.
func svcTodayMissing(today string) bool { return strings.TrimSpace(today) == "" }

// 抽屉发来的是「用户正在看哪本账」。如果那本账是归档的，把它填进提案会得到一张
// 确认不了、又没有选择器的卡片——一条死路。留空，让界面问。
func TestTradesFromImageDoesNotPrefillAnArchivedBook(t *testing.T) {
	at := assistantArchivedAt()
	router := &stubRouter{}
	vision := &stubVision{trades: []domain.TradeProposal{{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
	}}}
	svc := turnService(router, &stubExtractors{}, nil, []domain.Portfolio{
		{ID: "p1", Name: "主组合"},
		{ID: "old", Name: "退役账户", ArchivedAt: &at},
	})
	svc.vision = vision

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Image: screenshot(), Intent: string(IntentAddTrade), CurrentPortfolioID: "old",
	})
	if err != nil {
		t.Fatalf("TurnWithImage: %v", err)
	}
	if len(result.Proposals) != 1 {
		t.Fatalf("proposals = %+v", result.Proposals)
	}
	if result.Proposals[0].PortfolioID != "" {
		t.Fatalf("portfolio id = %q, want it left for the UI to ask",
			result.Proposals[0].PortfolioID)
	}
	if len(result.Proposals[0].Problems) != 0 {
		t.Fatalf("problems = %v, want none — the book is simply not chosen yet",
			result.Proposals[0].Problems)
	}
	// 归档这件事要说出来，否则「怎么没填我正在看的这本账」没有答案。
	if !strings.Contains(result.Reply, "已归档") {
		t.Fatalf("reply = %q", result.Reply)
	}
}

// 在用的账照常预填——这条路的价值就在于不用每笔都选一次。
func TestTradesFromImagePrefillsALiveBook(t *testing.T) {
	vision := &stubVision{trades: []domain.TradeProposal{{
		Code: "110022", Side: domain.TradeSideBuy, TradeDate: "2026-08-19", Amount: 1000, Shares: shares(500),
	}}}
	svc := imageService(t, &stubRouter{}, &stubQueue{}, vision)

	result, err := svc.TurnWithImage(context.Background(), "u1", AssistantTurnImageCommand{
		Image: screenshot(), Intent: string(IntentAddTrade), CurrentPortfolioID: "p1",
	})
	if err != nil {
		t.Fatalf("TurnWithImage: %v", err)
	}
	if result.Proposals[0].PortfolioID != "p1" {
		t.Fatalf("portfolio id = %q", result.Proposals[0].PortfolioID)
	}
}
