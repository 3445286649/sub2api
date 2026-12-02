import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { authContinuationQuery, clearPendingTeamInvite, pendingTeamInvite, rememberTeamInvite, resolvePostAuthRedirect, safeAuthRedirect } from '../teamInviteResume'

const invite = '/teams/invite/tinv_' + 'a'.repeat(48)
beforeEach(() => { localStorage.clear(); vi.useFakeTimers(); vi.setSystemTime(new Date('2026-12-02T00:00:00Z')) })
afterEach(() => vi.useRealTimers())

describe('team invitation authentication continuation', () => {
 it('survives login/register/verification transitions without automatically joining', () => {
  rememberTeamInvite(invite)
  expect(authContinuationQuery(undefined)).toEqual({ redirect: invite })
  expect(authContinuationQuery(invite)).toEqual({ redirect: invite })
  expect(resolvePostAuthRedirect('/dashboard')).toBe(invite)
  expect(resolvePostAuthRedirect(undefined)).toBe(invite)
  expect(pendingTeamInvite()).toBe(invite)
 })
 it('preserves an explicit OAuth binding or MCP destination', () => {
  rememberTeamInvite(invite)
  expect(resolvePostAuthRedirect('/settings/mcp?authorize=1')).toBe('/settings/mcp?authorize=1')
  expect(resolvePostAuthRedirect('/auth/bind')).toBe('/auth/bind')
 })
 it('expires after 24 hours even when preview is refreshed', () => {
  rememberTeamInvite(invite)
  vi.advanceTimersByTime(23 * 3600000)
  rememberTeamInvite(invite)
  vi.advanceTimersByTime(3600001)
  expect(pendingTeamInvite()).toBeNull()
  expect(resolvePostAuthRedirect(undefined)).toBe('/dashboard')
 })
 it('honors the earlier server invitation expiry and explicit dismissal', () => {
  rememberTeamInvite(invite, '2026-12-02T01:00:00Z')
  vi.advanceTimersByTime(3600001)
  expect(pendingTeamInvite()).toBeNull()
  rememberTeamInvite(invite)
  clearPendingTeamInvite()
  expect(resolvePostAuthRedirect(undefined)).toBe('/dashboard')
 })
 it('rejects unsafe redirects and malformed invitation paths', () => {
  for (const path of ['https://evil.example', '//evil.example', '/\\evil.example', '/login', '/register', '/email-verify', '/bad\npath']) expect(safeAuthRedirect(path)).toBeNull()
  rememberTeamInvite('/teams/invite/not-a-token')
  expect(pendingTeamInvite()).toBeNull()
 })
 it('recovers from corrupt browser storage', () => {
  localStorage.setItem('subapi.pending-team-invite', '{broken')
  rememberTeamInvite(invite)
  expect(pendingTeamInvite()).toBe(invite)
 })
 it('retains a URL-based fallback when browser storage is unavailable', () => {
  const write = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('disabled') })
  expect(() => rememberTeamInvite(invite)).not.toThrow()
  expect(resolvePostAuthRedirect(invite)).toBe(invite)
  write.mockRestore()
 })
})
