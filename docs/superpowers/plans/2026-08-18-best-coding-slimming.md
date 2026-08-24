# best-coding skill 瘦身 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 best-coding skill 一次研判的报告从 189 KB 压到 ≤30 KB、耗时从 ~57 min 压到 ~15 min，同时一条纪律都不删。

**Architecture:** 三层改动。① 承接层——新增 `state-latest.json`，让步骤 2 读一个 3 KB 的状态文件而不是昨天的 189 KB 报告，切断"昨天越长今天越长"的复利链。② 报告层——小节白名单 + 每节字节预算，写完由 `check_report.py` 机械校验，不靠自律。③ 输入层——新闻从整份 170 KB 正文改成读 10 KB 的关键标题流、按需 grep 原文。

**Tech Stack:** Python 3.13（仅 stdlib，本机无 pytest，测试用 `unittest`）、`jq`、Markdown。

## Global Constraints

- Skill 根目录：`/Users/ws.qiu/.claude/skills/best-coding/`，本计划所有相对路径以它为基准。
- 该目录**当前无版本控制**。Task 1 会在其中 `git init`，之后每个 task 一个 commit，全部提交在这个独立仓里；market 仓只收本计划文档本身。
- 报告全文硬上限 **30720** 字节。二级小节预算：`0.`=1800、`0.5`=4000、`1.`=3500、`2.`=6000、`3.`=3000、`4.`=7500、`6.`=1200、`7.`=1500、`附录`=1000，合计 29500，余量 1220。
- 本机 `python3` = `/usr/local/bin/python3`（3.13.7），**没有 pytest**，测试一律 `python3 -m unittest`。
- 纪律动作一条都不删：记分卡 / edge、反向证据检索、reject 对照组、换手上限 ≤2、位置硬阈值 ①②③、预登记四要素。改的只是它们在报告里占多少字。
- 所有新写的说明文字用中文，与现有 skill 文档风格一致。

---

### Task 1: 建仓 + `check_report.py`（TDD）

**Files:**
- Create: `/Users/ws.qiu/.claude/skills/best-coding/.gitignore`
- Create: `/Users/ws.qiu/.claude/skills/best-coding/scripts/check_report.py`
- Test: `/Users/ws.qiu/.claude/skills/best-coding/tests/test_check_report.py`

**Interfaces:**
- Consumes: 无（首个 task）
- Produces: `check_report.py` 的 CLI `python3 scripts/check_report.py <报告路径>`（退出码 0 通过 / 1 违规 / 2 用法错）；模块级 `check(text: str) -> list[str]` 返回违规描述列表，空列表表示通过；模块级常量 `TOTAL_LIMIT: int`、`BUDGETS: dict[str, int]`、`ALLOWED: list[tuple[int, str]]`。后续 Task 3、Task 8 依赖这个 CLI 与这些常量名。

- [ ] **Step 1: 初始化仓库并做基线提交**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
git init -q
printf '.DS_Store\n__pycache__/\n*.pyc\n' > .gitignore
git add -A
git commit -q -m "chore: snapshot best-coding skill before the slimming pass"
git log --oneline -1
```

Expected: 打印一行形如 `xxxxxxx chore: snapshot best-coding skill before the slimming pass`。

- [ ] **Step 2: 写失败的测试**

Create `/Users/ws.qiu/.claude/skills/best-coding/tests/test_check_report.py`:

```python
"""check_report.py 的行为测试。本机无 pytest，用 stdlib unittest。

跑法：cd ~/.claude/skills/best-coding && python3 -m unittest discover -s tests -v
"""
import os
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "scripts"))

import check_report  # noqa: E402


def valid_report():
    """一份最小的、应当完全通过的报告。"""
    lines = [
        "> 报告生成时间：2026-08-19 14:00｜数据时效：2026-08-19｜数据状态：盘中快照（截至 14:00）",
        "",
        "# 市场研判报告｜2026-08-19｜A股",
        "",
        "## 0. 一句话结论",
        "结论。",
        "",
        "## 0.5 上次研判复盘",
        "复盘。",
        "",
        "## 1. 宏观与大盘",
        "宏观。",
        "",
        "## 2. 当前值得关注（买入方向）",
        "",
        "### 2.1 短线机会（1–4 周）",
        "短线。",
        "",
        "### 2.2 中线主线（1–6 月）",
        "中线。",
        "",
        "### 2.3 长线赛道（6 月+）",
        "长线。",
        "",
        "## 3. 需要回避或减持（卖出方向）",
        "",
        "### 3.1 短线风险",
        "风险。",
        "",
        "### 3.2 中线压力",
        "压力。",
        "",
        "### 3.3 长线逻辑已破坏",
        "破坏。",
        "",
        "## 4. 当日资金流向与基金买卖方向",
        "",
        "### 4.1 当日资金流向速览",
        "速览。",
        "",
        "### 4.2 当日适合买入的基金方向",
        "",
        "#### 4.2.1 场内（ETF，盘中实时价成交）",
        "场内。",
        "",
        "#### 4.2.2 场外（联接基金/场外指数基金，收盘净值成交）",
        "场外。",
        "",
        "### 4.3 当日适合卖出/回避的基金方向",
        "",
        "#### 4.3.1 场内（ETF，盘中实时价成交）",
        "场内。",
        "",
        "#### 4.3.2 场外（联接基金/场外指数基金，收盘净值成交）",
        "场外。",
        "",
        "## 6. 下周关键催化剂日历",
        "日历。",
        "",
        "## 7. 风险提示",
        "风险。",
        "",
        "## 附录：数据来源一览",
        "来源。",
        "",
        "> **免责声明**：本报告基于公开信息整理，不构成投资建议。",
    ]
    return "\n".join(lines) + "\n"


class TestCheckReport(unittest.TestCase):
    def test_valid_report_passes(self):
        self.assertEqual(check_report.check(valid_report()), [])

    def test_budgets_sum_leaves_headroom(self):
        self.assertEqual(sum(check_report.BUDGETS.values()), 29500)
        self.assertEqual(check_report.TOTAL_LIMIT, 30720)

    def test_total_over_limit_is_flagged(self):
        text = valid_report().replace("宏观。", "宏观。" + "x" * 40000)
        msgs = check_report.check(text)
        self.assertTrue(any("全文" in m and "超出上限" in m for m in msgs), msgs)

    def test_unknown_heading_is_flagged(self):
        text = valid_report().replace(
            "## 0.5 上次研判复盘",
            "## 0.2 收盘前速览\n速览。\n\n## 0.5 上次研判复盘",
        )
        msgs = check_report.check(text)
        self.assertTrue(any("0.2 收盘前速览" in m for m in msgs), msgs)

    def test_deleted_section_5_is_flagged(self):
        text = valid_report().replace(
            "## 6. 下周关键催化剂日历",
            "## 5. 重点基金 / ETF 推荐与回避\n推荐。\n\n## 6. 下周关键催化剂日历",
        )
        msgs = check_report.check(text)
        self.assertTrue(any("5. 重点基金" in m for m in msgs), msgs)

    def test_missing_required_section_is_flagged(self):
        text = valid_report().replace("## 7. 风险提示\n风险。\n\n", "")
        msgs = check_report.check(text)
        self.assertTrue(any("缺少必需小节：7." in m for m in msgs), msgs)

    def test_section_over_budget_is_flagged(self):
        # 0.5 预算 4000 字节，塞 5000 个 ASCII 字符必然超
        text = valid_report().replace("复盘。", "复盘。" + "y" * 5000)
        msgs = check_report.check(text)
        self.assertTrue(any("小节 0.5" in m and "预算 4000" in m for m in msgs), msgs)

    def test_section_budget_counts_nested_subsections(self):
        # 4. 的预算 7500 要把 4.1/4.2/4.2.1… 全算进去
        text = valid_report().replace("速览。", "速览。" + "z" * 8000)
        msgs = check_report.check(text)
        self.assertTrue(any("小节 4." in m and "预算 7500" in m for m in msgs), msgs)

    def test_missing_timestamp_line_is_flagged(self):
        text = valid_report().split("\n", 1)[1]
        msgs = check_report.check(text)
        self.assertTrue(any("首行" in m for m in msgs), msgs)

    def test_missing_disclaimer_is_flagged(self):
        text = valid_report().replace("不构成投资建议。", "仅供参考。")
        msgs = check_report.check(text)
        self.assertTrue(any("免责声明" in m for m in msgs), msgs)

    def test_disclaimer_wording_variant_passes(self):
        # 模板里的实际措辞是"不构成任何形式的投资建议"，不能因为多了几个字就判不过
        text = valid_report().replace("不构成投资建议。", "不构成任何形式的投资建议。")
        self.assertEqual(check_report.check(text), [])


