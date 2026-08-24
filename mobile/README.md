# market 的 Android 壳

WebView 加载 http://example.com，壳里不含前端代码。前端改动 deploy 后手机上刷新即生效，不用重新出包。

## 一次性：工具链

    brew install openjdk@21
    brew install --cask android-commandlinetools
    source mobile/env.sh
    yes | sdkmanager --licenses > /dev/null
    sdkmanager "platform-tools" "platforms;android-36" "build-tools;36.0.0"

JDK 用 `openjdk@21` 这个 formula，**不要**用 `temurin@21` cask——后者是 pkg，安装要 sudo，在非交互 shell（含 Claude Code 的 `!` 模式）里拿不到密码会直接失败。

`openjdk@21` 是 keg-only 且没 symlink 进 `/Library`，系统的 `java_home` 看不见它，所以 `env.sh` 直接写死了它的路径。

验证：

    source mobile/env.sh
    java -version   # 21.x
    node -v         # v22.22.0
    adb version
    ls "$ANDROID_HOME/platforms"   # android-36
