-- 一次分析是怎么产生的：一次调用（standard），还是看多/看空/裁决三轮（debate）。
--
-- 双方论证各自成列，而不是只留裁决方写出来的报告：辩论的价值恰恰在于**即使裁决
-- 站在看多一边，看空的论点仍然摆在页面上**。一份悄悄把反方意见吸收进「风险提示」
-- 段落的报告，就是这套机制想要替代的那种单向叙事。
--
-- mode 落库的另一个用途是给记分卡切片：辩论产出的判断和常规产出的判断进同一张
-- analysis_verdict 表，于是「辩论到底有没有让判断更准」是一个能用数据回答的问题，
-- 而不是一个立场问题。
--
-- 三列都可空且有默认值：既有的分析记录读回来时行为不变。
ALTER TABLE analysis_run ADD COLUMN mode TEXT NOT NULL DEFAULT 'standard';
ALTER TABLE analysis_run ADD COLUMN debate_bull TEXT NOT NULL DEFAULT '';
ALTER TABLE analysis_run ADD COLUMN debate_bear TEXT NOT NULL DEFAULT '';
