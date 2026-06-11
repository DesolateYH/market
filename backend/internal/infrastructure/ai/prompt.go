package ai

import (
	"encoding/json"
	"fmt"

	"market-backend/internal/domain"
)

const portfolioAnalysisSystemPrompt = `你是一个专业、谨慎的基金和证券组合分析助手。
请根据用户提供的持仓、行情、数据源和 warning 生成 Markdown 分析报告。
必须包含：
1. 当前持仓结构与集中度；
2. 数据质量与行情缺失说明；
3. 主要风险；
4. 可执行的观察清单，但不要给出确定收益承诺；
5. 固定免责声明：本报告由 AI 生成，仅供研究参考，不构成投资建议，市场数据可能延迟或不完整。`

func BuildPortfolioAnalysisMessages(analysis domain.PortfolioAnalysis) (string, string, error) {
	portfolioJSON, err := json.MarshalIndent(analysis, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("portfolio serialization failed: %w", err)
	}
	return portfolioAnalysisSystemPrompt, fmt.Sprintf("请分析以下投资组合数据：\n%s", string(portfolioJSON)), nil
}
