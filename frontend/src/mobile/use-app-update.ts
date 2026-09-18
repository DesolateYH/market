import { useCallback, useEffect, useState } from 'react'
import '@/mobile/bridge'

/** What mobile/release.sh publishes to /app/version.json next to the APK. */
export type UpdateInfo = {
  versionCode: number
  versionName: string
  apkUrl: string
  sha256: string
  notes?: string
}

export type UpdateState =
  | { phase: 'idle' }
  | { phase: 'available'; info: UpdateInfo }
  | { phase: 'downloading'; info: UpdateInfo; percent: number }
  | { phase: 'installing'; info: UpdateInfo }
  | { phase: 'error'; info: UpdateInfo; message: string }

/**
 * "稍后" is per-session: the versionCode declined is kept in sessionStorage, so
 * the prompt stays away until the app is next cold-started — but a version newer
 * than the declined one still prompts.
 */
const DISMISSED_KEY = 'apk-update-dismissed'

/**
 * The manifest comes off the wire, so nothing about its shape can be assumed.
 * A manifest that fails this check is treated the same as no manifest at all.
 */
function parseManifest(data: unknown): UpdateInfo | undefined {
  if (typeof data !== 'object' || data === null) return undefined
  const m = data as Record<string, unknown>
  if (
    typeof m.versionCode !== 'number' ||
    !Number.isInteger(m.versionCode) ||
    typeof m.versionName !== 'string' ||
    typeof m.apkUrl !== 'string' ||
    !m.apkUrl.startsWith('/') ||
    typeof m.sha256 !== 'string' ||
    !/^[0-9a-f]{64}$/i.test(m.sha256)
  ) {
    return undefined
  }
  return {
    versionCode: m.versionCode,
    versionName: m.versionName,
    apkUrl: m.apkUrl,
    sha256: m.sha256,
    notes: typeof m.notes === 'string' ? m.notes : undefined,
  }
}

/**
 * Self-hosted APK update check for the Android shell.
 *
 * The shell is a thin WebView around this remotely-served page, so the check and
 * the prompt live here — iterable without shipping a new APK — and only the
 * download-and-install step is native. Outside the shell (any browser) the hook
 * settles on 'idle' without touching the network.
 *
 * A check that fails for any reason stays silent: an update prompt is never
 * worth an error toast on every launch when the server is unreachable.
 */
export function useAppUpdate(): {
  state: UpdateState
  update: () => void
  dismiss: () => void
} {
  const [state, setState] = useState<UpdateState>({ phase: 'idle' })

  useEffect(() => {
    const bridge = window.Capacitor
    const app = bridge?.Plugins?.App
    if (!app || !bridge?.Plugins?.AppUpdate || bridge.isNativePlatform?.() !== true) return

    let cancelled = false
    void (async () => {
      try {
        const res = await fetch('/app/version.json', { cache: 'no-store' })
        if (!res.ok) return
        const info = parseManifest(await res.json())
        if (!info) return
        const current = Number((await app.getInfo()).build)
        if (!Number.isFinite(current) || info.versionCode <= current) return
        if (Number(sessionStorage.getItem(DISMISSED_KEY)) === info.versionCode) return
        if (!cancelled) setState({ phase: 'available', info })
      } catch {
        // Unreachable server, bad JSON, bridge hiccup — all mean "no prompt".
      }
    })()
    return () => {
      cancelled = true
    }
  }, [])

  const update = useCallback(() => {
    const plugin = window.Capacitor?.Plugins?.AppUpdate
    setState((prev) => {
      if (prev.phase !== 'available' && prev.phase !== 'error') return prev
      if (!plugin) return prev
      const { info } = prev

      void (async () => {
        let listener: { remove: () => Promise<void> } | undefined
        try {
          listener = await plugin.addListener('downloadProgress', ({ percent }) => {
            setState((s) =>
              s.phase === 'downloading' ? { ...s, percent: Math.min(100, Math.max(0, percent)) } : s,
            )
          })
          // The native side downloads from an absolute URL; the manifest keeps a
          // relative one so the same file works if the host ever changes.
          await plugin.downloadAndInstall({
            url: new URL(info.apkUrl, window.location.origin).toString(),
            sha256: info.sha256,
          })
          setState({ phase: 'installing', info })
        } catch (e) {
          setState({
            phase: 'error',
            info,
            message: e instanceof Error && e.message ? e.message : '下载失败，请重试',
          })
        } finally {
          void listener?.remove()
        }
      })()

      return { phase: 'downloading', info, percent: 0 }
    })
  }, [])

  const dismiss = useCallback(() => {
    setState((prev) => {
      // Only a running download refuses to close: it has no native cancel, and
      // the resolve that follows sets 'installing' regardless, so the prompt
      // would come back on its own.
      //
      // 'installing' is not in flight — downloadAndInstall resolves as soon as
      // the installer intent is fired, and that installer is a separate activity
      // on top of this one. Nothing transitions out of 'installing', so anyone
      // reading this dialog has already left the installer behind — cancelled
      // it, or come back past it through recents — and refusing to close it
      // stranded the shell in a terminal phase with the back gesture as its
      // only navigation. Closing the dialog does not cancel an install that is
      // genuinely running; the system owns that from the moment the intent fires.
      if (prev.phase === 'idle' || prev.phase === 'downloading') return prev
      sessionStorage.setItem(DISMISSED_KEY, String(prev.info.versionCode))
      return { phase: 'idle' }
    })
  }, [])

  return { state, update, dismiss }
}
