# Android APK 壳（薄客户端）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 产出一个可侧载的签名 APK，用 WebView 加载线上 `http://example.com`，壳里不含任何前端代码。

**Architecture:** 仓库根下新建 `mobile/`，装 Capacitor 8 并生成 Android Gradle 工程。`capacitor.config.json` 的 `server.url` 指向服务器，WebView 因此加载远程页面而非本地 assets——前端怎么改都不用重新出包。明文 HTTP 用一份只放行单个 IP 的 `network_security_config.xml` 打开，不用 Capacitor 的全局 `cleartext` 开关。签名密钥放仓库外，口令走环境变量。

**Tech Stack:** Capacitor 8.5.0、Gradle 8.14.3（wrapper）、AGP 8.13.0、Temurin JDK 21、Android SDK platform 36、Node 22.22.0

**依据 spec:** `docs/superpowers/specs/2026-08-24-android-apk-shell-design.md`

## 关于 TDD

这个项目不写应用代码——全部是工具链安装、Gradle 配置和 XML。没有可以先写失败单测的函数。

所以标准的 red-green 循环在这里替换为：**每个任务结尾有一条具体的构建或运行命令，附带预期输出**。命令不通过就是任务没完成。不要为 Gradle 配置文件编造单元测试。

## Global Constraints

以下数值从 spec 逐字抄来，每个任务的要求都隐含包含本节：

- Capacitor 版本 `8.5.0`；`@capacitor/cli` 的 engines 是 `node >=22.0.0`
- `minSdkVersion = 24`、`compileSdkVersion = 36`、`targetSdkVersion = 36`
- Node 用 `~/.nvm/versions/node/v22.22.0/bin`（**不是** frontend 的 v20.20.0）
- JDK 用 Temurin 21。本机现有的 19 和 8 都不能用：AGP 8.13 要求 17+，19 是非 LTS 未测版本
- `ANDROID_HOME=/opt/homebrew/share/android-commandlinetools`
- 服务器地址 `http://example.com`
- app id `com.wsqiu.market`
- **口令绝不写进任何提交进 git 的文件**。keystore 放 `~/.android-keys/market-release.jks`，口令走环境变量
- `mobile/` 不依赖 `frontend/` 的任何构建产物。不要在 `mobile/` 里跑 `vite build`

## 与 spec 的三处有意偏离

写计划时读了 Capacitor 8 的实际模板文件，据此对 spec 做了三处调整。都是收窄或简化，不改变方案：

1. **配置文件用 `capacitor.config.json`，不是 spec 写的 `.ts`。** `.ts` 需要额外装 typescript 依赖，而 `mobile/` 里没有任何构建步骤——为一个配置文件引入编译链不值得。
2. **`.gitignore` 只加密钥相关三条**，不加 spec 列的 `local.properties` 和 `**/build/`。`cap add android` 生成的 `mobile/android/.gitignore` 已经覆盖了 `build/`、`*.apk`、`local.properties`、`.gradle/`（已核对模板内容），重复声明是噪音。spec 提的 `keystore.properties` 改叫 `mobile/.keystore-env`——同一个东西，用 shell 变量而非 properties 格式，因为 Gradle 侧是 `System.getenv()` 读的。
3. **验收第 4 条换了验证方式**，理由写在 Task 5 Step 2 里。

## 无需任何操作的一项

**返回键**：spec 已确认 Capacitor 默认行为就是 WebView history 后退、退到栈底才退出 app。计划里没有对应任务，因为不需要写任何代码或配置。Task 5 真机验收时顺手按几下确认即可。

## 已知会发生、不算缺陷的事

- targetSdk 36 强制 edge-to-edge，WebView 内容会顶到状态栏底下。前端 `safe-area-inset` 留白属于另一个项目（28 页移动适配），本计划不处理
- 应用图标沿用 Capacitor 默认占位图标。spec 没要求换图标，不做

## File Structure

