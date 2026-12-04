import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import AppSidebar from '../AppSidebar.vue'

const api = vi.hoisted(() => ({ enabled: vi.fn() }))
vi.mock('@/api/teams', () => ({ teamsAPI: api }))
vi.mock('@/api/admin/system', () => ({ checkUpdates: vi.fn() }))
vi.mock('@/api/auth', () => ({ getPublicSettings: vi.fn() }))
vi.mock('@/api', () => ({ supportAPI: { list: vi.fn() } }))
vi.mock('@/api/admin', () => ({ adminAPI: { support: { list: vi.fn() } } }))
vi.mock('@/api/admin/invoice', () => ({ adminInvoiceAPI: { getStats: vi.fn() }, INVOICE_PENDING_EVENT: 'invoice-pending' }))
vi.mock('@/stores', async () => {
  const { useAppStore } = await import('@/stores/app')
  return {
    useAppStore,
    useTicketNotificationStore: () => ({ unreadFor: () => 0, fetchAll: vi.fn(), setSession: vi.fn() }),
    useAuthStore: () => ({ isAdmin: false, isSimpleMode: false, isAuthenticated: true }),
    useAdminSettingsStore: () => ({ fetch: vi.fn(), customMenuItems: [] }),
    useOnboardingStore: () => ({})
  }
})
vi.mock('@/composables/useBatchImageAccess', async () => {
  const { ref } = await import('vue')
  return { useBatchImageAccess: () => ({ canUseBatchImage: ref(false), refreshBatchImageAccess: vi.fn() }) }
})
vi.mock('@/composables/useTheme', async () => {
  const { ref } = await import('vue')
  return { useTheme: () => ({ isDark: ref(false), toggleTheme: vi.fn() }) }
})
vi.mock('vue-i18n', async (importOriginal) => ({ ...await importOriginal<typeof import('vue-i18n')>(), useI18n: () => ({ t: (key: string) => key }) }))

describe('sidebar team navigation stability', () => {
  let wrappers: ReturnType<typeof mount>[]
  beforeEach(() => { setActivePinia(createPinia()); api.enabled.mockReset(); wrappers = [] })
  afterEach(() => wrappers.forEach(wrapper => wrapper.unmount()))

  it('shares an in-flight refresh and keeps an unconfirmed feature hidden', async () => {
    const { useAppStore } = await import('@/stores/app')
    const store = useAppStore()
    let reject!: (error: Error) => void
    api.enabled.mockReturnValueOnce(new Promise((_, fail) => { reject = fail }))
    const first = store.refreshTeamsFeature()
    const second = store.refreshTeamsFeature()
    expect(api.enabled).toHaveBeenCalledTimes(1)
    expect(store.teamsEnabled).toBe(false)
    reject(new Error('network unavailable'))
    await Promise.all([first, second])
    expect(store.teamsEnabled).toBe(false)
    api.enabled.mockResolvedValueOnce(true)
    await store.refreshTeamsFeature()
    expect(store.teamsEnabled).toBe(true)
  })

  it('keeps the team entry through page remount, a pending refresh, and a failed refresh', async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/keys', component: { template: '<div />' } },
      { path: '/usage', component: { template: '<div />' } },
      { path: '/:pathMatch(.*)*', component: { template: '<div />' } }
    ] })
    await router.push('/keys')
    const render = () => {
      const wrapper = mount(AppSidebar, { global: { plugins: [router], stubs: { VersionBadge: true } } })
      wrappers.push(wrapper)
      return wrapper
    }
    api.enabled.mockResolvedValueOnce(true)
    const first = render()
    await flushPromises()
    expect(first.find('a[href="/teams"]').exists()).toBe(true)
    first.unmount()
    wrappers = []
    let reject!: (error: Error) => void
    api.enabled.mockReturnValueOnce(new Promise((_, fail) => { reject = fail }))
    await router.push('/usage')
    const second = render()
    expect(second.find('a[href="/teams"]').exists()).toBe(true)
    await flushPromises()
    reject(new Error('temporary network failure'))
    await flushPromises()
    expect(second.find('a[href="/teams"]').exists()).toBe(true)
    api.enabled.mockResolvedValueOnce(false)
    await router.push('/keys')
    await flushPromises()
    expect(second.find('a[href="/teams"]').exists()).toBe(false)
  })
})
