import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { DebatePanel } from './DebatePanel'

afterEach(cleanup)

describe('DebatePanel', () => {
  // The whole value of the debate is that the bear case stays visible even when
  // the judge sided with the bull. Summarizing it away would be the single-voice
  // report this replaces.
  it('两方论证都渲染出来，不做取舍', () => {
    render(<DebatePanel debate={{ bull: '白酒估值已回到十年中位', bear: '动销数据尚未验证' }} />)

    expect(screen.getByText('看多方')).toBeInTheDocument()
    expect(screen.getByText('看空方')).toBeInTheDocument()
    expect(screen.getByText('白酒估值已回到十年中位')).toBeInTheDocument()
    expect(screen.getByText('动销数据尚未验证')).toBeInTheDocument()
  })

  it('辩论没跑完时说明报告来自常规分析', () => {
    render(<DebatePanel debate={{ bull: '多方论证', bear: '' }} fellBack />)

    expect(screen.getByText(/这次辩论没有跑完，上面的报告来自常规分析/)).toBeInTheDocument()
    expect(screen.getByText('这一轮没有跑完，没有看空方反驳。')).toBeInTheDocument()
  })

  it('辩论完整时不显示降级提示', () => {
    render(<DebatePanel debate={{ bull: '多', bear: '空' }} />)

    expect(screen.queryByText(/这次辩论没有跑完/)).not.toBeInTheDocument()
  })

  it('两方都为空时整块不出现', () => {
    const { container } = render(<DebatePanel debate={{ bull: '', bear: '   ' }} />)
    expect(container.firstChild).toBeNull()
  })
})
