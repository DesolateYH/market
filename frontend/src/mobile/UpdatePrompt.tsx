import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog'
import { useAppUpdate } from '@/mobile/use-app-update'

/**
 * The shell-update dialog. Renders nothing outside the Android shell — the hook
 * only ever leaves 'idle' when the native bridge is present.
 *
 * The dialog is controlled: while the download is running the X (and the Android
 * back gesture, which arrives as Escape) route through dismiss(), which ignores
 * them, so the progress view cannot be closed out from under the download. Once
 * the system installer has been launched they close it again — see dismiss().
 */
export function UpdatePrompt() {
  const { state, update, dismiss } = useAppUpdate()

  if (state.phase === 'idle') return null

  return (
    <Dialog open onOpenChange={(open) => !open && dismiss()}>
      <DialogContent>
        <DialogTitle>发现新版本 {state.info.versionName}</DialogTitle>
        {state.phase === 'available' && (
          <>
            <DialogDescription>{state.info.notes ?? '应用外壳有更新。'}</DialogDescription>
            <div className="mt-4 flex justify-end gap-2">
              <Button variant="outline" onClick={dismiss}>
                稍后
              </Button>
              <Button onClick={update}>立即更新</Button>
            </div>
          </>
        )}
        {state.phase === 'downloading' && (
          <>
            <DialogDescription>正在下载… {Math.round(state.percent)}%</DialogDescription>
            <div
              role="progressbar"
              aria-valuenow={Math.round(state.percent)}
              aria-valuemin={0}
              aria-valuemax={100}
              className="mt-4 h-2 w-full overflow-hidden rounded-full bg-muted"
            >
              <div className="h-full bg-primary transition-all" style={{ width: `${state.percent}%` }} />
            </div>
          </>
        )}
        {state.phase === 'installing' && (
          <DialogDescription>下载完成，正在拉起系统安装界面…</DialogDescription>
        )}
        {state.phase === 'error' && (
          <>
            <DialogDescription>{state.message}</DialogDescription>
            <div className="mt-4 flex justify-end gap-2">
              <Button variant="outline" onClick={dismiss}>
                稍后
              </Button>
              <Button onClick={update}>重试</Button>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
