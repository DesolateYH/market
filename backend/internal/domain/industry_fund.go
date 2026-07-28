package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

// ErrInvalidIndustry is returned when an unknown industry key is requested.
var ErrInvalidIndustry = errors.New("行业参数无效")

// Industry maps a curated, user-facing sector to the EastMoney fund-search
// keywords used to build its candidate pool.
type Industry struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Keywords []string `json:"-"`
}

// Industries is the curated v1 registry. Adding an industry = editing this list.
func Industries() []Industry {
	return []Industry{
		{Key: "yiyao", Label: "医药医疗", Keywords: []string{"医药", "医疗", "生物", "健康", "创新药"}},
		{Key: "keji", Label: "科技/TMT", Keywords: []string{"科技", "信息", "计算机", "软件", "数字经济", "人工智能"}},
		{Key: "bandaoti", Label: "半导体/芯片", Keywords: []string{"半导体", "芯片", "集成电路"}},
		{Key: "xinnengyuan", Label: "新能源", Keywords: []string{"新能源", "光伏", "储能", "风电", "电池"}},
		{Key: "qiche", Label: "智能/新能源汽车", Keywords: []string{"新能源车", "智能汽车", "汽车"}},
		{Key: "xiaofei", Label: "大消费", Keywords: []string{"消费", "大消费", "品牌消费"}},
		{Key: "baijiu", Label: "食品饮料/白酒", Keywords: []string{"白酒", "食品", "饮料"}},
		{Key: "jinrong", Label: "金融", Keywords: []string{"金融", "银行", "证券", "非银"}},
		{Key: "junkong", Label: "军工/国防", Keywords: []string{"军工", "国防", "航天"}},
		{Key: "zhizao", Label: "先进制造/高端装备", Keywords: []string{"高端装备", "制造", "机械"}},
		{Key: "hongli", Label: "红利/价值", Keywords: []string{"红利", "价值", "央企"}},
		{Key: "hulianwang", Label: "互联网/港股科技", Keywords: []string{"互联网", "恒生科技", "港股"}},
	}
}

// FindIndustry returns the registered industry for key, or ok=false.
func FindIndustry(key string) (Industry, bool) {
	for _, ind := range Industries() {
		if ind.Key == key {
			return ind, true
		}
	}
	return Industry{}, false
}

type IndustryRunStatus string

const (
	IndustryRunRunning   IndustryRunStatus = "running"
	IndustryRunCompleted IndustryRunStatus = "completed"
	IndustryRunFailed    IndustryRunStatus = "failed"
)

// IndustryFundRun is one persisted "discover funds for an industry" run.
type IndustryFundRun struct {
	ID            string             `json:"id"`
	IndustryKey   string             `json:"industry_key"`
	IndustryLabel string             `json:"industry_label"`
	Status        IndustryRunStatus  `json:"status"`
	Picks         []IndustryFundPick `json:"picks"`
	Report        string             `json:"report"`
	Warnings      []string           `json:"warnings"`
	CreatedAt     time.Time          `json:"created_at"`
	CompletedAt   *time.Time         `json:"completed_at,omitempty"`
	ErrorMessage  string             `json:"error_message,omitempty"`
}

// IndustryFundPick is one recommended fund with its real metrics + AI rationale.
type IndustryFundPick struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	FundType       string  `json:"fund_type,omitempty"`
	Return1M       float64 `json:"return_1m,omitempty"`
	Return3M       float64 `json:"return_3m,omitempty"`
	Return6M       float64 `json:"return_6m,omitempty"`
	Return1Y       float64 `json:"return_1y,omitempty"`
	Manager        string  `json:"manager,omitempty"`
	ManagerStar    int     `json:"manager_star,omitempty"`
	RankInCategory int     `json:"rank_in_category,omitempty"`
	CategoryTotal  int     `json:"category_total,omitempty"`
	ScaleYi        float64 `json:"scale_yi,omitempty"`
	Score          float64 `json:"score"`
	Reason         string  `json:"reason"`
	RiskNote       string  `json:"risk_note"`
	Position       int     `json:"position"`
}

// IndustryCurationCandidate is an enriched candidate fed to scoring + the AI.
type IndustryCurationCandidate struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	FundType       string  `json:"fund_type,omitempty"`
	Return1M       float64 `json:"return_1m"`
	Return3M       float64 `json:"return_3m"`
	Return6M       float64 `json:"return_6m"`
	Return1Y       float64 `json:"return_1y"`
	Manager        string  `json:"manager,omitempty"`
	ManagerStar    int     `json:"manager_star,omitempty"`
	RankInCategory int     `json:"rank_in_category,omitempty"`
	CategoryTotal  int     `json:"category_total,omitempty"`
	ScaleYi        float64 `json:"scale_yi,omitempty"`
	Score          float64 `json:"score"`
}

// IndustryCurationInput is the AI request payload.
type IndustryCurationInput struct {
	Industry   Industry                    `json:"industry"`
	Candidates []IndustryCurationCandidate `json:"candidates"`
}

// IndustryCurationDraftPick is one AI-selected fund (code MUST be in the input).
type IndustryCurationDraftPick struct {
	Code     string `json:"code"`
	Reason   string `json:"reason"`
	RiskNote string `json:"risk_note"`
}

// IndustryCurationDraft is the AI's parsed JSON output.
type IndustryCurationDraft struct {
	Picks    []IndustryCurationDraftPick `json:"picks"`
	Report   string                      `json:"report"`
	Warnings []string                    `json:"warnings"`
}

