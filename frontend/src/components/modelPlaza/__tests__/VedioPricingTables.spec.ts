import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import type { PlazaModel } from '@/api/modelPlaza'
import type { VedioPrice } from '@/api/admin/channels'
import VedioPricingTables from '../VedioPricingTables.vue'

function model(name: string, prices: VedioPrice[]): PlazaModel {
  return {
    name, platform: 'vedio', official_pricing: null,
    pricing: {
      billing_mode: 'request', media_prices: prices, intervals: [],
      input_price: null, output_price: null, cache_write_price: null, cache_read_price: null,
      image_input_price: null, image_output_price: null, per_request_price: null
    }
  }
}
function mountModels(models: PlazaModel[], rate = 1) {
  return mount(VedioPricingTables, {
    props: { entries: models.map(model => ({ model, rate })) },
    global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] }
  })
}

describe('Vedio pricing tables for users', () => {
  it('separates reference-video scenarios and sorts each by resolution, with token inputs and outputs in columns', () => {
    const prices: VedioPrice[] = [
      { unit: 'token', resolution: '1080p', reference_video: false, price: 56, output_price: 60, reserve_per_second: 1 },
      { unit: 'token', resolution: '720p', reference_video: true, price: 30, output_price: 40, reserve_per_second: 2 },
      { unit: 'token', resolution: '480p', reference_video: false, price: 50, output_price: 55, reserve_per_second: 0.5 },
      { unit: 'token', resolution: '480p', reference_video: true, price: 20, output_price: 25, reserve_per_second: 1 },
      { unit: 'token', resolution: '720p', reference_video: false, price: 52, output_price: 57, reserve_per_second: 0.7 }
    ]
    const before = structuredClone(prices)
    const wrapper = mountModels([model('seedance-2.5', prices)], 1.5)
    try {
      const blocks = wrapper.findAll('tbody')
      expect(blocks).toHaveLength(2)
      expect(blocks[0].find('td').text()).toContain('上传参考视频')
      expect(blocks[0].find('td').text()).not.toContain('不上传')
      expect(blocks[1].find('td').text()).toContain('不上传参考视频')
      expect(blocks[0].find('td').attributes('rowspan')).toBe('2')
      expect(blocks[1].find('td').attributes('rowspan')).toBe('3')
      const resolutions = blocks.map(block => block.findAll('tr').map((tr, i) => tr.findAll('td')[i === 0 ? 1 : 0].text()))
      expect(resolutions).toEqual([['480p', '720p'], ['480p', '720p', '1080p']])
      expect(wrapper.findAll('thead th').map(th => th.text())).toEqual(['模型', '清晰度 / 规格', '输入', '输出', '费用预留', '折扣倍率'])
      const cells = blocks[0].find('tr').findAll('td')
      expect(cells[2].text()).toBe('$30.00')
      expect(cells[3].text()).toBe('$37.50')
      expect(cells[4].text()).toBe('$1.50 / 秒')
      expect(prices).toEqual(before)
      expect(wrapper.findAll('input, select, button, textarea, [contenteditable]')).toHaveLength(0)
    } finally { wrapper.unmount() }
  })

  it('separates video, audio and image models, then vendors and billing units', () => {
    const perCall: VedioPrice[] = [{ unit: 'request', price: 1 }]
    const wrapper = mountModels([
      model('seedream-5.0', perCall), model('suno-music', perCall), model('kling-o3', perCall),
      model('wan-3.0', [{ unit: 'second', resolution: '720P', price: 0.5 }]),
      model('seedance-2.5', [{ unit: 'token', price: 56, output_price: 56, max_cost: 5 }]),
      model('seedance-2.5-value', [{ unit: 'second', price: 0.7 }])
    ])
    try {
      expect(wrapper.findAll('h3').map(h => h.text())).toEqual(['视频模型', '音频模型', '图片模型'])
      expect(wrapper.findAll('h4').map(h => h.text())).toEqual(['Seedance · 字节跳动', 'Wan · 通义万相', 'Kling · 可灵', 'Suno', 'Seedream · 字节跳动'])
      expect(wrapper.findAll('table')).toHaveLength(6)
      const tables = wrapper.findAll('table').map(table => table.text())
      expect(tables.filter(text => text.includes('seedance-2.5'))).toHaveLength(2)
      expect(tables.every(text => !(text.includes('suno-music') && text.includes('seedream')))).toBe(true)
      expect(wrapper.text()).not.toContain('官方价格')
      expect(wrapper.text()).not.toMatch(/估算|预计/)
    } finally { wrapper.unmount() }
  })

  it('orders 720p, 1080p, 2K and 4K naturally and retains duration/version variants', () => {
    const wrapper = mountModels([model('seedance-2.0-value', [
      { unit: 'second', resolution: '4k', price: 0.7 },
      { unit: 'second', resolution: '2K', price: 0.7 },
      { unit: 'second', resolution: '1080p', price: 0.6, duration: 5, version: 'v2' },
      { unit: 'second', resolution: '720P', price: 0.5 }
    ])])
    try {
      const rows = wrapper.findAll('tbody tr')
      expect(rows.map((row, i) => row.findAll('td')[i === 0 ? 1 : 0].text())).toEqual(['720P', '1080p5 秒 · v2', '2K', '4k'])
      expect(rows).toHaveLength(4)
      expect(wrapper.findAll('tbody')).toHaveLength(1)
      expect(wrapper.text()).not.toMatch(/不上传参考视频|上传参考视频/)
    } finally { wrapper.unmount() }
  })

  it('distinguishes missing prices from free prices and keeps unpriced models visible', () => {
    const wrapper = mountModels([
      model('suno-music', [{ unit: 'token', price: 0, max_cost: 1 }]),
      model('video-new', [])
    ])
    try {
      const token = wrapper.findAll('table').find(table => table.text().includes('suno-music'))!
      expect(token.findAll('tbody td')[2].text()).toBe('$0.00')
      expect(token.findAll('tbody td')[3].text()).toBe('-')
      expect(wrapper.text()).toContain('价格暂未公布')
      expect(wrapper.text()).toContain('其他视频模型')
    } finally { wrapper.unmount() }
  })
})
