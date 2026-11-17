import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import PaymentView from '../PaymentView.vue'
import { PAYMENT_RECOVERY_STORAGE_KEY } from '@/components/payment/paymentFlow'
import { formatPaymentAmount } from '@/components/payment/currency'
import AmountInput from '@/components/payment/AmountInput.vue'
import SubscriptionPlanCard from '@/components/payment/SubscriptionPlanCard.vue'
import PaymentSummaryCard from '@/components/payment/PaymentSummaryCard.vue'
import en from '@/i18n/locales/en'
import zh from '@/i18n/locales/zh'
import type { CheckoutInfoResponse, MethodLimit, SubscriptionPlan } from '@/types/payment'

const routeState = vi.hoisted(() => ({
  path: '/purchase',
  query: {} as Record<string, unknown>,
}))

const routerReplace = vi.hoisted(() => vi.fn())
const routerPush = vi.hoisted(() => vi.fn())
const routerResolve = vi.hoisted(() => vi.fn(() => ({ href: '/payment/stripe?mock=1' })))
const createOrder = vi.hoisted(() => vi.fn())
const deviceState = vi.hoisted(() => ({ mobile: true }))
const refreshUser = vi.hoisted(() => vi.fn())
const fetchActiveSubscriptions = vi.hoisted(() => vi.fn().mockResolvedValue(undefined))
const showError = vi.hoisted(() => vi.fn())
const showInfo = vi.hoisted(() => vi.fn())
const showWarning = vi.hoisted(() => vi.fn())
const showSuccess = vi.hoisted(() => vi.fn())
const loadPoints = vi.hoisted(() => vi.fn().mockResolvedValue(undefined))
const getCheckoutInfo = vi.hoisted(() => vi.fn())
const bridgeInvoke = vi.hoisted(() => vi.fn())
const translate = vi.hoisted(() => vi.fn((key: string) => key))
// Public settings live in a reactive holder so tests can flip feature flags after mount
// and exercise the watchers that react to them.
const appStoreState = vi.hoisted(() => ({
  pointsEnabled: true,
  setPublicSettings: (_value: Record<string, unknown> | undefined) => {},
}))

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => routeState,
    useRouter: () => ({
      replace: routerReplace,
      push: routerPush,
      resolve: routerResolve,
    }),
  }
})

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: translate,
    }),
  }
})

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    user: {
      id: 99,
      username: 'demo-user',
      balance: 0,
    },
    refreshUser,
  }),
}))

vi.mock('@/stores/payment', () => ({
  usePaymentStore: () => ({
    createOrder,
  }),
}))

vi.mock('@/stores/subscriptions', () => ({
  useSubscriptionStore: () => ({
    activeSubscriptions: [],
    fetchActiveSubscriptions,
  }),
}))

vi.mock('@/stores', async () => {
  const { reactive } = await import('vue')
  const state = reactive({ cachedPublicSettings: undefined as Record<string, unknown> | undefined })
  appStoreState.setPublicSettings = (value) => {
    state.cachedPublicSettings = value
  }
  return {
  usePointsStore: () => ({
    summary: {
      account: { available_points: 0, frozen_points: 0, debt_points: 0, lifetime_earned: 0, lifetime_spent: 0 },
      config: { enabled: appStoreState.pointsEnabled, invite_threshold_amount: 50, invite_reward_points: 1, qualification_window_days: 30, freeze_hours: 168 },
    },
    products: [],
    loading: false,
    redeemingProductId: null,
    load: loadPoints,
    redeem: vi.fn(),
  }),
    useAppStore: () => ({
      showError,
      showInfo,
      showWarning,
      showSuccess,
      get cachedPublicSettings() {
        return state.cachedPublicSettings
      },
    }),
  }
})

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    getCheckoutInfo,
  },
}))

vi.mock('@/utils/device', () => ({
  isMobileDevice: () => deviceState.mobile,
}))

function checkoutInfoFixture(overrides: Partial<CheckoutInfoResponse> = {}) {
  const wxpayMethod: MethodLimit = {
    daily_limit: 0,
    daily_used: 0,
    daily_remaining: 0,
    single_min: 0,
    single_max: 0,
    fee_rate: 0,
    available: true,
  }
  const data: CheckoutInfoResponse = {
    methods: {
      wxpay: wxpayMethod,
    },
    global_min: 0,
    global_max: 0,
    plans: [],
    balance_disabled: false,
    balance_recharge_multiplier: 1,
    balance_recharge_bonus_display_enabled: false,
    recharge_fee_rate: 0,
    help_text: '',
    help_image_url: '',
    stripe_publishable_key: '',
  }

  return {
    data: { ...data, ...overrides },
  }
}

