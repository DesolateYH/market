# DEFERRED — 第二十二批（手机端自我迭代）留给人的东西

自动迭代不碰的两类：一是 tier 4（原生配置、构建脚本、部署），二是评审反复挑出、但修复成本明显超过条目价值的。
每条写清楚：是什么、为什么没动、有权限的话该怎么做。

## 一、tier 4：原生与构建，自动迭代按规矩不碰

### 1. `mobile/release.sh` 少一步 `cap sync`，出的 APK 会静默用旧副本
`mobile/release.sh:48` 直接 `assembleRelease`，全程没有 `npx cap sync` / `cap copy`。
改了 `mobile/capacitor.config.json`（比如换服务器地址）或 `mobile/www/error.html` 之后跑 release.sh，
出来的 APK 用的还是 `android/app/src/main/assets/` 里的旧副本 —— **不报错、不提示**。
**该怎么做**：build 前插一步 `npx cap sync android`。

### 2. 断网错误页的「重试」按钮回不到服务器
`mobile/www/error.html:28` 的重试是 `location.reload()`，而这个页面是从本地 asset 源加载的
（`Bridge.java` 拼的是 `https://localhost/error.html`），所以重试只是重新渲染这张本地错误页，
永远回不到 `http://example.com`，只能杀进程重开。
顺带：`background:#fafafa` 是硬编码浅色，深色模式下冷启动会闪白。
**该怎么做**：`location.href = 'http://example.com'`；背景改成跟随 `prefers-color-scheme`。

### 3. `allowBackup="true"` 而登录 token 在 localStorage 里
`mobile/android/app/src/main/AndroidManifest.xml:5`，且没有 `fullBackupContent` / `dataExtractionRules` 排除规则。
非 root 手机上 `adb backup` 就能把 App 数据目录（含 WebView localStorage 里的会话 token）拷出来。
**该怎么做**：`allowBackup="false"`，或加 `dataExtractionRules` 把 WebView 目录排除掉。

### 4. release 用 debug keystore 签名（已知、且是有意的）
`mobile/android/app/build.gradle:29` 有注释说明是有意为之。风险是：换一台机器出包 → 签名不匹配 →
已装用户的应用内自更新装不上，只能卸载重装。这条不用改，但值得写进 mobile/README。

## 二、评审挑出、但成本超过价值的

### 5. 返回键：手写浮层与 Radix 浮层的"谁在上面"判断不精确
`frontend/src/mobile/dismissable-layer.ts` 的 `useDismissOnEscape` 在**文档里存在任意一个打开的 Radix 层**时
就整体让位（因为 Radix 自己会关掉它那层）。这个规则对「先开手写层、再开 Radix 层」是对的，
对「先开 Radix 菜单、再用 **Ctrl+K** 打开命令面板」不精确：一次 Escape / 返回会先关掉那个 Radix 菜单，
命令面板要再按一次才关。

- 触发面很窄：手机上没有 Ctrl+K，而 Radix 菜单打开时 body 是 `pointer-events:none`，点搜索图标进不来；
  也就是说**这条基本只在接了键盘的桌面/平板上出现**。
- 代价是多按一次键，不丢数据、不翻页、不退出。
- 另外「谁在视觉上更靠上」本身是有争议的：Radix 的内容 portal 到 body 末尾，同为 z-50 时按 DOM 顺序
  反而画在命令面板之上 —— 也就是说当前行为未必是错的。

**要做对需要什么**：一个跨两套系统的统一层栈（Radix 的 DismissableLayer 栈 + 本仓库的手写栈），
或者把三个手写浮层都改写成 Radix 的 `DismissableLayer`。前者要 hook 进 Radix 内部，后者是一次
真正的重构，都超出"顺手修"的范围。

### 6. 提取器仍然看不见的 class 写法
四条读 class 列表的守卫现在走共享的 `frontend/src/lib/class-lists.ts`（能看见 `cn(...)`、模板串、
三元、`Record<K, string>` class 表）。**仍然看不见**的，按"以后可能咬人"排序：