// composite pre-rank weights — initial heuristics, tunable.
const (
	wIndustryReturn1Y = 0.35
	wIndustryReturn6M = 0.20
	wIndustryReturn3M = 0.15
	wIndustryPeerRank = 0.15
	wIndustryManager  = 0.10
	wIndustryScale    = 0.05
)

// ScoreCandidates computes a transparent composite score per candidate and
// returns a copy sorted by score descending. Factors are min-max normalized
// within the set; missing data contributes neutrally so it is not over-penalized.
func ScoreCandidates(cands []IndustryCurationCandidate) []IndustryCurationCandidate {
	n := len(cands)
	if n == 0 {
		return []IndustryCurationCandidate{}
	}
	// A missing return is not a zero return. Candidates whose performance block
	// failed to load — or funds younger than the period — carried 0, and in a
	// sector that is down across the board 0 is the MAX of the sample, so
	// min-max handed them 1.0 and they outranked every real candidate. Peer rank
	// and scale already fall back to 0.5; these now do too.
	n1y := normalizeOptional(cands, func(c IndustryCurationCandidate) float64 { return c.Return1Y })
	n6m := normalizeOptional(cands, func(c IndustryCurationCandidate) float64 { return c.Return6M })
	n3m := normalizeOptional(cands, func(c IndustryCurationCandidate) float64 { return c.Return3M })

	out := make([]IndustryCurationCandidate, n)
	copy(out, cands)
	for i := range out {
		c := out[i]
		score := wIndustryReturn1Y*n1y[i] +
			wIndustryReturn6M*n6m[i] +
			wIndustryReturn3M*n3m[i] +
			wIndustryPeerRank*peerRankPercentile(c) +
			wIndustryManager*(float64(c.ManagerStar)/5) +
			wIndustryScale*scaleSanity(c.ScaleYi)
		out[i].Score = math.Round(score*10000) / 10000
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// normalizeOptional min-max normalizes a factor over the candidates that
// actually report it, giving the rest a neutral 0.5.
func normalizeOptional(cands []IndustryCurationCandidate, pick func(IndustryCurationCandidate) float64) []float64 {
	out := make([]float64, len(cands))
	present := make([]float64, 0, len(cands))
	for _, c := range cands {
		if v := pick(c); v != 0 {
			present = append(present, v)
		}
	}
	normalized := normalizeFloats(present)
	at := 0
	for i, c := range cands {
		if pick(c) == 0 {
			out[i] = 0.5
			continue
		}
		out[i] = normalized[at]
		at++
	}
	return out
}

func normalizeFloats(values []float64) []float64 {
	out := make([]float64, len(values))
	if len(values) == 0 {
		return out
	}
	mn, mx := values[0], values[0]
	for _, v := range values {
		if v < mn {
			mn = v
		}
		if v > mx {
			mx = v
		}
	}
	if mx == mn {
		for i := range out {
			out[i] = 0.5
		}
		return out
	}
	for i, v := range values {
		out[i] = (v - mn) / (mx - mn)
	}
	return out
}

func peerRankPercentile(c IndustryCurationCandidate) float64 {
	if c.CategoryTotal <= 0 || c.RankInCategory <= 0 {
		return 0.5 // 无同类排名数据时按中性处理，避免把新基金当作垫底
	}
	pct := 1 - float64(c.RankInCategory-1)/float64(c.CategoryTotal)
	if pct < 0 {
		return 0
	}
	if pct > 1 {
		return 1
	}
	return pct
}

func scaleSanity(scaleYi float64) float64 {
	switch {
	case scaleYi <= 0:
		return 0.5 // 未知，按中性处理
	case scaleYi < 0.5:
		return 0.3 // 迷你基金，清盘风险
	case scaleYi <= 100:
		return 1.0 // 健康规模
	default:
		return 0.6 // 规模过大
	}
}

// BuildIndustryPicks maps the AI draft back onto the scored candidates,
// dropping any code not in the shortlist (no invented funds) and de-duping.
// Returns the picks (in AI order) and warnings for anything dropped.
func BuildIndustryPicks(candidates []IndustryCurationCandidate, draft IndustryCurationDraft) ([]IndustryFundPick, []string) {
	byCode := make(map[string]IndustryCurationCandidate, len(candidates))
	for _, c := range candidates {
		byCode[NormalizeCode(c.Code)] = c
	}
	picks := []IndustryFundPick{}
	warnings := []string{}
	seen := map[string]bool{}
	for _, dp := range draft.Picks {
		code := NormalizeCode(dp.Code)
		if code == "" {
			warnings = append(warnings, "AI 返回了空代码，已忽略")
			continue
		}
		c, ok := byCode[code]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("AI 推荐的 %s 不在候选名单中，已忽略", code))
			continue
		}
		if seen[code] {
			warnings = append(warnings, fmt.Sprintf("AI 重复推荐了 %s，已忽略重复项", code))
			continue
		}
		seen[code] = true
		picks = append(picks, IndustryFundPick{
			Code: code, Name: c.Name, FundType: c.FundType,
			Return1M: c.Return1M, Return3M: c.Return3M, Return6M: c.Return6M, Return1Y: c.Return1Y,
			Manager: c.Manager, ManagerStar: c.ManagerStar, RankInCategory: c.RankInCategory,
			CategoryTotal: c.CategoryTotal, ScaleYi: c.ScaleYi, Score: c.Score,
			Reason: dp.Reason, RiskNote: dp.RiskNote, Position: len(picks),
		})
	}
	return picks, warnings
}
