import type { TeamRole } from '@/api/teams'

export type TeamTab = 'members' | 'keys' | 'usage' | 'wallet' | 'invitations' | 'settings'

export type TeamDialogKind =
  | 'create'
  | 'invite'
  | 'member'
  | 'key'
  | 'editKey'
  | 'deposit'
  | 'withdraw'
  | 'transfer'
  | 'dissolve'

export type TeamConfirmKind = 'leave' | 'remove' | 'reset' | 'revoke' | 'deleteKey' | 'rotateKey'

export const roleBadgeClass: Record<TeamRole, string> = {
  owner: 'badge-purple',
  admin: 'badge-primary',
  member: 'badge-gray',
}

const statusTone: Record<string, string> = {
  active: 'badge-success',
  accepted: 'badge-success',
  pending: 'badge-primary',
  suspended: 'badge-warning',
  disabled: 'badge-gray',
  declined: 'badge-gray',
  revoked: 'badge-gray',
  expired: 'badge-warning',
  exhausted: 'badge-gray',
  quota_exhausted: 'badge-danger',
}

export function statusBadgeClass(status: string): string {
  return statusTone[status] || 'badge-gray'
}

const avatarGradients = [
  'from-primary-500 to-teal-400',
  'from-violet-500 to-fuchsia-400',
  'from-amber-500 to-orange-400',
  'from-sky-500 to-indigo-400',
  'from-rose-500 to-pink-400',
  'from-emerald-500 to-lime-400',
]

export function avatarGradient(seed: number | string): string {
  const text = String(seed)
  let hash = 0
  for (let i = 0; i < text.length; i++) hash = (hash * 31 + text.charCodeAt(i)) >>> 0
  return avatarGradients[hash % avatarGradients.length]
}

export function initial(name?: string | null): string {
  const value = (name || '').trim()
  return value ? Array.from(value)[0].toUpperCase() : '?'
}

/** Percentage of a limit in [0, 100]; 0 when the limit is unlimited. */
export function usagePercent(used?: number, limit?: number): number {
  if (!limit || limit <= 0) return 0
  return Math.min(100, Math.max(0, ((used || 0) / limit) * 100))
}

export function progressTone(percent: number): string {
  if (percent >= 90) return 'from-red-500 to-red-400'
  if (percent >= 70) return 'from-amber-500 to-amber-400'
  return 'from-primary-500 to-primary-400'
}