function checkoutInfoWithPlansFixture(options: {
  checkout?: Partial<CheckoutInfoResponse>
  method?: Partial<MethodLimit>
  plan?: Partial<SubscriptionPlan>
} = {}) {
  const base = checkoutInfoFixture(options.checkout).data
  const plan: SubscriptionPlan = {
    id: 7,
    group_id: 3,
    name: 'Starter',
    description: '',
    price: 128,
    original_price: 0,
    validity_days: 30,
    validity_unit: 'day',
    rate_multiplier: 1,
    daily_limit_usd: null,
    weekly_limit_usd: null,
    monthly_limit_usd: null,
    features: [],
    group_platform: 'openai',
    sort_order: 1,
    for_sale: true,
    group_name: 'OpenAI',
    ...options.plan,
  }

  return {
    data: {
      ...base,
      methods: {
        ...base.methods,
        wxpay: {
          ...base.methods.wxpay,
          ...options.method,
        },
      },
      plans: [plan],
    },
  }
}

function jsapiOrderFixture(resumeToken: string) {
  return {
    order_id: 123,
    amount: 88,
    pay_amount: 88,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    out_trade_no: 'sub2_jsapi_123',
    result_type: 'jsapi_ready' as const,
    resume_token: resumeToken,
    jsapi: {
      appId: 'wx123',
      timeStamp: '1712345678',
      nonceStr: 'nonce',
      package: 'prepay_id=wx123',
      signType: 'RSA',
      paySign: 'signed',
    },
  }
}

function oauthOrderFixture() {
  return {
    order_id: 456,
    amount: 128,
    pay_amount: 128,
    fee_rate: 0,
    expires_at: '2099-01-01T00:10:00.000Z',
    payment_type: 'wxpay',
    result_type: 'oauth_required' as const,
    oauth: {
      authorize_url: '/api/v1/auth/oauth/wechat/payment/start?payment_type=wxpay&redirect=%2Fpurchase%3Ffrom%3Dwechat',
      appid: 'wx123',
      scope: 'snsapi_base',
      redirect_url: '/auth/wechat/payment/callback',
    },
  }
}

async function mountSubscriptionConfirm(options: Parameters<typeof checkoutInfoWithPlansFixture>[0] = {}) {
  vi.useRealTimers()
  routeState.path = '/purchase'
  routeState.query = {
    tab: 'subscription',
    group: '3',
  }
  routerReplace.mockReset().mockResolvedValue(undefined)
  routerPush.mockReset().mockResolvedValue(undefined)
  routerResolve.mockClear()
  createOrder.mockReset()
  refreshUser.mockReset()
  fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
  showError.mockReset()
  showInfo.mockReset()
  showWarning.mockReset()
  getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoWithPlansFixture(options))
  bridgeInvoke.mockReset()
  window.localStorage.clear()
  ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

  const wrapper = shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: {
          template: '<div><slot /></div>',
        },
        Teleport: true,
        Transition: false,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

async function mountSubscriptionPlanList(planCount: number) {
  vi.useRealTimers()
  routeState.path = '/purchase'
  routeState.query = { tab: 'subscription' }
  routerReplace.mockReset().mockResolvedValue(undefined)
  routerPush.mockReset().mockResolvedValue(undefined)
  routerResolve.mockClear()
  createOrder.mockReset()
  refreshUser.mockReset()
  fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
  showError.mockReset()
  showInfo.mockReset()
  showWarning.mockReset()
  const basePlan = checkoutInfoWithPlansFixture().data.plans[0]
  const plans = Array.from({ length: planCount }, (_, index) => ({
    ...basePlan,
    id: index + 1,
    name: `Plan ${index + 1}`,
  }))
  getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture({ plans }))
  bridgeInvoke.mockReset()
  window.localStorage.clear()
  ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

  const wrapper = shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: {
          template: '<div><slot /></div>',
        },
        Teleport: true,
        Transition: false,
      },
    },
  })
  await flushPromises()
  await flushPromises()
  return wrapper
}

