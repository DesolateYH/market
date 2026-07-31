# 支付宝基金持仓长图导入设计（视觉识别 + 切片）

日期：2026-07-31
状态：已确认

## 背景

一次性把支付宝里 30 只以上的基金持仓搬进系统。用户当前的做法是截一张**滚动长图**上传，
走现有的截图导入，准确率不稳。本设计只解决"一次性搬家"，不建长期同步管道。

### 为什么不直连支付宝

用户先问的是能否绕开 OCR、直接从支付宝取数。三条路径的结论：

| 路径 | 能拿到什么 | 结论 |
| --- | --- | --- |
| 支付宝开放平台 API | 商户侧能力（支付、营销、会员）；个人授权只到昵称头像一级 | **不存在**面向个人的持仓查询接口 |
| 支付宝账单导出 CSV | 申购/赎回**流水**，无基金代码、无份额净值 | 能还原成本，还原不出当前市值；分红再投与基金转换会算歪 |
| 抓蚂蚁财富 H5 接口 + 登录态 | 理论上是完整持仓 | **不做**：违反服务条款、有风控，且需把支付宝登录凭据存进自托管服务，风险与收益不对等 |

因此唯一可行方向是让**输入端更结构化**，即改进现有截图导入链路。

## 问题

现有链路（`portfolio_import_service.go:100-148`）：

```
image → 腾讯云 OCR → []string → 文本模型结构化 → []Draft → FundSearcher 匹配代码 → Preview
```

四个失效点，均可在代码中定位：

1. **长图未经任何尺寸处理就送上游**。`tencent.go:37` 把整张图 base64 后直接提交，
   没有边长或长宽比处理。上游服务对超长图会等比缩放或直接拒绝：一张 1080×12000 的
   长截图等比缩进 2048×2048 方框后约为 184×2048，文字不可读。视觉模型有同类缩放行为
   （各家的具体阈值以其文档为准，实现时校准）。这一条最能解释"准确率不稳"。
2. **版面被拍平**。腾讯云返回的 `TextDetections` 带坐标，但 `tencent.go:70-75` 只取
   `DetectedText` 丢掉坐标；文本模型于是只能按行序猜"哪个金额属于哪只基金"
   （`import_structurer.go:33-37`）。某行漏字或换行后整体错位，且错得安静。
3. **无整体校验**。预览只做了空名称计数和单条金额有效性检查
   （`portfolio_import_service.go:116-152`），没有任何机制能回答"这批数据整体对不对"。
4. **输出可能被截断**。`openai_analyzer.go:50` 写死 `MaxTokens: 1600`，30 条持仓的
   JSON 会顶到上限，截断后表现为 `parse import JSON` 失败，错误信息与真实原因无关。

## 方案

新链路：

```
long image ─► 切片(重叠) ─┬─► 视觉模型 ─┐
                          │  失败/不支持 ├─► []Draft ─► 合并去重 ─► FundSearcher ─► Preview(+合计校验)
                          └─► OCR ─► 文本模型 ─┘
                                                    粘贴文本 ─► 纯解析 ─► FundSearcher ─┘
```

### A. 长图切片

新增 `backend/internal/application/image_slice.go`，一组纯函数。切片是纯像素操作，不触达
任何外部服务，因此不需要定义接口再由 infrastructure 实现，由 service 直接调用。

- **判据**：解码后 `height > 2 × width` 视为长图；否则整图单片处理。
- **切法**：片高取 `width × 1.2`，相邻片**重叠 15%**。重叠是必须的——切口若落在某一行
  中间，该行在上下两片里都只剩半截，两边都读不出；有重叠则任何一行至少在某一片里完整。
