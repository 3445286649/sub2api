import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zhVendorStatus from '@/i18n/locales/zh/vendorStatus'
import enVendorStatus from '@/i18n/locales/en/vendorStatus'
import {
  VENDOR_STATUS_CATALOG,
  buildFallbackVendorStatusSnapshot,
  type VendorStatusSnapshot,
} from '@/api/vendorStatusCatalog'

const getVendorStatusMock = vi.fn()

vi.mock('@/api/vendorStatus', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/vendorStatus')>()
  return {
    ...actual,
    getVendorStatus: (...args: unknown[]) => getVendorStatusMock(...args),
  }
})

import { resetVendorStatusCacheForTest } from '@/composables/useVendorStatus'
import VendorStatusDrawer from '../VendorStatusDrawer.vue'

enableAutoUnmount(afterEach)

function createTestI18n(locale: 'zh' | 'en' = 'zh') {
  return createI18n({
    legacy: false,
    locale,
    messages: {
      zh: { ...zhVendorStatus },
      en: { ...enVendorStatus },
    },
  })
}

function snapshotWithOverrides(
  overrides: Record<string, Partial<VendorStatusSnapshot['vendors'][number]>>,
): VendorStatusSnapshot {
  const base = buildFallbackVendorStatusSnapshot()
  const vendors = base.vendors.map((item) => ({
    ...item,
    ...(overrides[item.id] ?? {}),
  }))
  return {
    updated_at: '2026-12-01T12:00:00Z',
    stale: false,
    refreshing: false,
    active_incident_count: vendors.filter((v) => v.status === 'degraded' || v.status === 'outage').length,
    vendors,
  }
}

const commonStubs = {
  BaseDialog: {
    props: ['show', 'title'],
    emits: ['close'],
    template: '<div v-if="show" class="stub-dialog"><slot /></div>',
  },
  UButton: {
    props: ['label', 'disabled'],
    emits: ['click'],
    template: '<button type="button" :disabled="disabled" @click="$emit(\'click\')">{{ label }}<slot /></button>',
  },
  UIcon: {
    props: ['name'],
    template: '<span class="stub-icon" />',
  },
}

describe('VendorStatus components & composable', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    resetVendorStatusCacheForTest()
  })

  it('renders all 15 official vendors across 3 groups and supports category filtering + manual refresh', async () => {
    getVendorStatusMock.mockResolvedValue(
      snapshotWithOverrides({
        openai: { status: 'operational', status_description: 'All Systems Operational' },
        anthropic: {
          status: 'degraded',
          incident_title: 'Elevated Claude API latency',
          incident_url: 'https://status.claude.com/incidents/123',
        },
        google_vertex_ai: { status: 'operational' },
      }),
    )

    const wrapper = mount(VendorStatusDrawer, {
      props: { open: true },
      global: {
        plugins: [createTestI18n('zh')],
        stubs: commonStubs,
      },
    })
    await flushPromises()

    expect(VENDOR_STATUS_CATALOG).toHaveLength(15)
    expect(wrapper.findAll('[data-testid^="vendor-card-"]')).toHaveLength(15)
    expect(wrapper.find('[data-testid="vendor-status-group-overseas"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="vendor-status-group-domestic"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="vendor-status-group-gateway"]').exists()).toBe(true)

    // Active incident callout rendered for Anthropic, sorted ahead of healthy cards in overseas group
    const incident = wrapper.get('[data-testid="vendor-incident-anthropic"]')
    expect(incident.text()).toContain('Elevated Claude API latency')
    expect(incident.get('a').attributes('href')).toBe('https://status.claude.com/incidents/123')
    const overseasCards = wrapper.findAll('[data-testid="vendor-status-group-overseas"] [data-testid^="vendor-card-"]')
    expect(overseasCards[0]?.attributes('data-testid')).toBe('vendor-card-anthropic')

    // Filter to domestic (5 items)
    await wrapper.get('[data-testid="vendor-category-tab-domestic"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="vendor-card-"]')).toHaveLength(5)
    expect(wrapper.find('[data-testid="vendor-status-group-overseas"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="vendor-status-group-domestic"]').exists()).toBe(true)

    // Filter to gateway (1 item)
    await wrapper.get('[data-testid="vendor-category-tab-gateway"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="vendor-card-"]')).toHaveLength(1)
    expect(wrapper.find('[data-testid="vendor-link-openrouter"]').attributes('href')).toBe('https://status.openrouter.ai')

    // Manual refresh triggers refresh=true
    await wrapper.get('[data-testid="vendor-status-refresh-btn"]').trigger('click')
    await flushPromises()
    expect(getVendorStatusMock).toHaveBeenLastCalledWith({ refresh: true })
  })

  it('falls back to all 15 static official links when backend endpoint fails', async () => {
    getVendorStatusMock.mockRejectedValue(new Error('network down'))

    const wrapper = mount(VendorStatusDrawer, {
      props: { open: true },
      global: {
        plugins: [createTestI18n('en')],
        stubs: commonStubs,
      },
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="vendor-status-fallback-hint"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid^="vendor-card-"]')).toHaveLength(15)
    expect(wrapper.get('[data-testid="vendor-link-openai"]').attributes('href')).toBe('https://status.openai.com')
  })

  it('hides the all-operational summary badge while any vendor is under maintenance', async () => {
    getVendorStatusMock.mockResolvedValue(
      snapshotWithOverrides({
        openai: { status: 'operational' },
        anthropic: { status: 'maintenance', incident_title: 'Scheduled API maintenance' },
      }),
    )

    const wrapper = mount(VendorStatusDrawer, {
      props: { open: true },
      global: {
        plugins: [createTestI18n('zh')],
        stubs: commonStubs,
      },
    })
    await flushPromises()

    expect(wrapper.text()).not.toContain('已监测厂商运行正常')
    expect(wrapper.text()).toContain('1 家正常')
  })
})
