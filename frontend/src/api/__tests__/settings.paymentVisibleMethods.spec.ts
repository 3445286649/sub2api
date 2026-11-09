import { describe, expect, it } from 'vitest'

import {
  getPaymentVisibleMethodSourceOptions,
  normalizePaymentVisibleMethodSource,
} from '@/api/admin/settings'

describe('admin settings payment visible method helpers', () => {
  it('normalizes aliases into canonical source keys per visible method', () => {
    expect(normalizePaymentVisibleMethodSource('alipay', 'official')).toBe('official_alipay')
    expect(normalizePaymentVisibleMethodSource('alipay', 'alipay_direct')).toBe('official_alipay')
    expect(normalizePaymentVisibleMethodSource('alipay', 'easypay')).toBe('easypay_alipay')
    expect(normalizePaymentVisibleMethodSource('alipay', 'zhifufm')).toBe('zhifufm_alipay')
    expect(normalizePaymentVisibleMethodSource('wxpay', 'zhifufm')).toBe('zhifufm_wxpay')
    expect(normalizePaymentVisibleMethodSource('alipay', 'zhifufm_wxpay')).toBe('')
    expect(normalizePaymentVisibleMethodSource('alipay', 'jianpay')).toBe('jianpay_alipay')
    expect(normalizePaymentVisibleMethodSource('wxpay', 'jianpay')).toBe('jianpay_wxpay')
    expect(normalizePaymentVisibleMethodSource('alipay', 'jianpay_wxpay')).toBe('')
    expect(normalizePaymentVisibleMethodSource('alipay', 'gateway_fiat')).toBe('gateway_fiat_alipay')
    expect(normalizePaymentVisibleMethodSource('wxpay', 'gateway_fiat')).toBe('gateway_fiat_wxpay')
    expect(normalizePaymentVisibleMethodSource('alipay', 'loucer')).toBe('loucer')
    expect(normalizePaymentVisibleMethodSource('wxpay', 'loucer')).toBe('loucer')

    expect(normalizePaymentVisibleMethodSource('wxpay', 'official')).toBe('official_wxpay')
    expect(normalizePaymentVisibleMethodSource('wxpay', 'wechat')).toBe('official_wxpay')
    expect(normalizePaymentVisibleMethodSource('wxpay', 'easypay')).toBe('easypay_wxpay')
  })

  it('rejects unknown or cross-method source values', () => {
    expect(normalizePaymentVisibleMethodSource('alipay', 'official_wxpay')).toBe('')
    expect(normalizePaymentVisibleMethodSource('wxpay', 'official_alipay')).toBe('')
    expect(normalizePaymentVisibleMethodSource('alipay', 'gateway_fiat_wxpay')).toBe('')
    expect(normalizePaymentVisibleMethodSource('alipay', 'unknown')).toBe('')
    expect(normalizePaymentVisibleMethodSource('wxpay', null)).toBe('')
  })

  it('exposes method-scoped source options instead of arbitrary strings', () => {
    expect(getPaymentVisibleMethodSourceOptions('alipay')).toEqual([
      {
        value: '',
        labelZh: '未配置',
        labelEn: 'Not configured',
      },
      {
        value: 'official_alipay',
        labelZh: '支付宝官方',
        labelEn: 'Official Alipay',
      },
      {
        value: 'easypay_alipay',
        labelZh: '易支付支付宝',
        labelEn: 'EasyPay Alipay',
      },
      { value: 'zhifufm_alipay', labelZh: '支付FM 支付宝', labelEn: 'FM Alipay' },
      { value: 'jianpay_alipay', labelZh: '简付 支付宝', labelEn: 'JianPay Alipay' },
      { value: 'loucer', labelZh: 'Loucer收款平台', labelEn: 'Loucer Payment Platform' },
      { value: 'gateway_fiat_alipay', labelZh: '聚合网关 支付宝', labelEn: 'Gateway Alipay' },
    ])

    expect(getPaymentVisibleMethodSourceOptions('wxpay')).toEqual([
      {
        value: '',
        labelZh: '未配置',
        labelEn: 'Not configured',
      },
      {
        value: 'official_wxpay',
        labelZh: '微信官方',
        labelEn: 'Official WeChat Pay',
      },
      {
        value: 'easypay_wxpay',
        labelZh: '易支付微信',
        labelEn: 'EasyPay WeChat Pay',
      },
      { value: 'zhifufm_wxpay', labelZh: '支付FM 微信', labelEn: 'FM WeChat Pay' },
      { value: 'jianpay_wxpay', labelZh: '简付 微信', labelEn: 'JianPay WeChat Pay' },
      { value: 'loucer', labelZh: 'Loucer收款平台', labelEn: 'Loucer Payment Platform' },
      { value: 'gateway_fiat_wxpay', labelZh: '聚合网关 微信', labelEn: 'Gateway WeChat Pay' },
    ])
  })
})
