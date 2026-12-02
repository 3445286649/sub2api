const STORAGE_KEY = 'subapi.pending-team-invite'
const MAX_AGE_MS = 24 * 60 * 60 * 1000
const INVITE_PATH = /^\/teams\/invite\/tinv_[a-f0-9]{48}$/i

// Only site-local destinations are allowed across authentication boundaries.
export function safeAuthRedirect(value: unknown): string | null {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//') || /[\\\s]/.test(value) || Array.from(value).some(char => char.charCodeAt(0) < 32 || char.charCodeAt(0) === 127)) return null
  const path = value.split(/[?#]/)[0]
  if (['/login', '/register', '/email-verify'].includes(path)) return null
  return value
}

export function clearPendingTeamInvite(): void {
  try { localStorage.removeItem(STORAGE_KEY) } catch { /* Storage may be disabled. */ }
}

export function rememberTeamInvite(path: string, expiresAt?: string): void {
  if (!INVITE_PATH.test(path)) return
  const now = Date.now()
  const expires = expiresAt ? Date.parse(expiresAt) : now + MAX_AGE_MS
  if (!Number.isFinite(expires) || expires <= now) return
  try {
    // Reopening the same invite must not keep extending its local lifetime.
    let previous: { path?: string; expiresAt?: number } | null = null
    try { previous = JSON.parse(localStorage.getItem(STORAGE_KEY) || 'null') } catch { /* Replace corrupt storage. */ }
    const deadline = previous?.path === path && typeof previous.expiresAt === 'number' && Number.isFinite(previous.expiresAt) && previous.expiresAt > now
      ? previous.expiresAt : now + MAX_AGE_MS
    localStorage.setItem(STORAGE_KEY, JSON.stringify({ path, expiresAt: Math.min(deadline, expires, now + MAX_AGE_MS) }))
  } catch { /* URL redirect remains available when storage is disabled. */ }
}

export function pendingTeamInvite(): string | null {
  try {
    const value = JSON.parse(localStorage.getItem(STORAGE_KEY) || 'null')
    if (value && INVITE_PATH.test(value.path) && Number.isFinite(value.expiresAt) && value.expiresAt > Date.now() && value.expiresAt <= Date.now() + MAX_AGE_MS) return value.path
  } catch { /* Ignore corrupt or unavailable storage. */ }
  clearPendingTeamInvite()
  return null
}

export function resolvePostAuthRedirect(explicit: unknown, fallback = '/dashboard'): string {
  const target = safeAuthRedirect(explicit)
  // Explicit authorization/binding destinations take precedence over an invite.
  if (target && target !== '/dashboard' && target !== '/admin/dashboard') return target
  return pendingTeamInvite() || target || fallback
}

export function authContinuationQuery(explicit: unknown): { redirect?: string } {
  const redirect = safeAuthRedirect(explicit) || pendingTeamInvite()
  return redirect ? { redirect } : {}
}