if __name__ == "__main__":
    unittest.main()
```

- [ ] **Step 3: 跑测试确认它失败**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding && python3 -m unittest discover -s tests -v
```

Expected: FAIL —— `ModuleNotFoundError: No module named 'check_report'`。

- [ ] **Step 4: 实现 `check_report.py`**

Create `/Users/ws.qiu/.claude/skills/best-coding/scripts/check_report.py`:

```python
#!/usr/bin/env python3
"""市场研判报告的结构与体积校验。

用法:
    python3 ~/.claude/skills/best-coding/scripts/check_report.py <报告路径>

退出码:
    0  全部通过
    1  存在违规（逐条打印到 stderr）
    2  用法错误或文件读不到

它替代人工自检里"结构与格式"那部分：全文体积、小节白名单、每节字节预算、
必需小节齐全、首行时间戳、末尾免责声明。判断类的检查（候选池是否独立于当日
行情、换手是否超限、位置档位是否采用脚本输出等）机器查不了，仍在 SKILL.md
的自检清单里由人过。
"""
import re
import sys

TOTAL_LIMIT = 30720  # 30 KB

# 允许出现的标题：(层级, 编号前缀)。不在表里的一律违规。
# 编号 5 空缺是有意的——原「5. 重点基金 / ETF 推荐与回避」与 4.2/4.3 重复，已删除，
# 保留跳号是为了让历史报告的小节编号仍能对上。
ALLOWED = [
    (1, "市场研判报告"),
    (2, "0."), (2, "0.5"),
    (2, "1."),
    (2, "2."), (3, "2.1"), (3, "2.2"), (3, "2.3"),
    (2, "3."), (3, "3.1"), (3, "3.2"), (3, "3.3"),
    (2, "4."), (3, "4.1"),
    (3, "4.2"), (4, "4.2.1"), (4, "4.2.2"),
    (3, "4.3"), (4, "4.3.1"), (4, "4.3.2"),
    (2, "6."),
    (2, "7."),
    (2, "附录"),
]

# 二级小节的字节预算。合计 29500，全文上限 30720，余量 1220 留给标题行与时间戳行。
BUDGETS = {
    "0.": 1800,
    "0.5": 4000,
    "1.": 3500,
    "2.": 6000,
    "3.": 3000,
    "4.": 7500,
    "6.": 1200,
    "7.": 1500,
    "附录": 1000,
}

HEADING = re.compile(r"^(#{1,4})\s+(.*)$")
# 长前缀优先，否则 "0.5 上次研判复盘" 会被 "0." 抢先匹配
KEYS = sorted({key for _, key in ALLOWED}, key=len, reverse=True)


def match_key(title):
    for key in KEYS:
        if title.startswith(key):
            return key
    return None


def check(text):
    """返回违规描述列表；空列表表示通过。"""
    violations = []
    lines = text.splitlines(keepends=True)

    total = len(text.encode("utf-8"))
    if total > TOTAL_LIMIT:
        violations.append(
            f"全文 {total} 字节，超出上限 {TOTAL_LIMIT}（超 {total - TOTAL_LIMIT}）"
        )

    sizes = {}      # 二级小节 key -> 字节数（含其下所有三/四级内容）
    current = None
    for lineno, line in enumerate(lines, 1):
        m = HEADING.match(line.rstrip("\n"))
        if m:
            level, title = len(m.group(1)), m.group(2).strip()
            key = match_key(title)
            if key is None or (level, key) not in ALLOWED:
                violations.append(f"第 {lineno} 行标题不在白名单内：{line.strip()}")
            if level == 2:
                current = key
                if key is not None:
                    sizes.setdefault(key, 0)
        if current is not None and current in sizes:
            sizes[current] += len(line.encode("utf-8"))

    for key, limit in BUDGETS.items():
        if key not in sizes:
            violations.append(f"缺少必需小节：{key}")
        elif sizes[key] > limit:
            violations.append(
                f"小节 {key} 占 {sizes[key]} 字节，预算 {limit}（超 {sizes[key] - limit}）"
            )

    first = next((l.strip() for l in lines if l.strip()), "")
    if not (
        first.startswith("> 报告生成时间：")
        and "数据时效：" in first
        and "数据状态：" in first
    ):
        violations.append("首行不是 '> 报告生成时间：…｜数据时效：…｜数据状态：…' 格式")

    tail = text.encode("utf-8")[-500:].decode("utf-8", "ignore")
    # 措辞有变体（"不构成投资建议" / "不构成任何形式的投资建议"），都放行
    if not re.search(r"不构成.{0,12}投资建议", tail):
        violations.append("末尾 500 字节内没有找到免责声明（'不构成…投资建议'）")

    return violations


def main(argv):
    if len(argv) != 2:
        print("用法: python3 check_report.py <报告路径>", file=sys.stderr)
        return 2
    try:
        with open(argv[1], encoding="utf-8") as fh:
            text = fh.read()
    except OSError as exc:
        print(f"读不到文件：{exc}", file=sys.stderr)
        return 2

    violations = check(text)
    if not violations:
        print(f"通过：{argv[1]}（{len(text.encode('utf-8'))} 字节 / 上限 {TOTAL_LIMIT}）")
        return 0

    print(f"不通过：{argv[1]}（{len(violations)} 项）", file=sys.stderr)
    for item in violations:
        print(f"  - {item}", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv))
```

- [ ] **Step 5: 跑测试确认全绿**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding && python3 -m unittest discover -s tests -v
```

Expected: `Ran 11 tests` + `OK`。

- [ ] **Step 6: 对着真实的 08-18 报告跑一遍，确认它抓得出问题**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && python3 ~/.claude/skills/best-coding/scripts/check_report.py \
  tmp_research_out/stock-research-20260818/市场研判报告-20260818.md; echo "exit=$?"
```

Expected: `exit=1`，stderr 里能看到 `全文 189233 字节，超出上限 30720`、若干条 `第 N 行标题不在白名单内`（`0.2 收盘前速览`、`0.5.0b …`、`0.5.4 …`、`5. 重点基金 …`、`1.1`–`1.5` 这些三级标题）、以及 `小节 0.5 占 … 预算 4000` 等超预算项。

