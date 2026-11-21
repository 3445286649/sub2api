import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh'
import type { PlazaModel, MediaPresentation } from '@/api/modelPlaza'
import type { VedioPrice } from '@/api/admin/channels'
import VedioPricingTables from '../VedioPricingTables.vue'

function model(name: string, prices: VedioPrice[], edition?: MediaPresentation['edition']): PlazaModel {
  return {
    name, platform: 'vedio', official_pricing: null,
    ...(edition ? { presentation: { vendor: '字节跳动', series: 'Seedance', edition } } : {}),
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
  it('labels the six documented Seedance editions once per classification header', () => {
    const groups = [
      { names: ['seedance-2.5', 'seedance-2.5-fast'], title: 'Seedance 2.5 · 官方折扣版', badge: '官方满血版', result: '返回官方结果链接', unit: 'token' as const },
      { names: ['seedance-2.5-value', 'seedance-2.5-fast-value'], title: 'Seedance 2.5 · 官方特价版', badge: '官方特价版', result: '不返回官方结果链接', unit: 'second' as const },
      { names: ['seedance-2.5-relay'], title: 'Seedance 2.5 · 官转折扣版', badge: '官方折扣版', result: '返回官方结果链接', unit: 'token' as const },
      { names: ['seedance-2.5-relay-value'], title: 'Seedance 2.5 · 官转特价版', badge: '官转特价版', result: '不返回官方结果链接', unit: 'second' as const },
      { names: ['seedance-2.0', 'seedance-2.0-fast', 'seedance-2.0-mini'], title: 'Seedance 2.0 · 官方折扣版', badge: '官方满血版', result: '返回官方结果链接', unit: 'token' as const },
      { names: ['seedance-2.0-value', 'seedance-2.0-fast-value', 'seedance-2.0-mini-value'], title: 'Seedance 2.0 · 官方特价版', badge: '官方特价版', result: '不返回官方结果链接', unit: 'second' as const }
    ]
    const editions: NonNullable<MediaPresentation['edition']>[] = [
      { key: 'seedance25Full', badge: 'full', special: false, official_result: true },
      { key: 'seedance25Special', badge: 'special', special: true, official_result: false },
      { key: 'seedance25Relay', badge: 'relay', special: false, official_result: true, face_reference: true },
      { key: 'seedance25RelaySpecial', badge: 'relaySpecial', special: true, official_result: false },
      { key: 'seedance20Full', badge: 'full', special: false, official_result: true },
      { key: 'seedance20Special', badge: 'special', special: true, official_result: false }
    ]
    const wrapper = mountModels(groups.flatMap((group, index) => group.names.map(name => model(name, [
      { unit: group.unit, resolution: '720p', price: 1, output_price: 2, reference_video: true },
      { unit: group.unit, resolution: '480p', price: 1, output_price: 2, reference_video: false }
    ], editions[index]))))
    try {
      const classifications = wrapper.findAll('.media-price-section')
      expect(classifications).toHaveLength(6)
      for (const group of groups) {
        const section = classifications.find(section => section.find('header').text().includes(group.title))!
        expect(section).toBeDefined()
        expect(section.findAll('header')).toHaveLength(1)
        expect(section.find('header').text()).toContain(group.badge)
        expect(section.find('[data-official-result]').text()).toBe(group.result)
        expect(section.find('header').text()).toContain(group.unit === 'token' ? '按 Token 计费' : '按秒计费')
        const modelNames = section.findAll('tbody').map(block => block.find('td div').text())
        expect([...new Set(modelNames)].sort()).toEqual([...group.names].sort())
        expect(section.find('table').text()).not.toMatch(/满血版|特价版|官方结果链接/)
      }
      expect(wrapper.text()).not.toMatch(/自动上传|素材库|公网链接/)
      expect(wrapper.findAll('[data-face-reference]')).toHaveLength(1)
      expect(classifications.find(section => section.find('header').text().includes('官转折扣版'))!.find('[data-face-reference]').text()).toContain('真人参考')
      expect(wrapper.findAll('tbody tr')).toHaveLength(24)
    } finally { wrapper.unmount() }
  })

  it('does not infer official or full editions from token billing or unrecognized model names', () => {
    const wrapper = mountModels([
      model('kling-v3-omni', [{ unit: 'token', price: 7.5, output_price: 7.5 }]),
      model('seedance-future', [{ unit: 'token', price: 1, output_price: 1 }]),
      model('seedance-2.5-value-custom', [{ unit: 'second', price: 1 }])
    ])
    try {
      expect(wrapper.text()).not.toMatch(/官方满血版|官方特价版|官转特价版|官方结果链接/)
      expect(wrapper.findAll('[data-official-result]')).toHaveLength(0)
      expect(wrapper.findAll('tbody')).toHaveLength(3)
    } finally { wrapper.unmount() }
  })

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
      expect(wrapper.findAll('thead th').map(th => th.text())).toEqual(['模型', '清晰度 / 规格', '输入', '输出', '费用预留', '分组倍率'])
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

  it('shows configured official prices to the right and derives each discount from the final selling rate', async () => {
    const prices: VedioPrice[] = [
      { unit: 'token', resolution: '720p', price: 56, output_price: 56, official_price: 70, official_output_price: 70, max_cost: 10 },
      { unit: 'token', resolution: '1080p', price: 35.7, output_price: 21.7, official_price: 51, official_output_price: 31, max_cost: 10 }
    ]
    const wrapper = mountModels([model('seedance-2.5', prices)])
    try {
      const headings = wrapper.findAll('thead th').map(th => th.text())
      expect(headings.indexOf('本站售价')).toBeLessThan(headings.indexOf('官方参考价'))
      expect(wrapper.findAll('[data-official-input]').map(c => c.text())).toEqual(['$70.00', '$51.00'])
      expect(wrapper.findAll('[data-discount]').map(c => c.text())).toEqual(['8折', '7折'])
      await wrapper.setProps({ entries: [{ model: model('seedance-2.5', prices), rate: .5 }] })
      expect(wrapper.findAll('[data-official-input]')[0].text()).toBe('$70.00')
      expect(wrapper.findAll('[data-selling-input]')[0].text()).toBe('$28.00')
      expect(wrapper.findAll('[data-discount]')[0].text()).toBe('4折')
      expect(prices[0].price).toBe(56)
    } finally { wrapper.unmount() }
  })

  it('supports differing input/output discounts, free prices, above-reference rates and absent official prices', () => {
    const wrapper = mountModels([model('seedance-2.5', [
      { unit: 'token', resolution: '480p', price: 56, output_price: 42, official_price: 70, official_output_price: 70 },
      { unit: 'token', resolution: '720p', price: 0, output_price: 0, official_price: 70, official_output_price: 70 },
      { unit: 'token', resolution: '1080p', price: 84, output_price: 70, official_price: 70, official_output_price: 70 },
      { unit: 'token', resolution: '4k', price: 20, output_price: 20 }
    ])])
    try {
      const discounts = wrapper.findAll('[data-discount]').map(c => c.text())
      expect(discounts[0]).toContain('输入 8折')
      expect(discounts[0]).toContain('输出 6折')
      expect(discounts[1]).toBe('免费')
      expect(discounts[2]).toContain('1.2x')
      expect(discounts[2]).toContain('原价')
      expect(discounts[3]).toBe('-')
      expect(wrapper.findAll('[data-official-input]')[3].text()).toBe('-')
      expect(wrapper.findAll('input, select, button')).toHaveLength(0)
    } finally { wrapper.unmount() }
  })
})