- **校准状态（2026-07-31）**：片高 1.2 倍、重叠 15% 仍是初值，**尚未用真实截图校准**。
  已经固定下来的是几何不变量：`TestSliceOverlapExceedsATypicalRowHeight` 按手机截图的典型
  尺寸（宽 1170px、每只基金约 150px）验证重叠带高于一行——1170 × 1.2 = 1404px 片高，
  重叠 210px，余量 60px。这保证跨切口的行至少在一片里完整，是切片能成立的前提；调小
  `sliceOverlapRatio` 会让该测试失败。
  仍待真实截图确认的是**缩放后的文字清晰度**——这一项无法用合成图代替。拿到图后按
  「每片文字清晰、片数未触发 12 片上限」复核，不满足则调大 `sliceHeightRatio`。
- **已知代价**：当长图剩余高度不足一片时，最后一片会贴底重取完整片高，可能与前一片
  几乎完全重叠，多花一次模型调用。合并去重会清掉重复行，功能不受影响，故不做优化。
- **实现**：标准库 `image` + `image/png` + `image/jpeg`，用 `SubImage` 取子图后重新编码
  为 PNG。不引入新依赖。
- **上限**：切片数上限 12 片，超出则截断并在 Preview 里加 warning 说明"图片过长，只处理了
  前 N 片"——静默截断会让人以为导全了。

### B. 视觉结构化 + OCR 回退

application 层新增接口，与现有 `ImportStructurer` 并列（`portfolio_import_service.go:32`）：

```go
type VisionStructurer interface {
    StructureImages(ctx context.Context, images []ImportImage, config domain.AIConfig) ([]domain.ImportedHoldingDraft, error)
}
```

实现放 `backend/internal/infrastructure/ai/vision_import_structurer.go`：

- 用 `openai.ChatMessagePart` 组 `MultiContent`，图片以 data URL 传入
  （`data:image/png;base64,…`）。
- **每片独立一次请求**。一片失败不至于全灭，且 Draft 能带上片序号用于定位。
- `MaxTokens` 单独设为 4000，不复用 `GenerateText` 的 1600（问题 4）。
- Prompt 复用现有约束语（`import_structurer.go:32-37`）：只输出 JSON 数组，字段
  `name/amount/yesterday_gain/holding_gain`，amount 是"金额"而非收益，不确定的行不输出。

**路径选择**（不新增设置项）：

- provider 为 `openai_compatible` → 走视觉。
- provider 为 `acp` → 直接走 OCR（ACP 是 stdio 协议，传不了图）。
- 视觉调用失败且 OCR 已配置 → 回退 OCR 链路；OCR 未配置 → 返回明确错误，提示二选一。

`domain.PortfolioImportPreview` 新增字段 `engine`（`vision` / `tencent_cloud`），告知本次
实际走的路径。现有 `ocr_provider` 字段保留不动，不破坏兼容。

### C. 合并去重

切片重叠必然产出重复行，在 `PortfolioImportService` 内合并：

- 去重键：**归一化名称 + 金额**。归一化在 application 层就地实现（去空格、全角空格、
  连字符、下划线后转大写）；`marketdata.normalizeFundName` 是包私有的，不为此导出。
- **同名同金额** → 直接丢弃后出现的（重叠区域的重复行）。
- **同名不同金额** → 两条都保留并加 warning。这种情况不替用户猜：可能是切口把金额切坏了，
  也可能是真的持有同一基金的两个份额类别被识别成了同名。

### D. 合计校验

请求可选携带 `total_amount`（用户从支付宝页面顶部手抄的持仓总金额）。

Preview 新增 `declared_total` / `items_total` / `total_diff` 三个字段。差额绝对值超过
`max(1元, declared_total × 0.5%)` 时加 warning，前端高亮。

**这个数必须手抄，不能从截图识别**：校验的意义在于引入一个独立真值；若合计也由同一模型
从同一张图读出，它错的时候会跟着一起错，校验就成了摆设。

不填则跳过校验，不阻断导入。纯计算，不落库。

### E. 粘贴补录

识别再准也会剩几只匹配不上，需要一个不必退回去重传截图的补录口子。

新端点 `POST /api/portfolio-imports/text`（与现有 `/api/portfolio-imports/screenshot` 同前缀），
body `{"text": "..."}`：

