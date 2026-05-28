import { describe, expect, it } from 'vitest'

import { DEFAULT_AI_CONFIG, loadSavedConfig, saveConfig } from './config'
import type { AIConfig } from '../types'

class MemoryStorage implements Storage {
  private values = new Map<string, string>()

  get length() {
    return this.values.size
  }

  clear() {
    this.values.clear()
  }

  getItem(key: string) {
    return this.values.get(key) ?? null
  }

  key(index: number) {
    return Array.from(this.values.keys())[index] ?? null
  }

  removeItem(key: string) {
    this.values.delete(key)
  }

  setItem(key: string, value: string) {
    this.values.set(key, value)
  }
}

describe('config storage', () => {
  it('returns defaults when no saved config exists', () => {
    const result = loadSavedConfig(new MemoryStorage())

    expect(result.config).toEqual(DEFAULT_AI_CONFIG)
    expect(result.hasSavedConfig).toBe(false)
  })

  it('saves and loads browser-local AI config', () => {
    const storage = new MemoryStorage()
    const config: AIConfig = {
      base_url: 'https://example.test/v1',
      api_key: 'secret',
      model_name: 'gpt-test',
      tushare_token: 'token',
    }

    saveConfig(storage, config)
    const result = loadSavedConfig(storage)

    expect(result.config).toEqual(config)
    expect(result.hasSavedConfig).toBe(true)
  })
})
