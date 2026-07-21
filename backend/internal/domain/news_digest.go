package domain

import (
	"strings"
	"time"
)

// DigestSentiment 表示某行业受新闻影响的方向。
type DigestSentiment string

const (
	SentimentPositive DigestSentiment = "positive"
	SentimentNegative DigestSentiment = "negative"
	SentimentNeutral  DigestSentiment = "neutral"
)

const (
	DigestStatusCompleted = "completed"
	DigestStatusFailed    = "failed"
)

// NormalizeSentiment 把模型返回的中英文情绪词归一到三种枚举之一，
// 无法识别时回退到中性，避免脏数据进入存储。
func NormalizeSentiment(raw string) DigestSentiment {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "positive", "利好", "正面", "积极":
		return SentimentPositive
	case "negative", "利空", "负面", "消极":
		return SentimentNegative
	default:
		return SentimentNeutral
	}
}

// IndustryImpact 是一条结构化的行业影响判断。
type IndustryImpact struct {
	Industry  string          `json:"industry"`
	Sentiment DigestSentiment `json:"sentiment"`
	Impact    string          `json:"impact"`
	Articles  []string        `json:"articles"`
}

// NewsDigestDraft 是 AI 解析出的原始解读（落库前）。
type NewsDigestDraft struct {
	Summary    string           `json:"summary"`
	Industries []IndustryImpact `json:"industries"`
	Warnings   []string         `json:"warnings"`
}

// NewsDigest 是一份持久化的全局资讯解读。
type NewsDigest struct {
	ID           string           `json:"id"`
	WindowFrom   int64            `json:"window_from"`
	WindowTo     int64            `json:"window_to"`
	ArticleCount int              `json:"article_count"`
	Summary      string           `json:"summary"`
	Industries   []IndustryImpact `json:"industries"`
	Model        string           `json:"model"`
	Status       string           `json:"status"`
	Warnings     []string         `json:"warnings"`
	CreatedAt    time.Time        `json:"created_at"`
	ErrorMessage string           `json:"error_message,omitempty"`
}
