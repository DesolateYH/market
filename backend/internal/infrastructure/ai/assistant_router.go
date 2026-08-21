package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/application"
	"market-backend/internal/domain"
)

// AssistantRouter decides what one chat turn is asking for.
//
// A text-only call on purpose: it is told whether an image is attached but never
// reads its bytes, which keeps routing cheap enough to run on every message.
type AssistantRouter struct {
	generator TextGenerator
}

func NewAssistantRouter() AssistantRouter {
	return NewAssistantRouterWithGenerator(NewAnalyzerDispatcher())
}

func NewAssistantRouterWithGenerator(generator TextGenerator) AssistantRouter {
	return AssistantRouter{generator: generator}
}

const assistantRouterSystemPrompt = `你是一个意图分类器。只输出 JSON 对象，不输出 Markdown、解释或代码块。
你不执行任何操作，也不编造用户没有提供的信息。`

// routerReply is the shape the model must answer in.
type routerReply struct {
	Intent      string `json:"intent"`
	PortfolioID string `json:"portfolio_id"`
	Reply       string `json:"reply"`
}

func buildRouterUserPrompt(req application.AssistantRouteRequest) (string, error) {
	index, err := json.MarshalIndent(req.Index, "", "  ")
	if err != nil {
		return "", fmt.Errorf("serialize assistant index: %w", err)
	}
	var b strings.Builder
	b.WriteString(`判断用户这句话想做哪一件事。

输出格式：{"intent": "", "portfolio_id": "", "reply": ""}

intent 只能是以下之一：
- ask：在问**某一个组合**的事（它的持仓、行情、穿透、上次分析），不要求改任何数据
- ask_account：在问**整个账户合计**的事——一共赚了多少、一共交了多少手续费、
  有几本账、哪本账赚最多、总资产多少。判断依据是"要把多本账加起来才能答"，
  而不是句子里有没有"一共"两个字
- import_holdings：想从截图导入持仓
- add_trade：想记一笔买入/卖出/分红
- patch_holdings：想改某个持仓的金额或成本、删掉某一行、或改现金
- watchlist_add：想把标的加进观察名单
- create_alert：想**新建**一条价格或收益的提醒
- patch_alert：想改**已有的**那条提醒——关掉它、重新打开它、或者换一个阈值。
  判断依据是句子指向的是账户索引里已经存在的一条规则
- unknown：以上都不像，或者信息不足以判断

规则：
1. portfolio_id 只能填下面「账户索引」里出现过的 id。**判断不出是哪个组合就留空字符串**——留空会让界面问用户，而填错会把钱记到别的组合上；ask_account 不需要 portfolio_id，留空；
2. reply 只在 intent 为 unknown 时填，用一句中文说明还缺什么信息；其余情况留空；
3. 不要输出任何金额、代码或日期——那是下一步的事，你只负责分类；
4. 分不出来就回 unknown。硬猜一个意图会让用户看到一张莫名其妙的卡片。

`)
	if req.HasImage {
		b.WriteString("这一轮**有一张图片**（你看不到内容）。持仓列表截图对应 import_holdings；交易确认单截图对应 add_trade。\n\n")
	}
	if req.CurrentPortfolioID != "" {
		fmt.Fprintf(&b, "用户当前正在看的组合 id：%s\n\n", req.CurrentPortfolioID)
	}
	for _, turn := range req.History {
		fmt.Fprintf(&b, "%s：%s\n", turn.Role, turn.Content)
	}
	fmt.Fprintf(&b, "\n账户索引：\n%s\n\n用户这句话：\n%s\n", index, req.Message)
	return b.String(), nil
}

// Route classifies one turn.
func (r AssistantRouter) Route(
	ctx context.Context, req application.AssistantRouteRequest, config domain.AIConfig,
) (application.AssistantRoute, error) {
	userPrompt, err := buildRouterUserPrompt(req)
	if err != nil {
		return application.AssistantRoute{}, err
	}
	text, err := r.generator.GenerateText(ctx, assistantRouterSystemPrompt, userPrompt, config)
	if err != nil {
		return application.AssistantRoute{}, err
	}
	var reply routerReply
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &reply); err != nil {
		return application.AssistantRoute{}, fmt.Errorf("parse assistant route JSON: %w", err)
	}

	intent := application.AssistantIntent(strings.TrimSpace(reply.Intent))
	if !intent.Valid() {
		// Never carry an invented intent forward.
		intent = application.IntentUnknown
	}
	// An image with no textual clue is a holdings screenshot far more often than
	// anything else, and guessing wrong costs one recognition rather than a wrong
	// write. The card says which reading it took.
	if intent == application.IntentUnknown && req.HasImage {
		intent = application.IntentImportHoldings
	}

	route := application.AssistantRoute{Intent: intent, Reply: strings.TrimSpace(reply.Reply)}
	if id := strings.TrimSpace(reply.PortfolioID); id != "" && knownBook(req.Index, id) {
		route.PortfolioID = id
	}
	return route, nil
}

// knownBook reports whether an id is one the index actually offered. A model that
// invents one is pointing at a book that is not there — or worse, at somebody
// else's — so it is dropped and the UI asks instead.
func knownBook(index application.AssistantIndex, id string) bool {
	for _, book := range index.Books {
		if book.ID == id {
			return true
		}
	}
	return false
}