- [ ] **Step 7: Commit**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
git add scripts/check_report.py tests/test_check_report.py
git commit -q -m "feat(scripts): add check_report.py to enforce report size and structure"
```

---

### Task 2: 步骤 2 改为读 `state-latest.json`

**Files:**
- Modify: `/Users/ws.qiu/.claude/skills/best-coding/SKILL.md`（`### 步骤 2：承接上一份报告（先看自己上次说了什么）` 整节，改前约在 33–48 行）

**Interfaces:**
- Consumes: 无代码依赖
- Produces: `state-latest.json` 的字段契约——顶层 `date` / `generated_at` / `edge` / `report` / `buy` / `sell` / `watch`；`buy` 与 `sell` 的元素含 `theme` / `layer` / `etf` / `otc` / `since` / `tier` / `thesis` / `falsify` / `review_by`；`watch` 的元素含 `theme` / `upgrade_cond` / `since`。Task 5（模板）、Task 8（回填）都按这份契约写。

- [ ] **Step 1: 替换步骤 2 整节**

在 `SKILL.md` 中，把从 `### 步骤 2：承接上一份报告（先看自己上次说了什么）` 开始、到 `详见 \`references/prediction-ledger.md\` 第三节。` 结束的整段，替换为：

```markdown
### 步骤 2：承接上一次研判（读状态文件，不读昨天的报告）

**在采集任何新数据之前，先读 `tmp_research_out/state-latest.json`。** 它是上一次研判留下的状态快照（约 3 KB），字段如下：

```json
{
  "date": "2026-08-18",
  "generated_at": "2026-08-18 14:55",
  "edge": -0.017,
  "report": "tmp_research_out/stock-research-20260818/市场研判报告-20260818.md",
  "buy": [
    {
      "theme": "银行",
      "layer": "mid",
      "etf": "sh512800",
      "otc": "012043",
      "since": "2026-08-11",
      "tier": "②",
      "thesis": "息差企稳 + 高股息在长端利率下行中相对占优",
      "falsify": "若三季报息差环比继续收窄",
      "review_by": "2026-11-11"
    }
  ],
  "sell": [],
  "watch": [
    { "theme": "房地产", "upgrade_cond": "新房或二手房成交价格同比止跌", "since": "2026-08-12" }
  ]
}
```

`sell` 与 `buy` 结构相同。`thesis` ≤40 字、`falsify` ≤30 字、`upgrade_cond` ≤30 字；`tier` ∈ `①②③`，来自 `score_ledger.py --positions`；`layer` ∈ `short` / `mid` / `long`。

**不要再去读昨天那份 Markdown 报告。** 它是给人看的，动辄十几万字节，整份读进来既慢又会诱使你把上次的叙事再复述一遍——这正是报告逐日膨胀的根源。状态文件里已经有你承接所需的全部字段。确实需要某个方向当初的完整论证时，再按方向名 `grep` 那份报告的对应段落。

`state-latest.json` 不存在时（首次运行或迁移期），退回去读最近一份 `tmp_research_out/stock-research-{YYYYMMDD}/市场研判报告-{YYYYMMDD}.md`，并在本次结束时按步骤 6 补写状态文件。两份都没有时，如实说明"本次为首次研判，无承接对象"，照常推进。

读到之后做四件事：

1. **抄下上次的名单**：`buy` / `sell` / `watch` 三组，连同每条的 `thesis`、`since`、`tier`、`falsify`。
2. **跑台账记分卡（硬性，先跑再写）**：执行
   `python ~/.claude/skills/best-coding/scripts/score_ledger.py --ledger tmp_research_out/predictions.jsonl --cache {本次输出目录}/klcache`，
   把完整输出落盘为 `{本次输出目录}/scorecard.txt`，**只把其中四个数字（买入侧平均超额、命中率、Brier、筛选器 edge）摘成一行写进报告 0.5 节**，不整段贴。**裁决一律以"超额收益"（相对中证全指 / 恒生指数 / 标普500）为准，绝对涨跌只作展示**——普涨日里所有方向的绝对涨跌都是正的，用它判对错量到的是 beta，不是判断力。未到复核日的标"进行中"，**不许把浮盈写成"判断正确"**。
3. **复盘兑现情况 + 反向搜证**：对 `buy` / `sell` 里的每一条逐个判定"对 / 错 / 未验证"。**判定的对象是 `thesis` 那句话，不是价格**——例如"上次以'库存去化到低位'推荐 A，至今超额 -6%，但库存数据仍在改善"，则理由未被证伪，判"未验证"而不是"错"。**每个沿用的方向都必须额外做一次专门找空头证据的检索**（模板见 `references/prediction-ledger.md` 第五节），结果写进复盘表的"反向证据"列，包括"检索过，未发现"这种结果。只累加顺向证据是确认偏误，不是复盘。检索照做，但写进报告的结果**每条 ≤20 字**。
4. **确立本次的默认立场**：**默认是"维持 `state-latest.json` 里的名单不变"**。本次研究要回答的不是"今天买什么"，而是"`thesis` 里那些理由，今天有哪一条被推翻了"。

这一步的意义：市场研判是路径依赖的决策——"要不要卖"取决于当初买的理由是否失效，而不是今天谁涨谁跌。跳过它，每份报告都会退化成孤立的截面快照，名单必然天天翻烧饼。

**记分卡里的"筛选器 edge"（入选组平均超额 − 未入池对照组平均超额）是本 skill 唯一的自我校验数字。edge ≤ 0 时必须在 0.5 节正面回应**，二选一：改门槛并写清代价，或者不改并用台账数字说明这个交换为什么值得。**回应压在 200 字以内，不单开小节。** 跳过、只统计有利窗口、事后改台账历史行，都视为作废整个度量层。详见 `references/prediction-ledger.md` 第三节。
```

- [ ] **Step 2: 在步骤 6 末尾加"写状态文件"**

在 `SKILL.md` 的 `### 步骤 6：产出多格式交付物` 一节末尾（`**若本次相对上次无调整，卡片上就写…**` 那段之后），追加一段：

```markdown
**报告定稿后、生成图片卡片之前，必须写状态文件**（这是下一次研判唯一的承接入口，漏写会让明天退化成"读昨天的大报告"）：

1. 写 `tmp_research_out/state-latest.json`（覆盖上一份），字段见步骤 2；
2. 同一份内容另存一份 `{本次输出目录}/state-{YYYYMMDD}.json` 作为存档。

`buy` / `sell` 必须与报告 4.2 / 4.3 的名单逐条一致，`watch` 必须与"回调观察区 + 观察区"一致。`thesis` 从报告里的入池理由压成 ≤40 字，不是重写一条新的。
```

- [ ] **Step 3: 校验 Markdown 没写坏**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
grep -c '^### 步骤' SKILL.md
grep -n 'state-latest.json' SKILL.md
python3 -c "
import re,sys
t=open('SKILL.md',encoding='utf-8').read()
assert t.count('\`\`\`')%2==0, '代码块围栏数为奇数，Markdown 写坏了'
assert '不要再去读昨天那份 Markdown 报告' in t
assert '报告定稿后、生成图片卡片之前，必须写状态文件' in t
print('ok')
"
```

Expected: `6`（步骤 1–6 共 6 个三级标题）、若干行 `state-latest.json` 命中、最后打印 `ok`。

- [ ] **Step 4: Commit**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
git add SKILL.md
git commit -q -m "feat(skill): hand off via state-latest.json instead of re-reading yesterday's report"
```

---

### Task 3: 报告结构改成白名单 + 字节预算

