import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { Task } from '@/types'

vi.mock('@/lib/portfolio-import-api', () => ({
  enqueuePortfolioScreenshotImport: vi.fn(),
  getPortfolioImportPreview: vi.fn(),
  importPortfolioText: vi.fn(),
}))

// The task centre stands in for the server: recognition runs there, which is the
// whole reason a reload does not interrupt it.
const tasks = new Map<string, Task>()
const taskCenter = {
  getTask: (id?: string | null) => (id ? tasks.get(id) : undefined),
  cancel: vi.fn(async () => {}),
  retry: vi.fn(async () => 'task-2'),
}
vi.mock('@/components/task-center-context', () => ({
  useTaskCenter: () => taskCenter,
}))

import { PortfolioScreenshotImport } from './PortfolioScreenshotImport'
import {
  enqueuePortfolioScreenshotImport,
  getPortfolioImportPreview,
  importPortfolioText,
} from '@/lib/portfolio-import-api'

const runningTask = (id = 'task-1'): Task => ({
  id,
  type: 'portfolio_import',
  label: '截图导入',
  status: 'running',
  stage: 'recognize',
  stage_message: '正在识别截图 3/11 段',
  current: 3,
  total: 11,
  created_at: 1,
  can_retry: false,
})

const succeededTask = (id = 'task-1', importId = 'import-1'): Task => ({
  id,
  type: 'portfolio_import',
  label: '截图导入',
  status: 'succeeded',
  result_run_id: importId,
  created_at: 1,
  can_retry: false,
})

const screenshotPreview = {
  id: 'import-1',
  items: [
    {
      name: '鹏华新能源汽车主题混合C',
      amount: 1503.04,
      recommended_code: '016067',
      match_confidence: 0.93,
      candidates: [],
      warnings: [],
      yesterday_gain: -26.25,
      holding_gain: -169.32,
    },
    {
      name: '中欧医疗创新股票C',
      amount: 974.05,
      recommended_code: '',
      match_confidence: 0,
      candidates: [],
      warnings: ['未匹配到代码'],
    },
  ],
  warnings: [],
  engine: 'vision',
  ocr_provider: 'vision',
  items_total: 2477.09,
}

const pngFile = () => new File(['png'], 'holdings.png', { type: 'image/png' })

/** What the upload answers with, and the task it queued reporting success. */
function queueThenSucceed(importId = 'import-1', taskId = 'task-1') {
  vi.mocked(enqueuePortfolioScreenshotImport).mockResolvedValue({ task_id: taskId, import_id: importId })
  tasks.set(taskId, succeededTask(taskId, importId))
}