| 文件 | 职责 |
|---|---|
| `mobile/package.json` | 只声明 3 个 Capacitor 依赖，无构建脚本 |
| `mobile/capacitor.config.json` | 全部壳行为：server.url、errorPath、webDir |
| `mobile/env.sh` | 导出 PATH/JAVA_HOME/ANDROID_HOME 并解掉 nvm 的 shell 函数。**不含任何口令**，提交进 git |
| `mobile/.keystore-env` | 只含签名口令的 export 语句。**不提交**，进 .gitignore |
| `mobile/www/index.html` | 占位页。`cap sync` 要求 webDir 存在，server.url 模式下实际不会被加载 |
| `mobile/www/error.html` | WebView 加载失败时显示。纯静态，不能依赖任何 Capacitor JS |
| `mobile/android/` | `cap add android` 生成的 Gradle 工程，提交进 git（自带 .gitignore 覆盖 build/、*.apk、local.properties） |
| `mobile/android/app/src/main/res/xml/network_security_config.xml` | 只放行 `example.com` 的明文 HTTP |
| `mobile/README.md` | 从零到出包的可照抄命令序列 |

---

### Task 1: Android 工具链就位 + `mobile/env.sh`

**Files:**
- Create: `mobile/env.sh`
- Create: `mobile/README.md`（本任务只写「工具链」一节，Task 5 补完）

**Interfaces:**
- Consumes: 无（第一个任务）
- Produces: `mobile/env.sh`。后续所有任务的命令都以 `source mobile/env.sh` 开头。它导出 `JAVA_HOME`、`ANDROID_HOME`，把 node 22 和 SDK 的 bin 加进 PATH，并 `unset -f node npm npx` 解掉 nvm 的 shell 函数

- [ ] **Step 1: 装 Temurin 21（这步要你本人跑，需要密码）**

`temurin@21` 是 pkg 类型的 cask，安装到 `/Library`，会要 sudo 密码。agent 无法代输，请在 Claude Code 里用 `!` 前缀自己跑：

```
! brew install --cask temurin@21
```

预期：安装结束后 `/usr/libexec/java_home -v 21` 能输出路径。

- [ ] **Step 2: 装 Android command-line tools**

这个 cask 是 generic artifact，不需要密码，agent 可以直接跑：

```bash
brew install --cask android-commandlinetools
```

Run: `ls /opt/homebrew/share/android-commandlinetools/cmdline-tools/latest/bin/sdkmanager`
预期：打印出该路径（文件存在）

- [ ] **Step 3: 写 `mobile/env.sh`**

```bash
#!/usr/bin/env bash
# 出包环境。用法：source mobile/env.sh
# 注意：这里不放任何口令。签名口令在 mobile/.keystore-env（不提交）。

export JAVA_HOME="$(/usr/libexec/java_home -v 21)"
export ANDROID_HOME="/opt/homebrew/share/android-commandlinetools"
export PATH="$HOME/.nvm/versions/node/v22.22.0/bin:$JAVA_HOME/bin:$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$PATH"

# nvm 在 zsh 里把 node/npm/npx 定义成了 shell 函数，会盖掉上面的 PATH。解掉。
unset -f node npm npx 2>/dev/null || true
```

- [ ] **Step 4: 接受 SDK 许可并装 SDK 组件**

```bash
source mobile/env.sh
yes | sdkmanager --licenses > /dev/null
sdkmanager "platform-tools" "platforms;android-36" "build-tools;36.0.0"
```

如果最后一条报 `Warning: Failed to find package build-tools;36.0.0`，先跑 `sdkmanager --list | grep "build-tools;36"` 看实际可用版本号，再用那个号装。

- [ ] **Step 5: 验证四件东西都到位**

Run:
```bash
source mobile/env.sh
java -version 2>&1 | head -1
node -v
adb version | head -1
ls "$ANDROID_HOME/platforms"
```

预期输出（版本尾号可能有小差异，大版本必须对）：
```
openjdk version "21.0.12" ...
v22.22.0
Android Debug Bridge version 1.0.41
android-36
```

四条里任何一条不对就别往下走——后面 Gradle 的报错会很难读。

- [ ] **Step 6: 写 `mobile/README.md` 的工具链一节**

```markdown
# market 的 Android 壳

WebView 加载 http://example.com，壳里不含前端代码。前端改动 deploy 后手机上刷新即生效，不用重新出包。

## 一次性：工具链

    brew install --cask temurin@21              # 要 sudo 密码
    brew install --cask android-commandlinetools
    source mobile/env.sh
    yes | sdkmanager --licenses > /dev/null
    sdkmanager "platform-tools" "platforms;android-36" "build-tools;36.0.0"

验证：

    source mobile/env.sh
    java -version   # 21.x
    node -v         # v22.22.0
    adb version
```

