import { beforeEach, describe, expect, it, vi } from 'vitest'
import axios from 'axios'

import { analyzePortfolio, getApiErrorMessage, isAbortError } from './api'
import type { AnalyzeRequest } from '../types'

vi.mock('axios', () => ({
  default: {
    create: vi.fn(() => ({
      post: vi.fn(async (_url: string, body: AnalyzeRequest) => ({ data: body })),
    })),
    isAxiosError: vi.fn(() => false),
  },
}))

describe('analyzePortfolio', () => {
  it('posts source configuration with the analyze request', async () => {
    const request: AnalyzeRequest = {
      holdings: [{ code: 'AAPL', amount: 1000 }],
      ai_config: {
        base_url: 'https://api.openai.com/v1',
        api_key: 'key',
        model_name: 'gpt-4o',
        tushare_token: '',
      },
      source_config: {
        market_quotes_enabled: true,
        information_sources: [
          {
            id: 'openai-web-search',
            name: 'OpenAI Web Search',
            type: 'openai_web_search',
            enabled: true,
            query: 'latest AAPL news',
            priority: 20,
            max_items: 5,
            timeout_seconds: 15,
          },
        ],
      },
    }

    const result = await analyzePortfolio(request)

    expect(result).toEqual(request)
    expect(axios.create).toHaveBeenCalled()
  })
})

describe('getApiErrorMessage', () => {
  beforeEach(() => vi.mocked(axios.isAxiosError).mockReturnValue(false))

  it('prefers response.data.message for axios errors', () => {
    vi.mocked(axios.isAxiosError).mockReturnValueOnce(true)
    expect(getApiErrorMessage({ response: { data: { message: '余额不足' } }, message: 'Network Error' })).toBe('余额不足')
  })
  it('falls back to response.data.error when message is absent', () => {
    vi.mocked(axios.isAxiosError).mockReturnValueOnce(true)
    expect(getApiErrorMessage({ response: { data: { error: 'bad request' } }, message: 'x' })).toBe('bad request')
  })
  it('replaces the transport-level message with something actionable', () => {
    vi.mocked(axios.isAxiosError).mockReturnValueOnce(true)
    // Was: passed axios's own "timeout" through to the user.
    expect(getApiErrorMessage({ message: 'timeout' })).toMatch(/超时/)
  })
  it('uses Error.message for a non-axios Error', () => {
    expect(getApiErrorMessage(new Error('boom'))).toBe('boom')
  })
  it('returns a default string for unknown values', () => {
    expect(getApiErrorMessage('weird')).toBe('请求失败')
    expect(getApiErrorMessage(null)).toBe('请求失败')
  })
})

describe('isAbortError', () => {
  beforeEach(() => vi.mocked(axios.isAxiosError).mockReturnValue(true))

  /**
   * Callers need this apart from the message, because an abort is not a failure
   * to report: the assistant shows it as a grey line under the question with a
   * resend button, not as the red 「AI 没连上」 block that means something broke.
   */
  it('recognises a request the caller aborted', () => {
    const err = Object.assign(new Error('canceled'), { isAxiosError: true, code: 'ERR_CANCELED' })
    expect(isAbortError(err)).toBe(true)
  })

  it('does not mistake a timeout or an outage for a stop', () => {
    for (const code of ['ECONNABORTED', 'ERR_NETWORK']) {
      const err = Object.assign(new Error('x'), { isAxiosError: true, code })
      expect(isAbortError(err), code).toBe(false)
    }
  })

  /**
   * The streaming answer paths use `fetch`, which aborts with a DOMException
   * named AbortError instead of an axios ERR_CANCELED. Without this branch,
   * pressing 停止 mid-answer would show the red 「无法连接到服务器」 box to
   * someone whose connection was fine.
   */
  it('recognises a fetch abort as well as an axios one', () => {
    vi.mocked(axios.isAxiosError).mockReturnValue(false)
    expect(isAbortError(new DOMException('The operation was aborted.', 'AbortError'))).toBe(true)
  })

  it('does not mistake a failed fetch for a stop', () => {
    vi.mocked(axios.isAxiosError).mockReturnValue(false)
    expect(isAbortError(new TypeError('Failed to fetch'))).toBe(false)
  })

  it('says no to things that are not errors at all', () => {
    // The blanket mock above answers true for everything, which real axios does
    // not; for this case it has to tell the truth or the test is asserting
    // against a situation that cannot happen.
    vi.mocked(axios.isAxiosError).mockReturnValue(false)
    expect(isAbortError(undefined)).toBe(false)
    expect(isAbortError('canceled')).toBe(false)
  })
})

describe('getApiErrorMessage network failures', () => {
  beforeEach(() => vi.mocked(axios.isAxiosError).mockReturnValue(true))

  const axiosError = (over: Record<string, unknown>) =>
    Object.assign(new Error('Network Error'), { isAxiosError: true, ...over })

  it('explains an unreachable server instead of saying "Network Error"', () => {
    expect(getApiErrorMessage(axiosError({ response: undefined, code: 'ERR_NETWORK' })))
      .toMatch(/无法连接到服务器/)
  })

  it('explains a timeout in terms the user can act on', () => {
    const err = axiosError({
      response: undefined, code: 'ECONNABORTED',
      message: 'timeout of 30000ms exceeded',
    })
    expect(getApiErrorMessage(err)).toMatch(/超时/)
    expect(getApiErrorMessage(err)).not.toMatch(/timeout of/)
  })

  /**
   * Stopping is not a network failure, and must not read like one.
   *
   * An aborted request has no `response`, so without its own branch it fell
   * through to 「无法连接到服务器，请检查网络后重试」 — telling someone who just
   * pressed 停止 that their connection is broken, and sending them to fix
   * something that was never wrong.
   */
  it('says the request was stopped, not that the network is down', () => {
    const err = axiosError({ response: undefined, code: 'ERR_CANCELED', message: 'canceled' })
    expect(getApiErrorMessage(err)).toMatch(/已停止/)
    expect(getApiErrorMessage(err)).not.toMatch(/网络/)
  })

  // The two are neighbours in the same no-response branch, and telling them
  // apart is the whole reason the branch above exists.
  it('keeps a timeout distinguishable from a stop', () => {
    const timedOut = axiosError({ response: undefined, code: 'ECONNABORTED', message: 'timeout' })
    expect(getApiErrorMessage(timedOut)).toMatch(/超时/)
    expect(getApiErrorMessage(timedOut)).not.toMatch(/已停止/)
  })

  it('falls back to a readable line for a 5xx with no body', () => {
    expect(getApiErrorMessage(axiosError({ response: { status: 502, data: undefined } })))
      .toMatch(/服务器/)
  })

  it('still prefers the server own message when there is one', () => {
    expect(getApiErrorMessage(axiosError({
      response: { status: 400, data: { message: '组合数据无效：请填写组合名称' } },
    }))).toBe('组合数据无效：请填写组合名称')
  })

  it('leaves a 4xx without a body as something specific, not "Network Error"', () => {
    expect(getApiErrorMessage(axiosError({ response: { status: 404, data: undefined } })))
      .toMatch(/404|未找到/)
  })
})
