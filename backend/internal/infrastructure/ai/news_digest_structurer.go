package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"market-backend/internal/domain"
)

type NewsDigestStructurer struct {
	generator TextGenerator
}

func NewNewsDigestStructurer() NewsDigestStructurer {
	return NewNewsDigestStructurerWithGenerator(NewAnalyzerDispatcher())
}

func NewNewsDigestStructurerWithGenerator(generator TextGenerator) NewsDigestStructurer {
	return NewsDigestStructurer{generator: generator}
}

func (s NewsDigestStructurer) Summarize(ctx context.Context, items []domain.NewsItem, config domain.AIConfig) (domain.NewsDigestDraft, error) {
	systemPrompt := `你是一名资深财经分析师。只输出 JSON 对象，不要输出 Markdown、解释或代码块。`
	userPrompt := buildNewsDigestUserPrompt(items)
	text, err := s.generator.GenerateText(ctx, systemPrompt, userPrompt, config)
	if err != nil {
		return domain.NewsDigestDraft{}, err
	}
	var draft domain.NewsDigestDraft
	if err := json.Unmarshal([]byte(extractJSONPayload(text)), &draft); err != nil {
		return domain.NewsDigestDraft{}, fmt.Errorf("parse news digest JSON: %w", err)
	}
	// 归一化情绪，防脏数据。
	for i := range draft.Industries {
		draft.Industries[i].Sentiment = domain.NormalizeSentiment(string(draft.Industries[i].Sentiment))
	}
	return draft, nil
}

type digestPromptArticle struct {
	Title  string `json:"title"`
	Source string `json:"source"`
	Time   string `json:"time"`
}

func buildNewsDigestUserPrompt(items []domain.NewsItem) string {
	arts := make([]digestPromptArticle, 0, len(items))
	for _, it := range items {
		arts = append(arts, digestPromptArticle{
			Title:  it.Title,
			Source: it.SourceLabel,
			Time:   time.Unix(it.PublishedAt, 0).In(domain.CNTime).Format("2006-01-02 15:04"),
		})
	}
	payload, _ := json.MarshalIndent(arts, "", "  ")
	return `下面是最近抓取到的财经新闻标题列表。请：
1. 用中文写一段总体摘要（Markdown，3-5 句），概括这批新闻反映的市场主线；
2. 列出受影响的主要行业（industries 数组），每项字段为 industry、sentiment、impact、articles：
   - industry：行业名称（你自由判断，如"半导体""新能源汽车""房地产"）；
   - sentiment：只能是 "positive"（利好）、"negative"（利空）、"neutral"（中性）之一；
   - impact：1-2 句说明预期影响及理由；
   - articles：支撑该判断的相关新闻标题数组（从输入里挑，可为空）；
3. 输出字段必须为 summary、industries、warnings；warnings 为字符串数组，无则给 []；
4. 只输出 JSON，不要代码块或额外文字。

新闻列表:
` + string(payload)
}