- [ ] **Step 7: Commit**

```bash
git add mobile/env.sh mobile/README.md
git commit -m "build(mobile): pin the toolchain the APK build needs"
```

---

### Task 2: Capacitor 工程初始化，debug APK 能构建出来

**Files:**
- Create: `mobile/package.json`
- Create: `mobile/capacitor.config.json`
- Create: `mobile/www/index.html`
- Create: `mobile/android/`（由 `cap add android` 生成，整棵目录提交）
- Modify: `.gitignore`

**Interfaces:**
- Consumes: `mobile/env.sh`（Task 1）
- Produces: `mobile/android/` Gradle 工程，含 `mobile/android/gradlew`。Task 3 和 4 会改 `mobile/android/app/src/main/AndroidManifest.xml`、`mobile/android/app/src/main/res/values/strings.xml`、`mobile/android/app/build.gradle`。app id 为 `com.wsqiu.market`，`namespace` 与 `applicationId` 都是这个值

- [ ] **Step 1: 建目录和占位 webDir**

```bash
mkdir -p mobile/www
```

`mobile/www/index.html`：

```html
<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><title>market</title></head>
<body>
<!-- 占位页。capacitor.config.json 里设了 server.url，WebView 加载的是服务器页面，
     这个文件不会被显示。cap sync 要求 webDir 存在，所以留着。 -->
</body>
</html>
```

- [ ] **Step 2: 装依赖并初始化**

```bash
source mobile/env.sh
cd mobile
npm init -y
npm install @capacitor/core@8.5.0 @capacitor/cli@8.5.0 @capacitor/android@8.5.0
npx cap init Market com.wsqiu.market --web-dir=www
```

`cap init` 会生成 `capacitor.config.json`（或 `.ts`，取决于是否检测到 typescript；本项目没装 typescript，所以是 `.json`）。

应用名这里传 ASCII `Market`，中文名在 Task 3 改 `strings.xml`——这样避免非 ASCII 参数在不同 shell 下的转义问题。

- [ ] **Step 3: 把 `capacitor.config.json` 改成远程加载**

完整替换 `mobile/capacitor.config.json`：

```json
{
  "appId": "com.wsqiu.market",
  "appName": "Market",
  "webDir": "www",
  "server": {
    "url": "http://example.com",
    "errorPath": "error.html"
  }
}
```

三点说明：
- `server.url` 让 WebView 加载服务器页面。官方文档标注这是开发用法（"not intended for use in production"），spec 里已记录为明确接受的取舍
- **不设** `server.cleartext: true`。那是全局放开明文 HTTP；Task 3 用只放行单个 IP 的 network security config 代替
- `errorPath` 指向的 `www/error.html` 在 Task 3 创建

- [ ] **Step 4: 生成 Android 工程**

```bash
source mobile/env.sh
cd mobile
npx cap add android
```

预期：生成 `mobile/android/`，末尾打印 `✔ add in ...` 和 `✔ copy android in ...`。

- [ ] **Step 5: .gitignore 追加签名相关条目**

`mobile/android/` 自带的 `.gitignore` 已经覆盖了 `build/`、`*.apk`、`local.properties`、`.gradle/`，不用重复。仓库根 `.gitignore` 只需加密钥相关的：

在 `.gitignore` 末尾追加：

```
# Android signing (keystore 放仓库外，口令走环境变量)
*.jks
*.keystore
mobile/.keystore-env
```

- [ ] **Step 6: 构建 debug APK——本任务的验证**

```bash
source mobile/env.sh
cd mobile && npx cap sync android && cd android && ./gradlew assembleDebug
```

第一次跑会下载 Gradle 8.14.3 发行包和一堆依赖，**约 3~8 分钟**，不要以为卡死了。

预期结尾：
```
BUILD SUCCESSFUL in Xm Ys
```

Run: `ls -la mobile/android/app/build/outputs/apk/debug/app-debug.apk`
预期：文件存在，大小约 4~6 MB

- [ ] **Step 7: 确认 APK 里没有前端代码**

这条是在验证整个方案的核心前提。

Run: `unzip -l mobile/android/app/build/outputs/apk/debug/app-debug.apk | grep "assets/public" | head -10`

预期：只列出 `assets/public/index.html`（那个占位页），**不应该**出现任何 `assets/public/assets/*.js` 之类的前端打包产物。若出现，说明 webDir 指错了。

