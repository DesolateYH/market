import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { CheckboxField } from './checkbox'

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('CheckboxField', () => {
  // The label is inside the <label>, so the text is part of the toggle target —
  // that is the whole reason the row exists rather than a bare input.
  it('点标签文字就能切换', () => {
    const onChange = vi.fn()
    render(<CheckboxField label="启用邮件通知" checked={false} onChange={onChange} />)
    fireEvent.click(screen.getByText('启用邮件通知'))
    expect(onChange).toHaveBeenCalled()
  })

  it('把标签接成勾选框的可及名称', () => {
    render(<CheckboxField label="仅失败尝试" checked onChange={() => {}} />)
    expect(screen.getByRole('checkbox', { name: '仅失败尝试' })).toBeChecked()
  })

  // 44px of row on a phone: every button and input already grew for a finger
  // about 9mm across, and a 13px checkbox missed by 15px reads as a tap that
  // did nothing.
  it('手机上整行至少 44px 高，勾选框本身也放大', () => {
    render(<CheckboxField label="启用" checked={false} onChange={() => {}} />)
    const box = screen.getByRole('checkbox')
    expect(box.className).toContain('max-md:size-5')
    expect(box.closest('label')!.className).toContain('max-md:min-h-11')
  })

  // The consequence of ticking belongs beside the tick, not in a paragraph the
  // caller has to remember to add — and inside the target, so the finger does
  // not have to avoid it.
  it('hint 跟在标签下面，仍在同一个可点区域里', () => {
    const onChange = vi.fn()
    render(<CheckboxField label="改用 OCR" hint="结果会标注「来自 OCR」" checked={false} onChange={onChange} />)
    fireEvent.click(screen.getByText('结果会标注「来自 OCR」'))
    expect(onChange).toHaveBeenCalled()
  })

  // Three sentences before the word 「复选框」 is what a screen reader would say
  // if the hint counted towards the name.
  it('hint 只作为描述，不挤进可及名称', () => {
    render(<CheckboxField label="改用 OCR" hint="结果会标注「来自 OCR」" checked={false} onChange={() => {}} />)
    expect(screen.getByRole('checkbox', { name: '改用 OCR' })).toBeInTheDocument()
  })

  // 「对比 招商中证白酒」 tells one card's box from the next; the visible text is
  // just 「对比」 on every one of them.
  it('调用方给的 aria-label 不会被覆盖', () => {
    render(<CheckboxField label="对比" aria-label="对比 招商中证白酒" checked={false} onChange={() => {}} />)
    expect(screen.getByRole('checkbox', { name: '对比 招商中证白酒' })).toBeInTheDocument()
  })

  it('调用方可以改行的排布但改不掉勾选框本身', () => {
    render(<CheckboxField className="absolute p-2 max-md:min-h-0" label="对比" checked={false} onChange={() => {}} />)
    const label = screen.getByRole('checkbox').closest('label')!
    expect(label.className).toContain('absolute')
    expect(screen.getByRole('checkbox').className).toContain('max-md:size-5')
  })

  it('disabled 会传下去', () => {
    render(<CheckboxField label="深度分析" checked={false} disabled onChange={() => {}} />)
    expect(screen.getByRole('checkbox')).toBeDisabled()
  })
})
