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

### 6. 守卫看不见 `className={cn(...)}`
四条读 class 列表的守卫（dark-mode-colors / fixed-backdrop-blur / markdown-typography / ios-zoom）
只从字面量 `className="…"` 里取 class，而全仓有 **108 处** `className={cn(...)}` —— 包括催生
`fixed-backdrop-blur` 那条规则的 `AppLayout.tsx` 本身。也就是说规则查不到自己的起因文件。
活体违规：`pages/LoginEventsPage.tsx:23` 的 `TYPE_CLASS` 常量表（`text-green-600` / `text-red-600`，全文件无 `dark:`）。
**该怎么做**：把 class 提取从"正则抓字面量"改成 token 级全文件扫描，或接一个真正的 JSX 解析。
（backlog id 13 / 22，本批没轮到。）