describe('PaymentView help text', () => {
  beforeEach(() => {
    vi.useRealTimers()
    routeState.path = '/purchase'
    routeState.query = {}
    createOrder.mockReset()
    window.localStorage.clear()
  })

  async function mountHelp(help_text: string, help_image_url = '') {
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture({ help_text, help_image_url }))
    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    return wrapper
  }

  it('keeps gateway requests stable across a failed create and gates the network from server options', async () => {
    const method = checkoutInfoFixture().data.methods.wxpay
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({ methods: { usdt_gateway: { ...method, networks: ['tron_mainnet'] } } }))
    createOrder.mockRejectedValue(new Error('response lost'))
    const wrapper = shallowMount(PaymentView, { global: { stubs: { AppLayout: { template: '<div><slot /></div>' }, Teleport: true, Transition: false } } })
    await flushPromises()
    const amountInput = wrapper.findComponent(AmountInput)
    amountInput.vm.$emit('update:modelValue', 12)
    await flushPromises()
    const pay = wrapper.findAll('button').find(button => button.text().includes('payment.createOrder'))!
    expect(pay.attributes('disabled')).toBeUndefined()
    await pay.trigger('click')
    await flushPromises()
    await pay.trigger('click')
    await flushPromises()
    expect(createOrder).toHaveBeenCalledTimes(2)
    const first = createOrder.mock.calls[0][0]
    expect(first).toMatchObject({ payment_type: 'usdt_gateway', crypto_network: 'tron_mainnet', amount: 12 })
    expect(first.client_request_id).toMatch(/^[0-9a-f-]{36}$/)
    expect(createOrder.mock.calls[1][0].client_request_id).toBe(first.client_request_id)
    wrapper.unmount()
  })

  it('renders headings, emphasis, links, and lists in payment help without starting checkout', async () => {
    const wrapper = await mountHelp('## Recharge help\n\n**Read first**\n\n- [Contact support](https://example.com/help)')
    const help = wrapper.get('.markdown-body')
    expect(help.get('h2').text()).toBe('Recharge help')
    expect(help.get('strong').text()).toBe('Read first')
    expect(help.get('li a').attributes('href')).toBe('https://example.com/help')
    expect(createOrder).not.toHaveBeenCalled()
  })

  it('removes scripts, event handlers, and unsafe URLs from rendered help', async () => {
    const wrapper = await mountHelp([
      '<script>alert(1)</script>',
      '<img src="https://example.com/help.png" onerror="alert(1)">',
      '[Unsafe](javascript:alert%281%29)',
      '[Support](https://example.com/help)',
    ].join('\n\n'))
    const help = wrapper.get('.markdown-body')
    expect(help.find('script').exists()).toBe(false)
    expect(help.get('img').attributes('onerror')).toBeUndefined()
    expect(help.findAll('a').map(link => link.attributes('href'))).toEqual([undefined, 'https://example.com/help'])
  })

  it('keeps plain-text soft line breaks and the separate help image preview', async () => {
    const wrapper = await mountHelp('First line\nSecond line', 'https://example.com/help.png')
    const help = wrapper.get('.markdown-body')
    expect(help.get('p').text()).toBe('First line\nSecond line')
    expect(help.find('br').exists()).toBe(false)
    await wrapper.get('img').trigger('click')
    expect(wrapper.findAll('img')).toHaveLength(2)
    expect(wrapper.findAll('img')[1].attributes('src')).toBe('https://example.com/help.png')
  })

  it('keeps image-only help without an empty Markdown container', async () => {
    const wrapper = await mountHelp('', 'https://example.com/help.png')
    expect(wrapper.find('.markdown-body').exists()).toBe(false)
    expect(wrapper.get('img').attributes('src')).toBe('https://example.com/help.png')
  })
})

describe('PaymentView subscription plan grid', () => {
  it.each([3, 4, 6])('keeps %i plans on the existing mobile/tablet/desktop grid', async (planCount) => {
    const wrapper = await mountSubscriptionPlanList(planCount)
    const cards = wrapper.findAllComponents(SubscriptionPlanCard)

    expect(cards).toHaveLength(planCount)
    expect([...(cards[0].element.parentElement?.classList ?? [])]).toEqual(expect.arrayContaining([
      'grid',
      'grid-cols-1',
      'sm:grid-cols-2',
      'lg:grid-cols-3',
    ]))
  })
})

describe('PaymentView recharge rate preview', () => {
  it.each([
    { multiplier: 0.5, displayed: '0.50' },
    { multiplier: 0.140845, displayed: '0.140845' },
  ])('uses the payment currency and displays multiplier $displayed', async ({ multiplier, displayed }) => {
    translate.mockClear()
    routeState.path = '/purchase'
    routeState.query = {}
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture({
      balance_recharge_multiplier: multiplier,
      methods: {
        stripe: {
          ...checkoutInfoFixture().data.methods.wxpay,
          currency: 'USD',
        },
      },
    }))

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          Teleport: true,
          Transition: false,
          // 费率预览文案在摘要卡里，必须渲染真实组件
          PaymentSummaryCard,
        },
      },
    })
    await flushPromises()
    wrapper.getComponent(AmountInput).vm.$emit('update:modelValue', 10)
    await flushPromises()

    expect(translate).toHaveBeenCalledWith('payment.rechargeRatePreview', {
      currency: 'USD',
      usd: displayed,
    })
    expect(en.payment.rechargeRatePreview).toBe('Current rate: 1 {currency} = {usd} USD')
    expect(zh.payment.rechargeRatePreview).toBe('当前倍率：1 {currency} = {usd} USD')
  })
})

