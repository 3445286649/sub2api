import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import VedioPriceList from '../VedioPriceList.vue'

describe('Vedio media selling prices', () => {
  it('estimates seconds using the selling multiplier', async () => {
    const w = mount(VedioPriceList, { props: { prices: [{ unit: 'second', price: 0.2, resolution: '1080p' }], rate: 1.5 } })
    expect(w.text()).toContain('$0.3 / 秒')
    expect(w.text()).toContain('预计 $1.5')
    await w.get('input').setValue(10)
    expect(w.text()).toContain('预计 $3')
    w.unmount()
  })
  it('shows the price for both songs and token escrow', () => {
    const music = mount(VedioPriceList, { props: { prices: [{ unit: 'item', price: 0.25 }], rate: 2, music: true } })
    expect(music.text()).toContain('一次生成两首，预计 $1')
    music.unmount()
    const token = mount(VedioPriceList, { props: { prices: [{ unit: 'token', price: 1, output_price: 2, max_cost: 5 }], rate: 1.5 } })
    expect(token.text()).toContain('输出 $3')
    expect(token.text()).toContain('预留上限 $7.5')
    token.unmount()
  })
})
