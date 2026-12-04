package provider

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/google/uuid"
)

const GatewayFiatWebhookPath = "/api/v1/payment/webhook/gateway-fiat"

var gatewayFiatIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type GatewayFiatCreateRequest struct {
	ReturnURL  string `json:"return_url,omitempty"`
	OutTradeNo string `json:"out_trade_no"`
	AmountFen  int64  `json:"amount_fen"`
	Method     string `json:"method"`
	ExpiresAt  string `json:"expires_at"`
	OpenID     string `json:"openid,omitempty"`
	ClientIP   string `json:"client_ip,omitempty"`
}

type GatewayFiatOrder struct {
	ProtocolVersion string            `json:"protocol_version"`
	MerchantID      string            `json:"merchant_id"`
	OutTradeNo      string            `json:"out_trade_no"`
	GatewayOrderID  string            `json:"gateway_order_id"`
	RequestDigest   string            `json:"request_digest"`
	Channel         string            `json:"channel"`
	Method          string            `json:"method"`
	AmountFen       int64             `json:"amount_fen"`
	Status          string            `json:"status"`
	Presentation    string            `json:"presentation,omitempty"`
	UserCancelled   bool              `json:"user_cancelled"`
	UpstreamClosed  bool              `json:"upstream_closed"`
	ProviderOrderID string            `json:"provider_order_id"`
	PayURL          string            `json:"pay_url"`
	QRCode          string            `json:"qr_code"`
	JSAPI           map[string]string `json:"jsapi,omitempty"`
	CreatedAt       string            `json:"created_at"`
	ExpiresAt       string            `json:"expires_at"`
}

type GatewayFiatEvent struct {
	EventID string           `json:"event_id"`
	Order   GatewayFiatOrder `json:"order"`
}

type GatewayFiat struct {
	baseURL        *url.URL
	merchantID     string
	keyID          string
	apiSecret      string
	callbackSecret string
	method         string
	wxAppID        string
	client         *http.Client
	paymentMode    string
}

func GatewayFiatMethodType(method string) string {
	switch method {
	case "alipay", "alipay_qr", "alipay_web", "alipay_wap", "jianpay", "jianpay_alipay", "zhifufm", "zhifufm_alipay":
		return payment.TypeAlipay
	case "wxpay", "wx_native", "wx_h5", "wx_jsapi", "jianpay_wxpay", "zhifufm_wxpay":
		return payment.TypeWxpay
	default:
		return ""
	}
}

func GatewayFiatRequestDigest(merchant string, req GatewayFiatCreateRequest) string {
	parts := []string{merchant, req.OutTradeNo, strconv.FormatInt(req.AmountFen, 10), req.Method, req.ExpiresAt, req.OpenID, req.ClientIP}
	// Preserve the digest of existing orders whose intent has no return URL.
	if req.ReturnURL != "" {
		parts = append(parts, req.ReturnURL)
	}
	hash := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(hash[:])
}

func NewGatewayFiat(_ string, config map[string]string) (*GatewayFiat, error) {
	u, err := url.Parse(strings.TrimSpace(config["apiUrl"]))
	if err != nil {
		return nil, errors.New("invalid gateway fiat provider URL")
	}
	loopback := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if err != nil || (u.Scheme != "https" && !(u.Scheme == "http" && loopback)) || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") || !gatewayFiatIDPattern.MatchString(config["merchantId"]) ||
		!gatewayFiatIDPattern.MatchString(config["keyId"]) || len(config["apiSecret"]) < 32 ||
		len(config["callbackSecret"]) < 32 || config["apiSecret"] == config["callbackSecret"] ||
		GatewayFiatMethodType(config["channelMethod"]) == "" ||
		(config["channelMethod"] == "wx_jsapi" && strings.TrimSpace(config["wxAppId"]) == "") {
		return nil, errors.New("invalid gateway fiat provider configuration")
	}
	u.Path = ""
	p := &GatewayFiat{baseURL: u, merchantID: config["merchantId"], keyID: config["keyId"],
		apiSecret: config["apiSecret"], callbackSecret: config["callbackSecret"], method: config["channelMethod"], wxAppID: config["wxAppId"]}
	p.client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	p.paymentMode = config["paymentMode"]
	return p, nil
}

