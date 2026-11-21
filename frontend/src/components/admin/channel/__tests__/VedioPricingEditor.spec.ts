import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { VedioPrice } from '@/api/admin/channels'
import VedioPricingEditor from '../VedioPricingEditor.vue'

describe('media reference prices and editable discounts', () => {
  it('converts edited discounts into the actual selling tariff without storing a second billing multiplier', async () => {
    const original: VedioPrice = { unit: 'token', price: 56, output_price: 56, official_price: 70, official_output_price: 70, reserve_per_second: 1.5 }
    const wrapper = mount(VedioPricingEditor, { props: { modelValue: [original] } })
    try {
      expect((wrapper.get('[data-input-discount]').element as HTMLInputElement).value).toBe('8')
      await wrapper.get('[data-input-discount]').setValue('7')
      const inputEdit = wrapper.emitted('update:modelValue')!.at(-1)![0] as VedioPrice[]
      expect(inputEdit[0].price).toBe(49)
      expect(inputEdit[0].output_price).toBe(56)
      expect(inputEdit[0].official_price).toBe(70)
      expect(inputEdit[0].reserve_per_second).toBe(1.5)
      await wrapper.setProps({ modelValue: inputEdit })
      await wrapper.get('[data-output-discount]').setValue('6')
      const outputEdit = wrapper.emitted('update:modelValue')!.at(-1)![0] as VedioPrice[]
      expect(outputEdit[0].output_price).toBe(42)
      expect(outputEdit[0].price).toBe(49)
      expect(original.price).toBe(56)
      await wrapper.setProps({ modelValue: [{ ...outputEdit[0], price: 35 }] })
      expect((wrapper.get('[data-input-discount]').element as HTMLInputElement).value).toBe('5')
    } finally { wrapper.unmount() }
  })

  it('lets an admin remove references without changing selling prices and clears token-only metadata on unit changes', async () => {
    const price: VedioPrice = { unit: 'token', price: 56, output_price: 56, official_price: 70, official_output_price: 70, reserve_per_second: 1.5 }
    const wrapper = mount(VedioPricingEditor, { props: { modelValue: [price] } })
    try {
      await wrapper.get('[data-official-price]').setValue('')
      const cleared = wrapper.emitted('update:modelValue')!.at(-1)![0] as VedioPrice[]
      expect(cleared[0].official_price).toBeUndefined()
      expect(cleared[0].price).toBe(56)
      await wrapper.setProps({ modelValue: cleared })
      expect(wrapper.get('[data-input-discount]').attributes('disabled')).toBeDefined()
      await wrapper.findAll('select').find(select => select.text().includes('每百万 Token'))!.setValue('request')
      const changed = wrapper.emitted('update:modelValue')!.at(-1)![0] as VedioPrice[]
      expect(changed[0].unit).toBe('request')
      expect(changed[0].price).toBe(56)
      expect(changed[0].official_output_price).toBeUndefined()
      expect(changed[0].reserve_per_second).toBeUndefined()
    } finally { wrapper.unmount() }
  })
})
