import { describe, it, expect, vi, beforeEach } from 'vitest'

const { get } = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('./http', () => ({ createClient: () => ({ get }) }))

import { listIndustries, listIndustryRuns } from './industry-api'

describe('industry-api', () => {
  beforeEach(() => get.mockReset())

  it('unwraps the industries envelope', async () => {
    get.mockResolvedValue({ data: { industries: [{ key: 'baijiu', label: '食品饮料/白酒' }] } })
    const out = await listIndustries()
    expect(out).toEqual([{ key: 'baijiu', label: '食品饮料/白酒' }])
    expect(get).toHaveBeenCalledWith('/industries')
  })

  it('lists recent runs with a limit param', async () => {
    get.mockResolvedValue({ data: [{ id: 'ir1', industry_key: 'baijiu' }] })
    const out = await listIndustryRuns()
    expect(out).toHaveLength(1)
    expect(get).toHaveBeenCalledWith('/industry-recommendation-runs', { params: { limit: 50 } })
  })
})
