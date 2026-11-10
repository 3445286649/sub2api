# Gateway fiat provider

The `gateway_fiat` provider uses the Merchant v2 HMAC identity and the fiat
order API. Create one provider instance per visible payment method. Its
`channelMethod` must match the instance's single supported type (`alipay` or
`wxpay`); configure the corresponding visible payment source to
`gateway_fiat_alipay` or `gateway_fiat_wxpay`. New instances start disabled.

Configuration fields: `apiUrl`, `merchantId`, `keyId`, `apiSecret`,
`callbackSecret`, `channelMethod`. For `wx_jsapi`, also set `wxAppId` to the
same AppID as SubAPI's WeChat OAuth. Use the gateway's fixed
`BEP_V2_FIAT_CALLBACK_URL` pointing to
`/api/v1/payment/webhook/gateway-fiat`; its callback must be served over HTTPS.
The gateway and SubAPI must agree on merchant/key IDs and both independent
secrets. Do not change identity or secrets on an instance with order history.

The gateway initially accepts one configured merchant identity. The supported
channel methods are `alipay_qr`, `alipay_web`, `alipay_wap`, `wx_native`,
`wx_h5`, `wx_jsapi`, `jianpay_alipay`, `jianpay_wxpay`,
`zhifufm_alipay`, and `zhifufm_wxpay`. Legacy `jianpay` and `zhifufm`
are Alipay aliases. Fiat amounts are exact CNY cents. A stable
`client_request_id` preserves the original local order after an uncertain
creation result. The gateway separately rejects a changed intent for an
existing merchant order number and confirms paid callbacks by querying the
same upstream channel before notifying SubAPI.

Expired local orders are closed only after the gateway validates the original
amount, digest, expiry and gateway order identity and confirms the provider is
closed. The close request is HMAC-signed with an empty body. A payment that wins
the close race is reconciled rather than cancelled. REVIEW, mismatched proof,
unsupported close and unknown close results leave the local order pending.
User/admin cancellation uses the separate HMAC-signed POST
`/api/v2/merchant/fiat/orders/:out_trade_no/cancel` with an empty body and is
available before expiry. Official channels use query/close/query. JianPay/FM
record user cancellation without claiming an upstream close. Responses expose
`user_cancelled` and `upstream_closed` separately. Late payment proof is retained
in `REVIEW` without automatic credit or refund. Expiry still uses `/close` and
requires confirmed upstream closure.

Refund support is administrator-only and full amount only on official
Alipay/WeChat channels. JianPay and FM Pay cannot be automatically refunded.
An uncertain refund retains its fixed refund request ID for subsequent
reconciliation. Do not enable a channel or a SubAPI provider instance until
simulated responses, callback delivery and exact amount checks pass against
the deployment's configuration.
