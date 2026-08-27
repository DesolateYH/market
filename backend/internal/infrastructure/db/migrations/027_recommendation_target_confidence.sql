-- 调仓建议的每个目标仓位过去都长得一样确定：「加仓白酒到 15%」和「新增某只光伏 ETF
-- 到 3%」，一个建立在景气、资金面、位置三类证据互相印证之上，一个可能只有单一信号，
-- 界面上并列着无从分辨哪一笔该重仓押、哪一笔只是试探。
--
-- 分析判断那条线（analysis_verdict）早就有 confidence，而且它存在的理由不是「显示一个
-- 数字」：记分卡按低/中/高三档拆分准确率，「如果高置信度一档反而更不准，说明这套分析在
-- 最有把握的时候错得最多，而总准确率恰好把这件事平均掉了」。置信度是为了校准。
--
-- 而校准需要一个只在生成那一刻存在的数字：入场时的累计净值。行情快照跑完就丢，第二天
-- 再读这条 run 已无法还原——020_industry_pick_entry_nav.sql 和 Verdict.NavAtVerdict 的
-- 注释都是同一个教训的记录。调仓建议的结算机制是下一轮的事（现有那套回测测的是
-- IndustryFundPick，不是 RecommendationTarget），但这两列今天就得开始写，否则从今天到
-- 结算上线之间的所有建议都永远评不了。
--
-- 用累计净值而不是单位净值：单位净值在分红日按分红金额下跌，用它算收益会把一次分红读成
-- 一次亏损。它与行情接口的 ACCNAV 同口径，可以直接相除。entry_nav_date 是该净值所属的
-- 交易日，也是将来在真实净值序列里定位「入场那根 bar」的唯一依据。
--
-- 前三列都可空 = 未知。entry_nav 存 0 比缺失危险得多：0 会被当成真实价格去做除数，把一只
-- 无法评判的基金报成 +∞% 的神来之笔。历史行保持 NULL，将来结算时按「缺少入场净值」排除
-- 并说明原因，而不是补一个 0。
--
-- is_new_sector 是顺手补的一处静默丢数据：validateTargets 一直在算它，却从来没有落库——
-- replaceTargets 的 INSERT 列清单、targetsFor 的 SELECT、006 的建表语句三处都没有这一列。
-- 所以「新领域」徽章只在生成后那一次响应里出现，重开这条 run 就消失了。它落在本次要动的
-- 同一个 INSERT / SELECT 里。历史行默认 0 = 不显示徽章，与今天的行为完全一致，不制造任何
-- 新说法。
ALTER TABLE recommendation_target ADD COLUMN confidence INTEGER;
ALTER TABLE recommendation_target ADD COLUMN entry_nav REAL;
ALTER TABLE recommendation_target ADD COLUMN entry_nav_date TEXT;
ALTER TABLE recommendation_target ADD COLUMN is_new_sector INTEGER NOT NULL DEFAULT 0;