- 一行一只，`名称 金额`；分隔符认 Tab、逗号、连续空格；金额认 `¥` 前缀与千分位逗号。
- **不走 AI**——两列数据用 LLM 是杀鸡用牛刀，且平白引入不确定性。
- 名称为纯 6 位数字时直接当基金代码用，跳过 `FundSearcher` 匹配。
- 复用现有 `FundSearcher` 与 `PortfolioImportPreview` 结构，前端复用同一张预览表。
- 解析失败的行报出**行号**与原文，不静默丢弃（与现有 CSV 导入的错误风格一致）。

### F. 前端

改动集中在 `frontend/src/components/PortfolioScreenshotImport.tsx`（125 行）与
`frontend/src/lib/portfolio-import-api.ts`：

- 上传区加"支付宝显示的持仓总金额"可选输入。
- 预览表上方显示 `Σ 各项 / 你填的总额 / 差额`，差额超阈值时红色高亮。
- 预览表下方加"粘贴补录"文本框，解析结果**追加**到现有预览行，不覆盖。
- 显示本次使用的 `engine`（视觉模型 / 腾讯云 OCR），让人知道走的哪条路。
- **不做多选文件上传**：用户用的是长图，切片在后端完成，multipart 多文件代码不必写。

## 数据流与错误处理

上传后的流程：解码 → 切片 → 逐片结构化 → 合并去重 → 逐条匹配代码 → 组装 Preview。

- 图片解码失败 → 400，提示图片无法解析。视觉路径由切片阶段的解码天然覆盖（错误用
  `domain.ErrInvalidHolding` 包装，handler 已据此返回 400）。OCR 路径不额外加解码校验：
  现有校验只看 Content-Type（`portfolio_import_service.go:159-170`），坏图交由上游 OCR 拒绝。
  为它补一层本地解码只能让错误文案更好看，却要求所有既有测试改用真实图片字节，不划算。
- 单片结构化失败 → 该片跳过，其余照常，Preview 加 warning 指明第几片失败。
- 全部片失败 → 走 OCR 回退；回退也失败则 502，错误信息包含两条路径各自的失败原因。
- 匹配代码失败 → 维持现状：该条 warning，保留行让用户手填（`portfolio_import_service.go:140`）。
- 图片不落盘，只在请求内处理，维持现状。

## 测试

后端：

- 切片：长图判据边界（`height == 2×width` 不切）、片数与重叠像素、非长图单片直通、
  超长图触发片数上限并产生 warning。
- 视觉结构化：data URL 组装正确、JSON 解析、单片失败不影响其余片（用 fake generator）。
- 路径选择：`acp` provider 直接走 OCR；视觉失败且 OCR 已配置时回退；两者都不可用时的错误文案。
- 合并去重：同名同金额去重、同名不同金额保留两条并 warning、名称归一化（全角空格/连字符）。
- 合计校验：差额在阈值内不告警、超阈值告警、未填总额时跳过。
- 文本解析：三种分隔符、`¥` 与千分位、6 位数字直通代码、坏行报出行号。

前端：总额输入与差额高亮（含未填时不显示）、粘贴补录追加而非覆盖现有预览行、engine 标识显示。

## 不做的事

- 支付宝直连、H5 抓包、账单 CSV 解析。
- 保存原图（维持现状：仅在请求内处理）。
- 长期同步管道（本次是一次性搬家）。
- 份额 / 净值级持仓（现有 `domain.Holding` 是金额制，不动）。
- 多选文件上传入口。

## 未采用的备选

**利用 OCR 坐标恢复版面**。腾讯云 `TextDetections` 本身带 `Polygon` 坐标，
`tencent.go:70-75` 把它丢了；保留坐标后可按 y 轴聚行、按 x 轴分列，不必让文本模型猜配对，
这会显著改善 OCR 回退路径的质量。本次不做：主路径已改为视觉模型，OCR 只是回退，
为回退路径投入这份改造不划算。若日后视觉模型成本或可用性成为问题，这是第一个该做的改进。