describe('PortfolioScreenshotImport', () => {
  beforeEach(() => {
    tasks.clear()
    sessionStorage.clear()
    vi.mocked(getPortfolioImportPreview).mockReset()
    vi.mocked(enqueuePortfolioScreenshotImport).mockReset()
    vi.mocked(importPortfolioText).mockReset()
  })

  afterEach(() => {
    cleanup()
  })

  it('uploads and applies valid rows', async () => {
    queueThenSucceed()
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)
    const user = userEvent.setup()
    const onApply = vi.fn()
    render(<PortfolioScreenshotImport mode="create" onApply={onApply} />)

    await user.upload(screen.getByLabelText('上传截图'), pngFile())
    expect(await screen.findByText('鹏华新能源汽车主题混合C')).toBeInTheDocument()
    await user.type(screen.getByLabelText('中欧医疗创新股票C 代码'), '006229')
    await user.click(screen.getByRole('button', { name: '应用到表单' }))

    expect(onApply).toHaveBeenCalledWith(
      [
        { code: '016067', amount: 1503.04 },
        { code: '006229', amount: 974.05 },
      ],
      'replace',
    )
  })

  it('sends the declared total with the screenshot', async () => {
    queueThenSucceed()
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    await user.type(screen.getByLabelText('持仓总金额'), '2477.09')
    const file = pngFile()
    await user.upload(screen.getByLabelText('上传截图'), file)

    // A single small screenshot goes up as a one-element list: sliceScreenshot
    // hands anything under its threshold straight back, untouched and undecoded.
    expect(enqueuePortfolioScreenshotImport).toHaveBeenCalledWith([file], 2477.09)
  })

  /**
   * A screenshot too big to cut still gets uploaded, and the degradation is said
   * out loud.
   *
   * The bug this whole path replaces was a silent fallback: the compressor could
   * not allocate a full-size canvas, quietly returned the original PNG, and the
   * upload died at the size ceiling telling the user to compress a file they had
   * no way to compress. Falling back is fine; doing it in silence is not.
   */
  it('falls back to the whole file when it cannot be cut, and says so', async () => {
    queueThenSucceed()
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    // Neither cutting nor compressing can run: jsdom has no decoder, so both
    // reach for createImageBitmap and get this.
    vi.stubGlobal('createImageBitmap', vi.fn().mockRejectedValue(new Error('no decoder')))
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    const file = new File([new Uint8Array(4 * 1024 * 1024)], 'holdings.png', { type: 'image/png' })
    await user.upload(screen.getByLabelText('上传截图'), file)

    expect(enqueuePortfolioScreenshotImport).toHaveBeenCalledWith([file], undefined)
    expect(warn).toHaveBeenCalled()
    vi.unstubAllGlobals()
    warn.mockRestore()
  })

  // The upload no longer waits for the answer, so what the user has to be able to
  // see is that something is still happening — and how far along it is.
  it('shows how far recognition has got, and offers to cancel', async () => {
    vi.mocked(enqueuePortfolioScreenshotImport).mockResolvedValue({ task_id: 'task-1', import_id: 'import-1' })
    tasks.set('task-1', runningTask())
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    await user.upload(screen.getByLabelText('上传截图'), pngFile())

    expect(await screen.findByText('正在识别截图 3/11 段')).toBeInTheDocument()
    expect(getPortfolioImportPreview).not.toHaveBeenCalled()
    await user.click(screen.getByRole('button', { name: /取消识别/ }))
    expect(taskCenter.cancel).toHaveBeenCalledWith('task-1')
  })

  // The reload: the component comes back knowing only the ids it remembered, and
  // collects a recognition that finished while the page was gone.
  it('picks its import back up after a reload', async () => {
    sessionStorage.setItem('portfolio-import:create:new', JSON.stringify({ taskId: 'task-1', importId: 'import-1' }))
    tasks.set('task-1', succeededTask())
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)

    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    expect(await screen.findByText('鹏华新能源汽车主题混合C')).toBeInTheDocument()
    expect(getPortfolioImportPreview).toHaveBeenCalledWith('import-1')
    expect(enqueuePortfolioScreenshotImport).not.toHaveBeenCalled()
  })

  // A reload landing before the task list arrives still has to ask: the answer
  // may already be waiting, and nothing else would trigger the fetch.
  it('asks for the preview even before the task list has arrived', async () => {
    sessionStorage.setItem('portfolio-import:create:new', JSON.stringify({ taskId: 'task-1', importId: 'import-1' }))
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)

    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    expect(await screen.findByText('鹏华新能源汽车主题混合C')).toBeInTheDocument()
  })

  // Two forms must not adopt each other's import: the edit page for p1 has
  // nothing to do with what was uploaded on 新建组合.
  it('keeps each form to its own import', async () => {
    sessionStorage.setItem('portfolio-import:create:new', JSON.stringify({ taskId: 'task-1', importId: 'import-1' }))
    tasks.set('task-1', succeededTask())
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)

    render(<PortfolioScreenshotImport mode="edit" portfolioId="p1" onApply={vi.fn()} />)

    await waitFor(() => expect(screen.getByLabelText('粘贴补录')).toBeInTheDocument())
    expect(getPortfolioImportPreview).not.toHaveBeenCalled()
  })

  // An import whose result has expired must say so, rather than sit there empty
  // or keep asking for a preview that will never come.
  it('explains an expired import and stops following it', async () => {
    sessionStorage.setItem('portfolio-import:create:new', JSON.stringify({ taskId: 'task-1', importId: 'import-1' }))
    tasks.set('task-1', succeededTask())
    vi.mocked(getPortfolioImportPreview).mockRejectedValue({ response: { status: 404 } })

    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    expect(await screen.findByText(/已经过期，请重新上传截图/)).toBeInTheDocument()
    await waitFor(() => expect(sessionStorage.getItem('portfolio-import:create:new')).toBeNull())
  })

  // Recognition failed, but the screenshot is still on the server: retry re-reads
  // it instead of asking for the file again.
  it('offers a retry that re-runs the same screenshot', async () => {
    sessionStorage.setItem('portfolio-import:create:new', JSON.stringify({ taskId: 'task-1', importId: 'import-1' }))
    tasks.set('task-1', {
      ...succeededTask(),
      status: 'failed',
      error: '识别超时（单段上限 1m30s），可稍后重试，或把截图裁短一些再传',
      can_retry: true,
    })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    expect(await screen.findByText(/识别失败：识别超时/)).toBeInTheDocument()
    expect(getPortfolioImportPreview).not.toHaveBeenCalled()

    tasks.set('task-2', succeededTask('task-2', 'import-1'))
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)
    await user.click(screen.getByRole('button', { name: /重试识别/ }))

    expect(taskCenter.retry).toHaveBeenCalledWith('task-1')
    expect(await screen.findByText('鹏华新能源汽车主题混合C')).toBeInTheDocument()
    // Same import id, so the retry's preview lands where this form is looking.
    expect(JSON.parse(sessionStorage.getItem('portfolio-import:create:new') ?? '{}')).toEqual({
      taskId: 'task-2',
      importId: 'import-1',
    })
  })

  // Once the rows are in the form, the import must not come back on the next
  // reload and overwrite what has been edited since.
  it('stops remembering the import once its rows are applied', async () => {
    queueThenSucceed()
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    await user.upload(screen.getByLabelText('上传截图'), pngFile())
    await screen.findByText('鹏华新能源汽车主题混合C')
    expect(sessionStorage.getItem('portfolio-import:create:new')).not.toBeNull()

    await user.click(screen.getByRole('button', { name: '应用到表单' }))

    expect(sessionStorage.getItem('portfolio-import:create:new')).toBeNull()
  })

  it('highlights a mismatch between the recognized total and the declared one', async () => {
    queueThenSucceed()
    vi.mocked(getPortfolioImportPreview).mockResolvedValue({
      ...screenshotPreview,
      declared_total: 3000,
      items_total: 2477.09,
      total_diff: -522.91,
      warnings: ['识别出的合计 2477.09 与你填写的 3000.00 相差 -522.91，可能有漏读或读错，请逐行核对'],
    })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    await user.upload(screen.getByLabelText('上传截图'), pngFile())

    // The gap shows up twice on purpose: as a number on the totals row and as
    // a sentence in the warning explaining what to do about it.
    expect(await screen.findByText(/^相差 -522\.91$/)).toBeInTheDocument()
    expect(screen.getByText(/识别出的合计 2477\.09 与你填写的 3000\.00 相差/)).toBeInTheDocument()
  })

  it('appends pasted rows to the existing preview instead of replacing them', async () => {
    queueThenSucceed()
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)
    vi.mocked(importPortfolioText).mockResolvedValue({
      id: 'preview-text',
      items: [{
        name: '华夏成长混合',
        amount: 500,
        recommended_code: '000001',
        match_confidence: 1,
        candidates: [],
        warnings: [],
      }],
      warnings: [],
      engine: 'text',
      ocr_provider: 'text',
      items_total: 500,
    })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    await user.upload(screen.getByLabelText('上传截图'), pngFile())
    await screen.findByLabelText('鹏华新能源汽车主题混合C 代码')

    await user.type(screen.getByLabelText('粘贴补录'), '华夏成长混合 500')
    await user.click(screen.getByRole('button', { name: '解析并追加' }))

    expect(await screen.findByLabelText('华夏成长混合 代码')).toBeInTheDocument()
    expect(screen.getByLabelText('鹏华新能源汽车主题混合C 代码')).toBeInTheDocument()
  })

  it('keeps the paste box reachable before anything is uploaded', () => {
    render(<PortfolioScreenshotImport mode="create" onApply={vi.fn()} />)

    expect(screen.getByLabelText('粘贴补录')).toBeInTheDocument()
    expect(screen.queryByText(/没识别到持仓/)).toBeNull()
    expect(screen.getByRole('button', { name: '应用到表单' })).toBeDisabled()
  })

  it('explains an empty recognition and still offers the paste box', async () => {
    queueThenSucceed()
    vi.mocked(getPortfolioImportPreview).mockResolvedValue({ ...screenshotPreview, items: [], items_total: 0 })
    const user = userEvent.setup()
    render(<PortfolioScreenshotImport mode="edit" onApply={vi.fn()} />)

    await user.upload(screen.getByLabelText('上传截图'), pngFile())

    expect(await screen.findByText(/没识别到持仓/)).toBeInTheDocument()
    expect(screen.getByLabelText('粘贴补录')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '追加到当前持仓' })).toBeDisabled()
    expect(screen.getByRole('button', { name: '覆盖当前持仓' })).toBeDisabled()
  })

  // 助手给的链接把 import id 带到了这里。这个组件没发起过这次识别，但结果是同一个。
  it('adopts an import handed to it by a link', async () => {
    vi.mocked(getPortfolioImportPreview).mockResolvedValueOnce(screenshotPreview)
    render(<PortfolioScreenshotImport mode="create" adoptImportId="import-1" onApply={vi.fn()} />)

    await waitFor(() => expect(getPortfolioImportPreview).toHaveBeenCalledWith('import-1'))
    expect(await screen.findByDisplayValue('016067')).toBeTruthy()
  })

  // 认领一次就够：重复认领会把用户已经在表单里改过的行盖回去。
  it('adopts it only once', async () => {
    vi.mocked(getPortfolioImportPreview).mockResolvedValue(screenshotPreview)
    const { rerender } = render(
      <PortfolioScreenshotImport mode="create" adoptImportId="import-1" onApply={vi.fn()} />,
    )
    await waitFor(() => expect(getPortfolioImportPreview).toHaveBeenCalledTimes(1))

    // 页面把 URL 上的参数消掉之后，prop 会变空。
    rerender(<PortfolioScreenshotImport mode="create" adoptImportId="" onApply={vi.fn()} />)
    expect(getPortfolioImportPreview).toHaveBeenCalledTimes(1)
    expect(await screen.findByDisplayValue('016067')).toBeTruthy()
  })
})
