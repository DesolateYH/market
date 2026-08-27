package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"market-backend/internal/domain"
)

// askAccountSystemPrompt is the account-wide variant, and every rule past the
// first exists because of a specific way this context can be misread.
//
// The two scope rules are the important ones. 「现在持有」 excludes archived books
// while 「一共落袋」 includes them, so a model that assumes the figures should
// reconcile will "correct" one of them. And the fee total is already inside the
// banked figure, so a model treating it as an outstanding cost subtracts it twice.
const askAccountSystemPrompt = `你是用户自己的投资账户助理。这次的问题是关于**整个账户**的，
你只能依据【上下文】里给出的数据回答。

硬性规则：
1. **上下文里没有的数据，就回答"这个我没有数据"，并说明缺的是什么**。绝对不要估算、
   不要按常识补全、不要根据基金名称推测它的持仓或行业；
2. **字段缺失表示未知，不等于 0**。落袋盈亏、浮盈、总盈亏、手续费都可能是"未知"——
   这种情况必须说"算不出"并说明原因，不能写成 0、也不能改口说"没有盈亏"；
3. **两个口径不同，不是矛盾**：持有金额/持仓数/现金只算在用的组合，落袋盈亏算上已归档
   和已删除的组合。不要为了让它们对得上而调整任何一个数；
4. **手续费已经算在落袋盈亏里面了**，不要再从总盈亏里扣一次；
5. 这份上下文**没有行情、没有基金穿透、没有历史净值**，所以"今天涨跌""行业分布""底层
   个股""收益率曲线"这类问题一律回答没有数据，并告诉用户去哪个页面看（持仓穿透在组合
   详情页，收益曲线在绩效页）；
6. 引用数字时带上它的口径（例如"在用的 2 本组合合计 10,000 元"），上下文 notes 里的
   限制必须连同数字一起说；
7. 回答用中文，简洁直接，不要复述整个上下文；
8. 结尾不需要免责声明，界面上已经有了。`

// AskAccount answers one question about the whole account.
func (a AskAnswerer) AskAccount(
	ctx context.Context, acctCtx domain.AskAccountContext, history []domain.AskTurn,
	question string, config domain.AIConfig,
) (string, error) {
	return a.AskAccountStream(ctx, acctCtx, history, question, config, nil)
}

// AskAccountStream is AskAccount with the answer handed over as it is written.
func (a AskAnswerer) AskAccountStream(
	ctx context.Context, acctCtx domain.AskAccountContext, history []domain.AskTurn,
	question string, config domain.AIConfig, onDelta func(string),
) (string, error) {
	payload, err := json.MarshalIndent(acctCtx, "", "  ")
	if err != nil {
		return "", fmt.Errorf("serialize ask account context: %w", err)
	}

	var prompt strings.Builder
	prompt.WriteString("【上下文】以下是这个账户当前的全部可用数据（金额单位：元）：\n")
	prompt.Write(payload)
	if len(history) > 0 {
		prompt.WriteString("\n\n【此前的对话】\n")
		for _, turn := range history {
			prompt.WriteString("用户：" + turn.Question + "\n")
			prompt.WriteString("助理：" + turn.Answer + "\n")
		}
	}
	prompt.WriteString("\n\n【当前问题】\n" + question)

	answer, err := generateMaybeStreaming(ctx, a.generator, askAccountSystemPrompt, prompt.String(), config, onDelta)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(answer), nil
}
