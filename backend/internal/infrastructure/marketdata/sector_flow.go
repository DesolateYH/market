package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"market-backend/internal/domain"

	"github.com/go-resty/resty/v2"
)

// sectorFlowLimit is how many sectors each side (inflow/outflow) carries. The
// AI only needs the day's leaders to judge 资金面; the full 500-row board is
// prompt noise.
const sectorFlowLimit = 10

// SectorFlowProvider reads the day's sector main-capital flow board from
// EastMoney (push2delay: the delayed mirror — push2 itself answers this host
// with an empty reply, and a recommendation doesn't need tick-fresh flows).
type SectorFlowProvider struct {
	client  *resty.Client
	baseURL string
	now     func() time.Time
}

type SectorFlowArgs struct {
	Timeout time.Duration
}

func NewSectorFlowProvider(args SectorFlowArgs) SectorFlowProvider {
	timeout := args.Timeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	client := resty.New()
	client.SetTimeout(timeout)
	return SectorFlowProvider{client: client, baseURL: "https://push2delay.eastmoney.com", now: time.Now}
}

// SectorFlows returns the day's top sector inflows and outflows, stamped with
// the observation time in market (Shanghai) time.
func (p SectorFlowProvider) SectorFlows(ctx context.Context) (domain.MarketContext, error) {
	inflows, err := p.fetchBoard(ctx, "1")
	if err != nil {
		return domain.MarketContext{}, fmt.Errorf("获取板块主力净流入失败: %w", err)
	}
	outflows, err := p.fetchBoard(ctx, "0")
	if err != nil {
		return domain.MarketContext{}, fmt.Errorf("获取板块主力净流出失败: %w", err)
	}
	return domain.MarketContext{
		AsOf:        p.now().In(shanghai()).Format("2006-01-02 15:04"),
		TopInflows:  inflows,
		TopOutflows: outflows,
		Note:        "东方财富延时行情，主力资金为超大单+大单净额，单位亿元；盘中数据收盘前可能变化",
	}, nil
}

// fetchBoard reads one side of the board: po=1 sorts by net inflow descending,
// po=0 ascending (the biggest outflows). fs=m:90+t:2 is the industry-board
// universe; the '+' must stay literal, so the URL is built by hand instead of
// through query-param encoding.
func (p SectorFlowProvider) fetchBoard(ctx context.Context, po string) ([]domain.SectorFlow, error) {
	url := p.baseURL + "/api/qt/clist/get?fid=f62&po=" + po +
		"&pz=" + strconv.Itoa(sectorFlowLimit) +
		"&pn=1&np=1&fltt=2&invt=2&fs=m:90+t:2&fields=f12,f14,f3,f62,f184"
	resp, err := p.client.R().
		SetContext(ctx).
		SetHeader("User-Agent", "Mozilla/5.0 (compatible; market-backend/1.0)").
		SetHeader("Referer", "https://data.eastmoney.com/").
		Get(url)
	if err != nil {
		return nil, err
	}
	if resp.IsError() {
		return nil, fmt.Errorf("上游返回 %d", resp.StatusCode())
	}
	var payload sectorFlowResponse
	if err := json.Unmarshal(resp.Body(), &payload); err != nil {
		return nil, fmt.Errorf("资金流数据无法解析: %w", err)
	}
	if payload.Data == nil || len(payload.Data.Diff) == 0 {
		return nil, fmt.Errorf("上游未返回资金流数据")
	}
	out := make([]domain.SectorFlow, 0, len(payload.Data.Diff))
	for _, row := range payload.Data.Diff {
		if row.Name == "" {
			continue
		}
		out = append(out, domain.SectorFlow{
			Name:         row.Name,
			ChangePct:    float64(row.ChangePct),
			MainInflowYi: math.Round(float64(row.NetInflow)/1e8*100) / 100,
			InflowPct:    float64(row.InflowPct),
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("上游未返回资金流数据")
	}
	return out, nil
}

type sectorFlowResponse struct {
	Data *struct {
		Diff []struct {
			Name      string        `json:"f14"`
			ChangePct tolerantFloat `json:"f3"`
			NetInflow tolerantFloat `json:"f62"`
			InflowPct tolerantFloat `json:"f184"`
		} `json:"diff"`
	} `json:"data"`
}

// tolerantFloat decodes EastMoney's numeric fields, which flip to the string
// "-" when a value is missing (e.g. right at the open). A dash reads as 0
// rather than failing the whole board.
type tolerantFloat float64

func (f *tolerantFloat) UnmarshalJSON(data []byte) error {
	text := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if text == "" || text == "-" || text == "null" {
		*f = 0
		return nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		*f = 0
		return nil
	}
	*f = tolerantFloat(value)
	return nil
}