- **`cva` 映射**：`components/ui/button-variants.ts` 的 variants/size 表既不挂在 `className=` 上、
  也不是 `Record<K, string>`。这是全 App 唯一定义按钮触控高度的地方，把 `max-md:h-11` 删掉不会有任何规则报警。
- **值套一层对象的表**：`lib/severity.ts` 的 `Record<string, SeverityStyle>`（class 藏在 `cls` 字段里）。
  它自己带 `dark:`，今天没事。
- **函数返回/字符串拼出来的 class**：`lib/gain-loss.ts` 的 `gainLossClass()`、`lib/run-labels.ts` 的状态色。
  今天只返回主题 token，明天有人在那儿写 `text-green-600` 抓不到。
- **单词型 class 表**（`{ a: 'markdown' }`）：为了不把中文 label 表误判成 class 表而刻意跳过。
- **`classLists` 的返回顺序**不是源码顺序（属性项全在表项之前）。`ios-zoom` 用「标签后第一条 class 列表」
  做配对，理论上可能越过一个更近的表。今天没有标签离表足够近；真出现就在 `classLists` 里按 `index` 排序。

**该怎么做**：接一个真正的 JSX/TS 解析（`ts-morph` 或 `@babel/parser`）替掉正则近似。
那是一次独立的投入，不适合顺手做。

### 7. 手机图标按钮放大到 44px 之后的视觉尾巴
`frontend/src/mobile/` 下 7 处图标按钮从 36px 改成 44px（commit 601484d），两个已知的视觉级副作用没动：
- 图标相对行首文字**下移约 4px**（那几个 `mt-2` / `-mt-0.5` / `mt-0.5` 是按 36px 盒子调的）。
  要抠的话把 `mt-2` 降成 `mt-1` 就能钉回去。
- `TradeList` 窄屏（320px）上标题的截断预算少了 8px。
两条都不影响功能，也没有测试拦着它们；留给看得见真机的人判断。

---

# DEFERRED — 第二十三批（web + 手机端同步，5 轮）

## 7. `session-token-scope` 守卫：改写尝试已丢弃，洞还在

`frontend/src/lib/session-token-scope.test.ts` 现在的规则是**关于调用点**的，不是关于值的：
对每一行 `getToken(`，它把 `lines.slice(i, i+5)` 拼起来，只要窗口里出现字面量 `Authorization` 就放行。
仓库里三个真实调用点（`lib/http.ts:27`、`lib/stream-post.ts:30`、`lib/task-api.ts:10`）都是
`const token = getToken()` 紧接着下一行建 header，所以窗口在第二行就被满足，**该绑定此后做了什么完全没有被读**。
下面七种形状今天全部静默通过：token 拼进 URL 模板、塞进 query 参数、写进日志、放进 `postMessage`、
出现在第五行之后、所在行的 `Authorization` 只是行尾注释、`${token ?? ''}`。

**本批做过一次改写并丢弃了。** 改写把规则从「跟调用点」换成「跟绑定」：收集 `… = getToken()` 绑定的名字，
然后要求每一条提到该名字的行要么是布尔守卫，要么是 `Bearer ${token}` 且同一行出现 `Authorization`。
它确实关掉了上面七种，但独立评审证明它**仍可绕过**，且引入了没被文档承认的误报：

- **仍可绕过**：`Authorization` 只是**行级闸门**，不是 header 闸门。把 key 改名就够了——
  `frame.postMessage({ Authorization: \`Bearer ${token}\` }, '*')` 返回 0 条；
  `` `/x?Authorization=Bearer ${token}` ``、
  `new EventSource(\`${API_BASE}/tasks/stream?Authorization=Bearer ${token}\`)`、
  `localStorage.setItem('Authorization', \`Bearer ${token}\`)` 同样静默通过。
  评审还确认「删掉整个 `/\bAuthorization\b/` 闸门」这个变异体能活过全部 21 条用例。
- **误报七种，一条都没写进文档**：`if (token && !cached)`、`Boolean(token)`、`if (token == null)`、
  `token?.length`、`log(token.length)`、React 依赖数组 `}, [token])`、
  以及 prettier 折行后的三元 header（`const headers = token` / `  ? { Authorization: ... }`）。
  最后一条尤其要命：现有写法一次重新格式化就会让套件变红。
