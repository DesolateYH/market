#!/usr/bin/env bash
# 出包环境。用法：source mobile/env.sh
# 注意：这里不放任何口令。签名口令在 mobile/.keystore-env（不提交）。

# JDK 21 用 brew 的 openjdk@21 formula（装在 /opt/homebrew，不需要 sudo）。
# 不用 temurin@21 cask：那个是 pkg，安装要 sudo，非交互 shell 里拿不到密码。
# 它是 keg-only 且没 symlink 进 /Library，所以系统的 java_home 看不见它，这里直接指路径。
_jh="/opt/homebrew/opt/openjdk@21/libexec/openjdk.jdk/Contents/Home"

# 回退：万一哪天真装了 /Library 下的 JDK 21。
# 注意 macOS 的 java_home 找不到指定版本时不报错，会静默回退到另一个版本
# （本机实测：-v 21 在没装 21 时返回 JDK 19 且退出码 0），所以下面必须校验版本号。
if [ ! -x "$_jh/bin/java" ]; then
    _jh="$(/usr/libexec/java_home -v 21 2>/dev/null)"
fi
if [ -z "$_jh" ] || ! "$_jh/bin/java" -version 2>&1 | head -1 | grep -q '"21\.'; then
    echo "env.sh: 找不到 JDK 21，解析到的是 ${_jh:-<空>}" >&2
    echo "env.sh: 装一下 → brew install openjdk@21" >&2
    unset _jh
    return 1 2>/dev/null || exit 1
fi
export JAVA_HOME="$_jh"
unset _jh

export ANDROID_HOME="/opt/homebrew/share/android-commandlinetools"
export PATH="$HOME/.nvm/versions/node/v22.22.0/bin:$JAVA_HOME/bin:$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$PATH"

# nvm 在 zsh 里把 node/npm/npx 定义成了 shell 函数，会盖掉上面的 PATH。解掉。
unset -f node npm npx 2>/dev/null || true
