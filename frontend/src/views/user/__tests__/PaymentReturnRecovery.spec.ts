import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const routeState = vi.hoisted(() => ({
  query: {} as Record<string, unknown>,
}))

const routerPush = vi.hoisted(() => vi.fn())
const pollOrderStatus = vi.hoisted(() => vi.fn())
const verifyOrder = vi.hoisted(() => vi.fn())
const verifyOrderPublic = vi.hoisted(() => vi.fn())
const resolveOrderPublicByResumeToken = vi.hoisted(() => vi.fn())
const refreshUser = vi.hoisted(() => vi.fn())
const copyToClipboard = vi.hoisted(() => vi.fn())

vi.mock('vue-router', async () => {
  const actual = await vi.importActual<typeof import('vue-router')>('vue-router')
  return {
    ...actual,
    useRoute: () => routeState,
    useRouter: () => ({ push: routerPush }),
  }
})

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

vi.mock('@/stores/payment', () => ({
  usePaymentStore: () => ({
    pollOrderStatus,
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    refreshUser,
  }),
}))

vi.mock('@/api/payment', () => ({
  paymentAPI: {
    verifyOrder,
    verifyOrderPublic,
    resolveOrderPublicByResumeToken,
  },
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copied: false, copyToClipboard }),
}))

import PaymentResultView from '@/views/user/PaymentResultView.vue'
import { PAYMENT_RECOVERY_STORAGE_KEY } from '@/components/payment/paymentFlow'

const orderFactory = (status: string) => ({
  id: 42,
  user_id: 9,
  amount: 88,
  pay_amount: 88,
  fee_rate: 0,
  payment_type: 'alipay',
  out_trade_no: 'sub2_20260420abcd1234',
  status,
  order_type: 'balance',
  created_at: '2026-04-20T12:00:00Z',
  expires_at: '2026-04-20T12:30:00Z',
  refund_amount: 0,
})

const recoverySnapshotFactory = (resumeToken: string) => ({
  orderId: 42,
  amount: 88,
  qrCode: '',
  expiresAt: '2099-01-01T00:10:00.000Z',
  paymentType: 'alipay',
  payUrl: 'https://pay.example.com/session/42',
  outTradeNo: 'sub2_20260420abcd1234',
  clientSecret: '',
  intentId: '',
  currency: '',
  countryCode: '',
  paymentEnv: '',
  payAmount: 88,
  orderType: 'balance',
  paymentMode: 'popup',
  resumeToken,
  createdAt: Date.UTC(2099, 0, 1, 0, 0, 0),
})


