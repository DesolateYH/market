# Android APK 壳（薄客户端）设计

日期：2026-08-24

## 目标

把现有的 Web 应用装到 Android 手机上，产出一个可侧载的签名 APK。

APK 是一个 Capacitor 壳，WebView 直接加载线上地址 `http://example.com`。壳里不含任何前端代码。

## 范围与拆分

这次要做的（本 spec，A 项目）和不做的（另开 spec，B 项目）分得很清：

**A 项目 · APK 打包（本 spec）**
- `mobile/` 目录、Capacitor 工程、Android 工具链、签名、出包脚本
- 工作量：工具链安装约 20 分钟，其余约半天

**B 项目 · 28 页移动端适配（不在本 spec）**
- 纯前端改动，和 APK 无关，改完浏览器上也受益
- 前端 28 个页面里只有 8 个用了 `md:` 响应式断点，其余是桌面优先的宽表格和图表
- 工作量：约 1~2 周
- 依赖关系：B 不阻塞 A。A 做完先装到真机上用，再按真实刮手的顺序推进 B

先做 A，出包装机，然后 B 单独走一次 brainstorming → spec → plan。

## 为什么是"远程 URL"而不是"资源打进 APK"

三个方案比较过：

1. **Capacitor + 远程 URL**（选定）
2. 手写裸 WebView Activity —— 返回键、下载、上传、错误页全要自己写，以后加原生能力从零搭
3. Capacitor + 前端产物打进 APK —— WebView origin 变成 `https://localhost`，跨域打服务器要改后端 CORS 白名单；且前端每改一次都要重新出包装机

选 1 的决定性理由：**B 项目要连续改 1~2 周前端**。远程 URL 模式下 `/deploy` 一次，手机上下拉刷新即生效，不用重新出包。方案 3 会让 B 项目的每次迭代都多一轮 Gradle 构建 + adb 安装。

附带好处：同源加载，后端 CORS 配置零改动。

## 工程落点

新目录 `mobile/`，与 `frontend/` 完全解耦：

```
mobile/
  package.json          # 只依赖 @capacitor/{cli,core,android}
  capacitor.config.ts   # server.url 指向服务器
  www/
    index.html          # 占位（server.url 模式下不会被加载，但 cap sync 要求 webDir 存在）
    error.html          # 加载失败时显示，见下
  android/              # cap add android 生成的 Gradle 工程，提交进 git
  README.md             # 工具链安装 + 出包步骤，可照抄执行
```

**为什么不放进 `frontend/`**：`@capacitor/cli@8.5.0` 的 engines 是 `node >=22.0.0`，而 frontend 锁在 node 20.20.0。远程 URL 方案本来就让壳对前端构建零依赖，正好各用各的 node —— `mobile/` 用 nvm 里已有的 v22.22.0。

## Capacitor 配置

版本：Capacitor 8.5.0（npm 上当前最新）。模板参数（从 `@capacitor/cli` 的 `android-template.tar.gz` 里读出）：

- `minSdkVersion = 24`（Android 7.0 起可装）
- `compileSdkVersion = 36` / `targetSdkVersion = 36`（Android 16）
- Gradle wrapper 8.14.3，AGP 8.13.0

壳的全部行为靠配置实现，不写 Java 代码：

| 行为 | 配置 |
|---|---|
| 加载服务器 | `server.url = 'http://example.com'` |
| 没网/服务器挂了不白屏 | `server.errorPath = 'error.html'` |
| 外链（新闻跳东财）走系统浏览器 | 默认行为，不配 `allowNavigation` |
| 明文 HTTP | 手写 `network_security_config.xml` 只放行 `example.com`；**不用** `cleartext: true`（那是全局放开） |
| 返回键 | Capacitor 默认即 WebView history 后退，退到栈底才退出 app，不改 |

`server.errorPath` 的官方说明是 "Specify path to a local html page to display in case of errors. On Android the html file won't have access to Capacitor plugins."。`www/error.html` 因此要是一个不依赖任何 Capacitor JS 的纯静态页，内容为"连不上服务器，检查网络"加一个重试按钮（`location.reload()`）。

## 工具链

本机实测缺口（三项全缺）：

| 需要 | 现状 |
|---|---|
| JDK 17 或 21 | 只有 19 和 8。AGP 8.13 要求 17+，19 是非 LTS 未测版本 |
| Android SDK（platform 36 + build-tools + platform-tools） | 完全没有，`~/Library/Android/sdk` 不存在 |
| adb | 没有（真机装包和远程调试都要） |

选定命令行工具链（约 500MB / 15~20 分钟），不装 Android Studio。两个 Homebrew cask 都已核实存在：

- `temurin@21` → Eclipse Temurin 21.0.12.1
- `android-commandlinetools` → 安装到 `/opt/homebrew/share/android-commandlinetools`

`ANDROID_HOME` 指向 `/opt/homebrew/share/android-commandlinetools`。SDK 组件用 `sdkmanager` 拉：`platform-tools`、`platforms;android-36`、`build-tools;36.0.0`。

真机调试走 adb + Chrome `chrome://inspect` 远程调试，不装模拟器。

安装步骤全部写进 `mobile/README.md`，做成可照抄的命令序列。

## 签名与密钥

受组织安全策略约束，这部分不妥协：

- keystore 放仓库外：`~/.android-keys/market-release.jks`，用 `keytool` 生成
- keystore 口令与 key 口令走环境变量，`app/build.gradle` 里用 `System.getenv()` 读取
- 任何提交进 git 的文件里都不出现口令
- `mobile/android/` 提交进 git；`.gitignore` 追加 `mobile/android/local.properties`、`mobile/android/**/build/`、`*.jks`、`*.keystore`、`keystore.properties`

出包命令：

```bash
cd mobile && npx cap sync android && cd android && ./gradlew assembleRelease
```

## 已知问题：edge-to-edge

targetSdk 36（Android 16）强制 edge-to-edge，WebView 内容会顶到状态栏底下。

处理分两边：壳这边设状态栏样式，前端那边用 `env(safe-area-inset-*)` 留白。后者属于 B 项目。

**A 项目验收时顶部会有点顶，这是预期结果，不算缺陷。**

## 验收标准

A 项目做完，以下五条都过才算数：

1. `assembleRelease` 产出已签名 APK
2. adb 装到真机能打开，登录口令能过，Dashboard 数据能拉出来
3. 飞行模式下打开显示 `error.html`，不是 Chrome 的白屏错误页
4. 服务器上 `/deploy` 一次前端，手机上下拉刷新能看到新内容 —— 验证"不用重新出包"这个核心收益成立
5. Chrome `chrome://inspect` 能远程调试 WebView —— B 项目要靠这个改 UI

## 明确接受的风险

两条都已向用户说明并由用户选择接受，此处留痕：

**1. 明文 HTTP**

服务器目前只有 `http://example.com`（域名已过期、443 未映射）。同网段或公共 WiFi 下，登录口令、会话 token、持仓金额可被抓包。

已提出的替代方案是先补 HTTPS（`deploy/init-letsencrypt.sh` 已就绪，缺一个有效域名），用户选择先出包、暂不补。

后续若要补 HTTPS，改动量很小：`capacitor.config.ts` 的 `server.url` 换成 https 域名，删掉 `network_security_config.xml`，重新出包。

**2. `server.url` 是开发用法**

Capacitor 官方文档对 `server.url` 标注 "This is not intended for use in production."。技术上它只是设置 WebView 的起始 URL，功能完全可用；侧载自用无问题。

代价是：这个 APK 不适合上 Google Play（纯 WebView 壳会被审核拒绝）。本项目是自用侧载，不受影响。
