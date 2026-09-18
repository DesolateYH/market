import { Suspense, useState } from 'react'
import { NavLink, Outlet, ScrollRestoration, useMatches } from 'react-router-dom'
import { KeyRound, LogOut, MessageSquare, Search, TrendingUp, User } from 'lucide-react'
import { useAuth } from '@/components/auth-context'
import { useIsMobile } from '@/hooks/use-mobile'
import { adminGroup, navGroups } from '@/lib/nav-items'
import { BottomNav } from '@/mobile/BottomNav'
import { useAndroidBack } from '@/mobile/use-android-back'
import { useScrolled } from '@/mobile/use-scrolled'
import { UpdatePrompt } from '@/mobile/UpdatePrompt'
import { BuildInfo } from '@/components/BuildInfo'
import { OfflineBar } from '@/components/OfflineBar'
import { ChangePassphraseDialog } from '@/components/ChangePassphraseDialog'
import { AssistantDrawer } from '@/components/assistant/AssistantDrawer'
import { CommandPalette } from '@/components/CommandPalette'
import { openAssistant } from '@/lib/assistant-open'
import { openCommandPalette } from '@/lib/command-palette-open'
import { pageTitleFrom } from '@/lib/page-title'
import { cn } from '@/lib/utils'
import { ModelBadge } from '@/components/ModelBadge'
import { NotificationBell } from '@/components/NotificationBell'
import { TaskCenter } from '@/components/TaskCenter'
import { ThemeToggle } from '@/components/ThemeToggle'
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
} from '@/components/ui/breadcrumb'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Separator } from '@/components/ui/separator'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from '@/components/ui/sidebar'
import { Skeleton } from '@/components/ui/skeleton'

function Brand() {
  return (
    <div className="flex items-center gap-2 overflow-hidden px-2 py-1.5">
      <div className="flex aspect-square size-8 shrink-0 items-center justify-center rounded-lg bg-primary text-primary-foreground">
        <TrendingUp className="size-4" />
      </div>
      {/* Goes away with the labels when the rail collapses to icons. */}
      <div className="grid flex-1 text-left leading-tight group-data-[collapsible=icon]:hidden">
        <span className="truncate font-semibold">AI 基金分析</span>
        <span className="truncate text-xs text-muted-foreground">投资组合工作台</span>
      </div>
    </div>
  )
}

function AppSidebar() {
  const { user } = useAuth()
  const { isMobile, setOpenMobile } = useSidebar()
  const groups = user?.role === 'admin' ? [...navGroups, adminGroup] : navGroups
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <Brand />
      </SidebarHeader>
      <SidebarContent>
        {groups.map((group) => (
          <SidebarGroup key={group.label}>
            <SidebarGroupLabel>{group.label}</SidebarGroupLabel>
            <SidebarGroupContent>
              <SidebarMenu>
                {group.items.map((item) => (
                  <SidebarMenuItem key={item.to}>
                    {/* NavLink owns the active state; asChild keeps the button's
                        tooltip, which is the only label once collapsed. */}
                    <SidebarMenuButton asChild tooltip={item.label}>
                      <NavLink
                        to={item.to}
                        end={item.to === '/'}
                        // A tap inside the mobile drawer has to close it, or the
                        // route changes underneath a sheet that stays open.
                        onClick={() => { if (isMobile) setOpenMobile(false) }}
                      >
                        {({ isActive }) => (
                          <>
                            <item.icon className={isActive ? 'text-primary' : undefined} />
                            <span className={isActive ? 'font-medium text-foreground' : undefined}>{item.label}</span>
                          </>
                        )}
                      </NavLink>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        ))}
      </SidebarContent>
      {/* Hidden when collapsed: both lines are prose, and neither survives a
          48px rail in any readable form. */}
      <SidebarFooter className="group-data-[collapsible=icon]:hidden">
        <ModelBadge />
        <BuildInfo />
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}

/**
 * The palette was reachable only by ⌘K, which no part of the UI mentioned and no
 * phone can produce. On the header it reads as a search field; below `sm` there
 * is only room for the icon.
 */
/** Opens the assistant. Icon-only: the header is already five controls wide. */
function AssistantTrigger() {
  return (
    <button
      type="button"
      aria-label="AI 助手"
      onClick={openAssistant}
      className="inline-flex h-9 w-9 max-md:size-11 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
    >
      <MessageSquare className="h-4 w-4" />
    </button>
  )
}

function SearchTrigger() {
  return (
    <>
      <button
        type="button"
        onClick={openCommandPalette}
        className="hidden h-9 w-56 items-center gap-2 rounded-md border border-input bg-background px-3 text-sm text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground sm:inline-flex lg:w-72"
      >
        <Search className="h-4 w-4 shrink-0" />
        搜索页面或组合
        <kbd className="ml-auto rounded border border-border px-1.5 font-mono text-xs">⌘K</kbd>
      </button>
      <button
        type="button"
        onClick={openCommandPalette}
        aria-label="搜索"
        className="inline-flex h-9 w-9 max-md:size-11 items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-accent-foreground sm:hidden"
      >
        <Search className="h-5 w-5" />
      </button>
    </>
  )
}

/**
 * UserMenu folds the account controls into one menu.
 *
 * They were two unlabelled icon buttons beside the bell and the theme toggle —
 * four adjacent glyphs, one of which logs you out.
 */
function UserMenu() {
  const { user, logout } = useAuth()
  const [pwOpen, setPwOpen] = useState(false)
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button
            type="button"
            aria-label="账号菜单"
            // `max-md:size-11` and not `max-md:h-11`: below `md` the name span
            // beside the avatar is `hidden`, so the trigger is icon-only and its
            // width collapses to 8 + 24 + 8 = 40px. Growing the height alone
            // ships a 40×44 target in a row whose gap is 2px.
            className="inline-flex h-9 max-md:size-11 items-center gap-2 rounded-md px-2 text-sm text-muted-foreground hover:bg-accent hover:text-accent-foreground"
          >
            <span className="flex size-6 items-center justify-center rounded-full bg-muted text-muted-foreground">
              <User className="size-3.5" />
            </span>
            <span className="hidden max-w-32 truncate md:inline">{user?.name}</span>
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-48">
          <DropdownMenuLabel className="font-normal">
            <span className="block truncate text-sm">{user?.name}</span>
            <span className="block text-xs text-muted-foreground">
              {user?.role === 'admin' ? '管理员' : '普通用户'}
            </span>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => setPwOpen(true)}>
            <KeyRound className="size-4" /> 修改口令
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => void logout()}>
            <LogOut className="size-4" /> 退出登录
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <ChangePassphraseDialog open={pwOpen} onOpenChange={setPwOpen} />
    </>
  )
}