- [ ] **Step 8: Commit**

```bash
git add mobile/ .gitignore
git commit -m "feat(mobile): stand up the Capacitor shell that points at the live site"
```

---

### Task 3: 明文 HTTP 白名单、中文应用名、断网错误页

**Files:**
- Create: `mobile/android/app/src/main/res/xml/network_security_config.xml`
- Create: `mobile/www/error.html`
- Modify: `mobile/android/app/src/main/AndroidManifest.xml`
- Modify: `mobile/android/app/src/main/res/values/strings.xml`

**Interfaces:**
- Consumes: Task 2 产出的 `mobile/android/` 工程
- Produces: 一个装到真机上能打开登录页、断网时显示中文错误页的 debug APK。Task 4 在此基础上加签名

- [ ] **Step 1: 写 network security config**

创建 `mobile/android/app/src/main/res/xml/network_security_config.xml`（`res/xml/` 目录已存在，里面有模板自带的 `file_paths.xml`）：

```xml
<?xml version="1.0" encoding="utf-8"?>
<network-security-config>
    <!-- 只为线上这台服务器放开明文 HTTP。其余域名一律仍走 HTTPS。
         服务器补上 HTTPS 之后，删掉这个文件并去掉 AndroidManifest 里的引用即可。 -->
    <domain-config cleartextTrafficPermitted="true">
        <domain includeSubdomains="false">example.com</domain>
    </domain-config>
</network-security-config>
```

- [ ] **Step 2: AndroidManifest 引用它**

在 `mobile/android/app/src/main/AndroidManifest.xml` 里，给 `<application>` 标签加一个属性。模板里这个标签现在长这样：

```xml
    <application
        android:allowBackup="true"
        android:icon="@mipmap/ic_launcher"
        android:label="@string/app_name"
        android:roundIcon="@mipmap/ic_launcher_round"
        android:supportsRtl="true"
        android:theme="@style/AppTheme">
```

改成（只加最后一行）：

```xml
    <application
        android:allowBackup="true"
        android:icon="@mipmap/ic_launcher"
        android:label="@string/app_name"
        android:roundIcon="@mipmap/ic_launcher_round"
        android:supportsRtl="true"
        android:theme="@style/AppTheme"
        android:networkSecurityConfig="@xml/network_security_config">
```

- [ ] **Step 3: 改中文应用名**

`mobile/android/app/src/main/res/values/strings.xml` 现在是（`cap init` 已把包名替换成 `com.wsqiu.market`）：

```xml
<?xml version='1.0' encoding='utf-8'?>
<resources>
    <string name="app_name">Market</string>
    <string name="title_activity_main">Market</string>
    <string name="package_name">com.wsqiu.market</string>
    <string name="custom_url_scheme">com.wsqiu.market</string>
</resources>
```

把前两条改成中文（后两条是包名，不能动）：

```xml
<?xml version='1.0' encoding='utf-8'?>
<resources>
    <string name="app_name">基金分析</string>
    <string name="title_activity_main">基金分析</string>
    <string name="package_name">com.wsqiu.market</string>
    <string name="custom_url_scheme">com.wsqiu.market</string>
</resources>
```

- [ ] **Step 4: 写断网错误页**

创建 `mobile/www/error.html`。官方对 `errorPath` 的说明是 "On Android the html file won't have access to Capacitor plugins"，所以这个页面**不能**引用任何 Capacitor JS，只能是纯静态 HTML + 内联样式和原生 JS：

```html
<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
  <title>连不上服务器</title>
  <style>
    body {
      margin: 0; min-height: 100vh;
      display: flex; flex-direction: column;
      align-items: center; justify-content: center;
      gap: 1.5rem; padding: 2rem;
      font-family: -apple-system, "PingFang SC", sans-serif;
      background: #fafafa; color: #333; text-align: center;
    }
    h1 { font-size: 1.25rem; margin: 0; }
    p { margin: 0; color: #777; font-size: 0.9rem; line-height: 1.6; }
    button {
      padding: 0.75rem 2rem; font-size: 1rem;
      border: none; border-radius: 0.5rem;
      background: #333; color: #fff;
    }
  </style>
</head>
<body>
  <h1>连不上服务器</h1>
  <p>检查手机网络，或确认服务器<br>example.com 是否在运行。</p>
  <button onclick="location.reload()">重试</button>
</body>
</html>
```

