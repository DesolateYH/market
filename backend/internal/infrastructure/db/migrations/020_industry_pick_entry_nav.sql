-- 行业基金推荐一直是只写不读的：跑完一轮"基金发现"，谁也无从知道那几只被推荐的
-- 基金后来涨了还是跌了。缺的不是算法，而是一个数字——推荐当时的净值。它只在生成
-- 那一刻存在（行情快照随即被丢弃），第二天再读这条 run 已无法还原。
--
-- entry_nav 记的是 **累计净值**（含分红再投），不是单位净值：单位净值在分红日会
-- 按分红金额下跌，用它算收益会把一次分红读成一次亏损。它与
-- Data_ACWorthTrend / 行情接口的 ACCNAV 同口径，可以直接相除。
-- entry_nav_date 是该净值所属的交易日，也是回测定位"入场那根 bar"的唯一依据——
-- 不做日期加减，只在真实净值序列里找这一天。
--
-- 两列都允许 NULL，沿用 018 的 drawdown_from_recent_high_pct：净值取不到时是
-- "未知"。这里存 0 比 018 更危险——0 会被当成真实价格去做除数，把一只无法评判的
-- 基金报成 +∞% 的神来之笔。历史行数据据此保持 NULL，回测时按"缺少入场净值"排除
-- 并说明原因，而不是补一个 0。
ALTER TABLE industry_recommendation_pick ADD COLUMN entry_nav REAL;
ALTER TABLE industry_recommendation_pick ADD COLUMN entry_nav_date TEXT;