describe('PaymentView desktop checkout launch', () => {
  let restoreOpen = () => {}
  afterEach(() => { deviceState.mobile = true; restoreOpen() })

  it('reserves the window in the click before a slow create response and reuses it', async () => {
    deviceState.mobile = false
    const popup = { closed: false, close: vi.fn(), location: { replace: vi.fn() }, document: { title: '', body: { textContent: '' } }, opener: window }
    const open = vi.spyOn(window, 'open').mockReturnValue(popup as unknown as Window)
    restoreOpen = () => open.mockRestore()
    const wrapper = await mountSubscriptionConfirm()
    let finish!: (value: unknown) => void
    createOrder.mockImplementation(() => new Promise(resolve => { finish = resolve }))
    const pay = wrapper.findAll('button').find(button => button.text().includes('payment.createOrder'))!
    await pay.trigger('click')
    expect(open).toHaveBeenCalledWith('about:blank', '_blank', expect.any(String))
    expect(open.mock.invocationCallOrder[0]).toBeLessThan(createOrder.mock.invocationCallOrder[0])
    finish({ order_id: 42, amount: 128, pay_amount: 128, fee_rate: 0, expires_at: '2099-01-01T00:00:00Z', payment_mode: 'popup', pay_url: 'https://pay.example/order' })
    await flushPromises()
    expect(popup.location.replace).toHaveBeenCalledWith('https://pay.example/order')
    expect(open).toHaveBeenCalledTimes(1)
    expect(popup.opener).toBeNull()
    expect(popup.close).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toContain('42')
    wrapper.unmount()
  })

  it.each(['failure', 'qr'])('closes the unused placeholder on %s', async (result) => {
    deviceState.mobile = false
    const popup = { closed: false, close: vi.fn(), location: { replace: vi.fn() }, document: { title: '', body: { textContent: '' } } }
    const open = vi.spyOn(window, 'open').mockReturnValue(popup as unknown as Window)
    restoreOpen = () => open.mockRestore()
    const wrapper = await mountSubscriptionConfirm()
    if (result === 'failure') createOrder.mockRejectedValue(new Error('network unavailable'))
    else createOrder.mockResolvedValue({ order_id: 42, amount: 128, pay_amount: 128, fee_rate: 0, expires_at: '2099-01-01T00:00:00Z', payment_mode: 'qrcode', qr_code: 'fixture-qr' })
    await wrapper.findAll('button').find(button => button.text().includes('payment.createOrder'))!.trigger('click')
    await flushPromises()
    expect(popup.close).toHaveBeenCalledTimes(1)
    expect(popup.location.replace).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})

describe('PaymentView subscription confirmation amounts', () => {
  it('quotes gateway USD plans in CNY while sending the original plan price', async () => {
    const base = checkoutInfoFixture().data.methods.wxpay
    const wrapper = await mountSubscriptionConfirm({ checkout: { methods: { usdt_gateway: { ...base, currency: 'CNY', networks: ['tron_mainnet'] } }, subscription_usd_to_cny_rate: 7.2 }, plan: { price: 12, currency: 'USD' } })
    const selector = wrapper.findComponent({ name: 'PaymentMethodSelector' })
    selector.vm.$emit('select', 'usdt_gateway')
    await flushPromises()
    const pay = wrapper.findAll('button').find(button => button.text().includes('payment.createOrder'))!
    expect(pay.text()).toContain(formatPaymentAmount(86.4, 'CNY'))
    expect(wrapper.text()).not.toContain(formatPaymentAmount(12, 'CNY'))
    createOrder.mockResolvedValue({ order_id: 8, amount: 12, pay_amount: 86.4, fee_rate: 0, expires_at: '2099-01-01T00:00:00Z', create_stage: 'unknown' })
    await pay.trigger('click')
    await flushPromises()
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({ amount: 12, plan_id: 7, payment_type: 'usdt_gateway', crypto_network: 'tron_mainnet' }))
    wrapper.unmount()
  })
  it('drops the saved gateway request ID once the status panel reports the order closed', async () => {
    const base = checkoutInfoFixture().data.methods.wxpay
    const wrapper = await mountSubscriptionConfirm({ checkout: { methods: { usdt_gateway: { ...base, currency: 'CNY', networks: ['tron_mainnet'] } }, subscription_usd_to_cny_rate: 7.2 }, plan: { price: 12, currency: 'USD' } })
    wrapper.findComponent({ name: 'PaymentMethodSelector' }).vm.$emit('select', 'usdt_gateway')
    await flushPromises()
    const pay = wrapper.findAll('button').find(button => button.text().includes('payment.createOrder'))!
    createOrder.mockResolvedValue({ order_id: 8, amount: 12, pay_amount: 86.4, fee_rate: 0, expires_at: '2099-01-01T00:00:00Z', create_stage: 'unknown' })
    await pay.trigger('click')
    await flushPromises()
    const intentKey = 'payment.crypto.intent.99'
    expect(window.localStorage.getItem(intentKey)).not.toBeNull()
    const panel = wrapper.findComponent({ name: 'PaymentStatusPanel' })
    expect(panel.exists()).toBe(true)
    // Still waiting: the saved request ID must survive so a retry reuses the same order.
    expect(window.localStorage.getItem(intentKey)).not.toBeNull()
    panel.vm.$emit('closed')
    await flushPromises()
    expect(window.localStorage.getItem(intentKey)).toBeNull()
    wrapper.unmount()
  })
  it('keeps subscription plan price independent from balance recharge multiplier', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 4,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 200,
        original_price: 300,
      },
    })

    const text = wrapper.text()
    const planPrice = formatPaymentAmount(200, 'CNY')
    const originalPrice = formatPaymentAmount(300, 'CNY')
    const convertedByRechargeMultiplier = formatPaymentAmount(50, 'CNY')

    expect(text).toContain(planPrice)
    expect(text).toContain(originalPrice)
    expect(text).not.toContain(convertedByRechargeMultiplier)
    expect(wrapper.findAll('button').some(button => button.text().includes(planPrice))).toBe(true)
  })

  it('keeps plan price when multiplier is not configured or payment currency is not CNY', async () => {
    const cnyWrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 0,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 7.99,
      },
    })

    expect(cnyWrapper.text()).toContain(formatPaymentAmount(7.99, 'CNY'))
    expect(cnyWrapper.text()).not.toContain(formatPaymentAmount(57.07, 'CNY'))

    const usdWrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 0.14,
      },
      method: {
        currency: 'USD',
      },
      plan: {
        price: 7.99,
        original_price: 9.99,
      },
    })

    expect(usdWrapper.text()).toContain(formatPaymentAmount(7.99, 'USD'))
    expect(usdWrapper.text()).toContain(formatPaymentAmount(9.99, 'USD'))
  })

  it('adds fee rate to the direct subscription plan price to match backend pay_amount', async () => {
    const wrapper = await mountSubscriptionConfirm({
      checkout: {
        balance_recharge_multiplier: 4,
        recharge_fee_rate: 2.5,
      },
      method: {
        currency: 'CNY',
      },
      plan: {
        price: 7.99,
      },
    })

    const text = wrapper.text()
    const price = formatPaymentAmount(7.99, 'CNY')
    const fee = formatPaymentAmount(0.20, 'CNY')
    const total = formatPaymentAmount(8.19, 'CNY')

    expect(text).toContain(price)
    expect(text).toContain(fee)
    expect(text).toContain(total)
    expect(wrapper.findAll('button').some(button => button.text().includes(total))).toBe(true)
  })
})

