package service

import dbent "github.com/Wei-Shaw/sub2api/ent"

func gatewayFiatCancelResult(order *dbent.PaymentOrder) string {
	if order.Status == OrderStatusCancelled && order.ProviderSnapshot["gateway_upstream_closed"] != true {
		return checkPaidResultAbandoned
	}
	return checkPaidResultCancelled
}