/**
 * CurrentPage names the route in the header, off the same `handle.title` the
 * document title is built from — so the two can never disagree.
 */
function CurrentPage() {
  const title = pageTitleFrom(useMatches())
  if (!title) return null
  return (
    <Breadcrumb className="hidden md:block">
      <BreadcrumbList>
        <BreadcrumbItem>
          <BreadcrumbPage>{title}</BreadcrumbPage>
        </BreadcrumbItem>
      </BreadcrumbList>
    </Breadcrumb>
  )
}

/**
 * The same title, unwrapped, for the phone header.
 *
 * A breadcrumb of one item is a desktop affordance; on a phone the header has
 * three controls beside it and needs the whole remaining width for the name.
 */
function CurrentPageMobile() {
  const title = pageTitleFrom(useMatches())
  if (!title) return null
  // 16px semibold, not 14px medium: on a phone this is the page's title, not a
  // breadcrumb crumb — `PageHeader` hides its own h1 below `md` precisely so this
  // is the only place the route is named.
  return <span className="truncate text-base font-semibold tracking-tight">{title}</span>
}

/**
 * DefaultPassphraseBanner says the deployment is still open to anyone who has read
 * its own README.
 *
 * Outside every page rather than inside one, and not dismissible: the app is
 * reachable over plain HTTP on a public IP, the default is a constant in the
 * source, and the only thing that has ever stood between the two is the operator
 * remembering unprompted. It disappears the moment the passphrase changes.
 */
function DefaultPassphraseBanner() {
  const { user } = useAuth()
  // The server only sets this for an admin, and the check is repeated here because
  // the banner tells the reader to do something a normal user cannot do.
  if (!user?.using_default_passphrase || user.role !== 'admin') return null
  return (
    <div className="border-b border-amber-300 bg-amber-50 px-4 py-2 text-sm text-amber-900 dark:border-amber-500/40 dark:bg-amber-950/40 dark:text-amber-200">
      管理员仍在使用初始口令，任何读过本项目说明的人都能登录。请点右上角账号菜单里的「修改口令」。
    </div>
  )
}

/**
 * The trigger does two different things, so it cannot carry one label: on a phone
 * it opens the drawer, on a desktop it collapses the rail.
 */
function NavTrigger() {
  const { isMobile } = useSidebar()
  return <SidebarTrigger aria-label={isMobile ? '打开菜单' : '收起或展开侧栏'} />
}

