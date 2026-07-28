import { describe, expect, it } from 'vitest'
import { parseHoldingsCSV } from './csv-holdings'

describe('parseHoldingsCSV', () => {
  it('round-trips the app\'s own export, BOM and all', () => {
    const csv = '﻿code,name,amount,cost_amount,holding_gain,weight_pct\r\n600519,贵州茅台,1000,900,100,25.00\r\n110011,易方达,3000,3200,-200,75.00\r\n'
    const { holdings, error } = parseHoldingsCSV(csv)
    expect(error).toBeUndefined()
    expect(holdings).toEqual([
      { code: '600519', name: '贵州茅台', amount: 1000, cost_amount: 900, holding_gain: 100 },
      { code: '110011', name: '易方达', amount: 3000, cost_amount: 3200, holding_gain: -200 },
    ])
  })

  it('accepts a bare code/amount sheet', () => {
    const { holdings, error } = parseHoldingsCSV('code,amount\nAAPL,500\n')
    expect(error).toBeUndefined()
    expect(holdings).toEqual([{ code: 'AAPL', amount: 500 }])
  })

  it('keeps a quoted name that contains a comma', () => {
    const { holdings } = parseHoldingsCSV('code,name,amount\n600519,"贵州茅台, 白酒""A""",1000\n')
    expect(holdings[0].name).toBe('贵州茅台, 白酒"A"')
  })

  it('undoes the formula-injection guard on import', () => {
    const { holdings } = parseHoldingsCSV("code,name,amount\n'=cmd,'@evil,100\n")
    expect(holdings[0]).toMatchObject({ code: '=cmd', name: '@evil' })
  })

  it('rejects a sheet with no code column', () => {
    const { error } = parseHoldingsCSV('name,amount\n贵州茅台,1000\n')
    expect(error).toMatch(/code/)
  })

  it('rejects a row with a non-positive or unparsable amount', () => {
    expect(parseHoldingsCSV('code,amount\nAAPL,0\n').error).toMatch(/第 2 行/)
    expect(parseHoldingsCSV('code,amount\nAAPL,abc\n').error).toMatch(/第 2 行/)
  })

  it('skips blank lines and trailing whitespace', () => {
    const { holdings, error } = parseHoldingsCSV('code,amount\n\nAAPL, 500 \n\n')
    expect(error).toBeUndefined()
    expect(holdings).toEqual([{ code: 'AAPL', amount: 500 }])
  })

  it('reports an empty sheet instead of importing nothing silently', () => {
    expect(parseHoldingsCSV('code,amount\n').error).toMatch(/没有可导入/)
    expect(parseHoldingsCSV('').error).toBeTruthy()
  })

  it('rejects a duplicate code, naming both rows', () => {
    // The form refuses duplicates on save ("持仓 X 重复，请合并为一行"), so
    // importing them silently just moves the failure to a later, less obvious
    // place.
    const { holdings, error } = parseHoldingsCSV('code,amount\n600519,1000\nAAPL,500\n600519,300\n')
    expect(error).toMatch(/600519/)
    expect(error).toMatch(/第 2 行/)
    expect(error).toMatch(/第 4 行/)
    expect(holdings).toEqual([])
  })

  it('treats codes differing only in case as the same position', () => {
    const { error } = parseHoldingsCSV('code,amount\naapl,500\nAAPL,300\n')
    expect(error).toMatch(/重复/)
  })
})
