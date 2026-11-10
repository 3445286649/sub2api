package service

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentauditlog"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/servertiming"
)

// --- Cancel & Expire ---

// Cancel rate limit configuration constants.
const (
	rateLimitUnitDay           = "day"
	rateLimitUnitMinute        = "minute"
	rateLimitUnitHour          = "hour"
	rateLimitModeFixed         = "fixed"
	checkPaidResultAlreadyPaid = "already_paid"
	checkPaidResultCancelled   = "cancelled"
	checkPaidResultAbandoned   = "cancelled_upstream_open"

	pendingPaymentReconcileLimit = 20
	pendingCryptoReconcileLimit  = 30
)

type checkPaidOptions struct {
	cancelIfUnpaid bool
}

func (s *PaymentService) checkCancelRateLimit(ctx context.Context, userID int64, cfg *PaymentConfig) error {
	if !cfg.CancelRateLimitEnabled || cfg.CancelRateLimitMax <= 0 {
		return nil
	}
	windowStart := cancelRateLimitWindowStart(cfg)
	operator := fmt.Sprintf("user:%d", userID)
	count, err := s.entClient.PaymentAuditLog.Query().
		Where(
			paymentauditlog.ActionEQ("ORDER_CANCELLED"),
			paymentauditlog.OperatorEQ(operator),
			paymentauditlog.CreatedAtGTE(windowStart),
		).Count(ctx)
	if err != nil {
		slog.Error("check cancel rate limit failed", "userID", userID, "error", err)
		return nil // fail open
	}
	if count >= cfg.CancelRateLimitMax {
		return infraerrors.TooManyRequests("CANCEL_RATE_LIMITED", "cancel rate limited").
			WithMetadata(map[string]string{
				"max":    strconv.Itoa(cfg.CancelRateLimitMax),
				"window": strconv.Itoa(cfg.CancelRateLimitWindow),
				"unit":   cfg.CancelRateLimitUnit,
			})
	}
	return nil
}

func cancelRateLimitWindowStart(cfg *PaymentConfig) time.Time {
	now := time.Now()
	w := cfg.CancelRateLimitWindow
	if w <= 0 {
		w = 1
	}
	unit := cfg.CancelRateLimitUnit
	if unit == "" {
		unit = rateLimitUnitDay
	}
	if cfg.CancelRateLimitMode == rateLimitModeFixed {
		switch unit {
		case rateLimitUnitMinute:
			t := now.Truncate(time.Minute)
			return t.Add(-time.Duration(w-1) * time.Minute)
		case rateLimitUnitDay:
			y, m, d := now.Date()
			t := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
			return t.AddDate(0, 0, -(w - 1))
		default: // hour
			t := now.Truncate(time.Hour)
			return t.Add(-time.Duration(w-1) * time.Hour)
		}
	}
	// rolling window
	switch unit {
	case rateLimitUnitMinute:
		return now.Add(-time.Duration(w) * time.Minute)
	case rateLimitUnitDay:
		return now.AddDate(0, 0, -w)
	default: // hour
		return now.Add(-time.Duration(w) * time.Hour)
	}
}

