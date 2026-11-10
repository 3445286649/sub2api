package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/google/uuid"
)

// The platform is configured once. The service binds an immutable per-order
// fiat or crypto adapter before it invokes any money-moving operation.
type Loucer struct{}

func NewLoucer(id string, config map[string]string) (*Loucer, error) {
	cfg := make(map[string]string, len(config)+1)
	for k, v := range config {
		cfg[k] = v
	}
	cfg["channelMethod"] = "alipay"
	if _, err := NewGatewayFiat(id, cfg); err != nil {
		return nil, err
	}
	for _, key := range []string{"alipayMode", "wxpayMode", "usdt_gatewayMode"} {
		if cfg[key] != "" && cfg[key] != "qrcode" && cfg[key] != "popup" {
			return nil, errors.New("platform presentation must be qrcode or popup")
		}
	}
	if config["allowedNetworks"] != "" && len(BepusdtNetworks(config)) == 0 {
		return nil, errors.New("platform requires a supported USDT network")
	}
	return &Loucer{}, nil
}
func (*Loucer) Name() string        { return "Loucer收款平台" }
func (*Loucer) ProviderKey() string { return payment.ProviderLoucer }
func (*Loucer) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{payment.TypeAlipay, payment.TypeWxpay, payment.TypeUSDTGateway}
}
func (*Loucer) CreatePayment(context.Context, payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	return nil, errors.New("platform payment requires a bound order adapter")
}
func (*Loucer) QueryOrder(context.Context, string) (*payment.QueryOrderResponse, error) {
	return nil, errors.New("platform query requires a bound order adapter")
}
func (*Loucer) VerifyNotification(context.Context, string, map[string]string) (*payment.PaymentNotification, error) {
	return nil, errors.New("platform notification requires a bound order adapter")
}
func (*Loucer) Refund(context.Context, payment.RefundRequest) (*payment.RefundResponse, error) {
	return nil, errors.New("platform refund requires a bound order adapter")
}

func createPlatformCashier(ctx context.Context, base *url.URL, merchant, key, secret string, client *http.Client, order, kind string) (string, error) {
	body, _ := json.Marshal(map[string]string{"out_trade_no": order, "kind": kind})
	const path = "/api/v2/merchant/cashier"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String()+path, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	ts, nonce := strconv.FormatInt(time.Now().Unix(), 10), uuid.NewString()
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Merchant-Id", merchant)
	request.Header.Set("X-Key-Id", key)
	request.Header.Set("X-Timestamp", ts)
	request.Header.Set("X-Nonce", nonce)
	request.Header.Set("X-Signature", BepusdtSignature(secret, merchant, key, http.MethodPost, path, ts, nonce, body))
	response, err := client.Do(request)
	if err != nil {
		return "", errors.New("platform cashier unavailable; query the original order")
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	var result struct {
		Path string `json:"path"`
	}
	if err != nil || len(raw) > 4096 || response.StatusCode != 200 || json.Unmarshal(raw, &result) != nil || !strings.HasPrefix(result.Path, "/pay/") {
		return "", errors.New("platform cashier response is invalid")
	}
	parsed, err := url.Parse(result.Path)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.RawQuery != "" || parsed.Fragment != "" || strings.Contains(parsed.Path, "..") {
		return "", errors.New("platform cashier path is invalid")
	}
	return base.Scheme + "://" + base.Host + result.Path, nil
}

func (p *Bepusdt) Cashier(ctx context.Context, outTradeNo string) (string, error) {
	return createPlatformCashier(ctx, p.baseURL, p.merchantID, p.keyID, p.apiSecret, p.client, outTradeNo, "crypto")
}
