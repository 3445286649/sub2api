/**
 * Shared constants and types for payment provider management.
 */

// --- Types ---

export interface ConfigFieldDef {
  key: string
  label: string
  sensitive: boolean
  optional?: boolean
  clearable?: boolean
  defaultValue?: string
  hintKey?: string
  options?: TypeOption[]
}

export interface TypeOption {
  value: string
  label: string
  [key: string]: unknown
}

export interface EasyPayCustomMethod {
  type: string
  upstreamType: string
  displayName: string
}

/** Callback URL paths for a provider. */
export interface CallbackPaths {
  notifyUrl?: string
  returnUrl?: string
}

// --- Constants ---

/** Maps provider key → available payment types. */
export const PROVIDER_SUPPORTED_TYPES: Record<string, string[]> = {
  easypay: ['alipay', 'wxpay'],
  zhifufm: ['alipay', 'wxpay'],
  jianpay: ['alipay', 'wxpay'],
  alipay: ['alipay'],
  wxpay: ['wxpay'],
  stripe: ['card', 'alipay', 'wxpay', 'link'],
  airwallex: ['airwallex'],
  usdt_bsc: ['usdt_bsc'],
  bepusdt: ['usdt_gateway'],
  gateway_fiat: ['alipay', 'wxpay'],
  loucer: ['alipay','wxpay','usdt_gateway'],
}

/** Available payment modes for EasyPay providers. */
export const EASYPAY_PAYMENT_MODES = ['qrcode', 'popup'] as const

/** Fixed display order for user-facing payment methods */
export const METHOD_ORDER = ['alipay', 'alipay_direct', 'wxpay', 'wxpay_direct', 'stripe', 'airwallex', 'usdt_bsc', 'usdt_gateway'] as const

export function isBuiltInAlipayMethod(type: string): boolean {
  return type === 'alipay' || type === 'alipay_direct'
}

export function isBuiltInWxpayMethod(type: string): boolean {
  return type === 'wxpay' || type === 'wxpay_direct'
}

/** Payment mode constants */
export const PAYMENT_MODE_QRCODE = 'qrcode'
export const PAYMENT_MODE_POPUP = 'popup'
/** Alipay-only: skip FACE_TO_FACE_PAYMENT precreate and open the Alipay
 * checkout page in a new tab instead. Backend `alipay.go` matches on this
 * literal (case-insensitive); other values fall back to the default
 * precreate→pagepay flow. */
export const PAYMENT_MODE_REDIRECT = 'redirect'

export const PAYMENT_CURRENCY_OPTIONS: TypeOption[] = [
  { value: 'CNY', label: 'CNY' },
  { value: 'HKD', label: 'HKD' },
  { value: 'USD', label: 'USD' },
  { value: 'EUR', label: 'EUR' },
  { value: 'GBP', label: 'GBP' },
  { value: 'AUD', label: 'AUD' },
  { value: 'CAD', label: 'CAD' },
  { value: 'SGD', label: 'SGD' },
  { value: 'JPY', label: 'JPY' },
  { value: 'KRW', label: 'KRW' },
  { value: 'NZD', label: 'NZD' },
]

// 与后端当前集成的 stripe-go v85.0.0 的 stripe.APIVersion 保持一致。
export const STRIPE_SDK_API_VERSION = '2026-03-25.dahlia'

/** Preferred popup size for payment gateways. Alipay's standard checkout
 * (QR + account login panel) needs ~1200×900 to render without any scrolling. */
const PAYMENT_POPUP_PREFERRED_WIDTH = 1250
const PAYMENT_POPUP_PREFERRED_HEIGHT = 900

/** Build a window.open features string sized to fit within the current screen
 * while preferring the above dimensions. Centers the popup on the available
 * work area so nothing is clipped on smaller laptop displays. */
export function getPaymentPopupFeatures(): string {
  const screen = typeof window !== 'undefined' ? window.screen : null
  const availW = screen?.availWidth ?? PAYMENT_POPUP_PREFERRED_WIDTH
  const availH = screen?.availHeight ?? PAYMENT_POPUP_PREFERRED_HEIGHT
  const width = Math.min(PAYMENT_POPUP_PREFERRED_WIDTH, availW - 40)
  const height = Math.min(PAYMENT_POPUP_PREFERRED_HEIGHT, availH - 40)
  const left = Math.max(0, Math.floor((availW - width) / 2))
  const top = Math.max(0, Math.floor((availH - height) / 2))
  return `width=${width},height=${height},left=${left},top=${top},scrollbars=yes,resizable=yes`
}

