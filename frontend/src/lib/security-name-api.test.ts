import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import axios from 'axios'

vi.mock('axios')
const mockedAxios = vi.mocked(axios, true)

describe('security-name-api', () => {
  beforeEach(() => {
    mockedAxios.create.mockReturnValue(mockedAxios as unknown as ReturnType<typeof axios.create>)
  })
  afterEach(() => vi.clearAllMocks())

  it('resolves a code to its name', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: { name: '贵州茅台' } })
    const { resolveSecurityName } = await import('./security-name-api')
    await expect(resolveSecurityName('600519')).resolves.toBe('贵州茅台')
    expect(mockedAxios.get).toHaveBeenCalledWith('/securities/resolve-name', { params: { code: '600519' } })
  })

  it('returns empty string when name missing', async () => {
    mockedAxios.get.mockResolvedValueOnce({ data: {} })
    const { resolveSecurityName } = await import('./security-name-api')
    await expect(resolveSecurityName('ZZZZ')).resolves.toBe('')
  })
})