- **`useAuthToken()` 这条路比承认的更宽**：`task-center-provider.tsx:49` 也是 `const token = useAuthToken()`，
  而它正是 EventSource 的 URL 构造处——把它的 `withTicket(...)` 换成 `?t=${token}`，两条规则都报 0 条。

**有权限的人该怎么做**：行级文本规则做不动这件事。要真正关掉，需要顺着值流走，
而不是顺着行走——一个轻量 AST 遍历（绑定 → 使用点 → 使用点的语法位置），
判定「这个使用点是不是某个 `Authorization` header 的值」而不是「这一行有没有那个词」。
同时必须把 `useAuthToken()` 的 React 路径纳入，否则 `task-center-provider` 这条最危险的路
（EventSource 不能设 header，天然想把凭据塞进 URL）始终在规则之外。
在那之前，请把「token 只进 Authorization header」当成**约定**而不是**已被机械保证的事实**。

## 8. 助手抽屉：`ProposalCard` 及其字段组件里还有五个不足 44px 的控件

本批把 `AssistantDrawer.tsx` 自己渲染的十一个控件都提到了 44px（commit `7813a22`），
但一条带提案的回复渲染的是 `ProposalCard` 和它的字段组件，那是另外几个文件，没动：

- `components/assistant/SimpleProposalFields.tsx:37` 的「去掉 <code>」是裸的
  `<button className="ml-auto text-xs text-muted-foreground underline">`，**没有任何 padding**，
  行高就是它的高度，约 16px。而且它是个破坏性操作。
- `components/assistant/ProposalCard.tsx:189` 的「确认」是 `size="sm"` → `max-md:h-10` = 40px。
- `components/assistant/ProposalCard.tsx:146`「加进哪个组合」的 `Select size="sm"`（`h-9 px-2 max-md:h-10`）。
- `components/assistant/TradeProposalFields.tsx:38`「方向」的 `Select size="sm"`。
- `components/assistant/HoldingsProposalFields.tsx:39`「不改这行」的 `Button ghost size="sm"`，
  它在一个 `flex items-center justify-between` 的逐行堆叠里，正是相邻目标的形状。

**结果是**：进提案的路（空状态的四个建议按钮）现在是 44px，提案里操作的路还是 16px / 40px。
**该怎么做**：跟本批一样在调用点加 `max-md:h-11`（`cn` 是 `twMerge`，会把 `max-md:h-10` 顶掉），
给那个裸 button 一个 `max-md:min-h-11` 加内边距。判据见
`frontend/src/lib/mobile-touch-target.test.ts` 的文档；注意隐式宽度的控件那条规则看不见。

## 9. `lib/portfolio-compare.ts` 的两处类型放宽（改动已做好又回退）

`frontend/src/lib/portfolio-compare.ts:10/18` 把 `risk_profile` / `riskProfile` 从闭合联合
`RiskProfile`（`lib/portfolio-api.ts:28`）放宽成 `string`，这是
`mobile/PortfolioCompare.tsx:91` 与 `pages/PortfoliosPage.tsx:265` 两处 `as RiskProfile` 强转的**唯一**理由。

本批做过收窄 + 删强转，独立评审确认：运行时逐字节不变（esbuild 产物相同），
`@ts-expect-error` 的 RED 是真的，反向断言也成立。**但驳回了它写下的理由**——
改动声称「今天往联合里加一个档位会编译通过并渲染空标签」，评审实测这是假的：
`RISK_LABELS: Record<RiskProfile, string>` 在**声明处**就会 `TS2741` 失败，根本到不了渲染点。
评审还指出两件事：这个 TypeScript 是 6.0.3，`strict` 默认开，所以强转其实是**承重**的
（只回退 lib 而保留无强转的渲染点会报 `TS7053`）；以及新测试把 `'moderate'` 这个字面量写死在
`@ts-expect-error` 里，将来真的加了 `moderate` 会让该测试以「指令未被使用」失败，
旁边的注释还会告诉读者相反的事。