export function AppLayout() {
  // Drives which shell renders. The hook reads the width in its lazy initializer,
  // so the first paint is already the right one — no flip from rail to bottom bar.
  const isMobile = useIsMobile()
  // Only the phone header reacts to it; a desktop header sits above a page that
  // is rarely the full width of the eye's travel, so its edge is always earned.
  const scrolled = useScrolled()
  // No-ops outside the Android shell. Mounted here because the layout is the one
  // component alive for the whole session.
  useAndroidBack()

  return (
    <SidebarProvider>
      {/* First focusable element in the document: the sidebar plus the header is
          16 tabs to cross before reaching any control on the page. */}
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:rounded-md focus:bg-primary focus:px-4 focus:py-2 focus:text-primary-foreground"
      >
        跳到主要内容
      </a>

      {/* No rail and no drawer on a phone: BottomNav owns navigation there, and a
          hamburger beside it would be a second way to reach the same ten pages. */}
      {!isMobile && <AppSidebar />}

      {/* SidebarInset is itself the <main> landmark, so the content wrapper below
          is a plain div: two <main> elements — one nested in the other — is invalid
          HTML and leaves "jump to main" ambiguous. The skip target stays on the
          wrapper rather than on the landmark, so it skips the header too; landing
          on the landmark would still leave five header controls to tab through. */}
      <SidebarInset>
        {/* No-op outside the Android shell, like useAndroidBack above. A Dialog,
            so it portals out and takes no room in this column. */}
        <UpdatePrompt />
        {isMobile ? (
          // 3rem rather than h-14's, and three controls rather than five: the
          // phone spends the reclaimed height on content. pt-[safe-area] clears
          // the status bar, which Android 16 draws the app underneath — and the
          // height grows by that same inset, because Tailwind heights are
          // border-box: a fixed h-12 plus the padding squeezed the content into
          // 48px minus the inset, which put the icons halfway under the cutout
          // of a hole-punch screen.
          <header
            className={cn(
              'sticky top-0 z-30 flex h-[calc(3rem+var(--sa-top))] shrink-0 items-center gap-2 border-b px-4 pt-[var(--sa-top)] transition-colors duration-200',
              // Landscape: the cutout is on a long edge, and the three controls
              // are pinned to the right one.
              'pl-[calc(1rem+var(--sa-left))] pr-[calc(1rem+var(--sa-right))]',
              // The edge and the frost arrive together, and only once something
              // is passing behind them — see mobile/use-scrolled.
              scrolled
                ? 'border-border bg-background/80 backdrop-blur-xl'
                : 'border-transparent bg-background',
            )}
          >
            <CurrentPageMobile />
            <div className="ml-auto flex items-center gap-0.5">
              <SearchTrigger />
              <NotificationBell />
              <UserMenu />
            </div>
          </header>
        ) : (
          <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center gap-2 border-b border-border bg-background/95 px-4 backdrop-blur">
            <NavTrigger />
            <Separator orientation="vertical" className="mr-1 h-4" />
            <CurrentPage />
            <div className="ml-auto flex items-center gap-1.5">
              <SearchTrigger />
              <AssistantTrigger />
              <ThemeToggle />
              <NotificationBell />
              <UserMenu />
            </div>
          </header>
        )}

        {/* Under the header, not above it. The header is `sticky top-0`, so it is
            the element that sits against the physical top of an edge-to-edge
            WebView and therefore the one carrying `pt-[var(--sa-top)]`. Anything
            rendered above it gets no inset: this banner's two lines ran
            underneath the clock and the signal icons while the header below held
            a status-bar-sized strip of nothing. Padding both would double the gap
            at rest, so the answer is order rather than more padding — and the
            banner is still outside every page, which is the point of it. */}
        <DefaultPassphraseBanner />

        {/* Under the header for the same reason as the banner above it, and
            below it in the order because a dropped network is the more
            immediately actionable of the two. */}
        <OfflineBar />

        {/* The phone's bottom padding clears the 3.5rem bar plus the gesture area;
            without it the last row of every list sits under the nav. */}
        <div
          id="main-content"
          tabIndex={-1}
          // The horizontal insets are 0 in portrait, so `calc(1rem + …)` is the
          // same 1rem it has always been; in landscape they hold the text clear
          // of the cutout. The `-mx-4` full-bleed pattern composes with this the
          // right way round — a row pulling itself out by exactly 1rem lands on
          // the safe-area boundary rather than under the camera.
          className="flex-1 px-4 py-6 focus:outline-none max-md:pb-[calc(4.5rem+var(--sa-bottom))] max-md:pl-[calc(1rem+var(--sa-left))] max-md:pr-[calc(1rem+var(--sa-right))] md:px-8 md:pt-6"
        >
          <div className="mx-auto max-w-6xl">
            {/* Pages are code-split; show a placeholder while a chunk loads. */}
            <Suspense fallback={<Skeleton className="h-64 w-full" />}>
              <Outlet />
            </Suspense>
          </div>
        </div>
      </SidebarInset>

      {isMobile && <BottomNav />}

      {/* Nothing was restoring the scroll position, which a data router does not
          do on its own: every page opened wherever the previous one had been
          scrolled to, and going back lost the reader's place. A phone feels both
          hardest, because a list there is several screens tall.

          The router's own key, deliberately. Keying on the pathname instead
          sounds better — a `?tab=` change would keep its place rather than
          jumping to the top — and is worse where it counts: it turns every entry
          into a page into a restoration, so re-opening a portfolio dropped the
          reader past its header, summary and tab bar, at an offset from some
          earlier visit. Landing at the top of a tab you just chose is the
          expected answer anyway; the tab strip is near the top of the page. */}
      <ScrollRestoration />

      <TaskCenter />
      <CommandPalette />
      <AssistantDrawer />
    </SidebarProvider>
  )
}
