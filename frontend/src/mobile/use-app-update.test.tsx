import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { render, cleanup, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { UpdatePrompt } from './UpdatePrompt'
import { DISMISSABLE_LAYER } from './dismissable-layer'

type ProgressHandler = (event: { percent: number }) => void

/**
 * Stands in for the bridge the native shell injects: the stock App plugin
 * reporting the installed versionCode, and our AppUpdate plugin. `fire` drives
 * download-progress events at whatever handler the hook registered;
 * `resolve`/`reject` settle the in-flight downloadAndInstall call.
 *
 * `addListener` returns its handle synchronously, matching the shell's generated
 * bridge (JSExport.getPluginJS) rather than @capacitor/core's promise shape.
 */
function stubBridge(installedBuild = '1') {
  let handler: ProgressHandler | undefined
  let settle: { resolve: () => void; reject: (e: Error) => void } | undefined
  const remove = vi.fn().mockResolvedValue(undefined)
  const downloadAndInstall = vi.fn(
    () =>
      new Promise<void>((resolve, reject) => {
        settle = { resolve, reject: (e: Error) => reject(e) }
      }),
  )
  window.Capacitor = {
    isNativePlatform: () => true,
    Plugins: {
      App: {
        addListener: vi.fn(),
        exitApp: vi.fn(),
        getInfo: () => Promise.resolve({ build: installedBuild, version: '1.0' }),
      },
      AppUpdate: {
        addListener: (_event, h) => {
          handler = h
          return { remove }
        },
        downloadAndInstall,
      },
    },
  }
  return {
    downloadAndInstall,
    remove,
    fire: (percent: number) => handler!({ percent }),
    resolve: () => settle!.resolve(),
    reject: (e: Error) => settle!.reject(e),
  }
}

const manifest = {
  versionCode: 2,
  versionName: '1.1',
  apkUrl: '/app/market.apk',
  sha256: 'a'.repeat(64),
  notes: '修了个 bug',
}

function stubManifest(body: unknown = manifest, ok = true) {
  const fetchMock = vi.fn().mockResolvedValue({ ok, json: () => Promise.resolve(body) })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

beforeEach(() => {
  delete window.Capacitor
  sessionStorage.clear()
})
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  delete window.Capacitor
})

describe('UpdatePrompt', () => {
  it('never touches the network in a browser', () => {
    // No window.Capacitor: the page is being read on a desktop. The manifest
    // request must not fire — every visitor would otherwise poll for an APK.
    const fetchMock = stubManifest()
    render(<UpdatePrompt />)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('stays silent when the installed build is current', async () => {
    stubBridge('2')
    const fetchMock = stubManifest()
    render(<UpdatePrompt />)
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    expect(screen.queryByText(/发现新版本/)).toBeNull()
  })

  it('prompts when the server has a newer versionCode', async () => {
    stubBridge('1')
    stubManifest()
    render(<UpdatePrompt />)
    expect(await screen.findByText('发现新版本 1.1')).toBeTruthy()
    expect(screen.getByText('修了个 bug')).toBeTruthy()
  })

  it('stays silent on a malformed manifest', async () => {
    stubBridge('1')
    const fetchMock = stubManifest({ versionCode: '2', apkUrl: 'http://evil/x.apk' })
    render(<UpdatePrompt />)
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    expect(screen.queryByText(/发现新版本/)).toBeNull()
  })

  it('稍后 hides the prompt for the rest of the session', async () => {
    stubBridge('1')
    stubManifest()
    const { unmount } = render(<UpdatePrompt />)
    await userEvent.click(await screen.findByRole('button', { name: '稍后' }))
    expect(screen.queryByText(/发现新版本/)).toBeNull()

    // A remount within the same session (e.g. route change) must not re-prompt.
    unmount()
    render(<UpdatePrompt />)
    await waitFor(() => expect((fetch as ReturnType<typeof vi.fn>).mock.calls.length).toBe(2))
    expect(screen.queryByText(/发现新版本/)).toBeNull()
  })

  it('立即更新 hands the native side an absolute URL and shows progress', async () => {
    const bridge = stubBridge('1')
    stubManifest()
    render(<UpdatePrompt />)
    await userEvent.click(await screen.findByRole('button', { name: '立即更新' }))

    await waitFor(() =>
      expect(bridge.downloadAndInstall).toHaveBeenCalledWith({
        url: `${window.location.origin}/app/market.apk`,
        sha256: 'a'.repeat(64),
      }),
    )

    bridge.fire(42)
    expect(await screen.findByText(/42%/)).toBeTruthy()

    bridge.resolve()
    expect(await screen.findByText(/正在拉起系统安装界面/)).toBeTruthy()
    await waitFor(() => expect(bridge.remove).toHaveBeenCalled())
  })

  it('a failed download shows the error and offers 重试', async () => {
    const bridge = stubBridge('1')
    stubManifest()
    render(<UpdatePrompt />)
    await userEvent.click(await screen.findByRole('button', { name: '立即更新' }))
    await waitFor(() => expect(bridge.downloadAndInstall).toHaveBeenCalled())

    bridge.reject(new Error('校验失败'))
    expect(await screen.findByText('校验失败')).toBeTruthy()

    await userEvent.click(screen.getByRole('button', { name: '重试' }))
    await waitFor(() => expect(bridge.downloadAndInstall).toHaveBeenCalledTimes(2))
  })
})

/**
 * The system installer is a separate activity the user can cancel. When they do,
 * the app comes back to the foreground still in 'installing' — a phase nothing
 * transitions out of — and the prompt has to be closable or the shell is stuck:
 * the back gesture is its only navigation.
 */
describe('UpdatePrompt 安装阶段', () => {
  async function reachInstalling() {
    const bridge = stubBridge('1')
    stubManifest()
    render(<UpdatePrompt />)
    await userEvent.click(await screen.findByRole('button', { name: '立即更新' }))
    await waitFor(() => expect(bridge.downloadAndInstall).toHaveBeenCalled())
    return bridge
  }

  it('返回手势能关掉已拉起安装器的弹层', async () => {
    const bridge = await reachInstalling()
    // downloadAndInstall resolves as soon as the installer intent is fired
    // (AppUpdatePlugin startActivity then call.resolve), so 'installing' means
    // "the installer was launched", not "an install is running".
    bridge.resolve()
    expect(await screen.findByText(/正在拉起系统安装界面/)).toBeTruthy()

    // The back handler only dispatches Escape when it finds an open layer.
    expect(document.querySelector(DISMISSABLE_LAYER)).not.toBeNull()
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))

    await waitFor(() => expect(screen.queryByText(/发现新版本/)).toBeNull())
  })

  it('安装阶段的关闭按钮能关掉弹层', async () => {
    const bridge = await reachInstalling()
    bridge.resolve()
    expect(await screen.findByText(/正在拉起系统安装界面/)).toBeTruthy()

    await userEvent.click(screen.getByRole('button', { name: '关闭' }))
    await waitFor(() => expect(screen.queryByText(/发现新版本/)).toBeNull())
  })

  it('下载还在跑的时候关不掉', async () => {
    // The counterpart: the native download has no cancel, and resolving it later
    // sets 'installing' unconditionally, so a prompt dismissed mid-download would
    // come back on its own with a progress bar nobody asked for.
    const bridge = await reachInstalling()
    bridge.fire(42)
    expect(await screen.findByText(/42%/)).toBeTruthy()

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await userEvent.click(screen.getByRole('button', { name: '关闭' }))

    expect(screen.getByText(/发现新版本/)).toBeTruthy()
    expect(screen.getByText(/42%/)).toBeTruthy()
  })
})
