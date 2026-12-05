#!/usr/bin/env python3
"""群通知助手（http://8.136.108.191/）有新消息时发 macOS 桌面通知。

做法：每隔几秒让 Orca 里打开的那个标签页请求 /api/updates（用页面已有的登录状态），
和上一次看到的消息 id 比较。前提：Orca 开着；标签页没开的话脚本会自己打开。

登录失效时自动重新登录，帐号密码从 macOS 钥匙串读取（不放在明文文件里）。存一次即可：
      security add-generic-password -U -s group-notify -a <用户名> -w
      （回车后按提示输入密码）

用法：python3 group_notify.py           # 在终端前台运行，日志打在终端里；Ctrl+C 或关掉终端即停止
      python3 group_notify.py --test    # 发一条测试通知后退出
"""
import fcntl
import json
import re
import shlex
import shutil
import subprocess
import sys
import time

ORCA = "/Applications/Orca.app/Contents/Resources/bin/orca"
ORCA_BUNDLE_ID = "com.stablyai.orca"
SITE = "http://8.136.108.191/"
INTERVAL = 8  # 秒
LOCK = "/tmp/group_notify.lock"
KEYCHAIN_SERVICE = "group-notify"
LOGIN_JS = ('fetch("/api/login", {method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify(%s)})'
            '.then(r => r.json()).then(d => JSON.stringify({success: !!d.success, error: d.error || null}))')

current_page = None  # 最近一次查询用的标签页 id，点通知时跳到它
current_worktree = None  # 该标签页所在的 Orca 工作区 id
can_login = True  # 自动登录失败后置为 False，直到查询恢复正常，避免每 8 秒用错误密码重试
JS = 'fetch("/api/updates").then(r => r.json()).then(d => JSON.stringify(d))'


def notify(title, body):
    # 装了 terminal-notifier（brew install terminal-notifier）时，点通知会跳到 Orca 里的这个页面；
    # 没装就退回 osascript，那样点通知只会打开「脚本编辑器」
    notifier = shutil.which("terminal-notifier")
    if notifier:
        args = [notifier, "-title", title, "-message", "\\" + body if body[:1] in "[-<" else body,
                "-sound", "Glass"]
        # 点通知时依次：把 Orca 切到前台 → 切到页面所在的工作区 → 切到这个标签页。
        # 顺序和那 1 秒不能省：Orca 不在前台时 worktree activate 不会真的切工作区，
        # 而 tab switch 本身不切工作区，停在别的工作区时点了看不到变化。
        # 不用 -activate：和 -execute 同时给时 -execute 有时不执行。
        # 两个 id 都经 shlex.join 加引号后才进 shell 命令
        cmds = [shlex.join(["/usr/bin/open", "-b", ORCA_BUNDLE_ID]), "sleep 1"]
        if current_worktree:
            cmds.append(shlex.join([ORCA, "worktree", "activate", "--worktree", "id:" + current_worktree]))
        if current_page:
            cmds.append(shlex.join([ORCA, "tab", "switch", "--page", current_page, "--focus"]))
        args += ["-execute", "; ".join(cmds)]
        if subprocess.run(args, capture_output=True).returncode == 0:
            return
        # 没给 terminal-notifier 通知权限时会失败，退回 osascript，保证通知不丢
    # 标题和正文走 argv，不拼进 AppleScript，消息内容里有引号也不会出问题
    subprocess.run(
        ["osascript",
         "-e", "on run argv",
         "-e", 'display notification (item 2 of argv) with title (item 1 of argv) sound name "Glass"',
         "-e", "end run",
         "--", title, body],
        check=False,
    )


def orca(*args):
    out = subprocess.run([ORCA, *args, "--json"], capture_output=True, text=True, timeout=30)
    data = json.loads(out.stdout)
    if not data.get("ok"):
        raise RuntimeError(json.dumps(data.get("error"), ensure_ascii=False))
    return data["result"]


def find_page():
    global current_worktree
    for tab in orca("tab", "list", "--worktree", "all")["tabs"]:
        if tab["url"].startswith(SITE):
            current_worktree = tab.get("worktreeId")
            return tab["browserPageId"]
    print(time.strftime("%F %T"), "Orca 里没有该页面的标签页，正在打开", flush=True)
    page = orca("tab", "create", "--url", SITE)["browserPageId"]
    time.sleep(3)  # 等页面加载
    return page


def credentials():
    def security(*args):
        out = subprocess.run(["security", "find-generic-password", "-s", KEYCHAIN_SERVICE, *args],
                             capture_output=True, text=True)
        if out.returncode != 0:
            raise RuntimeError("钥匙串里没有帐号密码，按脚本开头的说明存一次")
        return out.stdout
    account = re.search(r'"acct"<blob>="(.*)"', security())
    if not account:
        raise RuntimeError("钥匙串条目里读不到用户名")
    return {"username": account.group(1), "password": security("-w").rstrip("\n")}


def login(page):
    # json.dumps 负责转义，帐号密码里有引号也不会破坏这段 JS
    result = orca("eval", "--page", page, "--expression", LOGIN_JS % json.dumps(credentials()))
    data = json.loads(result["result"])
    if not data["success"]:
        raise RuntimeError("自动登录失败: " + str(data["error"]))
    orca("reload", "--page", page)  # 让页面从登录表单回到主界面
    print(time.strftime("%F %T"), "登录已失效，已自动重新登录", flush=True)


def fetch_groups():
    global can_login, current_page
    page = current_page = find_page()
    result = orca("eval", "--page", page, "--expression", JS)
    groups = json.loads(result["result"]).get("groups")
    if groups is None:
        if not can_login:
            raise RuntimeError("接口没有返回群列表，自动登录也没成功")
        can_login = False
        login(page)
        return None  # 页面正在刷新，下一轮再查
    can_login = True
    return groups


def main():
    if "--test" in sys.argv:
        notify("群通知助手", "测试通知：能看到这条就说明通知可用")
        return

    # 进程持有这把锁直到退出（包括被 kill），所以不会留下失效的锁
    lock = open(LOCK, "w")
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        print(time.strftime("%F %T"), "已经有一个在运行，本次不启动", flush=True)
        return

    seen = None  # {群 id: (最新消息 id, 公告更新时间)}；第一次只记基线，不弹旧消息
    failing = False
    while True:
        try:
            groups = fetch_groups()
        except Exception as e:
            print(time.strftime("%F %T"), "查询失败:", e, flush=True)
            if not failing:  # 连续失败只提醒一次
                notify("群通知助手：监听中断", str(e)[:200])
                failing = True
        else:
            if groups is None:
                time.sleep(INTERVAL)
                continue
            failing = False
            current = {}
            for g in groups:
                lm = g.get("last_message") or {}
                current[g["id"]] = (lm.get("id", 0), g.get("notice_updated_at"))
                if seen is None:
                    print(time.strftime("%F %T"), "开始监控:", g["name"], flush=True)
                    continue
                old_msg, old_notice = seen.get(g["id"], (0, None))
                if lm.get("id", 0) > old_msg:
                    print(time.strftime("%F %T"), g["name"], lm.get("content"), flush=True)
                    notify(g["name"], lm.get("content") or "[新消息]")
                if g.get("notice_updated_at") and g["notice_updated_at"] != old_notice:
                    notify(g["name"], "更新了群公告")
            seen = current
        time.sleep(INTERVAL)


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        print("\n" + time.strftime("%F %T"), "已停止监控", flush=True)
