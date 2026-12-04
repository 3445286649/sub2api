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

## Browser return recovery

New fiat orders persist a per-order HTTPS `return_url` in their immutable creation
snapshot, including the original site, order ID and signed `resume_token`.
Retries reuse that exact URL. The merchant API signature and request digest cover
it; a nonempty URL is appended as the final newline-delimited digest component.
Absent URLs retain the legacy digest. Existing orders are not rewritten.

FM, JianPay and official Alipay page/WAP channels receive this URL instead of the
static channel fallback. SubAPI selects the return origin from its deployment
allowlist. The gateway accepts a target only in an authenticated merchant create
request, validates HTTPS/size/no credentials/no fragment, and never fetches it or
accepts an unauthenticated redirect target.

The result page uses server state, not upstream `TRADE_SUCCESS`, and preserves
recovery on query errors. Unknown results retry at most 15 times after the initial
lookup, with a manual retry and an instruction not to pay twice. A legacy gateway
trade number can resolve only through the authenticated owner's fiat orders;
anonymous lookup remains restricted to the original SubAPI order number.

Rollout order: update the gateway first, then SubAPI. Older gateways reject the
new JSON field. No database schema change is required. Rollback must retain
support for the extended digest until orders created with `return_url` finish;
do not roll back to a binary that computes only the old digest for new orders.

## FM RSA effective expiry

Generic `method=alipay` orders may resolve to `channel=zhifufm_rsa`. RSA and FM
keys remain gateway responsibilities; SubAPI continues to use Merchant v2 HMAC.
RSA is not accepted for WeChat, direct RSA methods or official-channel refunds.

The original `gateway_fiat.create_request` and `request_digest` stay immutable.
An authenticated create/query result binds `gateway_fiat.resolved_order` with
the gateway order ID, channel, creation time and effective expiry. RSA requires
at least 100 fen and UTC timestamps with second precision, with
`created_at < expires_at <= min(original expiry, created_at + 15 minutes)`.
Other channels still require the original expiry. Comparisons use parsed times;
there is no current-time check that would prevent historical reconciliation.

`PaymentOrder.ExpiresAt` and API responses use the effective expiry. Retries
replay the original request, including its return URL and token. All later
proofs must match the first resolved identity and times exactly. Missing create
responses can be recovered by querying the original merchant order number;
callbacks also require signature, nonce and matching active-query evidence.

Binding and cancellation merge the latest snapshot under a database row lock.
Identical proofs do not update `updated_at`, preserving fulfillment leases and
expiry grace windows. First binding also retains the existing status timestamp.
Late creation responses do not overwrite terminal states
or return new payment entry points. Existing intent snapshots without a resolved
order bind on first verification; pre-intent legacy callbacks retain strict
transaction/expiry matching and cannot acquire an RSA identity.

Run provider and service tests from `backend`:

```powershell
go test ./internal/payment/provider -run GatewayFiat -count=1
go test -tags=unit ./internal/service -run 'GatewayFiat|Gateway.*Fiat' -count=1
```

`TestGatewayFiatPostgres*` additionally uses the existing
`SUBAPI_BEPUSDT_TEST_DSN` fixture helper. Point it only to a dedicated temporary
PostgreSQL database whose name contains `fixture`; each test creates and drops
its own schema. These tests cover conflicting first bindings, row-lock snapshot
merges, concurrent callbacks and exactly-once fulfillment. They make no real
payment requests. Production deployment, routing changes and a user-paid
end-to-end test are separate rollout steps. Once RSA orders exist, rollback
binaries must retain RSA channel and effective-expiry compatibility.
