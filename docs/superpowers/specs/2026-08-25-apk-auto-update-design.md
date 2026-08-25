# APK 自动更新系统 · 设计

2026-08-25

## 背景与目标

Android 壳是瘦 WebView(Capacitor 8,`server.url` 指向 http://example.com),前端改动不需要发包;只有壳本身(原生代码、插件、配置)变了才需要更新 APK。目前 APK 手动 gradle 构建、adb 侧载,没有商店分发。

目标:壳启动时自动发现新版 APK,应用内下载并拉起系统安装界面,一条脚本完成发版。

## 已确认的决策

1. **更新体验**:应用内下载 + 自动拉起安装(带下载进度)。
2. **发布流程**:一条发版脚本 `mobile/release.sh`。
3. **检查策略**:启动时静默检查一次,有新版弹「更新 / 稍后」;稍后则本次会话不再提示。不做强制更新(YAGNI)。
4. **实现方式**:检查逻辑与 UI 放远程 React 前端(Capacitor 在 server.url 模式下把 JS bridge 注入远程页面),原生只写一个迷你插件负责下载+安装。不引第三方插件。
5. **签名**:release 包用 debug keystore 签(`signingConfig signingConfigs.debug`)。与手机上已装的 debug 包签名一致,原地升级不用先卸载;零密钥/密码管理。代价:换构建机即丢签名,届时所有设备卸载重装一次——个人应用可接受。

## 架构与数据流

```
mobile/release.sh ──scp──▶ 服务器 deploy/static/app/{market.apk, version.json}
                                        │ nginx 静态服务 /app/
壳启动 ─▶ 前端(React) fetch /app/version.json
       ─▶ 对比 Plugins.App.getInfo().build(=versionCode)
       ─▶ 弹窗「更新/稍后」
       ─▶ 更新:调原生 AppUpdate.downloadAndInstall(url, sha256)
       ─▶ 下载(进度事件)→ sha256 校验 → FileProvider + ACTION_VIEW 拉起系统安装器
```

## 组件

### 1. 服务器静态目录

`deploy/static/app/` 存 `market.apk` + `version.json`,docker-compose 给 web 容器加一行 mount(`./static/app:/usr/share/nginx/html/app:ro`),nginx `/` 的 `try_files` 命中真实目录。**deploy 流程不写 `deploy/` 目录**,compose 改动要一次性手动 scp 到服务器并 recreate web 容器(与 nginx conf 同样的处理方式)。

`version.json`:

```json
{ "versionCode": 2, "versionName": "1.1", "apkUrl": "/app/market.apk", "sha256": "…", "notes": "更新说明" }
```

### 2. 前端检查 + 弹窗(frontend/src/mobile/)

- `use-app-update.ts`:壳内(`window.Capacitor?.isNativePlatform?.()`)启动时 fetch `/app/version.json`(no-store),与 `Plugins.App.getInfo().build` 数值比较。沿用本目录惯例:bridge 类型本地声明,不引 `@capacitor/*` npm 包。
- 状态机:`idle → available → downloading(percent) → installing`,任何失败进 `error` 可重试;「稍后」写 sessionStorage,本次会话不再弹。
- `UpdatePrompt.tsx`:shadcn Dialog,显示版本号 + notes + 进度条;挂在 `AppLayout`。浏览器端(非壳)完全不渲染、不发请求。

### 3. 原生插件 AppUpdate(~150 行 Java,无第三方依赖)

`mobile/android/app/src/main/java/com/wsqiu/market/AppUpdatePlugin.java`,`MainActivity.registerPlugin` 注册:

- `downloadAndInstall({url, sha256})`:后台线程 HttpURLConnection 下载到 `cacheDir/update.apk`,`notifyListeners("downloadProgress", {percent})` 回传进度;完成后校验 sha256(防下载损坏;防篡改的真正防线是 Android 对覆盖安装的签名一致性校验);Android 8+ 若未授权「安装未知应用」,先跳系统授权页并 reject(前端提示授权后重试);否则 FileProvider(已有 `${applicationId}.fileprovider`,file_paths 加 cache-path 已覆盖)+ `ACTION_VIEW` + `application/vnd.android.package-archive` 拉起安装。
- Manifest 增加 `REQUEST_INSTALL_PACKAGES` 权限。明文 HTTP 下载已被 network_security_config 对 example.com 放行。

### 4. 发版脚本 mobile/release.sh

沿用 `scripts/publish-report.sh` 的服务器约定(`MARKET_SERVER`/`MARKET_SSH_KEY` 环境变量,默认 root@example.com):

1. 自动递增 build.gradle 的 versionCode(versionName 可选参数)
2. `gradlew assembleRelease`(debug 签名)
3. 算 sha256,生成 version.json
4. rsync APK + version.json 到服务器 `/root/market/deploy/static/app/`
5. `--no-upload` 只打包不上传

本地 `deploy/static/app/` 目录的 `*.apk`/`version.json` 加 .gitignore(产物不入库)。

## 错误处理

| 场景 | 行为 |
| --- | --- |
| version.json 拉取失败/格式错 | 静默跳过,不打扰 |
| 下载失败 / sha256 不匹配 | 弹窗显示失败,可重试;校验失败不拉起安装 |
| 未授权安装未知应用 | 跳系统授权页,提示授权后重试 |
| 用户在系统安装界面取消 | 无感知,下次启动再提示(正常) |

## 测试

- 前端单测(vitest,沿用 use-android-back.test.tsx 的 mock window.Capacitor 模式):无 bridge 不发请求;同版本不弹;新版本弹;稍后写 sessionStorage;更新调插件且 URL 拼成绝对地址;进度事件驱动百分比。
- 原生部分无仪器化测试(个人项目不值得),靠端到端验证:装 versionCode=1 的包 → 服务器放 versionCode=2 的清单和 APK → 验证弹窗→下载→安装全链路。
- 构建验证:`gradlew assembleRelease` 成功产出已签名 APK。

## 发布后的一次性服务器操作

1. scp 更新后的 docker-compose.yml 到服务器,`docker compose up -d web`(挂载 /app 目录)。
2. 前端改动走既有 /deploy 流程上线,壳内才看得到更新弹窗。