/** Webhook paths for each provider (relative to origin). */
export const WEBHOOK_PATHS: Record<string, string> = {
  easypay: '/api/v1/payment/webhook/easypay',
  zhifufm: '/api/v1/payment/webhook/zhifufm',
  jianpay: '/api/v1/payment/webhook/jianpay',
  alipay: '/api/v1/payment/webhook/alipay',
  wxpay: '/api/v1/payment/webhook/wxpay',
  stripe: '/api/v1/payment/webhook/stripe',
  airwallex: '/api/v1/payment/webhook/airwallex',
  bepusdt: '/api/v1/payment/webhook/bepusdt',
  gateway_fiat: '/api/v1/payment/webhook/gateway-fiat',
}

export const RETURN_PATH = '/payment/result'

/** Fixed callback paths per provider — displayed as read-only after base URL. */
export const PROVIDER_CALLBACK_PATHS: Record<string, CallbackPaths> = {
  easypay: { notifyUrl: WEBHOOK_PATHS.easypay, returnUrl: RETURN_PATH },
  zhifufm: { notifyUrl: WEBHOOK_PATHS.zhifufm, returnUrl: RETURN_PATH },
  jianpay: { notifyUrl: WEBHOOK_PATHS.jianpay, returnUrl: RETURN_PATH },
  alipay: { notifyUrl: WEBHOOK_PATHS.alipay, returnUrl: RETURN_PATH },
  wxpay: { notifyUrl: WEBHOOK_PATHS.wxpay },
  // stripe: 不需要回调 URL 配置，Webhook 单独配置。
  // airwallex: 不需要回调 URL 配置，Webhook 在空中云汇后台配置。
}

