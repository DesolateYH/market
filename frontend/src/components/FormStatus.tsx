/**
 * FormStatus renders the inline "已保存 / 保存失败" line next to a submit button.
 *
 * The wrapper is always mounted, even with nothing to say: a live region that
 * only appears together with its text is announced by nothing — screen readers
 * watch existing regions for changes. Focus stays on the button after submit,
 * so this line is the only feedback a non-sighted user gets (toasts carry their
 * own live region, plain conditional <span>s do not).
 */
export function FormStatus({ saved, failed }: { saved?: boolean; failed?: boolean }) {
  return (
    <span role="status" aria-live="polite" className="text-sm">
      {failed ? (
        <span className="text-destructive">保存失败</span>
      ) : saved ? (
        <span className="text-emerald-600 dark:text-emerald-400">已保存</span>
      ) : null}
    </span>
  )
}