- [ ] **Step 5: 重新构建并装到真机**

手机需要先打开开发者选项里的 USB 调试，用数据线连上电脑。

```bash
source mobile/env.sh
cd mobile && npx cap sync android && cd android && ./gradlew assembleDebug
adb devices
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

`adb devices` 预期：列出一台设备且状态是 `device`（不是 `unauthorized`——那说明手机上的授权弹窗还没点允许）。

`adb install` 预期：最后打印 `Success`。

- [ ] **Step 6: 真机验证三条**

在手机上：

1. 桌面图标下的名字是 **基金分析**（不是 Market）
2. 点开能看到登录页，输入口令能进 Dashboard 并看到数据 —— 这条证明明文 HTTP 白名单生效了。如果卡在白屏，跑 `adb logcat | grep -i "cleartext\|ERR_"` 看是不是被明文策略拦了
3. 打开飞行模式，杀掉 app 重开 —— 应该看到中文的「连不上服务器」页面和重试按钮，**不是** Chrome 的英文错误页或纯白屏

三条都过再往下。

- [ ] **Step 7: Commit**

```bash
git add mobile/
git commit -m "feat(mobile): let the shell reach the plain-HTTP server and say so when it can't"
```

---

### Task 4: 签名与 release 出包

**Files:**
- Create: `~/.android-keys/market-release.jks`（**仓库外**，不提交）
- Create: `mobile/.keystore-env`（**不提交**，Task 2 已加进 .gitignore）
- Modify: `mobile/android/app/build.gradle`

**Interfaces:**
- Consumes: Task 3 产出的能跑通的 debug 工程
- Produces: 已签名的 `mobile/android/app/build/outputs/apk/release/app-release.apk`。build.gradle 从这四个环境变量读签名信息：`MARKET_KEYSTORE_PATH`、`MARKET_KEYSTORE_PASSWORD`、`MARKET_KEY_ALIAS`、`MARKET_KEY_PASSWORD`

- [ ] **Step 1: 生成 keystore（这步要你本人跑，会交互式问口令）**

keytool 会交互式要求输入 keystore 口令。agent 不该、也不能代你设置口令。请自己跑：

```
! mkdir -p ~/.android-keys && "$(/usr/libexec/java_home -v 21)/bin/keytool" -genkeypair -v -keystore ~/.android-keys/market-release.jks -alias market -keyalg RSA -keysize 4096 -validity 10000
```

它会问 keystore 口令、姓名、组织等。自签自用，组织信息随便填。alias 固定用 `market`（后面配置里写死了这个值）。

**口令自己记住或存进密码管理器。丢了就再也没法给这个 app 发升级包（Android 认签名，换签名等于换了一个 app，必须卸载重装）。**

- [ ] **Step 2: 写 `mobile/.keystore-env`（不提交，只在本机）**

创建 `mobile/.keystore-env`，把 `你的口令` 换成 Step 1 设的那个：

```bash
# 本机专用，不提交（.gitignore 已覆盖）。出包前 source 一下。
export MARKET_KEYSTORE_PATH="$HOME/.android-keys/market-release.jks"
export MARKET_KEYSTORE_PASSWORD='你的口令'
export MARKET_KEY_ALIAS='market'
export MARKET_KEY_PASSWORD='你的口令'
```

Step 1 里 keytool 若只问了一次口令，则 key 口令与 keystore 口令相同，两个变量填同一个值。

Run: `git check-ignore -v mobile/.keystore-env`
预期：打印出匹配的 .gitignore 规则行。**如果什么都没打印，立刻停下**——说明这个文件会被提交，回去检查 Task 2 Step 5。

- [ ] **Step 3: 改 `mobile/android/app/build.gradle` 加签名配置**

模板里 `android { ... }` 块现在是这样（`applicationId` 已被 `cap init` 换成 `com.wsqiu.market`）：

```gradle
    buildTypes {
        release {
            minifyEnabled false
            proguardFiles getDefaultProguardFile('proguard-android.txt'), 'proguard-rules.pro'
        }
    }