**Files:**
- Modify: `/Users/ws.qiu/.claude/skills/best-coding/SKILL.md`（`## 报告结构（固定模板）` 整节，改前约在 191–227 行）

**Interfaces:**
- Consumes: Task 1 的 `check_report.py` CLI 与 `BUDGETS` 数值
- Produces: 报告小节白名单与各节字节预算的权威文字表述，Task 5 的模板按它同步

- [ ] **Step 1: 替换 `## 报告结构（固定模板）` 整节**

把从 `## 报告结构（固定模板）` 到 `完整模板与示例见 \`assets/markdown-report-template.md\`。买入/卖出清单的固定列格式见 \`assets/buy-sell-checklist-template.md\`。` 的整段，替换为：

````markdown
## 报告结构（固定模板 + 字节预算）

**全文硬上限 30720 字节（30 KB）。** 写完必须跑 `scripts/check_report.py` 校验，不过不许交付。

小节白名单如下。**白名单以外的标题一律不许出现**——历史上报告长出过 `0.2 收盘前速览`、`0.5.0b edge 为负的正面回应`、`0.5.4 自我质证` 这类模板外的节，合计一万多字节，全是重复表达。想说的话写进已有小节里，不要新开标题。

```
# 市场研判报告｜{日期}｜{市场范围}

## 0. 一句话结论
## 0.5 上次研判复盘
## 1. 宏观与大盘
## 2. 当前值得关注（买入方向）
   ### 2.1 短线机会（1–4 周）
   ### 2.2 中线主线（1–6 月）
   ### 2.3 长线赛道（6 月+）
## 3. 需要回避或减持（卖出方向）
   ### 3.1 短线风险
   ### 3.2 中线压力
   ### 3.3 长线逻辑已破坏
## 4. 当日资金流向与基金买卖方向
   ### 4.1 当日资金流向速览
   ### 4.2 当日适合买入的基金方向
       #### 4.2.1 场内（ETF，盘中实时价成交）
       #### 4.2.2 场外（联接基金/场外指数基金，收盘净值成交）
   ### 4.3 当日适合卖出/回避的基金方向
       #### 4.3.1 场内（ETF，盘中实时价成交）
       #### 4.3.2 场外（联接基金/场外指数基金，收盘净值成交）
## 6. 下周关键催化剂日历
## 7. 风险提示
## 附录：数据来源一览
```

**编号 5 是空缺的**：原「5. 重点基金 / ETF 推荐与回避」与 4.2 / 4.3 覆盖同一批标的，已删除；保留跳号是为了让历史报告的小节编号仍能对上。第 1 节内部若要分小标题，用**加粗行**（`**1.1 全球宏观速览**`）而不是 `###`——三级标题在这一节不在白名单里。

每个二级小节的字节预算（含其下所有三/四级内容）：

| 小节 | 预算（字节） | 2026-08-18 实际 |
| --- | --- | --- |
| 0. 一句话结论 | 1,800 | 5,189 |
| 0.5 上次研判复盘 | 4,000 | ~54,000 |
| 1. 宏观与大盘 | 3,500 | 21,702 |
| 2. 当前值得关注 | 6,000 | 29,694 |
| 3. 需要回避或减持 | 3,000 | 10,538 |
| 4. 当日资金流向与基金买卖方向 | 7,500 | 41,794 |
| 6. 下周关键催化剂日历 | 1,200 | 3,945 |
| 7. 风险提示 | 1,500 | 7,287 |
| 附录 | 1,000 | 6,997 |
| **合计** | **29,500** | ~189,000 |

**各节的写法约束（预算靠这些约束达成，不是靠临时删字）：**

- **0.5 上次研判复盘**：整节就是一张表，每个方向 **1 行、≤80 字**，列固定为
  `方向 | 上次结论 | 至今超额 | 当初理由今天是否成立 | 反向证据 | 处置`。
  `score_ledger.py` 的输出**不整段贴**，落盘为 `{本次输出目录}/scorecard.txt`，正文只摘一行四个数字（买入侧平均超额、命中率、Brier、edge），附录里给文件名。edge ≤ 0 的正面回应压在 **200 字**以内，写在本节内，不单开小节。本次台账登记的条目并进这张表的"处置"列，不另起表。
- **2.1 / 2.2 / 2.3**：每个方向 **≤200 字**。**沿用的方向只写一行**"沿用 {MM-DD}，理由未变"，不重述论证——论证在 `state-latest.json` 的 `thesis` 里，没必要每天抄一遍。
- **3.1 / 3.2 / 3.3**：同上，每个方向 ≤200 字，沿用的一行带过。
- **4.2.2 / 4.3.2 场外子表**：**只写与对应场内子表的差异**——场外标的代码、天数型分批建议、申赎时点提示。逻辑与场内相同时直接写"同 4.2.1 场内逻辑"。"无对应场外工具"的显式声明保留，不得留空。
- **1. 宏观与大盘**：只保留**会影响本次名单**的部分。与名单无关的全球宏观叙事不写——它每天都成立，写了也不改变任何结论。
- **附录**：只列接口 URL 与落盘文件名，**不复述数据内容**。

完整模板与示例见 `assets/markdown-report-template.md`。买入/卖出清单的固定列格式见 `assets/buy-sell-checklist-template.md`。
````

- [ ] **Step 2: 确认白名单与脚本常量一致**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding && python3 - <<'PY'
import sys
sys.path.insert(0, 'scripts')
import check_report as c

doc = open('SKILL.md', encoding='utf-8').read()
print('脚本预算合计:', sum(c.BUDGETS.values()))

# 文档里必须能找到脚本认可的每一个二级小节 key，以及两个关键数字
for key in c.BUDGETS:
    assert key in doc, f'SKILL.md 没提到小节 {key}'
for num in ('30720', '29,500'):
    assert num in doc, f'SKILL.md 里没写 {num}'
# 白名单里的四级子表也要在文档里出现
for key in ('4.2.1', '4.2.2', '4.3.1', '4.3.2'):
    assert key in doc, f'SKILL.md 没提到子表 {key}'
# 第 5 节已删除：文档里不该再出现它作为标题
assert '## 5.' not in doc and '5. 重点基金' not in doc.split('编号 5 是空缺的')[0], \
    'SKILL.md 里还残留第 5 节'
print('ok')
PY
```

Expected: 打印 `脚本预算合计: 29500`，然后 `ok`。

- [ ] **Step 3: Commit**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
git add SKILL.md
git commit -q -m "feat(skill): cap the report at 30 KB with a section whitelist and per-section budgets"
```

---

### Task 4: 自检清单接入脚本 + 修 stale 输出路径

**Files:**
- Modify: `/Users/ws.qiu/.claude/skills/best-coding/SKILL.md`（`## 何时调用脚本` 一节的末段，改前约 266–273 行；`## 交付物自检清单` 整节，改前约 275–301 行）

**Interfaces:**
- Consumes: Task 1 的 `check_report.py` CLI
- Produces: 无

- [ ] **Step 1: 在「何时调用脚本」里加 check_report.py，并修掉不存在的输出路径**

把这一行：

```markdown
- **打分与位置口径（每次研判必跑，且要先跑）**：`scripts/score_ledger.py`。步骤 2 用 `--ledger` 出记分卡（超额、命中率、Brier 校准、筛选器 edge），步骤 4/5 用 `--positions` 算三个绝对量与档位。
```

改成（只在句末补一句，其余不动）：

