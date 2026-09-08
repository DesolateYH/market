import { afterEach, describe, expect, it } from 'vitest'
import { render, screen, cleanup } from '@testing-library/react'
import { Skeleton } from './skeleton'
import { Tabs, TabsList, TabsTrigger, TabsContent } from './tabs'
import { Select } from './select'
import { FilterChip, ToggleButton } from './toggle'
import { Input } from './input'
import { Button } from './button'
import { Card, CardContent, CardHeader, CardTitle } from './card'
import { Sheet, SheetContent } from './sheet'
import { Dialog, DialogContent, DialogTitle } from './dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem } from './dropdown-menu'

afterEach(() => cleanup())

describe('ui primitives', () => {
  it('Skeleton renders an element with the animate-pulse class', () => {
    render(<Skeleton data-testid="sk" className="h-4 w-10" />)
    expect(screen.getByTestId('sk').className).toContain('animate-pulse')
  })

  // A pulsing grey box is a purely visual cue. Without this the page was simply
  // empty to a screen reader and then, seconds later, had content in it, with
  // nothing in between to say it was working.
  // A group that already carries its own role="status" and label announced that
  // label and then "加载中" once per box inside it. An empty label makes the box
  // decorative so the group speaks once.
  it('Skeleton with an empty label is decorative and silent', () => {
    render(<Skeleton data-testid="sk" label="" className="h-4 w-10" />)
    const box = screen.getByTestId('sk')
    expect(box.getAttribute('role')).toBeNull()
    expect(box.getAttribute('aria-hidden')).toBe('true')
    expect(box.textContent).toBe('')
  })

  it('Skeleton announces that something is loading', () => {
    render(<Skeleton data-testid="sk" className="h-4 w-10" />)
    const block = screen.getByTestId('sk')
    expect(block.getAttribute('role')).toBe('status')
    expect(block.getAttribute('aria-busy')).toBe('true')
    expect(block.textContent).toBe('加载中')
  })

  // Several regions loading at once would otherwise say 「加载中」 three times and
  // tell the listener nothing about which is which.
  it('Skeleton takes a more specific label', () => {
    render(<Skeleton data-testid="sk" label="正在加载绩效曲线" />)
    expect(screen.getByTestId('sk').textContent).toBe('正在加载绩效曲线')
  })

  it('Tabs shows the active tab content', () => {
    render(
      <Tabs defaultValue="a">
        <TabsList>
          <TabsTrigger value="a">A</TabsTrigger>
          <TabsTrigger value="b">B</TabsTrigger>
        </TabsList>
        <TabsContent value="a">content-a</TabsContent>
        <TabsContent value="b">content-b</TabsContent>
      </Tabs>,
    )
    expect(screen.getByText('content-a')).toBeInTheDocument()
  })

  // The whole reason Select exists: 15 of the app's hand-styled selects had copied
  // Input's base classes and dropped the focus-visible ring, leaving keyboard users
  // with no visible focus. Comparing against Input pins that they stay in step.
  it('Select carries the same focus ring-3 as Input', () => {
    render(
      <>
        <Select data-testid="sel"><option>a</option></Select>
        <Input data-testid="inp" />
      </>,
    )
    const ring = 'focus-visible:ring-2'
    expect(screen.getByTestId('inp').className).toContain(ring)
    expect(screen.getByTestId('sel').className).toContain(ring)
  })

  it('Select size="sm" matches the small button height', () => {
    render(<Select size="sm" data-testid="sel"><option>a</option></Select>)
    expect(screen.getByTestId('sel').className).toContain('h-9')
  })

  /**
   * Form fields are 16px on a phone.
   *
   * Below that, Safari on iOS zooms the whole page the instant a field takes
   * focus, and it does not zoom back out — so tapping the passphrase box on the
   * login screen leaves the reader on a page one and a half times too wide, with
   * the keyboard up, panning sideways to find the button. 14px is the desktop
   * density and stays there.
   */
  it('sets form fields to 16px on a phone, which is what stops iOS zooming in', () => {
    render(
      <>
        <Input data-testid="inp" />
        <Select data-testid="sel"><option>a</option></Select>
      </>,
    )
    for (const id of ['inp', 'sel']) {
      expect(screen.getByTestId(id).className).toContain('max-md:text-base')
    }
  })

  /**
   * And 44px tall, which is the smallest thing a fingertip hits reliably.
   *
   * 40px is a mouse measurement. It survives on a desktop because a pointer is
   * one pixel wide; a finger covers about 9mm, and the app puts these next to
   * each other in rows — a miss is not a no-op, it is the adjacent control.
   */
  it('gives fields and buttons a 44px target on a phone', () => {
    render(
      <>
        <Input data-testid="inp" />
        <Button data-testid="btn">确定</Button>
        <Button size="icon" aria-label="图标" data-testid="ico" />
      </>,
    )
    expect(screen.getByTestId('inp').className).toContain('max-md:h-11')
    expect(screen.getByTestId('btn').className).toContain('max-md:h-11')
    expect(screen.getByTestId('ico').className).toContain('max-md:size-11')
  })

  // A toggle whose state lives only in a className tells a screen reader nothing.
  it('ToggleButton announces its pressed state', () => {
    render(<>
      <ToggleButton pressed>on</ToggleButton>
      <ToggleButton pressed={false}>off</ToggleButton>
    </>)
    expect(screen.getByRole('button', { name: 'on' }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('button', { name: 'off' }).getAttribute('aria-pressed')).toBe('false')
  })

  it('FilterChip announces its active state', () => {
    render(<>
      <FilterChip active>全部</FilterChip>
      <FilterChip active={false}>白酒</FilterChip>
    </>)
    expect(screen.getByRole('button', { name: '全部' }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('button', { name: '白酒' }).getAttribute('aria-pressed')).toBe('false')
  })

  // Both toggles default to type="button". Inside a form, a bare <button> submits,
  // so a filter chip in a search form would reload the page instead of filtering.
  it('both toggles default to type=button', () => {
    render(<>
      <ToggleButton pressed={false}>t</ToggleButton>
      <FilterChip active={false}>c</FilterChip>
    </>)
    expect(screen.getByRole('button', { name: 't' }).getAttribute('type')).toBe('button')
    expect(screen.getByRole('button', { name: 'c' }).getAttribute('type')).toBe('button')
  })
})

/**
 * The chrome around a phone modal is a target like any other.
 *
 * `Input`, `Button`, `TabsTrigger` and `CheckboxField` all grew to 44px on a
 * phone. The three controls below did not, and they are the ones with no
 * alternative: the X is how a sheet or a bottom-sheet dialog is dismissed, and a
 * row's `⋯` menu is the *only* place the phone shell puts 从名单移除, 删除账号
 * and 退出登录 — the desktop's inline buttons are not rendered at that width.
 *
 * A 32px item with no gap between items, holding an irreversible action, next to
 * two others: that is a mis-tap that deletes something.
 *
 * `min-h` rather than `h`: these compose with a caller's own classes through
 * `cn`, and tailwind-merge drops an earlier `h-*` when the caller passes one.
 * A minimum survives that, and lets a two-line menu item grow.
 */
describe('手机上的模态外壳与行操作菜单', () => {
  afterEach(() => cleanup())

  it('把 Sheet 的关闭键放大到 44px', () => {
    render(
      <Sheet open>
        <SheetContent>内容</SheetContent>
      </Sheet>,
    )
    expect(screen.getByRole('button', { name: '关闭' }).className).toContain('max-md:size-11')
  })

  it('把 Dialog 的关闭键放大到 44px', () => {
    render(
      <Dialog open>
        <DialogContent aria-describedby="">
          <DialogTitle>标题</DialogTitle>
        </DialogContent>
      </Dialog>,
    )
    expect(screen.getByRole('button', { name: '关闭' }).className).toContain('max-md:size-11')
  })

  it('把菜单项放大到 44px 一行', () => {
    render(
      <DropdownMenu open>
        <DropdownMenuContent>
          <DropdownMenuItem>退出登录</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>,
    )
    expect(screen.getByRole('menuitem', { name: '退出登录' }).className).toContain('max-md:min-h-11')
  })

  // A wider button needs wider room. The title's right padding is what keeps a
  // long first line out of the X's hit box, and it was sized for a 32px one.
  it('标题给放大后的关闭键留出位置', () => {
    render(
      <Dialog open>
        <DialogContent aria-describedby="">
          <DialogTitle>把这本组合归档，并停用它下面的全部告警规则</DialogTitle>
        </DialogContent>
      </Dialog>,
    )
    expect(screen.getByText(/把这本组合归档/).className).toContain('max-md:pr-11')
  })

  // The desktop density is what these were: 32px is fine for a pointer, and a
  // menu that is 44px per row on a monitor is a menu that runs off it.
  it('桌面上仍然是紧凑的 32px', () => {
    render(
      <DropdownMenu open>
        <DropdownMenuContent>
          <DropdownMenuItem>退出登录</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>,
    )
    const tokens = screen.getByRole('menuitem', { name: '退出登录' }).className.split(/\s+/)
    expect(tokens).toContain('py-1.5')
    expect(tokens).not.toContain('min-h-11')
  })
})

describe('CardTitle 的标题层级', () => {
  afterEach(() => cleanup())

  // Every section of every page is a Card, and the title was a plain div. A
  // screen reader user got one h1 per page and no way to jump between the
  // sections under it — the whole outline of a 6-card dashboard was invisible.
  it('卡片标题是二级标题，读屏器能据此跳转', () => {
    render(
      <Card>
        <CardHeader>
          <CardTitle>持仓行业分布</CardTitle>
        </CardHeader>
        <CardContent>内容</CardContent>
      </Card>,
    )
    const heading = screen.getByRole('heading', { name: '持仓行业分布' })
    expect(heading.tagName).toBe('H2')
  })

  // The class list is what every page tunes (text-base on dense list cards), so
  // it has to keep composing rather than being replaced by the heading defaults.
  it('仍然接受 className 覆盖', () => {
    render(<CardTitle className="text-base">流水</CardTitle>)
    const heading = screen.getByRole('heading', { name: '流水' })
    expect(heading.className).toContain('text-base')
    expect(heading.className).toContain('font-semibold')
  })
})
