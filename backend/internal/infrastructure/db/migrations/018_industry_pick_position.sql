-- 行业基金推荐借鉴市场研判方法论后，每个精选基金要带 AI 的位置判断
-- （position_note：未追高 / 追高但有依据），以及该判断依据的确定性口径
-- ——距近 30 个交易日高点的回撤。回撤允许 NULL：净值曲线取不到时是"未知"，
-- 存 0 会误读成"正处高点"。
ALTER TABLE industry_recommendation_pick ADD COLUMN position_note TEXT NOT NULL DEFAULT '';
ALTER TABLE industry_recommendation_pick ADD COLUMN drawdown_from_recent_high_pct REAL;