/** Per-provider config fields (excludes notifyUrl/returnUrl which are handled separately). */
export const PROVIDER_CONFIG_FIELDS: Record<string, ConfigFieldDef[]> = {
 loucer: [
 { key: "apiUrl", label:"平台地址", sensitive:false },
 { key: "merchantId", label:"商户号", sensitive:false },
 { key: "keyId", label:"密钥编号", sensitive:false },
 { key: "apiSecret", label:"接口密钥", sensitive:true },
 { key: "callbackSecret", label:"通知密钥", sensitive:true },
 ],
  gateway_fiat: [
    { key: 'apiUrl', label: 'API URL', sensitive: false },
    { key: 'merchantId', label: 'Merchant ID', sensitive: false },
    { key: 'keyId', label: 'Key ID', sensitive: false },
    { key: 'channelMethod', label: 'Channel method', sensitive: false, options: [
      { value: 'alipay_qr', label: '支付宝扫码' },
      { value: 'alipay_web', label: '支付宝网页' },
      { value: 'alipay_wap', label: '支付宝手机' },
      { value: 'wx_native', label: '微信 Native' },
      { value: 'wx_h5', label: '微信 H5' },
      { value: 'wx_jsapi', label: '微信 JSAPI' },
      { value: 'jianpay_alipay', label: '简付 支付宝' },
      { value: 'jianpay_wxpay', label: '简付 微信' },
      { value: 'zhifufm_alipay', label: 'FM 支付宝' },
      { value: 'zhifufm_wxpay', label: 'FM 微信' },
    ] },
    { key: 'wxAppId', label: 'WeChat JSAPI AppID', sensitive: false, optional: true },
    { key: 'apiSecret', label: 'API secret', sensitive: true },
    { key: 'callbackSecret', label: 'Callback secret', sensitive: true },
  ],
  jianpay: [
    { key: 'clientNo', label: '', sensitive: false },
    { key: 'merchantKey', label: '', sensitive: true },
    { key: 'apiBase', label: '', sensitive: false, defaultValue: 'https://jpay.hzjianban.com', hintKey: 'admin.settings.payment.jianpayGatewayHint' },
    { key: 'verifyAfterCallback', label: '', sensitive: false, defaultValue: 'true', hintKey: 'admin.settings.payment.jianpayVerifyHint', options: [{ value: 'true', label: 'On' }, { value: 'false', label: 'Off' }] },
  ],
  bepusdt: [
    { key: 'apiUrl', label: 'API URL', sensitive: false },
    { key: 'merchantId', label: 'Merchant ID', sensitive: false },
    { key: 'keyId', label: 'Key ID', sensitive: false },
    { key: 'apiSecret', label: '', sensitive: true },
    { key: 'callbackSecret', label: '', sensitive: true },
  ],
  zhifufm: [
    { key: 'pid', label: '', sensitive: false },
    { key: 'pkey', label: '', sensitive: true },
    { key: 'apiBase', label: '', sensitive: false, hintKey: 'admin.settings.payment.fmCheckoutHint' },
    { key: 'queryBase', label: '', sensitive: false, hintKey: 'admin.settings.payment.fmQueryBaseHint' },
    { key: 'verifyAfterCallback', label: '', sensitive: false, defaultValue: 'true', hintKey: 'admin.settings.payment.fmVerifyHint', options: [{ value: 'true', label: 'On' }, { value: 'false', label: 'Off' }] },
    { key: 'cidAlipay', label: '', sensitive: false, optional: true },
    { key: 'cidWxpay', label: '', sensitive: false, optional: true },
  ],
  easypay: [
    { key: 'pid', label: 'PID', sensitive: false },
    { key: 'pkey', label: 'PKey', sensitive: true },
    { key: 'apiBase', label: '', sensitive: false },
    {
      key: 'refundSuccessCode', label: '', sensitive: false, defaultValue: '1',
      hintKey: 'admin.settings.payment.field_refundSuccessCodeHint',
      options: [{ value: '1', label: '1' }, { value: '0', label: '0' }],
    },
    { key: 'cidAlipay', label: '', sensitive: false, optional: true },
    { key: 'cidWxpay', label: '', sensitive: false, optional: true },
  ],
  alipay: [
    { key: 'appId', label: 'App ID', sensitive: false },
    { key: 'privateKey', label: '', sensitive: true },
    { key: 'publicKey', label: '', sensitive: true },
  ],
  wxpay: [
    { key: 'appId', label: 'App ID', sensitive: false },
    { key: 'mchId', label: '', sensitive: false },
    { key: 'privateKey', label: '', sensitive: true },
    { key: 'apiV3Key', label: '', sensitive: true },
    { key: 'certSerial', label: '', sensitive: false },
    { key: 'publicKey', label: '', sensitive: true },
    { key: 'publicKeyId', label: '', sensitive: false },
  ],
  stripe: [
    { key: 'secretKey', label: '', sensitive: true },
    { key: 'publishableKey', label: '', sensitive: false },
    { key: 'webhookSecret', label: '', sensitive: true },
    { key: 'currency', label: '', sensitive: false, defaultValue: 'CNY', hintKey: 'admin.settings.payment.field_paymentCurrencyHint', options: PAYMENT_CURRENCY_OPTIONS },
  ],
  airwallex: [
    { key: 'clientId', label: '', sensitive: false },
    { key: 'apiKey', label: '', sensitive: true },
    { key: 'webhookSecret', label: '', sensitive: true },
    { key: 'apiBase', label: '', sensitive: false, defaultValue: 'https://api.airwallex.com/api/v1', hintKey: 'admin.settings.payment.field_airwallexApiBaseHint' },
    { key: 'countryCode', label: '', sensitive: false, defaultValue: 'CN' },
    { key: 'currency', label: '', sensitive: false, defaultValue: 'CNY', hintKey: 'admin.settings.payment.field_paymentCurrencyHint', options: PAYMENT_CURRENCY_OPTIONS },
    { key: 'accountId', label: '', sensitive: false, optional: true, clearable: true, hintKey: 'admin.settings.payment.field_accountIdHint' },
  ],
  usdt_bsc: [
    { key: 'receiveAddress', label: '', sensitive: false, hintKey: 'admin.settings.payment.field_usdtReceiveAddressHint' },
    { key: 'rateMode', label: '', sensitive: false, defaultValue: 'auto', hintKey: 'admin.settings.payment.field_usdtRateModeHint', options: [
      { value: 'auto', label: 'Auto' },
      { value: 'manual', label: 'Manual' },
    ] },
    { key: 'cnyPerUsdt', label: '', sensitive: false, defaultValue: '7.2', hintKey: 'admin.settings.payment.field_usdtCnyPerUsdtHint' },
    { key: 'rateApiUrl', label: '', sensitive: false, optional: true, defaultValue: '', hintKey: 'admin.settings.payment.field_usdtRateApiUrlHint' },
    { key: 'rateJSONPath', label: '', sensitive: false, optional: true, defaultValue: 'tether.cny', hintKey: 'admin.settings.payment.field_usdtRateJSONPathHint' },
    { key: 'rateCacheSeconds', label: '', sensitive: false, optional: true, defaultValue: '300', hintKey: 'admin.settings.payment.field_usdtRateCacheSecondsHint' },
    { key: 'rateFallbackToManual', label: '', sensitive: false, optional: true, defaultValue: 'true', hintKey: 'admin.settings.payment.field_usdtRateFallbackToManualHint', options: [
      { value: 'true', label: 'Enabled' },
      { value: 'false', label: 'Disabled' },
    ] },
    { key: 'confirmations', label: '', sensitive: false, defaultValue: '20', hintKey: 'admin.settings.payment.field_usdtConfirmationsHint' },
    { key: 'rpcUrl', label: '', sensitive: false, optional: true, defaultValue: 'https://1rpc.io/bnb', hintKey: 'admin.settings.payment.field_usdtRpcUrlHint' },
    { key: 'bscscanApiKey', label: '', sensitive: true, optional: true, clearable: true, hintKey: 'admin.settings.payment.field_usdtBscscanApiKeyHint' },
    { key: 'bscscanApiBase', label: '', sensitive: false, optional: true, defaultValue: 'https://api.bscscan.com/api', hintKey: 'admin.settings.payment.field_usdtBscscanApiBaseHint' },
    { key: 'tokenContract', label: '', sensitive: false, optional: true, defaultValue: '0x55d398326f99059ff775485246999027b3197955', hintKey: 'admin.settings.payment.field_usdtTokenContractHint' },
  ],
}

