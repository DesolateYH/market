# 群通知助手桌面通知

`group_notify.py`：http://8.136.108.191/ 有新群消息或群公告更新时，发 macOS 桌面通知。

前提：Orca 开着。该页面的标签页没开的话脚本会自己打开（脚本借用页面的登录状态查询 `/api/updates`）。

## 命令

```sh
# 启动（在终端前台运行，日志打在终端里；Ctrl+C 或关掉终端即停止）
python3 ~/GolandProjects/personal/market/group-notify/group_notify.py

# 发一条测试通知
python3 ~/GolandProjects/personal/market/group-notify/group_notify.py --test
```

同时只允许一个在跑，再开一个会提示「已经有一个在运行，本次不启动」。

## 自动登录

登录失效时脚本会自动重新登录，帐号密码从 macOS 钥匙串读取。存一次即可（回车后按提示输入密码）：

```sh
security add-generic-password -U -s group-notify -a <用户名> -w
```

## 点通知跳到 Orca

装了 terminal-notifier 并给了通知权限后，点通知会跳到 Orca 里的群通知助手页面：

```sh
brew install terminal-notifier
```

然后在 系统设置 → 通知 → terminal-notifier 里打开「允许通知」。没装或没给权限时脚本照常发通知，只是点了不会跳转。

没看到通知时：系统设置 → 通知 → 脚本编辑器（或 terminal-notifier），打开通知。
