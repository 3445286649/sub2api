import type { ApiKey } from '@/types'

export const CANVAS_PROTOCOL = 'sub2api.canvas'
export const CANVAS_PROTOCOL_VERSION = 2
export const STUDIO_PROTOCOL_VERSION = 3
// Open workspaces recheck the switch as well as on focus and before initialization.
export const CANVAS_SETTINGS_REFRESH_MS = 30_000
export const CANVAS_CONNECT_TIMEOUT_MS = 20_000

export const CANVAS_CAPABILITIES = ['image', 'text', 'video'] as const
export const STUDIO_CAPABILITIES = [...CANVAS_CAPABILITIES, 'audio'] as const
export type CanvasCapability = typeof STUDIO_CAPABILITIES[number]
export type CanvasSelection = Record<CanvasCapability, number[]>
export const emptyCanvasSelection = (): CanvasSelection => ({ image: [], text: [], video: [], audio: [] })

export function isCanvasKeyValid(key: ApiKey, userId: number): boolean {
  const expires = key.expires_at ? Date.parse(key.expires_at) : null
  return key.user_id === userId && key.status === 'active'
    && Boolean(key.key)
    && (expires === null || (Number.isFinite(expires) && expires > Date.now()))
}

export function isCanvasKeyAvailable(key: ApiKey, userId: number, _capability: CanvasCapability = 'image'): boolean {
  return isCanvasKeyValid(key, userId) && !(key.quota > 0 && key.quota_used >= key.quota)
}

export function isCanvasRoleSupported(key: ApiKey, role: CanvasCapability): boolean {
  if (key.group?.platform !== 'vedio') return true
  return role !== 'text' && (role !== 'image' || key.group.allow_image_generation === true)
}

// The first connection in each capability is its default. Never persist secrets.
export function parseCanvasSelection(value: unknown): CanvasSelection | null {
  if (!value || typeof value !== 'object') return null
  const selection = value as CanvasSelection
  if (!CANVAS_CAPABILITIES.every(role => Array.isArray(selection[role]) && selection[role].every(id => Number.isSafeInteger(id) && id > 0))) return null
  if (selection.audio !== undefined && (!Array.isArray(selection.audio) || !selection.audio.every(id => Number.isSafeInteger(id) && id > 0))) return null
  return Object.fromEntries(STUDIO_CAPABILITIES.map(role => [role, [...new Set(selection[role] || [])]])) as CanvasSelection
}

export function studioEntry(query: Record<string, unknown>): { view: 'canvas' | 'video'; projectId?: string } {
  const project = typeof query.project === 'string' && /^[a-zA-Z0-9_-]{1,128}$/.test(query.project) ? query.project : undefined
  return { view: query.view === 'video' ? 'video' : 'canvas', ...(project ? { projectId: project } : {}) }
}

export function canvasURL(origin: string, configuredPath = import.meta.env.VITE_INFINITE_CANVAS_PATH || '/canvas/'): string {
  const url = new URL(configuredPath, origin)
  if (url.origin !== origin || !url.pathname.startsWith('/canvas/') || url.search || url.hash || url.username || url.password) {
    throw new Error('Invalid canvas path')
  }
  return url.href
}

export function isCanvasMessage(
  event: MessageEvent,
  source: Window | null | undefined,
  origin: string,
  type: 'READY' | 'ACK' | 'ERROR',
  sessionId?: string,
  version = CANVAS_PROTOCOL_VERSION,
): boolean {
  const data: unknown = event.data
  if (!source || event.source !== source || event.origin !== origin || !data || typeof data !== 'object') return false
  const msg = data as Record<string, unknown>
  return msg.protocol === CANVAS_PROTOCOL && msg.version === version && msg.type === type
    && (sessionId === undefined || msg.sessionId === sessionId)
}

export function canvasMessage(type: 'INIT' | 'UPDATE' | 'DISPOSE', sessionId: string, version = CANVAS_PROTOCOL_VERSION) {
  return { protocol: CANVAS_PROTOCOL, version, type, sessionId }
}
