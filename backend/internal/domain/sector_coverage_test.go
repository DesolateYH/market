package domain

import "testing"

func TestIndustriesForNameMatchesEveryHitKeyword(t *testing.T) {
	keys := industryKeys(IndustriesForName("华夏中证新能源汽车ETF联接A"))
	if !containsKey(keys, "xinnengyuan") || !containsKey(keys, "qiche") {
		t.Fatalf("新能源汽车基金应同时命中新能源和汽车，实际 %v", keys)
	}
}

func TestIndustriesForNameIgnoresBroadBasedFunds(t *testing.T) {
	if got := IndustriesForName("易方达沪深300ETF联接A"); len(got) != 0 {
		t.Fatalf("宽基不应归入任何行业，实际 %v", industryKeys(got))
	}
	if got := IndustriesForName(""); len(got) != 0 {
		t.Fatalf("空名字不应命中行业，实际 %v", industryKeys(got))
	}
}

func TestCoveredIndustriesSkipsEmptyPositions(t *testing.T) {
	covered := CoveredIndustries([]CurrentPosition{
		{Code: "001", Name: "国泰CES半导体芯片ETF联接A", Amount: 100},
		{Code: "002", Name: "招商中证白酒指数A", Amount: 0}, // 已清仓，不算暴露
		{Code: "003", Name: "", Amount: 100},
	})
	if !covered["bandaoti"] {
		t.Fatal("半导体应被判为已覆盖")
	}
	if covered["baijiu"] {
		t.Fatal("金额为 0 的持仓不应算作已覆盖")
	}
}

func TestUncoveredIndustriesExcludesCoveredOnes(t *testing.T) {
	positions := []CurrentPosition{{Code: "001", Name: "国泰CES半导体芯片ETF联接A", Amount: 100}}
	keys := industryKeys(UncoveredIndustries(positions))
	if containsKey(keys, "bandaoti") {
		t.Fatal("已覆盖的半导体不应出现在未覆盖列表里")
	}
	if !containsKey(keys, "yiyao") {
		t.Fatal("未持有的医药应出现在未覆盖列表里")
	}
	if len(keys) != len(Industries())-1 {
		t.Fatalf("未覆盖数量应为总数减一，实际 %d", len(keys))
	}
}

func industryKeys(list []Industry) []string {
	out := make([]string, 0, len(list))
	for _, ind := range list {
		out = append(out, ind.Key)
	}
	return out
}

func containsKey(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
