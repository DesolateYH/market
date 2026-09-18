import { Monitor, Moon, Sun } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTheme, type Theme } from './theme-context'

const ORDER: Theme[] = ['system', 'light', 'dark']
const LABEL: Record<Theme, string> = { system: '跟随系统', light: '浅色', dark: '深色' }

export function ThemeToggle({ className }: { className?: string }) {
  const { theme, setTheme } = useTheme()
  const next = ORDER[(ORDER.indexOf(theme) + 1) % ORDER.length]
  const Icon = theme === 'system' ? Monitor : theme === 'light' ? Sun : Moon
  return (
    <button
      type="button"
      onClick={() => setTheme(next)}
      aria-label={`主题：${LABEL[theme]}（点击切换为${LABEL[next]}）`}
      title={`主题：${LABEL[theme]}`}
      className={cn('inline-flex h-9 w-9 max-md:size-11 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground', className)}
    >
      <Icon className="h-5 w-5" />
    </button>
  )
}
