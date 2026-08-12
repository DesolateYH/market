-- 一次分析里对某个持仓的结构化判断，以及它在 N 个交易日后被行情settle 出来的结果。
--
-- 为什么要有这张表：报告是散文，散文无法被检验。「关注其估值压力」既不会被后续
-- 行情证实也不会被证伪，于是「这套分析到底准不准」这个问题在此之前根本没有答案。
-- 把判断压成 (代码, 方向, 置信度, 窗口) 之后它才是一个能被未来价格结算的断言。
--
-- nav_at_verdict 必须在写入判断的当下就记下来。推荐回测在这件事上吃过亏：早期的
-- 推荐没有记入场净值，事后再也补不回来，那批样本永久无法评估。
--
-- verdict_date 是判断当天的交易日，结算时用它在累计净值序列里定位入场那根 bar；
-- 窗口是「入场 bar 之后第 horizon_days 根 bar」，不是「日期 + N 天」——本仓库没有
-- 交易日历，用日期加减会落到假期上。
--
-- key_assumption 单独成列而不是塞进 rationale：复盘一条错判时，「它建立在什么之上」
-- 比「当时有多确信」有用得多，而混在自由文本里就没法要求模型必须给。
CREATE TABLE IF NOT EXISTS analysis_verdict (
  id             TEXT NOT NULL PRIMARY KEY,
  user_id        TEXT NOT NULL,
  run_id         TEXT NOT NULL REFERENCES analysis_run(id) ON DELETE CASCADE,
  code           TEXT NOT NULL,
  name           TEXT NOT NULL DEFAULT '',
  action         TEXT NOT NULL,
  confidence     INTEGER NOT NULL,
  horizon_days   INTEGER NOT NULL,
  key_assumption TEXT NOT NULL DEFAULT '',
  rationale      TEXT NOT NULL DEFAULT '',
  nav_at_verdict REAL NOT NULL DEFAULT 0,
  verdict_date   TEXT NOT NULL,
  created_at     INTEGER NOT NULL
);

-- 一次分析里同一个代码只应有一条判断：模型偶尔会把同一只基金输出两次（一次 add
-- 一次 hold），两条都留下会让这只基金在记分卡里投两票。
CREATE UNIQUE INDEX IF NOT EXISTS idx_analysis_verdict_run_code
  ON analysis_verdict(run_id, code);

-- 读取形态一：某次分析的全部判断（报告页顶部的卡片区）。
CREATE INDEX IF NOT EXISTS idx_analysis_verdict_run
  ON analysis_verdict(user_id, run_id);

-- 读取形态二：这个账号最近一段时间的全部判断（记分卡按时间窗口扫）。
CREATE INDEX IF NOT EXISTS idx_analysis_verdict_recent
  ON analysis_verdict(user_id, created_at DESC);

-- 读取形态三：某个代码的历史判断（基金详情页的判断时间线）。
CREATE INDEX IF NOT EXISTS idx_analysis_verdict_code
  ON analysis_verdict(user_id, code, created_at DESC);

-- 结算结果单独一张表，理由和 recommendation_outcome 一样：判断行是写一次就不再
-- 变的，结算是事后反复重算的，混在一起会让重算去 UPDATE 判断行本身。
--
-- correct 用 INTEGER 而不是布尔，且允许 NULL：区间涨跌恰好为 0 时既不算判断对了
-- 也不算判断错了，它单列显示，不进准确率的分子与分母。
CREATE TABLE IF NOT EXISTS analysis_verdict_outcome (
  verdict_id       TEXT NOT NULL PRIMARY KEY
    REFERENCES analysis_verdict(id) ON DELETE CASCADE,
  user_id          TEXT NOT NULL,
  entry_trade_date TEXT NOT NULL,
  entry_nav        REAL NOT NULL,
  eval_trade_date  TEXT NOT NULL,
  eval_nav         REAL NOT NULL,
  return_pct       REAL NOT NULL,
  correct          INTEGER,
  computed_at      INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_analysis_verdict_outcome_user
  ON analysis_verdict_outcome(user_id, computed_at DESC);
