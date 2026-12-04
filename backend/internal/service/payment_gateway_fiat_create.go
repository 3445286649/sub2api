package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

func gatewayFiatClientIntent(req CreateOrderRequest) string {
	raw, _ := json.Marshal(struct {
		Amount      string
		PaymentType string
		OrderType   string
		PlanID      int64
		RenewalMode string
		OpenID      string
	}{strconv.FormatFloat(req.Amount, 'f', -1, 64), req.PaymentType, req.OrderType, req.PlanID, req.RenewalMode, req.OpenID})
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

func gatewayFiatSnapshot(order *dbent.PaymentOrder) map[string]any {
	if order == nil || order.ProviderSnapshot == nil {
		return nil
	}
	snapshot, _ := order.ProviderSnapshot[payment.ProviderGatewayFiat].(map[string]any)
	return snapshot
}

func (s *PaymentService) findGatewayFiatRequest(ctx context.Context, req CreateOrderRequest) (*dbent.PaymentOrder, error) {
	if req.ClientRequestID == "" {
		return nil, nil
	}
	order, err := s.entClient.PaymentOrder.Query().Where(paymentorder.UserIDEQ(req.UserID), paymentorder.ClientRequestIDEQ(req.ClientRequestID)).Only(ctx)
	if dbent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if psStringValue(order.ProviderKey) != payment.ProviderGatewayFiat ||
		psSnapshotStringValue(gatewayFiatSnapshot(order)["client_intent"]) != gatewayFiatClientIntent(req) {
		return nil, infraerrors.Conflict("CLIENT_REQUEST_CONFLICT", "client_request_id belongs to a different payment intent")
	}
	return order, nil
}

func buildGatewayFiatInitialSnapshot(sel *payment.InstanceSelection, req CreateOrderRequest, outTradeNo string, payAmount float64, expiry time.Time) map[string]any {
	snapshot := buildPaymentOrderProviderSnapshot(sel, req)
	if snapshot == nil {
		snapshot = make(map[string]any)
	}
	amount := strconv.FormatFloat(payAmount, 'f', 2, 64)
	parsedAmount, _ := decimal.NewFromString(amount)
	input := provider.GatewayFiatCreateRequest{OutTradeNo: outTradeNo, AmountFen: parsedAmount.Shift(2).IntPart(), Method: sel.Config["channelMethod"],
		ExpiresAt: expiry.UTC().Truncate(time.Second).Format(time.RFC3339)}
	if input.Method == "wx_jsapi" {
		input.OpenID = req.OpenID
	}
	if input.Method == "wx_h5" {
		input.ClientIP = req.ClientIP
	}
	snapshot[payment.ProviderGatewayFiat] = map[string]any{"client_intent": gatewayFiatClientIntent(req),
		"create_request": input, "request_digest": provider.GatewayFiatRequestDigest(sel.Config["merchantId"], input)}
	return snapshot
}

func gatewayFiatStoredRequest(order *dbent.PaymentOrder) (provider.GatewayFiatCreateRequest, error) {
	var request provider.GatewayFiatCreateRequest
	if order == nil || gatewayFiatSnapshot(order) == nil {
		return request, errors.New("gateway fiat creation snapshot missing")
	}
	raw, err := json.Marshal(gatewayFiatSnapshot(order)["create_request"])
	if err != nil || json.Unmarshal(raw, &request) != nil || request.OutTradeNo != order.OutTradeNo || request.AmountFen < 1 ||
		request.Method == "" || request.ExpiresAt == "" {
		return request, errors.New("gateway fiat creation snapshot invalid")
	}
	return request, nil
}

func (s *PaymentService) resumeGatewayFiatCreation(ctx context.Context, order *dbent.PaymentOrder, req CreateOrderRequest) (*CreateOrderResponse, error) {
	if order.PaidAt != nil || order.Status != OrderStatusPending {
		return &CreateOrderResponse{OrderID: order.ID, Amount: order.Amount, PayAmount: order.PayAmount,
			Status: order.Status, PaymentType: order.PaymentType, OutTradeNo: order.OutTradeNo, ExpiresAt: order.ExpiresAt}, nil
	}
	input, err := gatewayFiatStoredRequest(order)
	if err != nil {
		return nil, err
	}
	prov, err := s.getOrderProvider(ctx, order)
	if err != nil {
		return nil, err
	}
	gateway, ok := prov.(*provider.GatewayFiat)
	if !ok {
		return nil, errors.New("order provider is not gateway fiat")
	}
	pr, err := gateway.CreatePayment(ctx, payment.CreatePaymentRequest{OrderID: input.OutTradeNo,
		Amount: decimal.NewFromInt(input.AmountFen).Shift(-2).StringFixed(2), ExpiresAt: input.ExpiresAt,
		OpenID: input.OpenID, ClientIP: input.ClientIP, ReturnURL: input.ReturnURL})
	if err != nil {
		return nil, infraerrors.ServiceUnavailable("PAYMENT_CREATION_UNCONFIRMED", "payment creation is pending reconciliation").
			WithMetadata(map[string]string{"order_id": strconv.FormatInt(order.ID, 10)})
	}
	if pr.TradeNo == "" {
		return nil, infraerrors.ServiceUnavailable("PAYMENT_CREATION_UNCONFIRMED", "gateway fiat did not return an order identity")
	}
	quote, err := gatewayFiatMetadataOrder(pr.Metadata)
	if err != nil {
		return nil, err
	}
	order, err = s.persistGatewayFiatOrder(ctx, order.ID, quote, func(fresh *dbent.PaymentOrder, update *dbent.PaymentOrderUpdateOne) error {
		if fresh.Status == OrderStatusPending && fresh.PaidAt == nil {
			update.SetNillablePayURL(psNilIfEmpty(pr.PayURL)).SetNillableQrCode(psNilIfEmpty(pr.QRCode))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if order.PaidAt != nil || order.Status != OrderStatusPending {
		return &CreateOrderResponse{OrderID: order.ID, Amount: order.Amount, PayAmount: order.PayAmount,
			Status: order.Status, PaymentType: order.PaymentType, OutTradeNo: order.OutTradeNo, ExpiresAt: order.ExpiresAt}, nil
	}
	selected := &payment.InstanceSelection{PaymentMode: psSnapshotStringValue(order.ProviderSnapshot["payment_mode"])}
	resultType := pr.ResultType
	if resultType == "" {
		resultType = payment.CreatePaymentResultOrderCreated
	}
	response := buildCreateOrderResponse(order, req, order.PayAmount, selected, pr, resultType)
	if target, err := url.Parse(input.ReturnURL); err == nil {
		response.ResumeToken = target.Query().Get("resume_token")
	}
	return response, nil
}

// Bind recovery inside the order creation transaction, before any upstream call.
// Retries must replay this persisted URL, including the original token and origin.
func (s *PaymentService) bindGatewayFiatReturn(order *dbent.PaymentOrder, req CreateOrderRequest, sel *payment.InstanceSelection) error {
	if req.ReturnURL == "" {
		return nil
	} // Existing/internal callers without browser returns.
	resume := s.paymentResume()
	token, err := resume.CreateToken(ResumeTokenClaims{OrderID: order.ID, UserID: order.UserID,
		ProviderInstanceID: sel.InstanceID, ProviderKey: payment.ProviderGatewayFiat,
		PaymentType: req.PaymentType, CanonicalReturnURL: req.ReturnURL})
	if err != nil {
		return err
	}
	target, err := buildPaymentReturnURL(req.ReturnURL, order.ID, order.OutTradeNo, token)
	if err != nil {
		return err
	}
	input, err := gatewayFiatStoredRequest(order)
	if err != nil {
		return err
	}
	input.ReturnURL = target
	snapshot := gatewayFiatSnapshot(order)
	snapshot["create_request"] = input
	snapshot["request_digest"] = provider.GatewayFiatRequestDigest(sel.Config["merchantId"], input)
	return nil
}