func (*GatewayFiat) Name() string        { return "Gateway Fiat" }
func (*GatewayFiat) ProviderKey() string { return payment.ProviderGatewayFiat }
func (p *GatewayFiat) SupportedTypes() []payment.PaymentType {
	return []payment.PaymentType{GatewayFiatMethodType(p.method)}
}
func (p *GatewayFiat) MerchantIdentityMetadata() map[string]string {
	return map[string]string{"merchant_id": p.merchantID, "channel_method": p.method, "currency": "CNY"}
}

func (p *GatewayFiat) call(ctx context.Context, method, path string, body []byte) (*GatewayFiatOrder, error) {
	request, err := http.NewRequestWithContext(ctx, method, p.baseURL.String()+path, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid gateway fiat request")
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := uuid.NewString()
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Merchant-Id", p.merchantID)
	request.Header.Set("X-Key-Id", p.keyID)
	request.Header.Set("X-Timestamp", timestamp)
	request.Header.Set("X-Nonce", nonce)
	request.Header.Set("X-Signature", BepusdtSignature(p.apiSecret, p.merchantID, p.keyID, method, path, timestamp, nonce, body))
	response, err := p.client.Do(request)
	if err != nil {
		return nil, errors.New("gateway fiat request failed")
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
	if err != nil || len(raw) > 64<<10 {
		return nil, errors.New("gateway fiat response exceeds limit")
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("gateway fiat HTTP %d", response.StatusCode)
	}
	var order GatewayFiatOrder
	if json.Unmarshal(raw, &order) != nil {
		return nil, errors.New("invalid gateway fiat response")
	}
	if err := p.validateOrder(&order); err != nil {
		return nil, err
	}
	return &order, nil
}

func (p *GatewayFiat) validateOrder(order *GatewayFiatOrder) error {
	if order == nil || order.ProtocolVersion != "2" || order.MerchantID != p.merchantID ||
		!gatewayFiatIDPattern.MatchString(order.OutTradeNo) || !gatewayFiatIDPattern.MatchString(order.GatewayOrderID) ||
		order.Method != p.method || len(order.RequestDigest) != 64 || order.AmountFen < 1 || order.AmountFen > 9999900 ||
		len(order.ProviderOrderID) > 128 || len(order.PayURL) > 4096 || len(order.QRCode) > 4096 {
		return errors.New("gateway fiat order identity mismatch")
	}
	if (p.method == "alipay" || p.method == "wxpay") && order.Channel != p.method && order.Channel != "jianpay" && order.Channel != "zhifufm" &&
		!(p.method == "alipay" && order.Channel == "zhifufm_rsa") {
		return errors.New("gateway fiat channel mismatch")
	}
	if p.method != "alipay" && p.method != "wxpay" && gatewayFiatChannel(order.Method) != order.Channel {
		return errors.New("gateway fiat channel mismatch")
	}
	if order.PayURL != "" {
		u, err := url.Parse(order.PayURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return errors.New("gateway fiat returned an invalid checkout URL")
		}
	}
	if order.Presentation != "" && order.Presentation != "auto" && order.Presentation != "upstream" && order.Presentation != "loucer" {
		return errors.New("invalid gateway presentation")
	}
	switch order.Status {
	case "CREATING", "WAITING", "CHANNEL_ERROR", "PAID", "REFUNDED", "EXPIRED", "CANCELLED", "REVIEW":
	default:
		return errors.New("invalid gateway fiat order status")
	}
	created, err := time.Parse(time.RFC3339, order.CreatedAt)
	if err != nil {
		return errors.New("invalid gateway fiat creation time")
	}
	expiry, err := time.Parse(time.RFC3339, order.ExpiresAt)
	if err != nil || !expiry.After(created) {
		return errors.New("invalid gateway fiat expiry")
	}
	if order.Channel == "zhifufm_rsa" && (order.AmountFen < 100 ||
		created.Nanosecond() != 0 || expiry.Nanosecond() != 0 ||
		!strings.HasSuffix(order.CreatedAt, "Z") || !strings.HasSuffix(order.ExpiresAt, "Z") ||
		expiry.After(created.Add(15*time.Minute))) {
		return errors.New("invalid gateway fiat RSA amount or validity period")
	}
	return nil
}

// ValidateIntent checks the original request, whose digest must not be rebuilt
// from the effective (possibly shortened) RSA validity period.
func (order *GatewayFiatOrder) ValidateIntent(merchant string, input GatewayFiatCreateRequest) error {
	p := &GatewayFiat{merchantID: merchant, method: input.Method}
	if err := p.validateOrder(order); err != nil {
		return err
	}
	if order.OutTradeNo != input.OutTradeNo || order.AmountFen != input.AmountFen ||
		order.RequestDigest != GatewayFiatRequestDigest(merchant, input) {
		return errors.New("gateway fiat order does not match original intent")
	}
	original, err := time.Parse(time.RFC3339, input.ExpiresAt)
	actual, _ := time.Parse(time.RFC3339, order.ExpiresAt)
	if err != nil || actual.After(original) || (order.Channel != "zhifufm_rsa" && !actual.Equal(original)) {
		return errors.New("gateway fiat order expiry does not match original intent")
	}
	if order.Channel == "zhifufm_rsa" && (original.Nanosecond() != 0 || !strings.HasSuffix(input.ExpiresAt, "Z")) {
		return errors.New("gateway fiat RSA requires a fixed UTC original expiry")
	}
	return nil
}

func (p *GatewayFiat) orderMetadata(order *GatewayFiatOrder) map[string]string {
	metadata := p.MerchantIdentityMetadata()
	metadata["gateway_order_id"] = order.GatewayOrderID
	metadata["channel"] = order.Channel
	metadata["created_at"] = order.CreatedAt
	metadata["expires_at"] = order.ExpiresAt
	metadata["request_digest"] = order.RequestDigest
	// Keep the complete authenticated response for service-layer intent binding.
	raw, _ := json.Marshal(order)
	metadata["gateway_fiat_order"] = string(raw)
	return metadata
}

func gatewayFiatChannel(method string) string {
	switch method {
	case "alipay_qr", "alipay_web", "alipay_wap":
		return "alipay"
	case "wx_native", "wx_h5", "wx_jsapi":
		return "wxpay"
	case "jianpay", "jianpay_alipay", "jianpay_wxpay":
		return "jianpay"
	case "zhifufm", "zhifufm_alipay", "zhifufm_wxpay":
		return "zhifufm"
	default:
		return ""
	}
}

func (p *GatewayFiat) CreatePayment(ctx context.Context, req payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	if !gatewayFiatIDPattern.MatchString(req.OrderID) {
		return nil, errors.New("invalid gateway fiat order reference")
	}
	amount, err := payment.YuanToFen(req.Amount)
	if err != nil || amount < 1 || amount > 9999900 {
		return nil, errors.New("invalid gateway fiat amount")
	}
	expiry, err := time.Parse(time.RFC3339, req.ExpiresAt)
	if err != nil || expiry.Nanosecond() != 0 || !strings.HasSuffix(req.ExpiresAt, "Z") {
		return nil, errors.New("gateway fiat requires a fixed UTC order expiry")
	}
	input := GatewayFiatCreateRequest{OutTradeNo: req.OrderID, AmountFen: amount, Method: p.method, ExpiresAt: req.ExpiresAt, ReturnURL: req.ReturnURL}
	if p.method == "wx_jsapi" {
		input.OpenID = req.OpenID
	}
	if p.method == "wx_h5" {
		input.ClientIP = req.ClientIP
	}
	body, _ := json.Marshal(input)
	order, err := p.call(ctx, http.MethodPost, "/api/v2/merchant/fiat/orders", body)
	if err != nil {
		return nil, err
	}
	if order.ValidateIntent(p.merchantID, input) != nil || order.Status != "WAITING" {
		return nil, errors.New("gateway fiat create intent mismatch or pending reconciliation")
	}
	metadata := p.orderMetadata(order)
	result := &payment.CreatePaymentResponse{TradeNo: order.GatewayOrderID, PayURL: order.PayURL,
		QRCode: order.QRCode, Currency: "CNY", Metadata: metadata}
	useCashier := p.paymentMode == "popup" || order.QRCode == ""
	if order.Presentation != "" {
		useCashier = order.Presentation == "loucer" || (order.PayURL == "" && (order.QRCode == "" || p.paymentMode == "popup" || order.Presentation == "upstream"))
		if order.Presentation == "auto" && order.QRCode != "" {
			useCashier = p.paymentMode == "popup"
		}
		if order.Presentation == "upstream" || (order.Presentation == "auto" && order.QRCode == "" && order.PayURL != "") {
			metadata["payment_mode"] = "popup"
			result.QRCode = ""
		}
	}
	if (p.method == "alipay" || p.method == "wxpay") && useCashier {
		checkout, err := createPlatformCashier(ctx, p.baseURL, p.merchantID, p.keyID, p.apiSecret, p.client, req.OrderID, "fiat")
		if err != nil {
			return nil, err
		}
		result.PayURL = checkout
		result.QRCode = ""
		metadata["payment_mode"] = "popup"
	}
	if p.method == "wx_jsapi" {
		if order.JSAPI["appId"] == "" || order.JSAPI["appId"] != p.wxAppID || order.JSAPI["paySign"] == "" || order.JSAPI["package"] == "" {
			return nil, errors.New("gateway fiat JSAPI payload is incomplete")
		}
		result.ResultType = payment.CreatePaymentResultJSAPIReady
		result.JSAPI = &payment.WechatJSAPIPayload{AppID: order.JSAPI["appId"], TimeStamp: order.JSAPI["timeStamp"],
			NonceStr: order.JSAPI["nonceStr"], Package: order.JSAPI["package"], SignType: order.JSAPI["signType"], PaySign: order.JSAPI["paySign"]}
	}
	return result, nil
}

func (p *GatewayFiat) Query(ctx context.Context, outTradeNo string) (*GatewayFiatOrder, error) {
	if !gatewayFiatIDPattern.MatchString(outTradeNo) {
		return nil, errors.New("invalid gateway fiat order reference")
	}
	order, err := p.call(ctx, http.MethodGet, "/api/v2/merchant/fiat/orders/"+outTradeNo, nil)
	if err == nil && order.OutTradeNo != outTradeNo {
		return nil, errors.New("gateway fiat query identity mismatch")
	}
	return order, err
}

func (p *GatewayFiat) CloseOrder(ctx context.Context, outTradeNo string) (*GatewayFiatOrder, error) {
	if !gatewayFiatIDPattern.MatchString(outTradeNo) {
		return nil, errors.New("invalid gateway fiat order reference")
	}
	order, err := p.call(ctx, http.MethodPost, "/api/v2/merchant/fiat/orders/"+outTradeNo+"/close", nil)
	if err == nil && order.OutTradeNo != outTradeNo {
		return nil, errors.New("gateway fiat close identity mismatch")
	}
	if err == nil && order.Status != "PAID" && order.Status != "EXPIRED" && order.Status != "CANCELLED" && order.Status != "REVIEW" {
		return nil, errors.New("gateway fiat upstream close is not confirmed")
	}
	return order, err
}

func (p *GatewayFiat) CancelOrder(ctx context.Context, outTradeNo string) (*GatewayFiatOrder, error) {
	if !gatewayFiatIDPattern.MatchString(outTradeNo) {
		return nil, errors.New("invalid gateway fiat order reference")
	}
	order, err := p.call(ctx, http.MethodPost, "/api/v2/merchant/fiat/orders/"+outTradeNo+"/cancel", nil)
	if err == nil && (order.OutTradeNo != outTradeNo || (order.Status != "PAID" && order.Status != "CANCELLED" && order.Status != "EXPIRED" && order.Status != "REVIEW")) {
		return nil, errors.New("gateway fiat cancellation was not confirmed")
	}
	return order, err
}

func (p *GatewayFiat) QueryOrder(ctx context.Context, outTradeNo string) (*payment.QueryOrderResponse, error) {
	order, err := p.Query(ctx, outTradeNo)
	if err != nil {
		return nil, err
	}
	status := payment.ProviderStatusPending
	if order.Status == "PAID" {
		status = payment.ProviderStatusPaid
	} else if order.Status == "REFUNDED" {
		status = payment.ProviderStatusRefunded
	} else if order.Status == "EXPIRED" || order.Status == "CANCELLED" {
		status = payment.ProviderStatusFailed
	}
	metadata := p.orderMetadata(order)
	metadata["provider_order_id"] = order.ProviderOrderID
	metadata["gateway_status"] = order.Status
	metadata["request_digest"] = order.RequestDigest
	metadata["expires_at"] = order.ExpiresAt
	metadata["user_cancelled"] = strconv.FormatBool(order.UserCancelled)
	metadata["upstream_closed"] = strconv.FormatBool(order.UpstreamClosed)
	return &payment.QueryOrderResponse{TradeNo: order.GatewayOrderID, Status: status,
		Amount: float64(order.AmountFen) / 100, Metadata: metadata}, nil
}

func (p *GatewayFiat) VerifyEvent(raw string, headers map[string]string) (*GatewayFiatEvent, error) {
	ts, err := strconv.ParseInt(headers["x-timestamp"], 10, 64)
	if err != nil || ts < time.Now().Unix()-300 || ts > time.Now().Unix()+300 ||
		headers["x-merchant-id"] != p.merchantID || headers["x-key-id"] != p.keyID ||
		len(headers["x-nonce"]) < 16 || len(headers["x-nonce"]) > 128 {
		return nil, errors.New("invalid gateway fiat callback identity")
	}
	path := headers["request-path"]
	if path == "" {
		path = GatewayFiatWebhookPath
	}
	want := BepusdtSignature(p.callbackSecret, p.merchantID, p.keyID, http.MethodPost, path,
		headers["x-timestamp"], headers["x-nonce"], []byte(raw))
	if !hmac.Equal([]byte(want), []byte(headers["x-signature"])) {
		return nil, errors.New("invalid gateway fiat callback signature")
	}
	var event GatewayFiatEvent
	if json.Unmarshal([]byte(raw), &event) != nil || event.EventID == "" || len(event.EventID) > 128 ||
		event.Order.Status != "PAID" || event.Order.ProviderOrderID == "" {
		return nil, errors.New("invalid gateway fiat paid event")
	}
	if err := p.validateOrder(&event.Order); err != nil {
		return nil, err
	}
	return &event, nil
}

func (p *GatewayFiat) VerifyNotification(_ context.Context, raw string, headers map[string]string) (*payment.PaymentNotification, error) {
	event, err := p.VerifyEvent(raw, headers)
	if err != nil {
		return nil, err
	}
	metadata := p.MerchantIdentityMetadata()
	metadata["provider_order_id"] = event.Order.ProviderOrderID
	return &payment.PaymentNotification{OrderID: event.Order.OutTradeNo, TradeNo: event.Order.GatewayOrderID,
		Amount: float64(event.Order.AmountFen) / 100, Status: payment.NotificationStatusSuccess, Metadata: metadata}, nil
}

func (p *GatewayFiat) ConfirmNotification(ctx context.Context, n *payment.PaymentNotification) error {
	if n == nil || !gatewayFiatIDPattern.MatchString(n.OrderID) {
		return errors.New("invalid gateway fiat notification")
	}
	order, err := p.Query(ctx, n.OrderID)
	if err != nil {
		return err
	}
	if order.Status != "PAID" || order.GatewayOrderID != n.TradeNo || float64(order.AmountFen)/100 != n.Amount ||
		order.ProviderOrderID != n.Metadata["provider_order_id"] {
		return errors.New("gateway fiat query does not confirm notification")
	}
	return nil
}

type GatewayFiatRefund struct {
	RefundRequestID  string `json:"refund_request_id"`
	AmountFen        int64  `json:"amount_fen"`
	Status           string `json:"status"`
	ProviderRefundID string `json:"provider_refund_id"`
}

func (p *GatewayFiat) Refund(ctx context.Context, req payment.RefundRequest) (*payment.RefundResponse, error) {
	if !gatewayFiatIDPattern.MatchString(req.OrderID) || !gatewayFiatIDPattern.MatchString(req.TradeNo) {
		return nil, errors.New("invalid gateway fiat refund order")
	}
	amountFen, err := payment.YuanToFen(req.Amount)
	if err != nil {
		return nil, err
	}
	order, err := p.Query(ctx, req.OrderID)
	if err != nil {
		return nil, err
	}
	if order.GatewayOrderID != req.TradeNo || order.AmountFen != amountFen ||
		(order.Channel != "alipay" && order.Channel != "wxpay") || (order.Status != "PAID" && order.Status != "REFUNDED") {
		return nil, errors.New("gateway fiat refund requires a paid official-channel order and exact full amount")
	}
	path := "/api/v2/merchant/fiat/orders/" + req.OrderID + "/refund"
	body, _ := json.Marshal(struct {
		AmountFen int64 `json:"amount_fen"`
	}{amountFen})
	result, err := p.callRefund(ctx, http.MethodPost, path, body)
	if err != nil {
		return &payment.RefundResponse{RefundID: order.GatewayOrderID + "-refund", Status: payment.ProviderStatusPending}, nil
	}
	if result.AmountFen != amountFen || result.RefundRequestID != order.GatewayOrderID+"-refund" {
		return nil, errors.New("gateway fiat refund response does not match requested amount or identity")
	}
	return gatewayFiatRefundResponse(result)
}

func (p *GatewayFiat) QueryRefund(ctx context.Context, req payment.RefundQueryRequest) (*payment.RefundResponse, error) {
	if !gatewayFiatIDPattern.MatchString(req.OrderID) {
		return nil, errors.New("invalid gateway fiat refund order")
	}
	result, err := p.callRefund(ctx, http.MethodPost, "/api/v2/merchant/fiat/orders/"+req.OrderID+"/refund/reconcile", nil)
	if err != nil {
		return nil, err
	}
	if req.RefundID != "" && result.RefundRequestID != req.RefundID {
		return nil, errors.New("gateway fiat refund request ID mismatch")
	}
	if req.Amount != "" {
		amountFen, err := payment.YuanToFen(req.Amount)
		if err != nil || result.AmountFen != amountFen {
			return nil, errors.New("gateway fiat refund amount mismatch")
		}
	}
	return gatewayFiatRefundResponse(result)
}

func (p *GatewayFiat) callRefund(ctx context.Context, method, path string, body []byte) (GatewayFiatRefund, error) {
	request, err := http.NewRequestWithContext(ctx, method, p.baseURL.String()+path, bytes.NewReader(body))
	if err != nil {
		return GatewayFiatRefund{}, err
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := uuid.NewString()
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Merchant-Id", p.merchantID)
	request.Header.Set("X-Key-Id", p.keyID)
	request.Header.Set("X-Timestamp", timestamp)
	request.Header.Set("X-Nonce", nonce)
	request.Header.Set("X-Signature", BepusdtSignature(p.apiSecret, p.merchantID, p.keyID, method, path, timestamp, nonce, body))
	response, err := p.client.Do(request)
	if err != nil {
		return GatewayFiatRefund{}, errors.New("gateway fiat refund status uncertain")
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, (16<<10)+1))
	if err != nil || len(raw) > 16<<10 || response.StatusCode != http.StatusOK {
		return GatewayFiatRefund{}, errors.New("gateway fiat refund request was not confirmed")
	}
	var result GatewayFiatRefund
	if json.Unmarshal(raw, &result) != nil || !gatewayFiatIDPattern.MatchString(result.RefundRequestID) ||
		result.AmountFen < 1 || (result.Status != "PENDING" && result.Status != "SUCCEEDED" && result.Status != "FAILED") {
		return GatewayFiatRefund{}, errors.New("invalid gateway fiat refund response")
	}
	return result, nil
}

func gatewayFiatRefundResponse(result GatewayFiatRefund) (*payment.RefundResponse, error) {
	status := payment.ProviderStatusPending
	if result.Status == "SUCCEEDED" {
		status = payment.ProviderStatusSuccess
	} else if result.Status == "FAILED" {
		status = payment.ProviderStatusFailed
	}
	return &payment.RefundResponse{RefundID: result.RefundRequestID, Status: status}, nil
}

var _ payment.Provider = (*GatewayFiat)(nil)
var _ payment.NotificationConfirmer = (*GatewayFiat)(nil)
var _ payment.RefundQueryProvider = (*GatewayFiat)(nil)
