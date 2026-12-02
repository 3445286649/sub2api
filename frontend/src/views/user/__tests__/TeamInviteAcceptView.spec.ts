import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { reactive } from 'vue'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import en from '@/i18n/locales/en'
import TeamInviteAcceptView from '../TeamInviteAcceptView.vue'
import { pendingTeamInvite } from '@/utils/teamInviteResume'

const api = vi.hoisted(() => ({ preview: vi.fn(), accept: vi.fn() }))
const navigation = vi.hoisted(() => ({ push: vi.fn(), replace: vi.fn() }))
const route = { params: { token: 'tinv_' + 'a'.repeat(48) }, path: '/teams/invite/tinv_' + 'a'.repeat(48), fullPath: '/teams/invite/tinv_' + 'a'.repeat(48) }
const auth = reactive({ isAuthenticated: false, user: null as { id: number } | null, logout: vi.fn() })
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => navigation }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/api/teams', () => ({ teamsAPI: api }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<main><slot /></main>' } }))
enableAutoUnmount(afterEach)
const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh, en } })
const mountView = () => mount(TeamInviteAcceptView, { global: { plugins: [i18n], stubs: { RouterLink: { props: ['to'], template: '<a><slot /></a>' } } } })
beforeEach(() => {
 vi.clearAllMocks(); localStorage.clear(); auth.isAuthenticated = false; auth.user = null
 api.preview.mockResolvedValue({ team_id: 7, team_name: '邀请测试团队', valid: true })
 api.accept.mockResolvedValue({ team_id: 7 })
})
describe('invitation confirmation', () => {
 it('remembers an anonymous invitation and rechecks after signing in without autoaccept', async () => {
  const w = mountView(); await flushPromises()
  expect(w.text()).toContain('登录后接受邀请'); expect(pendingTeamInvite()).toBe(route.path)
  auth.isAuthenticated = true; auth.user = { id: 42 }; await flushPromises()
  expect(api.preview).toHaveBeenCalledTimes(2); expect(api.accept).not.toHaveBeenCalled()
  await w.findAll('button').find(button => button.text() === '接受邀请')!.trigger('click'); await flushPromises()
  expect(api.accept).toHaveBeenCalledWith(route.params.token); expect(pendingTeamInvite()).toBeNull()
  expect(navigation.replace).toHaveBeenCalledWith('/teams/7')
 })
 it('retains an invitation after a network failure', async () => {
  api.preview.mockRejectedValue({ message: 'offline' }); mountView(); await flushPromises()
  expect(pendingTeamInvite()).toBe(route.path)
 })
 it('keeps wrong-email invitations but clears revoked invitations', async () => {
  auth.isAuthenticated = true; auth.user = { id: 42 }
  api.preview.mockResolvedValue({ team_name: 'Team', valid: false, invalid_reason: 'TEAM_INVITATION_WRONG_TARGET' })
  const w = mountView(); await flushPromises()
  expect(w.text()).toContain('切换账号'); expect(w.text()).toContain('请使用受邀邮箱登录'); expect(pendingTeamInvite()).toBe(route.path)
  api.preview.mockResolvedValue({ team_name: 'Team', valid: false, invalid_reason: 'INVITATION_REVOKED' })
  auth.user = { id: 43 }; await flushPromises(); expect(pendingTeamInvite()).toBeNull()
 })
 it('lets the user explicitly dismiss a pending invite', async () => {
  const w = mountView(); await flushPromises()
  await w.findAll('button').find(button => button.text() === '暂不加入')!.trigger('click')
  expect(pendingTeamInvite()).toBeNull(); expect(navigation.replace).toHaveBeenCalledWith('/home')
 })
})