```

在 `buildTypes` **之前**插入 `signingConfigs` 块，并给 `release` 加一行 `signingConfig`：

```gradle
    signingConfigs {
        release {
            // 口令一律从环境变量读，绝不写进任何提交进 git 的文件。
            // 见 mobile/.keystore-env（不提交）。
            def keystorePath = System.getenv("MARKET_KEYSTORE_PATH")
            if (keystorePath) {
                storeFile file(keystorePath)
                storePassword System.getenv("MARKET_KEYSTORE_PASSWORD")
                keyAlias System.getenv("MARKET_KEY_ALIAS")
                keyPassword System.getenv("MARKET_KEY_PASSWORD")
            }
        }
    }
    buildTypes {
        release {
            signingConfig signingConfigs.release
            minifyEnabled false
            proguardFiles getDefaultProguardFile('proguard-android.txt'), 'proguard-rules.pro'
        }
    }
```

`if (keystorePath)` 那层判断的作用：没设环境变量时 `assembleDebug` 仍然能正常跑（不会因为 `file(null)` 直接抛异常），只有 `assembleRelease` 会失败——失败得早且信息明确，比签出一个没签名的包好。

- [ ] **Step 4: 出 release 包——本任务的验证**

```bash
source mobile/env.sh
source mobile/.keystore-env
cd mobile && npx cap sync android && cd android && ./gradlew assembleRelease
```

预期：`BUILD SUCCESSFUL`

Run: `ls -la mobile/android/app/build/outputs/apk/release/app-release.apk`
预期：文件存在

- [ ] **Step 5: 验证签名真的签上了**

```bash
source mobile/env.sh
"$ANDROID_HOME/build-tools/36.0.0/apksigner" verify --print-certs \
  mobile/android/app/build/outputs/apk/release/app-release.apk
```

预期输出里包含：
```
Signer #1 certificate DN: ...
Signer #1 certificate SHA-256 digest: ...
```

如果报 `DOES NOT VERIFY`，说明 signingConfig 没生效——回 Step 3 检查环境变量是否 source 了。

（build-tools 版本号若不是 `36.0.0`，用 `ls "$ANDROID_HOME/build-tools"` 看实际目录名。）

- [ ] **Step 6: Commit**

```bash
git add mobile/android/app/build.gradle
git commit -m "build(mobile): sign the release APK with a key that never enters the repo"
```

注意 `git add` 只加了 build.gradle。`mobile/.keystore-env` 和 keystore 本身都不该出现在 `git status` 里——加之前先 `git status --short` 确认一眼。

---

### Task 5: 真机验收 + README 完稿

**Files:**
- Modify: `mobile/README.md`

**Interfaces:**
- Consumes: Task 4 产出的签名 APK
- Produces: 无代码产出。这个任务是过 spec 的验收清单，并把 README 写完让下次出包不用重新推导

- [ ] **Step 1: 装签名包到真机**

```bash
source mobile/env.sh
adb uninstall com.wsqiu.market || true
adb install mobile/android/app/build/outputs/apk/release/app-release.apk
```

先卸载是因为 debug 包和 release 包签名不同，直接覆盖装会报 `INSTALL_FAILED_UPDATE_INCOMPATIBLE`。

预期：`Success`

- [ ] **Step 2: 过 spec 的五条验收**

逐条确认，**不要跳**：

1. **签名 APK 产出** —— Task 4 Step 5 的 `apksigner verify` 已通过
2. **真机能用** —— 打开 app，登录口令能过，Dashboard 数据能拉出来
3. **断网不白屏** —— 飞行模式下杀掉重开，显示中文「连不上服务器」页
4. **前端来自服务器，不在包里** —— 跑下面这条命令：

   ```bash
   unzip -l mobile/android/app/build/outputs/apk/release/app-release.apk | grep "assets/public"
   ```

   预期：只有 `assets/public/index.html` 和 `assets/public/error.html` 两行，没有任何 `.js`/`.css` 打包产物。这在结构上证明了页面是从服务器来的——加上第 3 条断网就打不开，两条合起来就是完整证明。

   （spec 里原本写的验收方式是「deploy 一次前端然后看手机」。改成这个是因为 `/deploy` 要重建 Docker 镜像、十几分钟，而这两条命令给出的是等价且更强的结论。下次你正常 deploy 时顺手在手机上刷一下即可。）

5. **能远程调试** —— 手机连着数据线，电脑 Chrome 打开 `chrome://inspect`，应该能看到 `com.wsqiu.market` 下的 WebView，点 inspect 能出 DevTools。**这条对接下来的 28 页移动适配是必需的**，一定要确认通。

   若列表里没有：Capacitor 的 release 构建默认关掉 WebView 调试。此时在 `mobile/capacitor.config.json` 里加：

   ```json
   {
     "android": {
       "webContentsDebuggingEnabled": true
     }
   }
   ```

   （加在顶层，和 `server` 平级。）然后重新 `cap sync` + `assembleRelease`。这是自用侧载包，打开远程调试可以接受。

