import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import UsagePayerFilter from '../UsagePayerFilter.vue'
import Select from '@/components/common/Select.vue'
import zh from '@/i18n/locales/zh/teams'
import en from '@/i18n/locales/en/teams'

describe('usage team history options', () => {
  it.each([
    ['zh', '已退出', '已解散'],
    ['en', 'Former member', 'Dissolved'],
  ])('labels former and dissolved teams in %s while preserving their IDs', (locale, former, dissolved) => {
    const wrapper = mount(UsagePayerFilter, {
      props: {
        modelValue: { payer: 'team', team_id: 3 },
        teams: [
          { id: 1, name: 'Current' },
          { id: 2, name: 'Former', history_status: 'former' },
          { id: 3, name: 'Old', history_status: 'dissolved' },
        ],
      },
      global: {
        plugins: [createI18n({ legacy: false, locale, messages: { zh: { teams: zh }, en: { teams: en } } })],
        stubs: { Select: true },
      },
    })
    const teamSelect = wrapper.findAllComponents(Select)[1]
    expect(teamSelect.props('modelValue')).toBe(3)
    expect(teamSelect.props('options').slice(1)).toEqual([
      { value: 1, label: 'Current' },
      { value: 2, label: `Former · ${former}` },
      { value: 3, label: `Old · ${dissolved}` },
    ])
    wrapper.unmount()
  })
})