// --- Helpers ---

/** Resolve type label for display. */
export function resolveTypeLabel(
  typeVal: string,
  _providerKey: string,
  allTypes: TypeOption[],
  _redirectLabel: string,
): TypeOption {
  return allTypes.find(pt => pt.value === typeVal) || { value: typeVal, label: typeVal }
}

/** Get available type options for a provider key. */
export function getAvailableTypes(
  providerKey: string,
  allTypes: TypeOption[],
  redirectLabel: string,
): TypeOption[] {
  const types = PROVIDER_SUPPORTED_TYPES[providerKey] || []
  return types.map(t => resolveTypeLabel(t, providerKey, allTypes, redirectLabel))
}

export function parseEasyPayCustomMethods(raw: string | undefined): EasyPayCustomMethod[] {
  if (!raw || !raw.trim()) return []
  try {
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .map(item => ({
        type: String(item?.type || '').trim(),
        upstreamType: String(item?.upstreamType || '').trim(),
        displayName: String(item?.displayName || '').trim(),
      }))
      .filter(item => item.type && item.upstreamType)
  } catch {
    return []
  }
}

export function serializeEasyPayCustomMethods(methods: EasyPayCustomMethod[]): string {
  const clean = methods
    .map(method => ({
      type: method.type.trim(),
      upstreamType: method.upstreamType.trim(),
      displayName: method.displayName.trim(),
    }))
    .filter(method => method.type && method.upstreamType)
  return clean.length ? JSON.stringify(clean) : ''
}

/** Extract base URL from a full callback URL by removing the known path suffix. */
export function extractBaseUrl(fullUrl: string, path: string): string {
  if (!fullUrl) return ''
  if (fullUrl.endsWith(path)) return fullUrl.slice(0, -path.length)
  // Fallback: try to extract origin
  try { return new URL(fullUrl).origin } catch { return fullUrl }
}