```markdown
- **报告校验（写完必跑，不过不许交付）**：`scripts/check_report.py <报告路径>`。查全文体积、小节白名单、每节字节预算、必需小节、首行时间戳、末尾免责声明。退出码非 0 就回去改，改完重跑。
- **打分与位置口径（每次研判必跑，且要先跑）**：`scripts/score_ledger.py`。步骤 2 用 `--ledger` 出记分卡（超额、命中率、Brier 校准、筛选器 edge），完整输出落盘为 `{本次输出目录}/scorecard.txt`；步骤 4/5 用 `--positions` 算三个绝对量与档位。
```

再把这一段：

```markdown
脚本产物都落盘到 `/sessions/laughing-inspiring-dijkstra/mnt/outputs/` 下。生成后用 `computer://` 链接给用户；图片卡片生成后应直接读取展示给用户看。
```

替换为：

```markdown
脚本产物一律落盘到当次输出目录 `tmp_research_out/stock-research-{YYYYMMDD}/` 下。图片卡片生成后直接读取展示给用户看。
```

- [ ] **Step 2: 替换自检清单整节**

条数变化：原 21 条 → 删掉第 15 条（免责声明位置）与第 16 条（时间戳与数据状态），两条已被 `check_report.py` 完全覆盖 → 19 条 → 新增一条「`state-latest.json` 写了吗」（Task 2 引入的新产物需要人来核对它与 4.2/4.3 是否一致，脚本查不了）→ **共 20 条**。第 8 条与第 14 条保留但只留内容判断，小节是否存在交给脚本。

把从 `## 交付物自检清单` 到 `自检没通过的话，回去改完再交付。` 的整段，替换为：

````markdown
## 交付物自检清单

**第 0 条是机械关卡，先过它再看别的：**

```bash
python3 ~/.claude/skills/best-coding/scripts/check_report.py \
  tmp_research_out/stock-research-{YYYYMMDD}/市场研判报告-{YYYYMMDD}.md
```

退出码非 0 就回去改，改完重跑，**不过不许交付**。它已经替你查掉了体积、小节白名单、各节预算、必需小节、首行时间戳、末尾免责声明这六项——下面 19 条里不再重复这些。

**第 1–7 条是本 skill 最容易失守的地方，优先自查：**

1. **候选池是否独立于当日行情**——把第 2.1 节和第 4.2 节的方向，跟"今日涨幅榜前五"和"今日主力净流入前五"并排比一比。**如果高度重合，本次研判就是失败的**，回去按步骤 4 的发现层重做，不要交付。
2. **反向自查**：随手挑本次买入名单里的两个方向，问自己"如果今天它跌了 3%，我还会把它放进名单吗？"答不上"会"的，说明它是被当日行情选出来的，删掉。
3. **是否读了 `state-latest.json` + 跑了记分卡**，第 0.5 节的复盘表是否覆盖了状态文件里的每个方向，每行都给出了"**至今超额** + 当初理由今天是否仍成立 + 反向证据检索结果"？裁决是不是用超额而不是绝对涨跌？未到复核日的有没有被写成"判断正确"？
4. **换手是否在上限内**（买入/卖出名单相对上次的新增+删除各 ≤2 项），每处变动是否都写明了"上次的哪条理由被推翻"？超限是否写了触发的系统性事件？
5. **是否检查了 5 日内反复**——有没有哪个方向在最近 5 个交易日里买卖翻转过？若有，是否点名了具体的反转事件？
6. **位置判断是否直接采用 `score_ledger.py --positions` 的输出**（年初至今 / 近 20 日 / 距 250 日均线，已完成日线 + 前复权 + 滞后档位），而不是手算、盘中快照或"距年内高点 -X%"？落入③高位档的有没有被漏放进买入名单？②档的依据是不是"今天才成立"的硬数据，而不是长期叙事？
7. **卖出名单是否点名了具体的当日新增基本面变化**，而不是拿"下跌 + 资金流出"充当两条证据？
8. **三层的内容是否都实**——2.1/2.2/2.3 与 3.1/3.2/3.3 六个小节里，有没有为了填满结构而硬凑的方向？（小节是否存在由第 0 条的脚本查，这里查内容。）
9. **每条推荐是否有明确理由**，而不是空洞的"看好"？沿用的方向是不是只写了一行"沿用 {MM-DD}，理由未变"，没有把上次的论证重抄一遍？
10. **所有数字是否有来源**，附录里是否列出了数据来源与落盘文件名（而不是把数据本身复述一遍）？
11. **有没有自相矛盾**（比如正文说某行业景气度见底，但又列入卖出清单且无法解释）？
12. **风险提示是否具体**（点名+数字+时间窗口），而不是套话？
13. **当日资金流向**是否已抓取当日数据并注明数据截止时间？（抓到资金流 ≠ 可以据此选方向，见第 1 条）
14. **场内/场外两个子表的内容是否各司其职**——场内给价位型建议、场外给天数型建议，4.2.2/4.3.2 是不是只写了与场内的差异（相同就写"同 4.2.1 场内逻辑"）而没有整段重述？场外卖出子表有没有把"当日资金流出"直接当成赎回理由？（子表是否存在由第 0 条的脚本查。）
15. **是否即时交付**——没有以"等收盘""收盘后补全""先给个简版"为由推迟或拆分报告？
16. **台账是否已追加**（`predictions.jsonl`）：本次每处新增/删除/翻转都登记了，且带齐 `p` / 预期超额区间 / 复核日 / 可证伪条件？维持不变的方向有没有被误重复登记？`note` 有没有超过 120 字？
17. **对照组是否记了**：本交易日看过但未入池的方向（含观察区里条件未满足的）有没有登记 ≤5 条 `reject`，并写明是 `narrative` 被拒还是门槛未到？
18. **筛选器 edge 为负时是否正面回应了**——选了"改门槛并写清代价"还是"不改并用台账数字说明交换值得"，而不是绕过、只统计有利窗口、或事后改台账历史行？回应是不是压在 200 字以内、没有单开小节？
19. **`basis` 标为 `narrative` 的方向有没有被单独当作买入依据**？（长期叙事解释不了"为什么是今天"）
20. **`state-latest.json` 写了吗**——`buy` / `sell` 是否与 4.2 / 4.3 名单逐条一致，`watch` 是否与观察区一致，`{本次输出目录}/state-{YYYYMMDD}.json` 存档是否也写了？

自检没通过的话，回去改完再交付。
````

- [ ] **Step 3: 确认改到位**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
echo "--- 1) stale 路径应已清除 ---"
grep -n 'laughing-inspiring-dijkstra\|computer://' SKILL.md; echo "grep exit=$? （应为 1，即无匹配）"
echo "--- 2) 自检清单应恰好 20 条 ---"
awk '/^## 交付物自检清单/{p=1} /^## 如果用户只问了一部分/{p=0} p' SKILL.md \
  | grep -c '^[0-9]\+\. \*\*'
echo "--- 3) check_report.py 应被引用两处 ---"
grep -c 'check_report.py' SKILL.md
```

Expected: 1) 无匹配行、`grep exit=1`；2) 打印 `20`；3) 打印 `2`（「何时调用脚本」一处 + 自检清单第 0 条一处）。

第 2 条用 `awk` 把范围限定在自检清单一节内——`SKILL.md` 的步骤 2 与步骤 4 里也有 `1. **…**` 形式的编号列表，直接对全文 grep 会数多。

- [ ] **Step 4: Commit**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
git add SKILL.md
git commit -q -m "feat(skill): gate delivery on check_report.py, drop the stale sandbox output path"
```

---

### Task 5: 同步 Markdown 报告模板

