/** The shared poll cadence for lists that follow a job. */
export const RUN_POLL_INTERVAL_MS = 5000

/**
 * How long to keep polling a list of runs.
 *
 * Two pages polled every 5 seconds unconditionally — 12 requests a minute for a
 * list of finished reports that will read the same all day — while every other
 * page that follows a job already stopped once nothing was running. Steady
 * traffic from an idle tab is what put a normal session within reach of the
 * request limit.
 *
 * `force` bridges the gap right after 运行一次: the run row is written by a
 * background goroutine, so it may not exist yet when the mutation's invalidate
 * refetches, and a status check alone could therefore never start polling and
 * miss the whole run. Callers set it for a bounded window, not indefinitely.
 */
export function pollWhileRunning(
  rows: readonly { status: string }[] | undefined,
  force = false,
): number | false {
  if (force) return RUN_POLL_INTERVAL_MS
  return (rows ?? []).some((row) => row.status === 'running') ? RUN_POLL_INTERVAL_MS : false
}
