import { GitCommit } from 'lucide-react'

// 构建时由 Docker build args 注入（VITE_GIT_COMMIT_TIME / VITE_GIT_COMMIT_SHA），
// 本地 dev 构建为空。用于肉眼确认线上跑的是不是最新代码。
const commitTime: string = import.meta.env.VITE_GIT_COMMIT_TIME ?? ''
const commitSha: string = import.meta.env.VITE_GIT_COMMIT_SHA ?? ''

function formatCommitTime(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

// 只读版本行：显示镜像构建时的最后一次 commit 时间与短 SHA。
export function BuildInfo() {
  const label = commitTime ? formatCommitTime(commitTime) : 'dev'
  return (
    <div
      className="flex items-center gap-1.5 px-3 py-1 text-xs text-muted-foreground/70"
      title={commitSha ? `commit ${commitSha}` : '本地开发构建'}
    >
      <GitCommit className="h-3.5 w-3.5 shrink-0" />
      <span className="truncate">
        版本：{label}
        {commitSha ? ` · ${commitSha.slice(0, 7)}` : ''}
      </span>
    </div>
  )
}