**Files:**
- Modify: `/Users/ws.qiu/.claude/skills/best-coding/assets/markdown-report-template.md`

**Interfaces:**
- Consumes: Task 3 的白名单与预算数值、Task 2 的 `state-latest.json` 字段名
- Produces: 无

- [ ] **Step 1: 折叠 0.5 的三个子节为一节一表**

把模板里从 `## 0.5 上次研判复盘（对照上一份报告）` 到 `**未入池对照组（≤5 条 \`reject\`）**：{方向 | 代码 | 为什么没进（narrative 被拒 / 门槛未到，点名是哪条门槛）}` 的整段（含 `### 0.5.0` / `### 0.5.1` / `### 0.5.2` 三个子标题），替换为：

```markdown
## 0.5 上次研判复盘

> 预算 4000 字节。对照 `tmp_research_out/state-latest.json`（`{date}` 那一版）。首次研判时写"本次为首次研判，无承接对象"，跳过表格。
> **本节没有子标题**——`0.5.0` / `0.5.x` 这类三级标题不在白名单内，`check_report.py` 会拦。

**记分卡**：买入侧平均超额 {X.X} pp｜命中率 {N/M}｜Brier {0.XX}｜筛选器 edge {±X.X} pp（完整输出见 `{本次输出目录}/scorecard.txt`）

**edge 的回应**（≤200 字，edge > 0 时一句话即可）：{edge ≤ 0 时二选一 —— ① 改门槛：改什么、放宽后会引入什么新错误、从今天起分段统计；② 不改：用台账数字说明这个交换为什么值得（错过了什么 vs 挡住了什么）。不许绕过或只统计有利窗口。}

| 方向 | 上次结论 | 至今超额 | 当初理由今天是否成立 | 反向证据 | 处置 |
| --- | --- | --- | --- | --- | --- |
| {theme} | {buy ②/avoid/mid 主线} | {+X.X pp} | {成立 / 被推翻：{什么推翻了它} / 未验证} | {≤20 字；"检索无"也要写} | {沿用 / 删除 / 新登记 p={0.XX} 复核 {MM-DD}} |

> 每行 ≤80 字。本次台账登记（新增/删除/翻转，以及 ≤5 条 `reject` 对照组）并进"处置"列，不另起表。

**本次改动**：{买入名单新增 X 项、删除 Y 项；卖出名单新增 X 项、删除 Y 项。若为 0，写"本次无调整，沿用 {MM-DD} 名单"。}
```

- [ ] **Step 2: 第 1 节的三级结构确认用加粗而非 `###`**

模板第 1 节现在已经用 `**1.1 全球宏观速览**` 这类加粗行，符合白名单。只在 `## 1. 宏观与大盘` 标题下方新增一行提示：

```markdown
> 预算 3500 字节。**只写会影响本次名单的部分**——与名单无关的全球宏观叙事每天都成立，写了也不改变任何结论。子标题用加粗行（`**1.1 …**`），不要用 `###`，三级标题在本节不在白名单内。
```

- [ ] **Step 3: 场外子表改成只写差异**

把 `#### 4.2.2 场外（ETF 联接基金 / 场外指数基金，按当日收盘净值成交）` 下的表格与说明，替换为：

```markdown
#### 4.2.2 场外（联接基金/场外指数基金，收盘净值成交）

> **只写与 4.2.1 的差异**：场外标的代码、天数型分批建议、申赎时点。逻辑与场内相同时直接写"同 4.2.1 场内逻辑"，不重述入池理由与位置数据。无对应工具时显式写"无对应场外工具"，不得留空。

| 方向 | 场外标的（联接/场外基金） | 与场内的差异 |
| --- | --- | --- |
| {theme} | {联接基金名称+代码；无则"无对应场外工具"} | {例：分 2–3 笔、隔 1–2 个交易日一笔；15:00 前下单按当日净值、之后按下一交易日净值；申购确认 T+1、有申赎费，按中线逻辑持有，不做短线波段。位置与理由同 4.2.1} |
```

同样把 `#### 4.3.2 场外（联接基金 / 场外指数基金，赎回按收盘净值、到账 T+N）` 下的表格与说明替换为：

```markdown
#### 4.3.2 场外（联接基金/场外指数基金，收盘净值成交）

> **只写与 4.3.1 的差异**。**当日资金流出是短线信号，对场外持有人不构成赎回理由**——只有"中线逻辑同步走坏"才建议赎回，否则写"场外持有人观望，无需因当日资金流赎回"。

| 方向 | 场外标的（联接/场外基金） | 中线逻辑是否走坏 | 与场内的差异 |
| --- | --- | --- | --- |
| {theme} | {代码；无则"无对应场外工具"} | {是/否 + 一句话依据} | {走坏：分批赎回，注明赎回费与到账 T+N；未坏：观望} |
```

- [ ] **Step 4: 删掉第 5 节**

把从 `## 5. 重点基金 / ETF 推荐与回避` 到它下面 `- **{基金名称（代码）}**\n  - 回避理由：{具体原因，不是"业绩不佳"这种套话}` 的整段删除（即 `## 6. 下周关键催化剂日历` 之前的全部内容），换成一行说明：

```markdown
<!-- 编号 5 空缺：原「5. 重点基金 / ETF 推荐与回避」与 4.2/4.3 覆盖同一批标的，已删除。保留跳号以便历史报告的小节编号仍能对上。 -->
```

- [ ] **Step 5: 给其余各节加预算提示**

在这几个标题的下一行分别插入一行引用：

- `## 0. 一句话结论` → `> 预算 1800 字节。一句话就是一句话，不要展开成段。`
- `## 2. 当前值得关注（买入方向）` → `> 预算 6000 字节（含 2.1/2.2/2.3）。每个方向 ≤200 字；**沿用的方向只写一行**"沿用 {MM-DD}，理由未变"，论证在 state-latest.json 的 thesis 里，不必每天重抄。`
- `## 3. 需要回避或减持（卖出方向）` → `> 预算 3000 字节（含 3.1/3.2/3.3）。同第 2 节：每个方向 ≤200 字，沿用的一行带过。`
- `## 4. 当日资金流向与基金买卖方向` → `> 预算 7500 字节（含 4.1/4.2/4.3 及全部子表）。`
- `## 6. 下周关键催化剂日历` → `> 预算 1200 字节。只列未来 2 周内、且会影响本报告名单的事件。`
- `## 7. 风险提示` → `> 预算 1500 字节。四条以内，每条要点名+数字+时间窗口。`
- `## 附录：数据来源一览` → `> 预算 1000 字节。只列接口 URL 与落盘文件名，不复述数据内容。`

- [ ] **Step 6: 用模板本身跑一遍校验**

模板里的占位符文本远短于真实内容，且结构与白名单一致，可以直接拿它当 smoke test：

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
# 模板开头有一段"# Markdown 研报模板"说明，先剥掉再校验
python3 - <<'PY'
import io, os, re, subprocess, sys, tempfile
src = open('assets/markdown-report-template.md', encoding='utf-8').read()
body = src[src.index('> 报告生成时间：'):]
with tempfile.NamedTemporaryFile('w', suffix='.md', delete=False, encoding='utf-8') as fh:
    fh.write(body)
    path = fh.name
r = subprocess.run([sys.executable, 'scripts/check_report.py', path],
                   capture_output=True, text=True)
