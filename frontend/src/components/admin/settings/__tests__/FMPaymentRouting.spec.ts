import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import FMPaymentRouting from '../FMPaymentRouting.vue'
import { adminPaymentAPI } from '@/api/admin/payment'
import type { ProviderInstance } from '@/types/payment'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: 'zh' }) }))
vi.mock('@/api/admin/payment', () => ({ adminPaymentAPI: { getConfig: vi.fn(), updateConfig: vi.fn() } }))
vi.mock('@/api/client', () => ({ apiClient: {} }))

describe('FM payment routing', () => {
  it.each([
    ['loucer', 'loucer', 'loucer'],
    ['gateway_fiat', 'gateway_fiat_alipay', 'gateway_fiat_wxpay'],
  ])('offers %s independently of official providers and saves its source', async (providerKey, alipaySource, wxpaySource) => {
    vi.mocked(adminPaymentAPI.getConfig).mockResolvedValue({ data: { payment_visible_method_alipay_source: 'zhifufm_alipay', payment_visible_method_wxpay_source: 'official_wxpay' } } as never)
    vi.mocked(adminPaymentAPI.updateConfig).mockResolvedValue({} as never)
    const providers = [
      { provider_key: providerKey, enabled: true, supported_types: ['alipay', 'wxpay'] },
      { provider_key: 'alipay', enabled: false, supported_types: ['alipay'] },
      { provider_key: 'wxpay', enabled: true, supported_types: ['wxpay'] },
    ] as ProviderInstance[]
    const wrapper = mount(FMPaymentRouting, { props: { providers } })
    await flushPromises()
    expect(wrapper.find(`#fm-source-alipay option[value="${alipaySource}"]`).exists()).toBe(true)
    expect(wrapper.find(`#fm-source-wxpay option[value="${wxpaySource}"]`).exists()).toBe(true)
    expect(adminPaymentAPI.updateConfig).not.toHaveBeenCalled()
    await wrapper.get('#fm-source-alipay').setValue(alipaySource)
    await wrapper.get('form').trigger('submit')
    expect(adminPaymentAPI.updateConfig).toHaveBeenLastCalledWith({
      payment_visible_method_alipay_source: alipaySource,
      payment_visible_method_wxpay_source: 'official_wxpay',
      payment_visible_method_alipay_enabled: true,
      payment_visible_method_wxpay_enabled: true,
    })
    wrapper.unmount()
    vi.clearAllMocks()
  })

  it.each([
    ['loucer', 'loucer', 'loucer'],
    ['gateway_fiat', 'gateway_fiat_alipay', 'gateway_fiat_wxpay'],
  ])('requires an enabled %s instance supporting the method, even when official providers are enabled', async (providerKey, alipaySource, wxpaySource) => {
    vi.mocked(adminPaymentAPI.getConfig).mockResolvedValue({ data: { payment_visible_method_alipay_source: 'official_alipay', payment_visible_method_wxpay_source: 'official_wxpay' } } as never)
    const officialProviders = [
      { provider_key: 'alipay', enabled: true, supported_types: ['alipay'] },
      { provider_key: 'wxpay', enabled: true, supported_types: ['wxpay'] },
    ] as ProviderInstance[]
    const gateway = { provider_key: providerKey, enabled: false, supported_types: ['alipay', 'wxpay'] } as ProviderInstance
    const wrapper = mount(FMPaymentRouting, { props: { providers: [...officialProviders, gateway] } })
    await flushPromises()
    expect(wrapper.find(`#fm-source-alipay option[value="${alipaySource}"]`).exists()).toBe(false)
    expect(wrapper.find(`#fm-source-wxpay option[value="${wxpaySource}"]`).exists()).toBe(false)
    await wrapper.setProps({ providers: [...officialProviders, { ...gateway, enabled: true, supported_types: ['wxpay'] }] })
    expect(wrapper.find(`#fm-source-alipay option[value="${alipaySource}"]`).exists()).toBe(false)
    expect(wrapper.find(`#fm-source-wxpay option[value="${wxpaySource}"]`).exists()).toBe(true)
    await wrapper.setProps({ providers: officialProviders })
    expect(wrapper.find(`#fm-source-wxpay option[value="${wxpaySource}"]`).exists()).toBe(false)
    wrapper.unmount()
    vi.clearAllMocks()
  })

  it.each(['loucer', 'gateway_fiat_alipay'])('retains selected %s when its instance is unavailable', async (source) => {
    vi.mocked(adminPaymentAPI.getConfig).mockResolvedValue({ data: { payment_visible_method_alipay_source: source, payment_visible_method_wxpay_source: '' } } as never)
    const wrapper = mount(FMPaymentRouting, { props: { providers: [] } })
    await flushPromises()
    expect(wrapper.get<HTMLSelectElement>('#fm-source-alipay').element.value).toBe(source)
    expect(wrapper.find(`#fm-source-alipay option[value="${source}"]`).exists()).toBe(true)
    expect(wrapper.find('#fm-source-alipay option[value=""]').exists()).toBe(true)
    wrapper.unmount()
    vi.clearAllMocks()
  })

  it('offers JianPay without FM and keeps unavailable WeChat hidden', async () => {
    vi.mocked(adminPaymentAPI.getConfig).mockResolvedValue({ data: { payment_visible_method_alipay_source: 'jianpay_alipay', payment_visible_method_wxpay_source: '' } } as never)
    vi.mocked(adminPaymentAPI.updateConfig).mockResolvedValue({} as never)
    const providers = [{ provider_key: 'jianpay', enabled: true, supported_types: ['alipay'] }] as ProviderInstance[]
    const wrapper = mount(FMPaymentRouting, { props: { providers } })
    await flushPromises()
    expect(wrapper.get('#fm-source-alipay').text()).toContain('简付 支付宝')
    expect(wrapper.get('#fm-source-wxpay').text()).not.toContain('简付 微信')
    await wrapper.get('form').trigger('submit')
    expect(adminPaymentAPI.updateConfig).toHaveBeenLastCalledWith(expect.objectContaining({ payment_visible_method_alipay_source: 'jianpay_alipay' }))
    await wrapper.setProps({ providers: [{ ...providers[0], supported_types: ['alipay', 'wxpay'] }] as ProviderInstance[] })
    expect(wrapper.get('#fm-source-wxpay').text()).toContain('简付 微信')
    wrapper.unmount()
    vi.clearAllMocks()
  })
  it('loads without changing routing and saves only selected payment sources', async () => {
    vi.mocked(adminPaymentAPI.getConfig).mockResolvedValue({ data: { payment_visible_method_alipay_source: 'easypay_alipay', payment_visible_method_wxpay_source: 'zhifufm_wxpay' } } as never)
    vi.mocked(adminPaymentAPI.updateConfig).mockResolvedValue({} as never)
    const providers = [
      { provider_key: 'easypay', enabled: true, supported_types: ['alipay', 'wxpay'] },
      { provider_key: 'zhifufm', enabled: true, supported_types: ['alipay', 'wxpay'] },
    ] as ProviderInstance[]
    const wrapper = mount(FMPaymentRouting, { props: { providers } })
    await flushPromises()
    expect(adminPaymentAPI.updateConfig).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('支付FM 支付宝')
    await wrapper.get('#fm-source-alipay').setValue('zhifufm_alipay')
    await wrapper.get('form').trigger('submit')
    expect(adminPaymentAPI.updateConfig).toHaveBeenCalledWith({
      payment_visible_method_alipay_source: 'zhifufm_alipay', payment_visible_method_wxpay_source: 'zhifufm_wxpay',
      payment_visible_method_alipay_enabled: true, payment_visible_method_wxpay_enabled: true,
    })
    wrapper.unmount()
  })
})