describe('PaymentView WeChat JSAPI flow', () => {
  beforeEach(() => {
    routeState.path = '/purchase'
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-123',
    }
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture())
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = {
      invoke: bridgeInvoke,
    }
  })

  it('resets payment state and redirects to /payment/result after JSAPI reports success', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-123'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:ok' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(routerPush).toHaveBeenCalledWith({
      path: '/payment/result',
      query: {
        order_id: '123',
        out_trade_no: 'sub2_jsapi_123',
        resume_token: 'resume-token-123',
      },
    })
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('resets payment state when JSAPI reports cancellation', async () => {
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-cancel'))
    bridgeInvoke.mockImplementation((_action, _payload, callback) => {
      callback({ err_msg: 'get_brand_wcpay_request:cancel' })
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(showInfo).toHaveBeenCalledWith('payment.qr.cancelled')
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('clears stale recovery state when JSAPI never becomes available', async () => {
    vi.useFakeTimers()
    createOrder.mockResolvedValue(jsapiOrderFixture('resume-token-missing-bridge'))
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined

    const wrapper = shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })

    await flushPromises()
    await vi.advanceTimersByTimeAsync(4000)
    await flushPromises()
    await flushPromises()

    expect(showError).toHaveBeenCalledWith(
      'payment.errors.wechatJsapiUnavailable payment.errors.wechatOpenInWeChatHint',
    )
    expect(routerPush).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
    expect(wrapper.html()).not.toContain('payment-status-panel-stub')
  })

  it('clears a stale recovery snapshot before handling wechat resume callback params', async () => {
    createOrder.mockRejectedValueOnce(new Error('resume failed'))
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify({
      orderId: 999,
      amount: 66,
      qrCode: 'stale-qr',
      expiresAt: '2099-01-01T00:10:00.000Z',
      paymentType: 'alipay',
      payUrl: 'https://pay.example.com/stale',
      outTradeNo: 'stale-out-trade-no',
      clientSecret: '',
      intentId: '',
      currency: '',
      countryCode: '',
      paymentEnv: '',
      payAmount: 66,
      orderType: 'balance',
      paymentMode: 'popup',
      resumeToken: '',
      createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
    }))

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      wechat_resume_token: 'resume-token-123',
    }))
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('keeps subscription resume context for token-only WeChat callbacks', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-subscription-7',
      payment_type: 'wxpay_direct',
      order_type: 'subscription',
      plan_id: '7',
    }
    getCheckoutInfo.mockResolvedValue(checkoutInfoWithPlansFixture())
    createOrder.mockResolvedValue(oauthOrderFixture())

    const originalLocation = window.location
    const locationState = {
      href: 'http://localhost/purchase',
      origin: 'http://localhost',
    }
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: locationState,
    })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(routerReplace).toHaveBeenCalledWith({ path: '/purchase', query: {} })
    expect(createOrder).toHaveBeenCalledWith(expect.objectContaining({
      payment_type: 'wxpay',
      order_type: 'subscription',
      plan_id: 7,
      wechat_resume_token: 'resume-subscription-7',
    }))
    expect(locationState.href).toContain('/api/v1/auth/oauth/wechat/payment/start?')
    expect(new URL(locationState.href, 'http://localhost').searchParams.get('redirect')).toBe(
      '/purchase?from=wechat&payment_type=wxpay&order_type=subscription&plan_id=7&renewal_mode=extend',
    )

    Object.defineProperty(window, 'location', {
      configurable: true,
      value: originalLocation,
    })
  })

  it('falls back to QR flow when mobile WeChat payment is unavailable', async () => {
    routeState.query = {
      wechat_resume: '1',
      wechat_resume_token: 'resume-token-h5',
      payment_type: 'wxpay_direct',
    }
    createOrder
      .mockRejectedValueOnce({ reason: 'WECHAT_H5_NOT_AUTHORIZED' })
      .mockResolvedValueOnce({
        order_id: 778,
        amount: 88,
        pay_amount: 88,
        fee_rate: 0,
        expires_at: '2099-01-01T00:10:00.000Z',
        payment_type: 'wxpay',
        qr_code: 'weixin://wxpay/bizpayurl?pr=fallback-native',
        out_trade_no: 'sub2_qr_778',
      })

    shallowMount(PaymentView, {
      global: {
        stubs: {
          Teleport: true,
          Transition: false,
        },
      },
    })
    await flushPromises()
    await flushPromises()

    expect(createOrder).toHaveBeenNthCalledWith(1, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: true,
      wechat_resume_token: 'resume-token-h5',
    }))
    expect(createOrder).toHaveBeenNthCalledWith(2, expect.objectContaining({
      payment_type: 'wxpay',
      is_mobile: false,
      payment_source: 'hosted_redirect',
    }))
    expect(showWarning).toHaveBeenCalledWith('payment.errors.mobilePaymentFallbackToQr')
    expect(showError).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toContain('weixin://wxpay/bizpayurl?pr=fallback-native')
  })
})