print(r.stdout or r.stderr)
os.unlink(path)
sys.exit(r.returncode)
PY
echo "exit=$?"
```

Expected: `exit=0`，输出形如 `通过：/var/folders/…（NNNN 字节 / 上限 30720）`。

两种失败各有对策：

- 报 **"标题不在白名单内"** —— Step 1–5 有某个标题没改干净（多半是 `### 0.5.x` 或 `## 5.` 的残留），回去修标题。
- 报 **"小节 X 超预算"** —— 模板里的说明性 `>` 引用块比真实报告的正文还长（4.2/4.3 尤其明显）。把那段说明压短，或搬进 `SKILL.md` 的"各节的写法约束"里，**不要放宽预算**——预算是这次改动的目的本身。

- [ ] **Step 7: Commit**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
git add assets/markdown-report-template.md
git commit -q -m "feat(assets): collapse 0.5, drop section 5, make OTC subtables diff-only"
```

---

### Task 6: 台账瘦身 —— `note` ≤120 字 + `evidence` 字段

**Files:**
- Modify: `/Users/ws.qiu/.claude/skills/best-coding/references/prediction-ledger.md`（第一节的字段表，改前约 25–42 行）

**Interfaces:**
- Consumes: 无
- Produces: `predictions.jsonl` 新增可选字段 `evidence: string[]`；`note` 字段的 ≤120 字约束

- [ ] **Step 1: 改字段表**

把字段表里的这一行：

```markdown
| `note` | | 一句话备注 |
```

替换为：

```markdown
| `note` | | 一句话备注，**≤120 字**。超长会被 `score_ledger.py` 读出来、再在次日复盘里复述一遍，是报告膨胀的一条隐性来源 |
| `evidence` | | 字符串数组，只放**证据的 URL 或落盘文件名**（如 `["stock-research-20260818/flow_ind_in.json"]`），**不放正文**。`note` 里写不下的数字与出处放这里 |
```

- [ ] **Step 2: 在字段表后补一段说明**

在 `` `p` 怎么给：…先想清楚再写。 `` 那段之后，追加：

```markdown
`note` 为什么要限长：2026-08-18 有一条 `reject` 的 `note` 写了约 500 字（把统计局整份房价数据抄了进去）。这类长备注会被记分卡读出来、在次日的 0.5 节里再复述一遍，两天翻一倍。**结论写进 `note`，数据留在 `evidence` 指向的原始文件里**——需要时按文件名 grep，比抄一遍便宜得多。
```

- [ ] **Step 3: 校验现有台账里超限的条目（只报数，不改历史行）**

台账 append-only，历史行不动，但要知道现状：

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && python3 - <<'PY'
import json
over = []
for i, line in enumerate(open('tmp_research_out/predictions.jsonl', encoding='utf-8'), 1):
    line = line.strip()
    if not line or line.startswith('#'):
        continue
    try:
        rec = json.loads(line)
    except json.JSONDecodeError:
        print(f'第 {i} 行不是合法 JSON，跳过')
        continue
    n = len(rec.get('note') or '')
    if n > 120:
        over.append((i, rec.get('date'), rec.get('name'), n))
print(f'note 超过 120 字的历史条目：{len(over)} 条')
for row in over:
    print('  行%-4d %s %-28s %d 字' % row)
PY
```

Expected: 打印一个计数与明细。**历史行保持原样不动**（台账 append-only，改历史行等于作废整个度量层），这一步只是确认新约束的落差有多大。

- [ ] **Step 4: Commit**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
git add references/prediction-ledger.md
git commit -q -m "feat(references): cap ledger note at 120 chars, move long evidence to an evidence array"
```

---

### Task 7: 新闻取数改成"读关键流、grep 全量流"

**Files:**
- Modify: `/Users/ws.qiu/.claude/skills/best-coding/references/information-sources.md`（在 `## 六、信息采集的三个原则` 之前插入新的一节）

**Interfaces:**
- Consumes: 无
- Produces: 约定两个落盘文件名 `news_key.txt`（读）与 `news_titles.txt`（grep），Task 8 的验收会引用

- [ ] **Step 1: 插入新一节**

在 `## 六、信息采集的三个原则` 这一行**之前**，插入：

````markdown
## 五之补、快讯流：读关键流，grep 全量流

华尔街见闻的快讯接口（`.data.items[]`）一次能拉回几百条，落盘的原始 JSON 单日合计接近 1 MB。**不要把它整份读进上下文**——2026-08-18 那次把 170 KB 的 `news_all.txt` 整份读了，约 6 万 token，是当天最大的一笔输入开销，而其中绝大多数是"英国 6 月三个月 ILO 失业率"这种与 A 股名单毫无关系的条目。

原始 JSON 照常落盘（要留证据、要能回溯），但**读的时候分两层**：

```bash
cd tmp_research_out/stock-research-{YYYYMMDD}

# 全量标题流（约 44 KB / 500 条）—— 落盘备查，用来 grep，不整份读
for f in news*.json; do
  jq -r '.data.items[]
         | [(.display_time|strflocaltime("%H:%M")),
            (if (.title//"")=="" then ((.content_text//"")|gsub("\n";" ")|.[0:60]) else .title end)]
         | join(" ")' "$f"
done | sort -ru > news_titles.txt

# 关键流（约 10 KB / 110 条）—— 只读这一份
for f in news*.json; do
  jq -r '.data.items[] | select(.score >= 2)
         | [(.display_time|strflocaltime("%H:%M")),
            (if (.title//"")=="" then ((.content_text//"")|gsub("\n";" ")|.[0:60]) else .title end)]
         | join(" ")' "$f"
done | sort -ru > news_key.txt

wc -c news_key.txt news_titles.txt
```

- `score` 是接口自带的重要度（1 = 例行快讯，2/3 = 重要）。`score >= 2` 实测能把 500 条压到 110 条、44 KB 压到 10 KB，**相对整份读 `news_all.txt` 是 17 倍缩减**。
- `title` 对快讯常为空字符串（不是 `null`，所以 `//` 不会兜底），必须显式判空后回退到 `content_text` 前 60 字——这一点写错会得到一堆只有时间戳的空行。
- 查某个具体方向时，**grep 全量流**而不是重读 JSON：`grep 半导体 news_titles.txt`。命中之后要看正文，再按关键词回 JSON 取那一条：
  `jq -r '.data.items[] | select(.content_text | test("半导体")) | .content_text' news*.json | head -20`
- 不再生成 `news_all.txt`。它是"把所有正文拼成一个大文件"的旧做法，正是要消灭的那个东西。
````