- [ ] **Step 3: 把 README 写完**

完整替换 `mobile/README.md`：

```markdown
# market 的 Android 壳

WebView 加载 http://example.com，壳里不含前端代码。
前端改完 deploy 一下，手机上下拉刷新即生效，不用重新出包。

设计文档：`docs/superpowers/specs/2026-08-24-android-apk-shell-design.md`

## 一次性：工具链

    brew install --cask temurin@21              # 要 sudo 密码
    brew install --cask android-commandlinetools
    source mobile/env.sh
    yes | sdkmanager --licenses > /dev/null
    sdkmanager "platform-tools" "platforms;android-36" "build-tools;36.0.0"

验证：

    source mobile/env.sh
    java -version   # 21.x
    node -v         # v22.22.0
    adb version
    ls "$ANDROID_HOME/platforms"   # android-36

## 一次性：签名密钥

keystore 在仓库外：`~/.android-keys/market-release.jks`，alias `market`。
口令在 `mobile/.keystore-env`（不提交）。

丢了口令就没法再给这个 app 发升级包，只能卸载重装。

新机器上重建：

    mkdir -p ~/.android-keys
    "$(/usr/libexec/java_home -v 21)/bin/keytool" -genkeypair -v \
      -keystore ~/.android-keys/market-release.jks -alias market \
      -keyalg RSA -keysize 4096 -validity 10000

然后照 `mobile/.keystore-env` 的四个变量写一份。

## 出包

    source mobile/env.sh
    source mobile/.keystore-env
    cd mobile && npx cap sync android && cd android && ./gradlew assembleRelease

产物：`mobile/android/app/build/outputs/apk/release/app-release.apk`

装机（debug 和 release 签名不同，覆盖装会失败，所以先卸）：

    adb uninstall com.wsqiu.market || true
    adb install mobile/android/app/build/outputs/apk/release/app-release.apk

## 改 UI 时的调试

电脑 Chrome 打开 `chrome://inspect`，选 com.wsqiu.market 下的 WebView。

改前端不用重新出包：改完 `/deploy`，手机上下拉刷新。

## 已知取舍

- **明文 HTTP**：服务器只有 http（域名过期、443 未映射）。
  `app/src/main/res/xml/network_security_config.xml` 只为 example.com 放开明文。
  同网段或公共 WiFi 下口令和持仓金额可被抓包，这是已知接受的风险。
  服务器补上 HTTPS 后：改 `capacitor.config.json` 的 `server.url` 为 https 域名，
  删掉那个 xml 和 AndroidManifest 里的 `android:networkSecurityConfig` 引用，重新出包。

- **`server.url` 是开发用法**：Capacitor 官方标注 "not intended for use in production"。
  功能完全可用，但这个包不适合上 Google Play（纯 WebView 壳会被审核拒）。自用侧载不受影响。

- **顶部顶到状态栏**：targetSdk 36 强制 edge-to-edge，前端要用 `env(safe-area-inset-*)` 留白。
  属于「28 页移动端适配」那个项目，不在本壳的范围内。

- **图标是 Capacitor 默认占位图**。
```

- [ ] **Step 4: Commit**

```bash
git add mobile/README.md mobile/capacitor.config.json
git commit -m "docs(mobile): write down how to rebuild the APK from scratch"
```

（`capacitor.config.json` 只在 Step 2 第 5 条需要开 `webContentsDebuggingEnabled` 时才有改动；没改就从 `git add` 里去掉。）

---

## 完成后的状态

- 手机上有一个叫「基金分析」的 app，打开就是线上站点
- 前端 28 页的适配工作可以直接开始：改代码 → `/deploy` → 手机刷新，不碰 Android 工具链
- `mobile/README.md` 是自包含的，换机器或隔几个月回来都能照着出包

**不在本计划范围内、需要另开 spec 的：** 28 页移动端适配、服务器补 HTTPS、推送通知、离线缓存。