function mountPaymentView() {
  return shallowMount(PaymentView, {
    global: {
      stubs: {
        AppLayout: defineComponent({
          setup(_props, { slots }) {
            return () => h('div', slots.default?.())
          },
        }),
        Teleport: true,
        Transition: false,
        AmountInput: defineComponent({
          props: {
            modelValue: Number,
            bonusEnabled: Boolean,
            creditMultiplier: Number,
            creditAmountFor: Function,
            formatCreditAmount: Function,
          },
          emits: ['update:modelValue'],
          setup(props, { emit }) {
            const preview = () => {
              if (typeof props.creditAmountFor === 'function') {
                return Number(props.creditAmountFor(Number(props.modelValue || 0))).toFixed(2)
              }
              return Number(props.creditMultiplier || 1).toFixed(2)
            }
            return () => h('div', [
              h('input', {
                class: 'amount-input-stub',
                type: 'number',
                onInput: (event: Event) => {
                  emit('update:modelValue', Number((event.target as HTMLInputElement).value))
                },
              }),
              props.bonusEnabled
                ? h('span', { class: 'amount-input-credit-preview-stub' }, `credit:${preview()}`)
                : null,
            ])
          },
        }),
        PaymentMethodSelector: true,
        // 赠送说明和金额明细都在这个子组件里，必须渲染真实组件才能断言文案
        PaymentSummaryCard,
      },
    },
  })
}

