/**
 * The shape of the pieces of Capacitor's runtime bridge this app uses.
 *
 * Declared locally rather than imported from `@capacitor/*`: the page is served
 * from the web and the Android shell only points a WebView at it, so the frontend
 * has no Capacitor packages and every desktop visitor would otherwise download
 * plugin wrappers for a bridge that is not there. The native side injects
 * `window.Capacitor` before the app boots, and these calls are the whole
 * surface we need off it.
 */

export type PluginListenerHandle = { remove: () => Promise<void> }

export type CapacitorBridge = {
  isNativePlatform?: () => boolean
  Plugins?: {
    App?: {
      addListener: (
        event: 'backButton',
        handler: (event: { canGoBack: boolean }) => void,
      ) => Promise<PluginListenerHandle>
      exitApp: () => Promise<void>
      /** `build` is the Android versionCode, as a string. */
      getInfo: () => Promise<{ build: string; version: string }>
    }
    /** Our own ~150-line native plugin; see mobile/android AppUpdatePlugin. */
    AppUpdate?: {
      addListener: (
        event: 'downloadProgress',
        handler: (event: { percent: number }) => void,
      ) => Promise<PluginListenerHandle>
      downloadAndInstall: (options: { url: string; sha256: string }) => Promise<void>
    }
  }
}

declare global {
  interface Window {
    Capacitor?: CapacitorBridge
  }
}