func (s *PaymentService) CancelOrder(ctx context.Context, orderID, userID int64) (string, error) {
	o, err := s.entClient.PaymentOrder.Get(ctx, orderID)
	if err != nil {
		return "", infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if o.UserID != userID {
		return "", infraerrors.Forbidden("FORBIDDEN", "no permission for this order")
	}
	if o.Status != OrderStatusPending {
		if o.Status == OrderStatusCancelled && psStringValue(o.ProviderKey) == payment.ProviderGatewayFiat {
			return gatewayFiatCancelResult(o), nil
		}
		return "", infraerrors.BadRequest("INVALID_STATUS", "order cannot be cancelled in current status")
	}
	return s.cancelCore(ctx, o, OrderStatusCancelled, fmt.Sprintf("user:%d", userID), "user cancelled order")
}

func (s *PaymentService) AdminCancelOrder(ctx context.Context, orderID int64) (string, error) {
	o, err := s.entClient.PaymentOrder.Get(ctx, orderID)
	if err != nil {
		return "", infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if o.Status != OrderStatusPending {
		if o.Status == OrderStatusCancelled && psStringValue(o.ProviderKey) == payment.ProviderGatewayFiat {
			return gatewayFiatCancelResult(o), nil
		}
		return "", infraerrors.BadRequest("INVALID_STATUS", "order cannot be cancelled in current status")
	}
	return s.cancelCore(ctx, o, OrderStatusCancelled, "admin", "admin cancelled order")
}

func (s *PaymentService) cancelCore(ctx context.Context, o *dbent.PaymentOrder, fs, op, ad string) (string, error) {
	if psStringValue(o.ProviderKey) == payment.ProviderGatewayFiat {
		input, err := gatewayFiatStoredRequest(o)
		if err != nil {
			return "", err
		}
		expectedAmount, err := payment.YuanToFen(strconv.FormatFloat(o.PayAmount, 'f', 2, 64))
		snapshot := psOrderProviderSnapshot(o)
		if err != nil || snapshot == nil || snapshot.MerchantID == "" || input.AmountFen != expectedAmount ||
			input.ExpiresAt != o.ExpiresAt.UTC().Truncate(time.Second).Format(time.RFC3339) ||
			psSnapshotStringValue(gatewayFiatSnapshot(o)["request_digest"]) != provider.GatewayFiatRequestDigest(snapshot.MerchantID, input) {
			return "", infraerrors.Conflict("GATEWAY_FIAT_INTENT_MISMATCH", "gateway fiat original payment intent cannot be verified")
		}
		prov, err := s.getOrderProvider(ctx, o)
		if err != nil {
			return "", err
		}
		gateway, ok := prov.(*provider.GatewayFiat)
		if !ok {
			return "", infraerrors.Conflict("GATEWAY_FIAT_CANCEL_UNAVAILABLE", "gateway fiat provider is unavailable")
		}
		validate := func(quote *provider.GatewayFiatOrder, gatewayID string) bool {
			return quote != nil && quote.OutTradeNo == o.OutTradeNo && quote.MerchantID == snapshot.MerchantID &&
				quote.Method == input.Method && quote.AmountFen == input.AmountFen && quote.ExpiresAt == input.ExpiresAt &&
				quote.RequestDigest == psSnapshotStringValue(gatewayFiatSnapshot(o)["request_digest"]) &&
				(gatewayID == "" || quote.GatewayOrderID == gatewayID)
		}
		acceptPaid := func(quote *provider.GatewayFiatOrder) (string, error) {
			if quote.ProviderOrderID == "" {
				return "", infraerrors.Conflict("GATEWAY_FIAT_PAYMENT_RECONCILIATION", "paid order is missing provider payment proof")
			}
			metadata := gateway.MerchantIdentityMetadata()
			metadata["provider_order_id"] = quote.ProviderOrderID
			if err := s.HandlePaymentNotification(ctx, &payment.PaymentNotification{OrderID: o.OutTradeNo,
				TradeNo: quote.GatewayOrderID, Amount: float64(input.AmountFen) / 100,
				Status: payment.NotificationStatusSuccess, Metadata: metadata}, payment.ProviderGatewayFiat); err != nil {
				return "", err
			}
			return checkPaidResultAlreadyPaid, nil
		}
		before, err := gateway.Query(ctx, o.OutTradeNo)
		if err != nil || !validate(before, o.PaymentTradeNo) {
			return "", infraerrors.Conflict("GATEWAY_FIAT_INTENT_MISMATCH", "gateway fiat order does not match original payment intent")
		}
		if before.Status == "PAID" {
			return acceptPaid(before)
		}
		if before.Status == "REVIEW" {
			return "", infraerrors.Conflict("PAYMENT_REVIEW_REQUIRED", "gateway fiat payment requires review; order remains pending")
		}
		var closed *provider.GatewayFiatOrder
		if fs == OrderStatusCancelled {
			closed, err = gateway.CancelOrder(ctx, o.OutTradeNo)
		} else {
			closed, err = gateway.CloseOrder(ctx, o.OutTradeNo)
		}
		if err != nil {
			return "", infraerrors.Conflict("GATEWAY_FIAT_CLOSE_UNCONFIRMED", "暂时无法确认支付取消结果，请稍后重试；请勿重复付款")
		}
		if !validate(closed, before.GatewayOrderID) {
			return "", infraerrors.Conflict("GATEWAY_FIAT_INTENT_MISMATCH", "gateway fiat close response does not match original payment intent")
		}
		if closed.Status == "PAID" {
			return acceptPaid(closed)
		}
		if closed.Status == "REVIEW" {
			return "", infraerrors.Conflict("PAYMENT_REVIEW_REQUIRED", "gateway fiat payment requires review; order remains pending")
		}
		if closed.Status != "EXPIRED" && closed.Status != "CANCELLED" {
			return "", infraerrors.Conflict("GATEWAY_FIAT_CLOSE_UNCONFIRMED", "upstream payment close is not confirmed; order remains pending")
		}
		if fs == OrderStatusCancelled && closed.Status == "CANCELLED" && !closed.UserCancelled {
			return "", infraerrors.Conflict("GATEWAY_FIAT_CLOSE_UNCONFIRMED", "gateway did not confirm user cancellation")
		}
		state := OrderStatusExpired
		action := "ORDER_EXPIRED"
		if fs == OrderStatusCancelled {
			state, action = OrderStatusCancelled, "ORDER_CANCELLED"
		}
		snapshotData := make(map[string]any, len(o.ProviderSnapshot)+1)
		for key, value := range o.ProviderSnapshot {
			snapshotData[key] = value
		}
		snapshotData["gateway_upstream_closed"] = closed.UpstreamClosed || closed.Status == "EXPIRED"
		count, err := s.entClient.PaymentOrder.Update().Where(paymentorder.IDEQ(o.ID), paymentorder.StatusEQ(OrderStatusPending)).SetStatus(state).SetProviderSnapshot(snapshotData).ClearPayURL().ClearQrCode().Save(ctx)
		if err != nil {
			return "", err
		}
		if count == 0 {
			return "", infraerrors.Conflict("INVALID_STATUS", "order status changed while closing")
		}
		o.ProviderSnapshot, o.Status = snapshotData, state
		s.writeAuditLog(ctx, o.ID, action, op, map[string]any{"detail": ad, "upstream_status": closed.Status, "upstream_closed": closed.UpstreamClosed})
		return gatewayFiatCancelResult(o), nil
	}
	if isFMOrder(o) {
		active, err := s.fmOrderHasReview(ctx, o.ID)
		if err != nil {
			return "", err
		}
		if active {
			return "", infraerrors.Conflict("PAYMENT_REVIEW_REQUIRED", "payment is being verified; cancellation is unavailable")
		}
	}
	if psStringValue(o.ProviderKey) == payment.ProviderBepusdt {
		return s.cancelBepusdtOrder(ctx, o, fs, op)
	}
	if o.PaymentTradeNo != "" || o.PaymentType != "" {
		if s.checkPaid(ctx, o) == checkPaidResultAlreadyPaid {
			return checkPaidResultAlreadyPaid, nil
		}
	}
	c, err := s.entClient.PaymentOrder.Update().Where(paymentorder.IDEQ(o.ID), paymentorder.StatusEQ(OrderStatusPending)).SetStatus(fs).Save(ctx)
	if err != nil {
		return "", fmt.Errorf("update order status: %w", err)
	}
	if c > 0 {
		auditAction := "ORDER_CANCELLED"
		if fs == OrderStatusExpired {
			auditAction = "ORDER_EXPIRED"
		}
		s.writeAuditLog(ctx, o.ID, auditAction, op, map[string]any{"detail": ad})
	}
	return checkPaidResultCancelled, nil
}

func (s *PaymentService) checkPaid(ctx context.Context, o *dbent.PaymentOrder) string {
	return s.checkPaidWithOptions(ctx, o, checkPaidOptions{cancelIfUnpaid: true})
}

func (s *PaymentService) reconcilePaid(ctx context.Context, o *dbent.PaymentOrder) string {
	return s.checkPaidWithOptions(ctx, o, checkPaidOptions{})
}

func (s *PaymentService) checkPaidWithOptions(ctx context.Context, o *dbent.PaymentOrder, opts checkPaidOptions) string {
	if isFMOrder(o) {
		return ""
	} // FM queries are reserved for persisted, verified callback tasks.
	if psStringValue(o.ProviderKey) == payment.ProviderBepusdt {
		if err := s.reconcileBepusdtOrder(ctx, o); err != nil {
			return ""
		}
		fresh, err := s.entClient.PaymentOrder.Get(ctx, o.ID)
		if err == nil && fresh.PaidAt != nil {
			return checkPaidResultAlreadyPaid
		}
		return ""
	}
	prov, err := s.getOrderProvider(ctx, o)
	if err != nil {
		return ""
	}
	queryRef := paymentOrderQueryReference(o, prov)
	if queryRef == "" {
		return ""
	}
	finishProviderCall := servertiming.ObserveDependency(ctx, "payment")
	resp, err := prov.QueryOrder(ctx, queryRef)
	finishProviderCall()
	if err != nil {
		slog.Warn("query upstream failed", "orderID", o.ID, "error", err)
		return ""
	}
	if psStringValue(o.ProviderKey) == payment.ProviderGatewayFiat {
		input, intentErr := gatewayFiatStoredRequest(o)
		snapshot := psOrderProviderSnapshot(o)
		if intentErr != nil || snapshot == nil || resp.TradeNo != o.PaymentTradeNo || resp.Amount != float64(input.AmountFen)/100 || resp.Amount != o.PayAmount || resp.Metadata["request_digest"] != provider.GatewayFiatRequestDigest(snapshot.MerchantID, input) || resp.Metadata["expires_at"] != input.ExpiresAt {
			return ""
		}
		if resp.Metadata["gateway_status"] == "REVIEW" {
			copySnapshot := make(map[string]any, len(o.ProviderSnapshot)+1)
			for key, value := range o.ProviderSnapshot {
				copySnapshot[key] = value
			}
			copySnapshot["fm_review_status"] = "review"
			o.ProviderSnapshot = copySnapshot
			return ""
		}
		if resp.Metadata["gateway_status"] == "CANCELLED" && resp.Metadata["user_cancelled"] == "true" && o.Status == OrderStatusPending {
			copySnapshot := make(map[string]any, len(o.ProviderSnapshot)+1)
			for key, value := range o.ProviderSnapshot {
				copySnapshot[key] = value
			}
			copySnapshot["gateway_upstream_closed"] = resp.Metadata["upstream_closed"] == "true"
			n, updateErr := s.entClient.PaymentOrder.Update().Where(paymentorder.IDEQ(o.ID), paymentorder.StatusEQ(OrderStatusPending)).SetStatus(OrderStatusCancelled).SetProviderSnapshot(copySnapshot).ClearPayURL().ClearQrCode().Save(ctx)
			if updateErr == nil && n > 0 {
				o.Status, o.ProviderSnapshot = OrderStatusCancelled, copySnapshot
				s.writeAuditLog(ctx, o.ID, "ORDER_CANCELLED", "gateway", map[string]any{"detail": "cashier cancellation synchronized"})
			}
			return ""
		}
	}
	if resp.Status == payment.ProviderStatusPaid {
		if !isValidProviderAmount(resp.Amount) {
			s.writeAuditLog(ctx, o.ID, "PAYMENT_INVALID_AMOUNT", prov.ProviderKey(), map[string]any{
				"expected": o.PayAmount,
				"paid":     resp.Amount,
				"tradeNo":  resp.TradeNo,
				"queryRef": queryRef,
			})
			slog.Warn("query upstream returned invalid paid amount", "orderID", o.ID, "queryRef", queryRef, "paid", resp.Amount)
			retriedResp, retryOK := requeryPaidOrderOnce(ctx, prov, queryRef)
			if !retryOK {
				return ""
			}
			resp = retriedResp
		}
		notificationTradeNo := o.PaymentTradeNo
		if upstreamTradeNo := strings.TrimSpace(resp.TradeNo); prov.ProviderKey() == payment.TypeUSDTBSC || prov.ProviderKey() == payment.ProviderJianPay {
			if upstreamTradeNo != "" {
				notificationTradeNo = upstreamTradeNo
			}
		} else if paymentOrderShouldPersistUpstreamTradeNo(queryRef, upstreamTradeNo, notificationTradeNo) {
			if _, updateErr := s.entClient.PaymentOrder.Update().
				Where(paymentorder.IDEQ(o.ID)).
				SetPaymentTradeNo(upstreamTradeNo).
				Save(ctx); updateErr != nil {
				slog.Error("persist upstream trade no during checkPaid failed", "orderID", o.ID, "tradeNo", upstreamTradeNo, "error", updateErr)
			} else {
				o.PaymentTradeNo = upstreamTradeNo
			}
			notificationTradeNo = upstreamTradeNo
		}
		if err := s.handlePaymentNotification(ctx, &payment.PaymentNotification{TradeNo: notificationTradeNo, OrderID: o.OutTradeNo, Amount: resp.Amount, Status: payment.ProviderStatusSuccess, Metadata: resp.Metadata}, prov.ProviderKey(), true); err != nil {
			slog.Error("fulfillment failed during checkPaid", "orderID", o.ID, "error", err)
			if prov.ProviderKey() == payment.ProviderJianPay {
				return ""
			}
			// Still return already_paid — order was paid, fulfillment can be retried
		}
		return checkPaidResultAlreadyPaid
	}
	if !opts.cancelIfUnpaid {
		return ""
	}
	if cp, ok := prov.(payment.CancelableProvider); ok {
		finishProviderCall := servertiming.ObserveDependency(ctx, "payment")
		_ = cp.CancelPayment(ctx, queryRef)
		finishProviderCall()
	}
	return ""
}

func requeryPaidOrderOnce(ctx context.Context, prov payment.Provider, queryRef string) (*payment.QueryOrderResponse, bool) {
	if prov == nil || strings.TrimSpace(queryRef) == "" {
		return nil, false
	}
	finishProviderCall := servertiming.ObserveDependency(ctx, "payment")
	resp, err := prov.QueryOrder(ctx, queryRef)
	finishProviderCall()
	if err != nil {
		slog.Warn("query upstream retry failed", "queryRef", queryRef, "error", err)
		return nil, false
	}
	if resp == nil || resp.Status != payment.ProviderStatusPaid || !isValidProviderAmount(resp.Amount) {
		return nil, false
	}
	return resp, true
}

func paymentOrderQueryReference(order *dbent.PaymentOrder, prov payment.Provider) string {
	if order == nil {
		return ""
	}

	providerKey := ""
	if prov != nil {
		providerKey = strings.TrimSpace(prov.ProviderKey())
	}
	if providerKey == "" {
		if snapshot := psOrderProviderSnapshot(order); snapshot != nil {
			providerKey = strings.TrimSpace(snapshot.ProviderKey)
		}
	}
	if providerKey == "" {
		providerKey = strings.TrimSpace(psStringValue(order.ProviderKey))
	}
	if providerKey == "" {
		providerKey = strings.TrimSpace(order.PaymentType)
	}

	switch payment.GetBasePaymentType(providerKey) {
	case payment.ProviderGatewayFiat:
		return strings.TrimSpace(order.OutTradeNo)
	case payment.ProviderJianPay:
		// Never send the merchant order number as a platform orderId. Orders
		// without a saved ID remain recoverable through a verified callback.
		return strings.TrimSpace(order.PaymentTradeNo)
	case payment.TypeAlipay, payment.TypeEasyPay, payment.TypeWxpay, payment.ProviderZhifuFM:
		return strings.TrimSpace(order.OutTradeNo)
	default:
		if tradeNo := strings.TrimSpace(order.PaymentTradeNo); tradeNo != "" {
			return tradeNo
		}
		return strings.TrimSpace(order.OutTradeNo)
	}
}

func paymentOrderShouldPersistUpstreamTradeNo(queryRef, upstreamTradeNo, currentTradeNo string) bool {
	upstreamTradeNo = strings.TrimSpace(upstreamTradeNo)
	if upstreamTradeNo == "" {
		return false
	}
	if strings.EqualFold(upstreamTradeNo, strings.TrimSpace(currentTradeNo)) {
		return false
	}
	if strings.EqualFold(upstreamTradeNo, strings.TrimSpace(queryRef)) {
		return false
	}
	return true
}

// VerifyOrderByOutTradeNo actively queries the upstream provider to check
// if a payment was made, and processes it if so. This handles the case where
// the provider's notify callback was missed (e.g. EasyPay popup mode).
func (s *PaymentService) VerifyOrderByOutTradeNo(ctx context.Context, outTradeNo string, userID int64) (*dbent.PaymentOrder, error) {
	outTradeNo, err := normalizeOrderLookupOutTradeNo(outTradeNo)
	if err != nil {
		return nil, err
	}
	o, err := s.entClient.PaymentOrder.Query().
		Where(paymentorder.OutTradeNo(outTradeNo)).
		Only(ctx)
	// Legacy native checkouts returned the gateway ID. Resolve it only for the
	// authenticated owner and this provider; never broaden the anonymous lookup.
	if dbent.IsNotFound(err) && userID > 0 {
		o, err = s.entClient.PaymentOrder.Query().Where(paymentorder.UserIDEQ(userID),
			paymentorder.ProviderKeyEQ(payment.ProviderGatewayFiat), paymentorder.PaymentTradeNoEQ(outTradeNo)).Only(ctx)
	}
	if err != nil {
		return nil, infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	if o.UserID != userID {
		return nil, infraerrors.Forbidden("FORBIDDEN", "no permission for this order")
	}
	// Only verify orders that are still pending or recently expired.
	// Gateway orders are throttled per order: each check costs a signed gateway query.
	if (o.Status == OrderStatusPending || o.Status == OrderStatusExpired || (o.Status == OrderStatusCancelled && psStringValue(o.ProviderKey) == payment.ProviderGatewayFiat)) &&
		(psStringValue(o.ProviderKey) != payment.ProviderBepusdt && psStringValue(o.ProviderKey) != payment.ProviderGatewayFiat || bepusdtVerifyAllowed(o.ID, time.Now())) {
		result := s.reconcilePaid(ctx, o)
		if result == checkPaidResultAlreadyPaid {
			// Reload order to get updated status
			o, err = s.entClient.PaymentOrder.Get(ctx, o.ID)
			if err != nil {
				return nil, fmt.Errorf("reload order: %w", err)
			}
		}
	}
	return s.attachFMReviewStatus(ctx, o), nil
}

// ReconcilePendingPaymentOrders actively checks recent pending Alipay and WeChat
// orders so missed provider notifications do not wait until order expiry to fulfill.
func (s *PaymentService) ReconcilePendingPaymentOrders(ctx context.Context) (int, error) {
	now := time.Now()
	orders, err := s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.StatusEQ(OrderStatusPending),
			paymentorder.ExpiresAtGT(now),
			paymentorder.Or(
				paymentorder.ProviderKeyEQ(payment.ProviderGatewayFiat),
				paymentorder.PaymentTypeEQ(payment.TypeWxpay),
				paymentorder.PaymentTypeHasPrefix(payment.TypeWxpay+"_"),
				paymentorder.ProviderKeyEQ(payment.TypeWxpay),
				paymentorder.ProviderKeyHasPrefix(payment.TypeWxpay+"_"),
				paymentorder.PaymentTypeEQ(payment.TypeAlipay),
				paymentorder.PaymentTypeHasPrefix(payment.TypeAlipay+"_"),
				paymentorder.ProviderKeyEQ(payment.TypeAlipay),
				paymentorder.ProviderKeyHasPrefix(payment.TypeAlipay+"_"),
			),
		).
		Order(dbent.Asc(paymentorder.FieldCreatedAt)).
		Limit(pendingPaymentReconcileLimit).
		All(ctx)
	if err != nil {
		return 0, fmt.Errorf("query pending payment orders: %w", err)
	}

	recovered := 0
	for _, order := range orders {
		if s.reconcilePaid(ctx, order) == checkPaidResultAlreadyPaid {
			recovered++
		}
	}
	return recovered, nil
}

// ReconcilePendingCryptoOrders actively checks pending on-chain payment orders.
// Blockchain providers do not send webhooks in the first implementation, so
// this periodic reconciliation is the authoritative auto-credit path.
func (s *PaymentService) ReconcilePendingCryptoOrders(ctx context.Context) (int, error) {
	s.cryptoReconcileMu.Lock()
	defer s.cryptoReconcileMu.Unlock()
	now := time.Now()
	orders, err := s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.IDGT(s.cryptoReconcileCursor),
			paymentorder.StatusIn(OrderStatusPending, OrderStatusExpired, OrderStatusCancelled),
			paymentorder.ExpiresAtGT(now.Add(-paymentGraceMinutes*time.Minute)),
			paymentorder.Or(
				paymentorder.PaymentTypeEQ(payment.TypeUSDTBSC),
				paymentorder.ProviderKeyEQ(payment.TypeUSDTBSC),
			),
		).
		Order(dbent.Asc(paymentorder.FieldID)).
		Limit(pendingCryptoReconcileLimit).
		All(ctx)
	if err != nil {
		return 0, fmt.Errorf("query pending crypto orders: %w", err)
	}
	if len(orders) == 0 {
		s.cryptoReconcileCursor = 0
		return 0, nil
	}

	recovered := 0
	for _, order := range orders {
		if err := ctx.Err(); err != nil {
			return recovered, err
		}
		// Advance even on a provider timeout; the next sweep must reach newer orders.
		s.cryptoReconcileCursor = order.ID
		orderCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if s.reconcilePaid(orderCtx, order) == checkPaidResultAlreadyPaid {
			recovered++
		}
		cancel()
	}
	if len(orders) < pendingCryptoReconcileLimit {
		s.cryptoReconcileCursor = 0
	}
	return recovered, nil
}

// VerifyOrderPublic returns the currently persisted public order state without
// triggering any upstream reconciliation. Signed resume-token recovery is the
// only public recovery path allowed to query upstream state.
func (s *PaymentService) VerifyOrderPublic(ctx context.Context, outTradeNo string) (*dbent.PaymentOrder, error) {
	outTradeNo, err := normalizeOrderLookupOutTradeNo(outTradeNo)
	if err != nil {
		return nil, err
	}
	o, err := s.entClient.PaymentOrder.Query().
		Where(paymentorder.OutTradeNo(outTradeNo)).
		Only(ctx)
	if err != nil {
		return nil, infraerrors.NotFound("NOT_FOUND", "order not found")
	}
	return s.attachFMReviewStatus(ctx, o), nil
}

func normalizeOrderLookupOutTradeNo(raw string) (string, error) {
	outTradeNo := strings.TrimSpace(raw)
	if outTradeNo == "" {
		return "", infraerrors.BadRequest("INVALID_OUT_TRADE_NO", "out_trade_no is required")
	}
	if len(outTradeNo) > 64 {
		return "", infraerrors.BadRequest("INVALID_OUT_TRADE_NO", "out_trade_no is invalid")
	}
	for _, ch := range outTradeNo {
		switch {
		case ch >= 'a' && ch <= 'z':
		case ch >= 'A' && ch <= 'Z':
		case ch >= '0' && ch <= '9':
		case ch == '_' || ch == '-':
		default:
			return "", infraerrors.BadRequest("INVALID_OUT_TRADE_NO", "out_trade_no is invalid")
		}
	}
	return outTradeNo, nil
}

func (s *PaymentService) ExpireTimedOutOrders(ctx context.Context) (int, error) {
	now := time.Now()
	orders, err := s.entClient.PaymentOrder.Query().Where(paymentorder.StatusEQ(OrderStatusPending), paymentorder.ExpiresAtLTE(now)).All(ctx)
	if err != nil {
		return 0, fmt.Errorf("query expired: %w", err)
	}
	n := 0
	for _, o := range orders {
		// Check upstream payment status before expiring — the user may have
		// paid just before timeout and the webhook hasn't arrived yet.
		outcome, _ := s.cancelCore(ctx, o, OrderStatusExpired, "system", "order expired")
		if outcome == checkPaidResultAlreadyPaid {
			slog.Info("order was paid during expiry", "orderID", o.ID)
			continue
		}
		if outcome != "" {
			n++
		}
	}
	return n, nil
}

// getOrderProvider creates a provider using the order's original instance config.
// Falls back to registry lookup if instance ID is missing (legacy orders).
func (s *PaymentService) getOrderProvider(ctx context.Context, o *dbent.PaymentOrder) (payment.Provider, error) {
	inst, err := s.getOrderProviderInstance(ctx, o)
	if err != nil {
		return nil, fmt.Errorf("load order provider instance: %w", err)
	}
	if inst != nil {
		if inst.ProviderKey == payment.ProviderLoucer {
			return s.createLoucerOrderProvider(ctx, inst, o)
		}
		return s.createProviderFromInstance(ctx, inst)
	}
	if !paymentOrderAllowsRegistryFallback(o) {
		return nil, fmt.Errorf("order %d provider instance is unresolved", o.ID)
	}
	providerKey := paymentOrderFallbackProviderKey(s.registry, o)
	if providerKey == "" {
		return nil, fmt.Errorf("order %d provider fallback key is missing", o.ID)
	}
	if !s.webhookRegistryFallbackAllowed(ctx, providerKey) {
		return nil, fmt.Errorf("order %d provider fallback is ambiguous for %s", o.ID, providerKey)
	}
	s.EnsureProviders(ctx)
	return s.registry.GetProvider(o.PaymentType)
}

func paymentOrderAllowsRegistryFallback(order *dbent.PaymentOrder) bool {
	if order == nil {
		return false
	}
	if psOrderProviderSnapshot(order) != nil {
		return false
	}
	if strings.TrimSpace(psStringValue(order.ProviderInstanceID)) != "" {
		return false
	}
	if strings.TrimSpace(psStringValue(order.ProviderKey)) != "" {
		return false
	}
	return true
}

func paymentOrderFallbackProviderKey(registry *payment.Registry, order *dbent.PaymentOrder) string {
	if order == nil {
		return ""
	}
	if registry != nil {
		if key := strings.TrimSpace(registry.GetProviderKey(payment.PaymentType(order.PaymentType))); key != "" {
			return key
		}
	}
	return strings.TrimSpace(payment.GetBasePaymentType(strings.TrimSpace(order.PaymentType)))
}

func (s *PaymentService) createProviderFromInstance(ctx context.Context, inst *dbent.PaymentProviderInstance) (payment.Provider, error) {
	if inst == nil {
		return nil, fmt.Errorf("payment provider instance is missing")
	}

	cfg, err := s.loadBalancer.GetInstanceConfig(ctx, int64(inst.ID))
	if err != nil {
		return nil, fmt.Errorf("load provider instance config: %w", err)
	}
	if inst.PaymentMode != "" {
		cfg["paymentMode"] = inst.PaymentMode
	}

	instID := strconv.FormatInt(int64(inst.ID), 10)
	prov, err := createPaymentProviderFromInstance(inst.ProviderKey, instID, cfg)
	if err != nil {
		return nil, fmt.Errorf("create provider from instance: %w", err)
	}
	return prov, nil
}

func psStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