describe('Payment return recovery regressions', () => {
  const subOrder = 'sub2_return_fixture'
  const gatewayOrder = 'gateway_return_fixture'
  const wrappers: ReturnType<typeof mount>[] = []
  const completed = () => ({ ...orderFactory('COMPLETED'), out_trade_no: subOrder })
  const saved = () => ({ ...recoverySnapshotFactory('fixture-only-resume'), outTradeNo: subOrder })
  const render = async () => {
    const wrapper = mount(PaymentResultView, { global: { stubs: { OrderStatusBadge: true, CryptoTxReceipt: true } } })
    wrappers.push(wrapper)
    await flushPromises()
    return wrapper
  }

  beforeEach(() => {
    vi.useFakeTimers()
    routeState.query = {}
    window.localStorage.clear()
    ;[routerPush, pollOrderStatus, verifyOrder, verifyOrderPublic, resolveOrderPublicByResumeToken, refreshUser].forEach(mock => mock.mockReset())
    refreshUser.mockResolvedValue({})
  })
  afterEach(() => {
    wrappers.splice(0).forEach(wrapper => wrapper.unmount())
    vi.useRealTimers()
  })

  it('keeps unrelated recovery, bounds retries and allows manual recovery of a legacy return', async () => {
    routeState.query = { out_trade_no: gatewayOrder, trade_status: 'TRADE_SUCCESS', type: 'alipay', money: '100.00' }
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify(saved()))
    verifyOrder.mockRejectedValue({ response: { status: 404 } })
    verifyOrderPublic.mockRejectedValue({ response: { status: 404 } })
    const wrapper = await render()
    expect(wrapper.text()).toContain('payment.result.verifying')
    expect(wrapper.text()).not.toContain('payment.result.failed')
    expect(verifyOrder).toHaveBeenCalledWith(gatewayOrder)
    expect(verifyOrderPublic).toHaveBeenCalledWith(gatewayOrder)
    expect(pollOrderStatus).not.toHaveBeenCalled()
    expect(resolveOrderPublicByResumeToken).not.toHaveBeenCalled()
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).not.toBeNull()
    await vi.advanceTimersByTimeAsync(60000)
    expect(verifyOrderPublic).toHaveBeenCalledTimes(16)
    expect(wrapper.text()).toContain('payment.result.unconfirmed')
    verifyOrder.mockResolvedValue({ data: completed() })
    const retry = wrapper.findAll('button').find(button => button.text() === 'payment.result.retryVerification')!
    await retry.trigger('click')
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.text()).toContain('payment.result.success')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBeNull()
  })

  it('uses signed recovery even when upstream appends its own trade number', async () => {
    routeState.query = { resume_token: 'fixture-only-resume', order_id: '42', out_trade_no: [subOrder, gatewayOrder], trade_status: 'TRADE_SUCCESS' }
    resolveOrderPublicByResumeToken.mockResolvedValue({ data: completed() })
    const wrapper = await render()
    expect(wrapper.text()).toContain('payment.result.success')
    expect(verifyOrder).not.toHaveBeenCalled()
    expect(refreshUser).toHaveBeenCalledTimes(1)
  })

  it('recovers from a transient resume lookup error without local storage or login', async () => {
    routeState.query = { resume_token: 'fixture-only-resume' }
    resolveOrderPublicByResumeToken.mockRejectedValueOnce(new Error('temporary network outage'))
    const wrapper = await render()
    expect(wrapper.text()).toContain('payment.result.verifying')
    resolveOrderPublicByResumeToken.mockResolvedValue({ data: completed() })
    await vi.advanceTimersByTimeAsync(60000)
    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('payment.result.success')
  })

  it('waits for the callback after a valid return and preserves a newer checkout snapshot', async () => {
    routeState.query = { resume_token: 'fixture-only-resume' }
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, JSON.stringify(saved()))
    resolveOrderPublicByResumeToken.mockResolvedValue({ data: { ...completed(), status: 'PENDING' } })
    const wrapper = await render()
    expect(wrapper.text()).toContain('payment.result.processing')
    const newer = JSON.stringify({ ...saved(), orderId: 99, outTradeNo: 'sub2_other_order', resumeToken: 'another-token' })
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, newer)
    resolveOrderPublicByResumeToken.mockResolvedValue({ data: completed() })
    await vi.advanceTimersByTimeAsync(2000)
    expect(wrapper.text()).toContain('payment.result.success')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBe(newer)
  })

  it('keeps a different existing snapshot after resolving the returned order', async () => {
    routeState.query = { resume_token: 'fixture-only-resume' }
    const other = JSON.stringify({ ...saved(), outTradeNo: 'sub2_other_order' })
    window.localStorage.setItem(PAYMENT_RECOVERY_STORAGE_KEY, other)
    resolveOrderPublicByResumeToken.mockResolvedValue({ data: completed() })
    const wrapper = await render()
    expect(wrapper.text()).toContain('payment.result.success')
    expect(window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY)).toBe(other)
  })

  it('shows a confirmed backend failure and never trusts TRADE_SUCCESS by itself', async () => {
    routeState.query = { out_trade_no: subOrder, trade_status: 'TRADE_SUCCESS' }
    verifyOrder.mockResolvedValue({ data: { ...completed(), status: 'FAILED' } })
    const wrapper = await render()
    expect(wrapper.text()).toContain('payment.result.failed')
    await vi.advanceTimersByTimeAsync(60000)
    expect(verifyOrder).toHaveBeenCalledTimes(1)
    expect(refreshUser).not.toHaveBeenCalled()
  })

  it('does not start polling after unmount while the first request is in flight', async () => {
    routeState.query = { resume_token: 'fixture-only-resume' }
    let resolve!: (value: unknown) => void
    resolveOrderPublicByResumeToken.mockImplementation(() => new Promise(done => { resolve = done }))
    const wrapper = await render()
    wrapper.unmount()
    resolve({ data: { ...completed(), status: 'PENDING' } })
    await flushPromises()
    await vi.advanceTimersByTimeAsync(60000)
    expect(resolveOrderPublicByResumeToken).toHaveBeenCalledTimes(1)
    expect(refreshUser).not.toHaveBeenCalled()
  })
})
