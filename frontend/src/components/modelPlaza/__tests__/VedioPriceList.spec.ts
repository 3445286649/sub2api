import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import VedioPriceList from '../VedioPriceList.vue'
import type { VedioPrice } from '@/api/admin/channels'

function mountPrices(prices: VedioPrice[], rate = 1, music = false) {
  return mount(VedioPriceList, {
    props: { prices, rate, music },
    global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] }
  })
}

describe('Vedio media selling prices', () => {
  it('distinguishes token settlement from escrow, retaining all specifications', () => {
    const w = mountPrices([
      { unit: 'token', price: 56, output_price: 56, reserve_per_second: 1.5, resolution: '720p', reference_video: false },
      { unit: 'token', price: 33.6, output_price: 33.6, max_cost: 5, resolution: '1080p', reference_video: true, duration: 5, version: 'v2' }
    ], 2)
    expect(w.text()).toContain('输入')
    expect(w.text()).toContain('输出')
    expect(w.text()).toContain('$112.00')
    expect(w.text()).toContain('/ 1M Token')
    expect(w.text()).toContain('每秒预留 $3.00，完成后按 Token 结算')
    expect(w.text()).toContain('预留上限 $10.00，完成后按 Token 结算')
    expect(w.text()).toContain('无参考视频')
    expect(w.text()).toContain('含参考视频')
    expect(w.text()).toContain('5 秒')
    expect(w.text()).toContain('v2')
    expect(w.text()).not.toContain('$0.00')
    w.unmount()
  })
  it('displays updated channel prices and selling rates without editable estimates', async () => {
    const w = mountPrices([{ unit: 'second', price: 0.2, resolution: '1080p' }], 1.5)
    expect(w.text()).toContain('$0.30')
    expect(w.text()).toContain('/ 秒')
    expect(w.text()).toContain('1080p')
    expect(w.findAll('input, select, button, textarea, [contenteditable]')).toHaveLength(0)
    expect(w.text()).not.toMatch(/估算|预计/)
    await w.setProps({ rate: 2 })
    expect(w.text()).toContain('$0.40')
    await w.setProps({ prices: [{ unit: 'second', price: 0.35, resolution: '720p' }] })
    expect(w.text()).toContain('$0.70')
    expect(w.text()).not.toContain('1080p')
    w.unmount()
  })
  it('keeps music billed per request and gives per-item prices the correct unit', () => {
    const music = mountPrices([{ unit: 'request', price: 1 }], 1.5, true)
    expect(music.text()).toContain('$1.50')
    expect(music.text()).toContain('/ 次')
    expect(music.text()).not.toMatch(/预计|\$3.00/)
    music.unmount()
    const item = mountPrices([{ unit: 'item', price: 0.25 }], 2, true)
    expect(item.text()).toContain('$0.50')
    expect(item.text()).toContain('/ 首')
    item.unmount()
  })
})