- [ ] **Step 2: 用真实数据验证命令能跑通、体积达标**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260818
for f in news*.json; do
  jq -r '.data.items[] | select(.score >= 2)
         | [(.display_time|strflocaltime("%H:%M")),
            (if (.title//"")=="" then ((.content_text//"")|gsub("\n";" ")|.[0:60]) else .title end)]
         | join(" ")' "$f"
done 2>/dev/null | sort -ru > /tmp/news_key_check.txt
wc -lc /tmp/news_key_check.txt
head -3 /tmp/news_key_check.txt
```

Expected: 约 `110` 行、约 `9700` 字节；前三行是"HH:MM 中文标题"形式，**不能**出现只有时间戳的空行。

- [ ] **Step 3: Commit**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
git add references/information-sources.md
git commit -q -m "feat(references): read a 10 KB key-news stream instead of 170 KB of full bodies"
```

---

### Task 8: 回填 `state-latest.json` 并做端到端验收

**Files:**
- Create: `/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/state-latest.json`
- Create: `/Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260818/state-20260818.json`

**Interfaces:**
- Consumes: Task 2 定义的 state 字段契约、Task 1 的 `check_report.py`
- Produces: 下一次研判的承接入口

- [ ] **Step 1: 从 08-18 报告的 4.2 / 4.3 抽出名单**

读取 `tmp_research_out/stock-research-20260818/市场研判报告-20260818.md` 的 **4.2 与 4.3 两节**（不要整份读，用 `sed`/`awk` 按标题切片）：

```bash
cd /Users/ws.qiu/GolandProjects/personal/market/tmp_research_out/stock-research-20260818
awk '/^### 4\.2 /{p=1} /^## 5\./{p=0} p' 市场研判报告-20260818.md > /tmp/s42_43.md
wc -c /tmp/s42_43.md && head -40 /tmp/s42_43.md
```

Expected: 约 35 KB 的切片，包含 4.2.1 / 4.2.2 / 4.3.1 / 4.3.2 四张表。

- [ ] **Step 2: 手工构造 state 文件**

按 Task 2 的契约，把切片里每个方向填成一条记录。`tier` 直接抄报告里"位置判断"列已有的档位（不重新计算），`since` 抄"相对上次"列里的入池日；`thesis` 从"入池理由"列压到 ≤40 字；`falsify` 优先从台账 `predictions.jsonl` 里同 `symbol` 的 `falsifier` 字段取，取不到就从报告的"观察触发点"压。`edge` 取报告 0.5 节里的 `-1.7%` → `-0.017`。

写入 `tmp_research_out/state-latest.json`，结构：

```json
{
  "date": "2026-08-18",
  "generated_at": "2026-08-18 14:55",
  "edge": -0.017,
  "report": "tmp_research_out/stock-research-20260818/市场研判报告-20260818.md",
  "buy": [],
  "sell": [],
  "watch": []
}
```

（`buy` / `sell` / `watch` 三个数组按上面抽出的内容逐条填满，不要留空。）

- [ ] **Step 3: 校验 state 文件合法且字段齐全**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market && python3 - <<'PY'
import json, sys
s = json.load(open('tmp_research_out/state-latest.json', encoding='utf-8'))
req_top = {'date', 'generated_at', 'edge', 'report', 'buy', 'sell', 'watch'}
missing = req_top - set(s)
assert not missing, f'顶层缺字段: {missing}'
assert s['buy'], 'buy 为空——08-18 报告的 4.2 有名单，说明 Step 2 没填'
assert s['date'] == '2026-08-18', f"date 应为 2026-08-18，实为 {s['date']}"
req_item = {'theme', 'layer', 'etf', 'otc', 'since', 'tier', 'thesis', 'falsify', 'review_by'}
bad = []
for side in ('buy', 'sell'):
    for it in s[side]:
        m = req_item - set(it)
        if m:
            bad.append((side, it.get('theme'), sorted(m)))
        if len(it.get('thesis', '')) > 40:
            bad.append((side, it.get('theme'), f"thesis {len(it['thesis'])} 字 > 40"))
        if len(it.get('falsify', '')) > 30:
            bad.append((side, it.get('theme'), f"falsify {len(it['falsify'])} 字 > 30"))
        if it.get('tier') not in ('①', '②', '③'):
            bad.append((side, it.get('theme'), f"tier 非法: {it.get('tier')}"))
        if it.get('layer') not in ('short', 'mid', 'long'):
            bad.append((side, it.get('theme'), f"layer 非法: {it.get('layer')}"))
for w in s['watch']:
    m = {'theme', 'upgrade_cond', 'since'} - set(w)
    if m:
        bad.append(('watch', w.get('theme'), sorted(m)))
assert not bad, bad
size = len(open('tmp_research_out/state-latest.json','rb').read())
print(f'ok — buy {len(s["buy"])} 条 / sell {len(s["sell"])} 条 / watch {len(s["watch"])} 条，{size} 字节')
assert size < 8192, f'state 文件 {size} 字节，超过 8 KB，说明 thesis 写太长了'
PY
```

Expected: `ok — buy N 条 / sell M 条 / watch K 条，NNNN 字节`。

- [ ] **Step 4: 存档一份到当日目录**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market
cp tmp_research_out/state-latest.json tmp_research_out/stock-research-20260818/state-20260818.json
ls -l tmp_research_out/state-latest.json tmp_research_out/stock-research-20260818/state-20260818.json
```

Expected: 两个文件都在，大小相同。

- [ ] **Step 5: 全套回归**

```bash
cd /Users/ws.qiu/.claude/skills/best-coding
python3 -m unittest discover -s tests -v 2>&1 | tail -3
echo "--- 历史报告应当全部不通过（证明校验有效）---"
cd /Users/ws.qiu/GolandProjects/personal/market
for d in 20260814 20260817 20260818; do
  python3 ~/.claude/skills/best-coding/scripts/check_report.py \
    "tmp_research_out/stock-research-$d/市场研判报告-$d.md" >/dev/null 2>&1
  echo "$d exit=$?"
done
echo "--- skill 仓提交历史 ---"
cd /Users/ws.qiu/.claude/skills/best-coding && git log --oneline
```

Expected: 单测 `OK`；三份历史报告全部 `exit=1`；git log 有 8 条提交（1 条基线 + 7 条改动）。

- [ ] **Step 6: Commit（market 仓）**

```bash
cd /Users/ws.qiu/GolandProjects/personal/market
git add tmp_research_out/state-latest.json tmp_research_out/stock-research-20260818/state-20260818.json
git commit -q -m "chore(research): seed state-latest.json from the 2026-08-18 report

The best-coding skill now hands off through this file instead of re-reading
the previous day's 189 KB report. Backfilled from 4.2/4.3 so the next run
picks up the state path rather than the migration fallback."
git log --oneline -1
```

---

## 验收（对照 spec 的「验证」一节）

实施完成后，下一次真实研判时逐项确认：

1. `python3 ~/.claude/skills/best-coding/scripts/check_report.py <当日报告>` 退出码为 0
2. 报告体积 ≤ 30720 字节
3. `tmp_research_out/state-latest.json` 已更新到当日，`buy` / `sell` 与报告 4.2 / 4.3 名单逐条一致
4. 全流程 ≤ 15 min（从开始采集到卡片生成）
5. 纪律未丢失：0.5 节复盘表覆盖了 state 里的每个方向且每行都有反向证据检索结果；台账当日追加了新增/删除/翻转与 ≤5 条 `reject`
6. `news_key.txt` 与 `news_titles.txt` 都已落盘，且**没有**生成 `news_all.txt`
7. 再下一次研判时确认步骤 2 走的是 state 路径（未读昨天的 md），报告体积没有反弹

---

## 实施后记

Task 1 的 `check_report.py` 实际实现与本计划正文给出的代码**有出入**，以 `/Users/ws.qiu/.claude/skills/best-coding/scripts/check_report.py` 为准。计划里那版 `match_key()` 有两个会让校验器静默放行的洞，都是在 TDD 与 review 中暴露的：

1. `str.startswith` 无边界，`## 0.2 收盘前速览` 会被合法 key `0.` 前缀吞掉；`## 0.5.4 自我质证` 会被 `0.5` 吞掉。修法：key 之后紧跟数字或 `.` 时不算匹配。
2. 二级标题不在白名单时字节被丢弃，不计入任何小节。修法：`key is None` **或** `(level, key) not in ALLOWED` 都走 stray 桶并上报字节数，保证每个二级小节的字节要么进预算桶、要么进 stray 桶。

最终 16 个测试通过。若要重跑本计划，Task 1 请直接用仓库里的实现，不要照抄正文代码。
