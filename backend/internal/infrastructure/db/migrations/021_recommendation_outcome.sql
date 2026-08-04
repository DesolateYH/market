-- 推荐效果回测的落库结果：某一轮推荐里的某只基金，在推荐后 N 个交易日的真实收益。
--
-- 为什么不能挂在 industry_recommendation_pick 上：replaceIndustryPicks 在每次
-- Complete 时都会先 DELETE 再 INSERT 整批 pick 行，任何"事后算出来的"字段都会被
-- 连带抹掉。回测结果的生命周期和 pick 行不同，必须单独一张表。
--
-- entry_nav / eval_nav 都取自同一条累计净值序列（FundNavHistory），所以
-- return_pct 可以直接由这一行自证：eval_nav / entry_nav - 1。故意不混用 pick 上
-- 记录的入场净值——基金份额拆分后上游会重述整条历史，而那个快照不会跟着重述，
-- 两者相除会把一次拆分报成一笔巨额收益。
--
-- eval_trade_date 是净值序列里入场那根 bar 之后第 horizon_days 根 bar 的日期，
-- 不是"入场日期 + N 天"。本仓库没有交易日历，也不该现编一个：+30 天会落在假期
-- 或周末上，春节前后能差出一整周。
--
-- horizon_days 进唯一键：同一只基金的 30 日与 90 日结果是两次不同的测量，互不覆盖；
-- 而同一 (run, code, horizon) 重算时必须 UPDATE 而不是新增一行，否则每打开一次
-- 回测页样本量就翻一倍，平均收益跟着漂。
CREATE TABLE IF NOT EXISTS recommendation_outcome (
  id               TEXT NOT NULL PRIMARY KEY,
  user_id          TEXT NOT NULL,
  run_id           TEXT NOT NULL
    REFERENCES industry_recommendation_run(industry_recommendation_run_id) ON DELETE CASCADE,
  code             TEXT NOT NULL,
  horizon_days     INTEGER NOT NULL,
  entry_trade_date TEXT NOT NULL,
  entry_nav        REAL NOT NULL,
  eval_trade_date  TEXT NOT NULL,
  eval_nav         REAL NOT NULL,
  return_pct       REAL NOT NULL,
  computed_at      INTEGER NOT NULL
);

-- 重算幂等所依赖的唯一键。
CREATE UNIQUE INDEX IF NOT EXISTS idx_recommendation_outcome_measurement
  ON recommendation_outcome(run_id, code, horizon_days);

-- 读取形态始终是"这个账号这一轮推荐在这个周期下的全部结果"。
CREATE INDEX IF NOT EXISTS idx_recommendation_outcome_run
  ON recommendation_outcome(user_id, run_id, horizon_days);
