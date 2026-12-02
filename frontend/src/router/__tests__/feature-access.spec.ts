import { rememberTeamInvite } from '@/utils/teamInviteResume'
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'

type NavigationGuard = (
  to: Record<string, any>,
  from: Record<string, any>,
  next: ReturnType<typeof vi.fn>
) => Promise<void>

const routerHarness = vi.hoisted(() => ({
  guard: null as NavigationGuard | null,
}))

const authStore = vi.hoisted(() => ({
  checkAuth: vi.fn(),
  isAuthenticated: true,
  isAdmin: false,
  isSimpleMode: false,
  hasPendingAuthSession: false,
}))

const appStore = vi.hoisted(() => ({
  siteName: 'Sub2API',
  backendModeEnabled: false,
  publicSettingsLoaded: false,
  cachedPublicSettings: null as null | {
    payment_enabled?: boolean
    risk_control_enabled?: boolean
    subscription_enabled?: boolean
    infinite_canvas_enabled?: boolean
    custom_menu_items?: []
  },
  fetchPublicSettings: vi.fn(),
}))

vi.mock('vue-router', () => ({
  createWebHistory: vi.fn(() => ({})),
  createRouter: vi.fn(() => ({
    beforeEach: vi.fn((guard: NavigationGuard) => {
      routerHarness.guard = guard
    }),
    afterEach: vi.fn(),
    onError: vi.fn(),
  })),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authStore,
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => appStore,
}))

vi.mock('@/stores/adminSettings', () => ({
  useAdminSettingsStore: () => ({ customMenuItems: [] }),
}))

vi.mock('@/stores/adminCompliance', () => ({
  useAdminComplianceStore: () => ({
    initialized: true,
    fetchStatus: vi.fn(),
    requireAcknowledgement: vi.fn(),
  }),
}))

vi.mock('@/composables/useNavigationLoading', () => ({
  useNavigationLoadingState: () => ({
    startNavigation: vi.fn(),
    endNavigation: vi.fn(),
    isLoading: { value: false },
  }),
}))

vi.mock('@/composables/useRoutePrefetch', () => ({
  useRoutePrefetch: () => ({
    triggerPrefetch: vi.fn(),
    cancelPendingPrefetch: vi.fn(),
    resetPrefetchState: vi.fn(),
  }),
}))

function createDeferred<T>() {
  let resolve!: (value: T | PromiseLike<T>) => void
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise
  })
  return { promise, resolve }
}

function runGuard(meta: Record<string, unknown>, path: string) {
  if (!routerHarness.guard) {
    throw new Error('router guard was not registered')
  }

  const next = vi.fn()
  const navigation = routerHarness.guard(
    {
      path,
      fullPath: path,
      name: 'FeatureRoute',
      params: {},
      meta: { requiresAuth: true, ...meta },
    },
    {},
    next
  )
  return { navigation, next }
}

