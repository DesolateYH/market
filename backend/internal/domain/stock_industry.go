package domain

import (
	"errors"
	"strings"
)

// ErrUnclassifiedCode marks a code the exchange carries but files under no
// industry — index ETFs, most notably. It is distinct from "unknown code":
// there is nothing wrong with the holding, it simply has no single industry,
// and an industry mix has to say so rather than invent a blank slice.
var ErrUnclassifiedCode = errors.New("该代码没有所属行业板块")

// StockIndustry is one listed code and the industry board it trades under.
type StockIndustry struct {
	Code     string `json:"code"`
	Name     string `json:"name,omitempty"`
	Industry string `json:"industry"`
}

// ExchangePrefix is the market number EastMoney's quote APIs expect in front of
// a six-digit code: 1 for Shanghai, 0 for Shenzhen and Beijing.
//
// Getting it wrong does not fail. Asking for "1.000858" (五粮液's code under
// Shanghai) answers HTTP 200 with an index called 500信息 and an empty industry,
// so a wrong prefix silently misfiles a holding instead of erroring. The rule is
// therefore pinned by test rather than left to a retry-the-other-market loop.
func ExchangePrefix(code string) (string, bool) {
	code = NormalizeCode(code)
	if len(code) != 6 {
		return "", false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	// 6xxxxx 主板, 5xxxxx 沪市基金/ETF, 9xxxxx B 股 → 上交所; the rest (0/3 深市,
	// 1xxxxx 深市基金, 4/8 北交所) answer under 0.
	if strings.IndexByte("659", code[0]) >= 0 {
		return "1." + code, true
	}
	return "0." + code, true
}