describe('PaymentView recharge bonus campaign', () => {
  beforeEach(() => {
    routeState.path = '/purchase'
    routeState.query = {}
    routerReplace.mockReset().mockResolvedValue(undefined)
    routerPush.mockReset().mockResolvedValue(undefined)
    routerResolve.mockClear()
    createOrder.mockReset()
    refreshUser.mockReset()
    fetchActiveSubscriptions.mockReset().mockResolvedValue(undefined)
    showError.mockReset()
    showInfo.mockReset()
    showWarning.mockReset()
    bridgeInvoke.mockReset()
    window.localStorage.clear()
    ;(window as Window & { WeixinJSBridge?: { invoke: typeof bridgeInvoke } }).WeixinJSBridge = undefined
  })

  it('keeps the selected method when the discounted amount fits its limit', async () => {
    const method = checkoutInfoFixture().data.methods.wxpay
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      methods: {
        wxpay: { ...method, single_max: 80 },
        alipay: { ...method, single_max: 200 },
      },
      recharge_bonus_tiers: [{ min_amount: 100, bonus_percent: 20 }],
      recharge_bonus_mode: 'discount',
    }))
    const wrapper = mountPaymentView()
    await flushPromises()
    wrapper.getComponent({ name: 'PaymentMethodSelector' }).vm.$emit('select', 'wxpay')
    await flushPromises()
    expect(wrapper.getComponent({ name: 'PaymentMethodSelector' }).props('selected')).toBe('wxpay')
    await wrapper.get('.amount-input-stub').setValue('100')
    await flushPromises()
    expect(wrapper.getComponent({ name: 'PaymentMethodSelector' }).props('selected')).toBe('wxpay')
    wrapper.unmount()
  })

  it.each([
    ['bonus', 240, 0, 102.5],
    ['discount', 200, 20, 82],
  ] as const)('uses %s tiers without stacking the legacy bonus', async (mode, credited, discount, total) => {
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      balance_recharge_multiplier: 2,
      balance_recharge_bonus_enabled: true,
      balance_recharge_bonus_threshold: 100,
      balance_recharge_bonus_percent: 10,
      recharge_bonus_tiers: [{ min_amount: 100, bonus_percent: 20 }],
      recharge_bonus_mode: mode,
      recharge_fee_rate: 2.5,
      recharge_bonus_notice: '<img src=x onerror="alert(1)"><strong>Campaign</strong>',
    }))
    const wrapper = mountPaymentView()
    await flushPromises()
    await wrapper.get('.amount-input-stub').setValue('100')
    await flushPromises()
    const summary = wrapper.getComponent(PaymentSummaryCard)
    expect(summary.props('creditedAmount')).toBe(credited)
    expect(summary.props('discountAmount')).toBe(discount)
    expect(summary.props('totalAmount')).toBe(total)
    expect(wrapper.get('[data-testid="recharge-bonus-notice"]').html()).not.toContain('onerror')
    expect(wrapper.find('.cp-cols-side').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows bonus percent and credited amount when display switch is enabled and multiplier is greater than 1', async () => {
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      balance_recharge_multiplier: 1.1,
      balance_recharge_bonus_display_enabled: true,
    }))

    const wrapper = mountPaymentView()
    await flushPromises()
    await wrapper.get('.amount-input-stub').setValue('100')
    await flushPromises()

    expect(wrapper.text()).toContain('payment.rechargeBonusBanner')
    expect(wrapper.text()).toContain('payment.rechargeBonusPreview')
    expect(wrapper.text()).toContain('$110.00')
    expect(wrapper.text()).toContain('credit:110.00')
  })

  it('does not show recharge bonus campaign when display switch is disabled even if multiplier is greater than 1', async () => {
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      balance_recharge_multiplier: 1.1,
      balance_recharge_bonus_display_enabled: false,
    }))

    const wrapper = mountPaymentView()
    await flushPromises()
    await wrapper.get('.amount-input-stub').setValue('100')
    await flushPromises()

    expect(wrapper.text()).not.toContain('payment.rechargeBonusBanner')
    expect(wrapper.text()).not.toContain('payment.rechargeBonusPreview')
    expect(wrapper.find('.amount-input-credit-preview-stub').exists()).toBe(false)
  })

  it('does not apply threshold bonus rule below threshold', async () => {
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      balance_recharge_multiplier: 1.5,
      balance_recharge_bonus_display_enabled: true,
      balance_recharge_bonus_enabled: true,
      balance_recharge_bonus_threshold: 100,
      balance_recharge_bonus_percent: 20,
    }))

    const wrapper = mountPaymentView()
    await flushPromises()
    await wrapper.get('.amount-input-stub').setValue('80')
    await flushPromises()

    expect(wrapper.text()).toContain('payment.rechargeBonusBanner')
    expect(wrapper.text()).toContain('payment.rechargeBonusPreview')
    expect(wrapper.text()).toContain('$80.00')
    expect(wrapper.text()).toContain('credit:80.00')
  })

  it('uses threshold bonus rule instead of recharge multiplier when threshold is reached', async () => {
    getCheckoutInfo.mockResolvedValue(checkoutInfoFixture({
      balance_recharge_multiplier: 1.5,
      balance_recharge_bonus_display_enabled: true,
      balance_recharge_bonus_enabled: true,
      balance_recharge_bonus_threshold: 100,
      balance_recharge_bonus_percent: 20,
    }))

    const wrapper = mountPaymentView()
    await flushPromises()
    await wrapper.get('.amount-input-stub').setValue('100')
    await flushPromises()

    expect(wrapper.text()).toContain('payment.rechargeBonusBanner')
    expect(wrapper.text()).toContain('payment.rechargeBonusPreview')
    expect(wrapper.text()).toContain('$120.00')
    expect(wrapper.text()).toContain('credit:120.00')
  })
})

