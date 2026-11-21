import { describe, expect, it } from 'vitest'
import type { ApiKey } from '@/types'
import { canvasURL, isCanvasKeyAvailable, isCanvasKeyValid, isCanvasRoleSupported, studioEntry, parseCanvasSelection, isCanvasMessage, CANVAS_PROTOCOL, CANVAS_PROTOCOL_VERSION } from '../infiniteCanvas'

const key = { user_id: 1, status: 'active', key: 'fixture', quota: 10, quota_used: 0,
  expires_at: null, group: { platform: 'openai', allow_image_generation: true } } as ApiKey

describe('canvas access boundaries', () => {
  it('separates generation quota from read-only recovery and does not import URL credentials', () => {
    const exhausted = { ...key, quota_used: 10 }
    expect(isCanvasKeyValid(exhausted, 1)).toBe(true)
    expect(isCanvasKeyAvailable(exhausted, 1)).toBe(false)
    expect(isCanvasRoleSupported({ ...key, group: { ...key.group, platform: 'vedio' } } as ApiKey, 'text')).toBe(false)
    expect(studioEntry({ view: 'video', project: 'abc-123', apiKey: 'secret' })).toEqual({ view: 'video', projectId: 'abc-123' })
    expect(studioEntry({ view: 'https://other.test', project: '../admin' })).toEqual({ view: 'canvas' })
    expect(parseCanvasSelection({ image: [1], text: [], video: [] })).toEqual({ image: [1], text: [], video: [], audio: [] })
    expect(parseCanvasSelection({ image: [], text: [], video: [], audio: ['secret'] })).toBeNull()
  })
  it('requires an owned, active key with available quota', () => {
    expect(isCanvasKeyAvailable(key, 1)).toBe(true)
    for (const candidate of [
      { ...key, user_id: 2 }, { ...key, status: 'inactive' }, { ...key, quota_used: 10 },
      { ...key, expires_at: '2020-01-01' }, { ...key, expires_at: 'invalid' }, { ...key, key: '' },
    ]) expect(isCanvasKeyAvailable(candidate as ApiKey, 1)).toBe(false)
  })

  it('allows users to assign any of their valid keys to image, text and video', () => {
    const gemini = { ...key, group: { ...key.group, platform: 'gemini' } } as ApiKey
    expect(isCanvasKeyAvailable(gemini, 1, 'image')).toBe(true)
    for (const platform of ['composite', 'openai', 'grok', 'anthropic']) {
      const candidate = { ...key, group: { platform, allow_image_generation: false } } as ApiKey
      for (const role of ['image', 'text', 'video'] as const) expect(isCanvasKeyAvailable(candidate, 1, role)).toBe(true)
    }
    expect(isCanvasKeyAvailable({ ...key, group: undefined } as ApiKey, 1, 'video')).toBe(true)
  })

  it('only embeds a same-origin canvas path without credentials or URL parameters', () => {
    expect(canvasURL('https://site.test', '/canvas/releases/one/')).toBe('https://site.test/canvas/releases/one/')
    for (const path of ['https://other.test/canvas/', '//other.test/canvas/', '/canvas/../admin', '/canvas/?apiKey=fixture', '/canvas/#key', 'https://name:pass@site.test/canvas/']) {
      expect(() => canvasURL('https://site.test', path)).toThrow()
    }
  })

  it('rejects wrong senders, origins, protocol versions and stale sessions', () => {
    const source = window
    const data = { protocol: CANVAS_PROTOCOL, version: CANVAS_PROTOCOL_VERSION, type: 'ACK', sessionId: 'current' }
    const event = (changes: MessageEventInit = {}) => new MessageEvent('message', { source, origin: window.location.origin, data, ...changes })
    expect(isCanvasMessage(event(), source, window.location.origin, 'ACK', 'current')).toBe(true)
    expect(isCanvasMessage(event({ origin: 'https://other.test' }), source, window.location.origin, 'ACK', 'current')).toBe(false)
    expect(isCanvasMessage(event({ source: null }), source, window.location.origin, 'ACK', 'current')).toBe(false)
    expect(isCanvasMessage(event({ data: { ...data, version: 1 } }), source, window.location.origin, 'ACK', 'current')).toBe(false)
    expect(isCanvasMessage(event(), source, window.location.origin, 'ACK', 'old')).toBe(false)
    expect(isCanvasMessage(event({ data: null }), source, window.location.origin, 'ACK', 'current')).toBe(false)
  })
})