**该怎么做**：收窄两个标注、删两处强转、删两个随之失效的 `import type`，这部分是对的；
但把理由改写成它真正买到的东西——去掉一个欺骗读者的强转，让 `RISK_LABELS` 的查表在两个渲染点
也由编译器证明穷尽，而不是只在声明处。测试别写死具体字面量。

# DEFERRED — 卡异动看板与群聊里的判断（2026-12-01）

## 10. 卡异动看板只算了 5.4.4 条的第（二）项

深交所《交易规则》5.4.4 条的严重异常波动有三项可算：（一）主板连续十个交易日内四次出现
5.4.3 条第一项的同向异常波动（连续三个交易日累计偏离值 ±20%）；（二）十个交易日累计偏离值
+100%（-50%）；（三）三十个交易日 +200%（-70%）。`domain/severe_move.go` 的
`ComputeSevereMove` 只算第（二）项的上行方向。

**结果是**：一只票十日内已经有三次异常波动时，第四次也会触发，那条线可能比看板上的临界价低，
看板不知道。下行的 -50%、-70% 也不在表里。

**为什么没做**：2026-11 核对过的三只票（北纬科技、华东重机、真视通）里，第（一）项和第（三）项
都没有先触发的例子——华东重机 11-25 是十日内第三次异常波动，同一天先到了 +100%。没有交易所
结果可以对，写出来也证明不了它是对的。三日 ±20% 的算法本身对得上公告：这三只票 11 月的八次
异常波动公告，日期全部和复算一致。

**该怎么做**：先按 5.4.5 条的重新起算把三日 ±20% 的触发日算出来，数十日内同向的次数；
到三次时再给一条「第四次」的临界价，和现有的临界价取低的那个。上线前找一只因为「四次」
而不是「+100%」被公告的票来对，查公告的接口见 `CLAUDE.md`。

## 11. 对应指数是反推的；沪市、创业板、科创板没有核对

规则原文不写「对应指数」是哪一个。深证A指是用结果反推出来的：用它算，三只票的十次公告全部对得上；
用深证成指，华东重机在触发那天（11-25）只有 98.35%。候选名单 `fs=m:0+t:6` 只取深市主板，
所以现在不会把别的板算错，只是没有。

**缺什么**：创业板的线不一样（5.4.3 条三日 ±30%，5.4.4 条十日内三次）；沪市是上交所自己的
《交易规则》，对应指数查到的二手说法互相矛盾（上证综指、上证A股指数各有人说），没有读到原文。

**该怎么做**：每个板各找一只被公告过严重异常波动的票，拿候选指数分别复算，哪个指数能让触发日
落在公告前一个交易日，就是哪个。没有对上公告之前不要把那个板加进看板。

## 12. 群聊、研报里的判断不能直接导进 `Verdict`

有过这个提议：把外部观点规约成 `VerdictDraft`，复用结算和判断记分卡。没有做，原因有三条。

- **结算只看方向。** `domain/analysis_verdict.go:212` 是
  `correct := (returnPct > 0) == action.ExpectsRise()`，`Verdict` 没有目标价或幅度的字段。
  「明天涨停」按 add 导入，收涨就判对：一份手工核验里记「不成立」的两条（说涨停、实际 +7.15%
  和 +5.07%）导进来都会变成对。
- **入场和评估都落在日线上。** 入场 bar 取判断写下的那天（`application/verdict_service.go:267`），
  收益按净值序列算。竞价买、第二天上午卖的判断，这套结算表达不了。
- **带条件的计划没有方向。**「低开就撤，高开就拿」只能落 watch，而 watch 不计分
  （`analysis_verdict.go:36` 的注释写了为什么）。这是对的，不要为了导入给它发明阈值。

**该怎么做**：要接，先给判断加一个目标（到价、涨停、幅度）和对应的结算规则，再谈导入。
一个档位不到 `MinConfidenceBucketSample`（5 条）不出准确率，这条现有规则导入时要保留——
这次的样本里最显眼的一个数字是 3/3。