describe('feature route guard', () => {
  it.each([false, undefined])('blocks direct canvas access when its opt-in switch is %s', async (enabled) => {
    appStore.cachedPublicSettings = { infinite_canvas_enabled: enabled }
    appStore.publicSettingsLoaded = true
    const { navigation, next } = runGuard({ requiresInfiniteCanvas: true }, '/infinite-canvas/')
    await navigation
    expect(appStore.fetchPublicSettings).toHaveBeenCalledWith(true)
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  it('allows canvas access only after fresh settings confirm it is enabled', async () => {
    appStore.fetchPublicSettings.mockImplementation(async () => {
      appStore.cachedPublicSettings = { infinite_canvas_enabled: true }
      appStore.publicSettingsLoaded = true
    })
    const { navigation, next } = runGuard({ requiresInfiniteCanvas: true }, '/infinite-canvas')
    await navigation
    expect(next).toHaveBeenCalledWith()
  })

  it('blocks a stale enabled canvas when settings cannot be refreshed', async () => {
    appStore.cachedPublicSettings = { infinite_canvas_enabled: true }
    appStore.fetchPublicSettings.mockRejectedValue(new Error('offline'))
    const { navigation, next } = runGuard({ requiresInfiniteCanvas: true }, '/infinite-canvas')
    await navigation
    expect(next).toHaveBeenCalledWith('/dashboard')
  })

  beforeAll(async () => {
    await import('@/router')
  })

  beforeEach(() => {
    localStorage.clear()
    appStore.backendModeEnabled = false
    authStore.isAuthenticated = true
    authStore.isAdmin = false
    authStore.isSimpleMode = false
    appStore.publicSettingsLoaded = false
    appStore.cachedPublicSettings = null
    appStore.fetchPublicSettings.mockReset()
  })

  it('waits for the first public-settings request before deciding payment access', async () => {
    const deferred = createDeferred<{ payment_enabled: boolean }>()
    appStore.fetchPublicSettings.mockImplementation(async () => {
      const settings = await deferred.promise
      appStore.cachedPublicSettings = settings
      appStore.publicSettingsLoaded = true
      return settings
    })

    const { navigation, next } = runGuard({ requiresPayment: true }, '/purchase')

    await vi.waitFor(() => expect(appStore.fetchPublicSettings).toHaveBeenCalledTimes(1))
    expect(next).not.toHaveBeenCalled()

    deferred.resolve({ payment_enabled: true })
    await navigation
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it.each([
    ['payment', { requiresPayment: true }, '/purchase'],
    ['risk control', { requiresRiskControl: true }, '/admin/risk-control'],
    ['subscription', { requiresSubscription: true }, '/subscriptions'],
  ])('does not treat a failed %s settings load as explicitly disabled', async (_name, meta, path) => {
    authStore.isAdmin = meta.requiresRiskControl === true
    appStore.fetchPublicSettings.mockResolvedValue(null)

    const { navigation, next } = runGuard(meta, path)
    await navigation

    expect(appStore.publicSettingsLoaded).toBe(false)
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it.each([
    ['payment', { requiresPayment: true }, { payment_enabled: false }, '/dashboard'],
    [
      'risk control',
      { requiresRiskControl: true },
      { risk_control_enabled: false },
      '/admin/settings',
    ],
    ['subscription', { requiresSubscription: true }, { subscription_enabled: false }, '/dashboard'],
  ])('redirects when loaded settings explicitly disable %s', async (_name, meta, settings, target) => {
    authStore.isAdmin = meta.requiresRiskControl === true
    appStore.cachedPublicSettings = settings
    appStore.publicSettingsLoaded = true

    const { navigation, next } = runGuard(meta, '/feature')
    await navigation

    expect(appStore.fetchPublicSettings).not.toHaveBeenCalled()
    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith(target)
  })
})

describe('subscription route guard (opt-out flag)', () => {
  beforeEach(() => {
    authStore.isAdmin = false
    authStore.isSimpleMode = false
    appStore.publicSettingsLoaded = true
    appStore.fetchPublicSettings.mockReset()
  })

  it.each([
    ['missing key', {}],
    ['explicit true', { subscription_enabled: true }],
  ])('lets /subscriptions through when the flag is %s', async (_name, settings) => {
    appStore.cachedPublicSettings = settings

    const { navigation, next } = runGuard({ requiresSubscription: true }, '/subscriptions')
    await navigation

    expect(next).toHaveBeenCalledOnce()
    expect(next).toHaveBeenCalledWith()
  })

  it('sends admins to the admin dashboard when subscriptions are disabled', async () => {
    authStore.isAdmin = true
    appStore.cachedPublicSettings = { subscription_enabled: false }

    const { navigation, next } = runGuard({ requiresSubscription: true }, '/subscriptions')
    await navigation

    expect(next).toHaveBeenCalledWith('/admin/dashboard')
  })
})

describe('team invitation authentication guard', () => {
  beforeAll(async () => { await import('@/router') })
  beforeEach(() => {
    localStorage.clear()
    authStore.isAuthenticated = true
    authStore.isAdmin = false
    authStore.isSimpleMode = false
    appStore.backendModeEnabled = false
    appStore.publicSettingsLoaded = true
    appStore.cachedPublicSettings = {}
    appStore.fetchPublicSettings.mockReset()
  })
  it('resumes a stored invitation after a default login, register, verification, or OAuth landing', async () => {
    const invite = '/teams/invite/tinv_' + 'a'.repeat(48)
    rememberTeamInvite(invite)
    for (const path of ['/login', '/register', '/email-verify', '/auth/oidc/callback']) {
      const next = vi.fn()
      await routerHarness.guard!({ path: '/dashboard', params: {}, query: {}, meta: { requiresAuth: true } }, { path, name: 'Auth' }, next)
      expect(next).toHaveBeenCalledWith(invite)
    }
  })
  it('preserves authenticated login redirects and rejects external destinations', async () => {
    for (const [redirect, expected] of [['/settings/mcp?authorize=1', '/settings/mcp?authorize=1'], ['https://evil.example', '/dashboard']]) {
      const next = vi.fn()
      await routerHarness.guard!({ path: '/login', params: {}, query: { redirect }, meta: { requiresAuth: false } }, { path: '/home' }, next)
      expect(next).toHaveBeenCalledWith(expected)
    }
  })
  it('does not turn a normal dashboard visit or payment callback into an invitation redirect', async () => {
    rememberTeamInvite('/teams/invite/tinv_' + 'a'.repeat(48))
    appStore.publicSettingsLoaded = true
    for (const path of ['/usage', '/auth/wechat/payment/callback']) {
      const next = vi.fn()
      await routerHarness.guard!({ path: '/dashboard', params: {}, query: {}, meta: { requiresAuth: true } }, { path, name: 'Existing' }, next)
      expect(next).toHaveBeenCalledWith()
    }
  })
  it('does not bypass backend-only mode with a stored invitation', async () => {
    rememberTeamInvite('/teams/invite/tinv_' + 'a'.repeat(48))
    appStore.backendModeEnabled = true
    const next = vi.fn()
    await routerHarness.guard!({ path: '/dashboard', params: {}, query: {}, meta: { requiresAuth: true } }, { path: '/login', name: 'Login' }, next)
    expect(next).toHaveBeenCalledWith('/login')
  })

})