describe('PaymentView subscription feature flag', () => {
  beforeEach(() => { appStoreState.pointsEnabled = false })
  afterEach(() => {
    appStoreState.pointsEnabled = true
    appStoreState.setPublicSettings(undefined)
  })

  function tabLabels(wrapper: Awaited<ReturnType<typeof mountSubscriptionPlanList>>) {
    return wrapper
      .findAll('button')
      .map((button) => button.text())
      .filter((text) => text === 'payment.tabTopUp' || text === 'payment.tabSubscribe')
  }

  it('keeps the top-up / subscribe switcher when subscription_enabled is absent (opt-out default)', async () => {
    const wrapper = await mountSubscriptionPlanList(2)

    expect(tabLabels(wrapper)).toEqual(['payment.tabTopUp', 'payment.tabSubscribe'])
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(2)
  })

  it('drops the subscribe tab and ignores ?tab=subscription when subscriptions are disabled', async () => {
    appStoreState.setPublicSettings({ subscription_enabled: false })
    const wrapper = await mountSubscriptionPlanList(2)

    // 发票开具标签依附充值存在，切换器仍显示，但订阅标签必须消失
    expect(tabLabels(wrapper)).toEqual(['payment.tabTopUp'])
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(0)
    expect(wrapper.text()).toContain('payment.rechargeAccount')
  })

  it('shows an unavailable notice instead of a doomed top-up form when balance recharge is disabled too', async () => {
    appStoreState.setPublicSettings({ subscription_enabled: false })
    const wrapper = await mountSubscriptionConfirm({ checkout: { balance_disabled: true } })

    expect(tabLabels(wrapper)).toEqual([])
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(0)
    expect(wrapper.text()).not.toContain('payment.confirmSubscription')
    expect(wrapper.text()).not.toContain('payment.rechargeAccount')
    expect(wrapper.text()).toContain('payment.billingUnavailable')
    wrapper.unmount()
  })

  it('falls back from the subscribe tab to top-up when the flag flips off after mount', async () => {
    const wrapper = await mountSubscriptionPlanList(2)
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(2)

    appStoreState.setPublicSettings({ subscription_enabled: false })
    await flushPromises()

    expect(tabLabels(wrapper)).toEqual(['payment.tabTopUp'])
    expect(wrapper.findAllComponents(SubscriptionPlanCard)).toHaveLength(0)
    expect(wrapper.text()).toContain('payment.rechargeAccount')
    wrapper.unmount()
  })

  it('enters the subscribe tab when a subscription-only site turns subscriptions back on', async () => {
    appStoreState.setPublicSettings({ subscription_enabled: false })
    const wrapper = await mountSubscriptionConfirm({ checkout: { balance_disabled: true } })
    expect(wrapper.text()).toContain('payment.billingUnavailable')

    appStoreState.setPublicSettings({ subscription_enabled: true })
    await flushPromises()

    expect(wrapper.text()).not.toContain('payment.billingUnavailable')
    expect(wrapper.text()).not.toContain('payment.rechargeAccount')
    expect(wrapper.findAllComponents(SubscriptionPlanCard).length).toBeGreaterThan(0)
    wrapper.unmount()
  })
})

describe('PaymentView storefront tab', () => {
  const storefrontSettings = {
    recharge_storefront_enabled: true,
    recharge_storefront_channels: [
      { id: 'backup-1', name: '备用一', url: 'https://shop.example.com/', enabled: true, sort_order: 1 },
      { id: 'backup-2', name: '备用二', url: 'https://pay.example.com/shop/2', enabled: true, sort_order: 2 },
    ],
  }

  beforeEach(() => {
    appStoreState.pointsEnabled = true
    routeState.query = {}
    getCheckoutInfo.mockReset().mockResolvedValue(checkoutInfoFixture())
  })
  afterEach(() => {
    routeState.query = {}
    appStoreState.setPublicSettings(undefined)
  })

  function tabButtons(wrapper: ReturnType<typeof mountPaymentView>) {
    return wrapper.findAll('button').filter((button) => button.text().startsWith('payment.tab') || button.text() === 'points.shop')
  }

  it('does not add the storefront tab when no channel is configured', async () => {
    const wrapper = mountPaymentView()
    await flushPromises()

    expect(tabButtons(wrapper).map((button) => button.text())).not.toContain('payment.tabStorefront')
    expect(wrapper.find('[data-testid="storefront-shortcut"]').exists()).toBe(false)
  })

  it('appends the storefront tab last with an amber backup badge', async () => {
    appStoreState.setPublicSettings(storefrontSettings)
    const wrapper = mountPaymentView()
    await flushPromises()

    const buttons = tabButtons(wrapper)
    const last = buttons[buttons.length - 1]
    expect(last.text()).toContain('payment.tabStorefront')
    const badge = last.get('[data-testid="payment-tab-badge"]')
    expect(badge.text()).toBe('payment.storefront.badge')
    expect(badge.classes()).toContain('bg-amber-100')
    expect(wrapper.findAll('[data-testid="payment-tab-badge"]')).toHaveLength(1)
  })

  it('opens the storefront tab from ?tab=storefront and keeps the account card', async () => {
    appStoreState.setPublicSettings(storefrontSettings)
    routeState.query = { tab: 'storefront', channel: 'backup-2' }
    const wrapper = mountPaymentView()
    await flushPromises()

    const panel = wrapper.findComponent({ name: 'StorefrontPanel' })
    expect(panel.exists()).toBe(true)
    expect(panel.props('channelId')).toBe('backup-2')
    expect(wrapper.text()).toContain('payment.rechargeAccount')
  })

  it('switches to the storefront tab from the payment method shortcut', async () => {
    appStoreState.setPublicSettings(storefrontSettings)
    const wrapper = mountPaymentView()
    await flushPromises()

    await wrapper.get('[data-testid="storefront-shortcut"]').trigger('click')
    expect(wrapper.findComponent({ name: 'StorefrontPanel' }).exists()).toBe(true)
  })

  it('keeps only the storefront tab and skips checkout when online payment is disabled', async () => {
    appStoreState.pointsEnabled = false
    appStoreState.setPublicSettings({ ...storefrontSettings, payment_enabled: false })
    const wrapper = mountPaymentView()
    await flushPromises()

    expect(getCheckoutInfo).not.toHaveBeenCalled()
    expect(wrapper.findComponent({ name: 'StorefrontPanel' }).exists()).toBe(true)
    expect(wrapper.text()).not.toContain('payment.billingUnavailable')
  })
})
