package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"entgo.io/ent/dialect"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/ent/paymentproviderinstance"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// validateProviderConfig runs the provider's constructor to surface config-level
// errors at save time (e.g. wxpay missing certSerial), instead of only failing
// when an order is created. Returns the structured ApplicationError from the
// constructor so the frontend i18n layer can localize it.
//
// Only validates enabled instances — a disabled instance may be a half-filled
// draft the admin will complete later.
func (s *PaymentConfigService) validateProviderConfig(providerKey string, config map[string]string) error {
	_, err := provider.CreateProvider(providerKey, "_validate_", config)
	return err
}

// --- Provider Instance CRUD ---

func (s *PaymentConfigService) ListProviderInstances(ctx context.Context) ([]*dbent.PaymentProviderInstance, error) {
	return s.entClient.PaymentProviderInstance.Query().Order(paymentproviderinstance.BySortOrder()).All(ctx)
}

// ProviderInstanceResponse is the API response for a provider instance.
type ProviderInstanceResponse struct {
	ID              int64             `json:"id"`
	ProviderKey     string            `json:"provider_key"`
	Name            string            `json:"name"`
	Config          map[string]string `json:"config"`
	SupportedTypes  []string          `json:"supported_types"`
	Limits          string            `json:"limits"`
	Enabled         bool              `json:"enabled"`
	RefundEnabled   bool              `json:"refund_enabled"`
	AllowUserRefund bool              `json:"allow_user_refund"`
	SortOrder       int               `json:"sort_order"`
	PaymentMode     string            `json:"payment_mode"`
}

// ListProviderInstancesWithConfig returns provider instances with decrypted config.
func (s *PaymentConfigService) ListProviderInstancesWithConfig(ctx context.Context) ([]ProviderInstanceResponse, error) {
	instances, err := s.entClient.PaymentProviderInstance.Query().
		Order(paymentproviderinstance.BySortOrder()).All(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]ProviderInstanceResponse, 0, len(instances))
	for _, inst := range instances {
		resp := ProviderInstanceResponse{
			ID: int64(inst.ID), ProviderKey: inst.ProviderKey, Name: inst.Name,
			SupportedTypes: splitTypes(inst.SupportedTypes), Limits: inst.Limits,
			Enabled: inst.Enabled, RefundEnabled: inst.RefundEnabled, AllowUserRefund: inst.AllowUserRefund,
			SortOrder: inst.SortOrder, PaymentMode: inst.PaymentMode,
		}
		resp.Config, err = s.decryptAndMaskConfig(inst.ProviderKey, inst.Config)
		if err != nil {
			return nil, fmt.Errorf("decrypt config for instance %d: %w", inst.ID, err)
		}
		result = append(result, resp)
	}
	return result, nil
}

// decryptAndMaskConfig returns the stored config with sensitive fields omitted.
// Admin UIs display masked placeholders for these; the raw values never leave
// the server. Callers that need the full config (e.g. payment runtime) must
// use decryptConfig directly.
func (s *PaymentConfigService) decryptAndMaskConfig(providerKey, encrypted string) (map[string]string, error) {
	cfg, err := s.decryptConfig(encrypted)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, nil
	}
	masked := make(map[string]string, len(cfg))
	for k, v := range cfg {
		if isSensitiveProviderConfigField(providerKey, k) {
			continue
		}
		masked[k] = v
	}
	return masked, nil
}

// pendingOrderStatuses are order statuses considered "in progress".
var pendingOrderStatuses = []string{
	payment.OrderStatusPending,
	payment.OrderStatusPaid,
	payment.OrderStatusRecharging,
}

// providerSensitiveConfigFields is the authoritative list of config keys that
// are treated as secrets per provider. Must stay in sync with the frontend
// definition at frontend/src/components/payment/providerConfig.ts
// (PROVIDER_CONFIG_FIELDS, fields with sensitive: true).
//
// Key matching is case-insensitive. Non-listed keys (e.g. appId, notifyUrl,
// stripe publishableKey) are returned in plaintext by the admin GET API.
var providerSensitiveConfigFields = map[string]map[string]struct{}{
	payment.TypeEasyPay:         {"pkey": {}},
	payment.ProviderZhifuFM:     {"pkey": {}},
	payment.ProviderJianPay:     {"merchantkey": {}},
	payment.TypeAlipay:          {"privatekey": {}, "publickey": {}, "alipaypublickey": {}},
	payment.TypeWxpay:           {"privatekey": {}, "apiv3key": {}, "publickey": {}},
	payment.TypeStripe:          {"secretkey": {}, "webhooksecret": {}},
	payment.TypeAirwallex:       {"apikey": {}, "webhooksecret": {}},
	payment.TypeUSDTBSC:         {"bscscanapikey": {}, "apikey": {}},
	payment.ProviderBepusdt:     {"apisecret": {}, "callbacksecret": {}},
	payment.ProviderGatewayFiat: {"apisecret": {}, "callbacksecret": {}},
	payment.ProviderLoucer:      {"apisecret": {}, "callbacksecret": {}},
}

// providerPendingOrderProtectedConfigFields lists config keys that cannot be
// changed while the instance has in-progress orders. This includes secrets plus
// all provider identity fields that are snapshotted into orders or used by
// webhook/refund verification.
var providerPendingOrderProtectedConfigFields = map[string]map[string]struct{}{
	payment.ProviderLoucer:      {"apisecret": {}, "callbacksecret": {}, "merchantid": {}, "keyid": {}, "apiurl": {}},
	payment.TypeEasyPay:         {"pkey": {}, "pid": {}},
	payment.ProviderZhifuFM:     {"pkey": {}, "pid": {}, "apibase": {}, "querybase": {}, "verifyaftercallback": {}},
	payment.ProviderJianPay:     {"merchantkey": {}, "clientno": {}, "apibase": {}},
	payment.TypeAlipay:          {"privatekey": {}, "publickey": {}, "alipaypublickey": {}, "appid": {}},
	payment.TypeWxpay:           {"privatekey": {}, "apiv3key": {}, "publickey": {}, "appid": {}, "mpappid": {}, "mchid": {}, "publickeyid": {}, "certserial": {}},
	payment.TypeStripe:          {"secretkey": {}, "webhooksecret": {}, "currency": {}},
	payment.TypeAirwallex:       {"clientid": {}, "apikey": {}, "webhooksecret": {}, "apibase": {}, "accountid": {}, "currency": {}},
	payment.TypeUSDTBSC:         {"receiveaddress": {}, "tokencontract": {}, "cnyperusdt": {}, "ratemode": {}, "rateapiurl": {}, "ratejsonpath": {}, "ratecacheseconds": {}, "ratefallbacktomanual": {}, "confirmations": {}, "bscscanapibase": {}, "bscscanapikey": {}, "apikey": {}},
	payment.ProviderGatewayFiat: {"apisecret": {}, "callbacksecret": {}, "merchantid": {}, "keyid": {}, "apiurl": {}, "channelmethod": {}, "wxappid": {}},
}

func isSensitiveProviderConfigField(providerKey, fieldName string) bool {
	fields, ok := providerSensitiveConfigFields[providerKey]
	if !ok {
		return false
	}
	_, found := fields[strings.ToLower(fieldName)]
	return found
}

func hasPendingOrderProtectedConfigChange(providerKey string, currentConfig, nextConfig map[string]string) bool {
	fields, ok := providerPendingOrderProtectedConfigFields[providerKey]
	if !ok {
		return false
	}
	for fieldName := range fields {
		if providerConfigFieldValue(currentConfig, fieldName) != providerConfigFieldValue(nextConfig, fieldName) {
			return true
		}
	}
	return false
}

func providerConfigFieldValue(config map[string]string, fieldName string) string {
	for key, value := range config {
		if strings.EqualFold(key, fieldName) {
			return value
		}
	}
	return ""
}

func (s *PaymentConfigService) countPendingOrders(ctx context.Context, providerInstanceID int64) (int, error) {
	return s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.ProviderInstanceIDEQ(strconv.FormatInt(providerInstanceID, 10)),
			paymentorder.StatusIn(pendingOrderStatuses...),
		).Count(ctx)
}

func (s *PaymentConfigService) countPendingOrdersByPlan(ctx context.Context, planID int64) (int, error) {
	return s.entClient.PaymentOrder.Query().
		Where(
			paymentorder.PlanIDEQ(planID),
			paymentorder.StatusIn(pendingOrderStatuses...),
		).Count(ctx)
}

var validProviderKeys = map[string]bool{
	payment.TypeEasyPay: true, payment.TypeAlipay: true, payment.TypeWxpay: true, payment.TypeStripe: true, payment.TypeAirwallex: true, payment.TypeUSDTBSC: true,
	payment.ProviderBepusdt: true, payment.ProviderZhifuFM: true, payment.ProviderJianPay: true,
	payment.ProviderGatewayFiat: true, payment.ProviderLoucer: true,
}

func (s *PaymentConfigService) CreateProviderInstance(ctx context.Context, req CreateProviderInstanceRequest) (*dbent.PaymentProviderInstance, error) {
	if !isCryptoProviderKey(req.ProviderKey) && req.ProviderKey != payment.ProviderJianPay && req.ProviderKey != payment.ProviderGatewayFiat {
		return s.createProviderInstance(ctx, req)
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	copyService := *s
	copyService.entClient = tx.Client()
	if req.ProviderKey == payment.ProviderJianPay || req.ProviderKey == payment.ProviderGatewayFiat {
		if err = lockJianPayMerchantMethods(ctx, tx.Client()); err != nil {
			return nil, err
		}
	}
	inst, err := copyService.createProviderInstance(ctx, req)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return inst, nil
}

func lockJianPayMerchantMethods(ctx context.Context, client *dbent.Client) error {
	if client.Driver().Dialect() == dialect.Postgres {
		_, err := client.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", int64(738294017))
		return err
	}
	return nil
}

func (s *PaymentConfigService) createProviderInstance(ctx context.Context, req CreateProviderInstanceRequest) (*dbent.PaymentProviderInstance, error) {
	if err := validateJianPayPaymentMode(req.ProviderKey, req.PaymentMode); err != nil {
		return nil, err
	}
	if (req.ProviderKey == payment.ProviderBepusdt || req.ProviderKey == payment.ProviderZhifuFM || req.ProviderKey == payment.ProviderJianPay) && (req.RefundEnabled || req.AllowUserRefund) {
		return nil, infraerrors.BadRequest("REFUND_UNSUPPORTED", "this provider does not support refunds")
	}
	if (req.ProviderKey == payment.ProviderGatewayFiat || req.ProviderKey == payment.ProviderLoucer) && req.AllowUserRefund {
		return nil, infraerrors.BadRequest("REFUND_UNSUPPORTED", "gateway fiat refunds require administrator approval")
	}
	typesStr := joinTypes(req.SupportedTypes)
	if err := validateProviderRequest(req.ProviderKey, req.Name, typesStr); err != nil {
		return nil, err
	}
	if err := validateGatewayFiatMethod(req.ProviderKey, req.Config, typesStr, req.Enabled); err != nil {
		return nil, err
	}
	if req.ProviderKey == payment.TypeEasyPay || req.ProviderKey == payment.ProviderZhifuFM {
		if err := validateEasyPayCustomMethods(req.Config, typesStr); err != nil {
			return nil, err
		}
	}
	if err := s.validateVisibleMethodEnablementConflicts(ctx, 0, req.ProviderKey, typesStr, req.Enabled); err != nil {
		return nil, err
	}
	if err := s.validateJianPayMerchantMethods(ctx, 0, req.ProviderKey, req.Config, typesStr, req.Enabled); err != nil {
		return nil, err
	}
	if req.Enabled {
		if err := s.validateCryptoEnablement(ctx, 0, req.ProviderKey, req.Config, typesStr); err != nil {
			return nil, err
		}
		if err := s.validateProviderConfig(req.ProviderKey, req.Config); err != nil {
			return nil, err
		}
	}
	enc, err := s.encryptConfig(req.Config)
	if err != nil {
		return nil, err
	}
	allowUserRefund := req.AllowUserRefund && req.RefundEnabled
	return s.entClient.PaymentProviderInstance.Create().
		SetProviderKey(req.ProviderKey).SetName(req.Name).SetConfig(enc).
		SetSupportedTypes(typesStr).SetEnabled(req.Enabled).SetPaymentMode(req.PaymentMode).
		SetSortOrder(req.SortOrder).SetLimits(req.Limits).SetRefundEnabled(req.RefundEnabled).
		SetAllowUserRefund(allowUserRefund).
		Save(ctx)
}

func validateJianPayPaymentMode(providerKey, mode string) error {
	if providerKey == payment.ProviderJianPay && mode != "" && mode != "qrcode" && mode != "popup" {
		return infraerrors.BadRequest("VALIDATION_ERROR", "JianPay payment mode must be qrcode or popup")
	}
	return nil
}

func (s *PaymentConfigService) validateJianPayMerchantMethods(ctx context.Context, excludeID int64, providerKey string, config map[string]string, supportedTypes string, enabled bool) error {
	if providerKey != payment.ProviderJianPay || !enabled {
		return nil
	}
	clientNo := strings.TrimSpace(config["clientNo"])
	instances, err := s.entClient.PaymentProviderInstance.Query().Where(
		paymentproviderinstance.ProviderKeyEQ(payment.ProviderJianPay),
		paymentproviderinstance.EnabledEQ(true),
	).All(ctx)
	if err != nil {
		return fmt.Errorf("check JianPay merchant methods: %w", err)
	}
	for _, inst := range instances {
		if int64(inst.ID) == excludeID {
			continue
		}
		otherConfig, err := s.decryptConfig(inst.Config)
		if err != nil {
			return fmt.Errorf("read JianPay merchant config: %w", err)
		}
		if clientNo != "" && clientNo == strings.TrimSpace(otherConfig["clientNo"]) {
			continue
		}
		for _, method := range []string{payment.TypeAlipay, payment.TypeWxpay} {
			if payment.InstanceSupportsType(supportedTypes, payment.PaymentType(method)) && payment.InstanceSupportsType(inst.SupportedTypes, payment.PaymentType(method)) {
				return infraerrors.Conflict("JIANPAY_METHOD_MERCHANT_CONFLICT", fmt.Sprintf("JianPay payment method %s is already enabled for another merchant", method))
			}
		}
	}
	return nil
}

func validateProviderRequest(providerKey, name, supportedTypes string) error {
	if strings.TrimSpace(name) == "" {
		return infraerrors.BadRequest("VALIDATION_ERROR", "provider name is required")
	}
	if !validProviderKeys[providerKey] {
		return infraerrors.BadRequest("VALIDATION_ERROR", fmt.Sprintf("invalid provider key: %s", providerKey))
	}
	if providerKey == payment.ProviderJianPay {
		for _, method := range splitTypes(supportedTypes) {
			if method != payment.TypeAlipay && method != payment.TypeWxpay {
				return infraerrors.BadRequest("VALIDATION_ERROR", "JianPay only supports alipay and wxpay")
			}
		}
	}
	if providerKey == payment.ProviderBepusdt {
		for _, entry := range splitTypes(supportedTypes) {
			if entry != payment.TypeUSDTGateway {
				return infraerrors.BadRequest("VALIDATION_ERROR", "bepusdt only supports usdt_gateway")
			}
		}
	}
	if providerKey == payment.ProviderGatewayFiat {
		for _, entry := range splitTypes(supportedTypes) {
			if entry != payment.TypeAlipay && entry != payment.TypeWxpay {
				return infraerrors.BadRequest("VALIDATION_ERROR", "gateway fiat only supports alipay and wxpay")
			}
		}
	}
	if providerKey == payment.ProviderLoucer {
		for _, entry := range splitTypes(supportedTypes) {
			if entry != payment.TypeAlipay && entry != payment.TypeWxpay && entry != payment.TypeUSDTGateway {
				return infraerrors.BadRequest("VALIDATION_ERROR", "Loucer platform supports alipay, wxpay and usdt_gateway only")
			}
		}
	}
	// supported_types can be empty (provider accepts no payment types until configured)
	return nil
}

func validateGatewayFiatMethod(providerKey string, config map[string]string, supportedTypes string, enabled bool) error {
	if providerKey != payment.ProviderGatewayFiat {
		return nil
	}
	method := strings.TrimSpace(config["channelMethod"])
	if method == "" && !enabled {
		return nil
	}
	types := splitTypes(supportedTypes)
	if len(types) != 1 || provider.GatewayFiatMethodType(method) != types[0] {
		return infraerrors.BadRequest("VALIDATION_ERROR", "gateway fiat instance must bind exactly one payment type matching channelMethod")
	}
	return nil
}

var easyPayCustomMethodCodePattern = regexp.MustCompile(`^[a-z0-9_-]+$`)
var easyPayUpstreamMethodCodePattern = regexp.MustCompile(`^[a-z0-9_.-]+$`)

type easyPayCustomMethodConfig struct {
	Type         string `json:"type"`
	UpstreamType string `json:"upstreamType"`
	DisplayName  string `json:"displayName"`
}

func validateEasyPayCustomMethods(config map[string]string, supportedTypes string) error {
	if config == nil {
		config = map[string]string{}
	}
	raw := strings.TrimSpace(config["customMethods"])
	methods := make([]easyPayCustomMethodConfig, 0)
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &methods); err != nil {
			return infraerrors.BadRequest("VALIDATION_ERROR", "customMethods must be a JSON array")
		}
	}

	customTypes := make(map[string]struct{}, len(methods))
	for _, method := range methods {
		method.Type = strings.TrimSpace(method.Type)
		method.UpstreamType = strings.TrimSpace(method.UpstreamType)
		if method.Type == "" || method.UpstreamType == "" {
			return infraerrors.BadRequest("VALIDATION_ERROR", "customMethods upstreamType is required")
		}
		if !easyPayCustomMethodCodePattern.MatchString(method.Type) {
			return infraerrors.BadRequest("VALIDATION_ERROR", "customMethods type may only contain lowercase letters, digits, underscores, and hyphens")
		}
		if !easyPayUpstreamMethodCodePattern.MatchString(method.UpstreamType) {
			return infraerrors.BadRequest("VALIDATION_ERROR", "customMethods upstreamType may only contain lowercase letters, digits, periods, underscores, and hyphens")
		}
		if easyPayCustomMethodTypeConflictsWithBuiltin(method.Type) {
			return infraerrors.BadRequest("VALIDATION_ERROR", "customMethods type cannot start with alipay or wxpay")
		}
		if _, exists := customTypes[method.Type]; exists {
			return infraerrors.BadRequest("VALIDATION_ERROR", "duplicate customMethods type")
		}
		customTypes[method.Type] = struct{}{}
	}

	for _, supportedType := range splitTypes(supportedTypes) {
		supportedType = strings.TrimSpace(supportedType)
		if supportedType == "" || supportedType == payment.TypeAlipay || supportedType == payment.TypeWxpay {
			continue
		}
		if !easyPayCustomMethodCodePattern.MatchString(supportedType) {
			return infraerrors.BadRequest("VALIDATION_ERROR", fmt.Sprintf("supported EasyPay custom type %s may only contain lowercase letters, digits, underscores, and hyphens", supportedType))
		}
		if _, exists := customTypes[supportedType]; !exists {
			return infraerrors.BadRequest("VALIDATION_ERROR", fmt.Sprintf("supported EasyPay custom type %s has no customMethods mapping", supportedType))
		}
	}
	return nil
}

func easyPayCustomMethodTypeConflictsWithBuiltin(methodType string) bool {
	return strings.HasPrefix(methodType, payment.TypeAlipay) || strings.HasPrefix(methodType, payment.TypeWxpay)
}

// UpdateProviderInstance updates a provider instance by ID (patch semantics).
// NOTE: This function exceeds 30 lines due to per-field nil-check patch update
// boilerplate and pending-order safety checks.
func (s *PaymentConfigService) UpdateProviderInstance(ctx context.Context, id int64, req UpdateProviderInstanceRequest) (*dbent.PaymentProviderInstance, error) {
	inst, err := s.entClient.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !isCryptoProviderKey(inst.ProviderKey) && inst.ProviderKey != payment.ProviderJianPay && inst.ProviderKey != payment.ProviderGatewayFiat {
		return s.updateProviderInstance(ctx, id, req)
	}
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if inst.ProviderKey == payment.ProviderJianPay || inst.ProviderKey == payment.ProviderGatewayFiat {
		if err = lockJianPayMerchantMethods(ctx, tx.Client()); err != nil {
			return nil, err
		}
	}
	if err = lockCryptoProviderInstance(ctx, tx.Client(), id); err != nil {
		return nil, err
	}
	copyService := *s
	copyService.entClient = tx.Client()
	updated, err := copyService.updateProviderInstance(ctx, id, req)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *PaymentConfigService) updateProviderInstance(ctx context.Context, id int64, req UpdateProviderInstanceRequest) (*dbent.PaymentProviderInstance, error) {
	current, err := s.entClient.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load provider instance: %w", err)
	}
	if req.PaymentMode != nil {
		if err := validateJianPayPaymentMode(current.ProviderKey, *req.PaymentMode); err != nil {
			return nil, err
		}
	}
	var pendingOrderCount *int
	getPendingOrderCount := func() (int, error) {
		if pendingOrderCount != nil {
			return *pendingOrderCount, nil
		}
		count, err := s.countPendingOrders(ctx, id)
		if err != nil {
			return 0, fmt.Errorf("check pending orders: %w", err)
		}
		pendingOrderCount = &count
		return count, nil
	}
	nextEnabled := current.Enabled
	if req.Enabled != nil {
		nextEnabled = *req.Enabled
	}
	nextSupportedTypes := current.SupportedTypes
	if req.SupportedTypes != nil {
		nextSupportedTypes = joinTypes(req.SupportedTypes)
	}
	if err := validateProviderRequest(current.ProviderKey, current.Name, nextSupportedTypes); err != nil {
		return nil, err
	}
	if err := s.validateVisibleMethodEnablementConflicts(ctx, id, current.ProviderKey, nextSupportedTypes, nextEnabled); err != nil {
		return nil, err
	}
	var mergedConfig map[string]string
	if req.Config != nil {
		currentConfig, err := s.decryptConfig(current.Config)
		if err != nil {
			return nil, fmt.Errorf("decrypt existing config: %w", err)
		}
		mergedConfig, err = s.mergeConfig(ctx, id, req.Config)
		if err != nil {
			return nil, err
		}
		if (current.ProviderKey == payment.ProviderJianPay || current.ProviderKey == payment.ProviderGatewayFiat) && hasPendingOrderProtectedConfigChange(current.ProviderKey, currentConfig, mergedConfig) {
			count, err := s.countProviderHistory(ctx, id)
			if err != nil {
				return nil, err
			}
			if count > 0 {
				return nil, infraerrors.Conflict("PROVIDER_HISTORY_FROZEN", "merchant credentials are referenced by orders; create a new instance")
			}
		}
		if current.ProviderKey == payment.ProviderLoucer && hasPendingOrderProtectedConfigChange(current.ProviderKey, currentConfig, mergedConfig) {
			count, err := s.countProviderHistory(ctx, id)
			if err != nil {
				return nil, err
			}
			if count > 0 {
				return nil, infraerrors.Conflict("PROVIDER_HISTORY_FROZEN", "platform signing identity is referenced by historical orders; create a new instance")
			}
		}
		if isCryptoProviderKey(current.ProviderKey) && current.ProviderKey != payment.ProviderLoucer && !reflect.DeepEqual(currentConfig, mergedConfig) {
			count, e := s.countProviderHistory(ctx, id)
			if e != nil {
				return nil, e
			}
			if count > 0 {
				return nil, infraerrors.Conflict("PROVIDER_HISTORY_FROZEN", "crypto provider configuration is frozen after an order is created; create a new instance")
			}
		}
		if current.ProviderKey == payment.ProviderZhifuFM && hasPendingOrderProtectedConfigChange(current.ProviderKey, currentConfig, mergedConfig) {
			count, e := s.fmPendingReviews(ctx, id)
			if e != nil {
				return nil, e
			}
			if count > 0 {
				return nil, infraerrors.Conflict("PENDING_ORDERS", "FM instance has unresolved callback reviews")
			}
		}
		if hasPendingOrderProtectedConfigChange(current.ProviderKey, currentConfig, mergedConfig) {
			count, err := getPendingOrderCount()
			if err != nil {
				return nil, err
			}
			if count > 0 {
				return nil, infraerrors.Conflict("PENDING_ORDERS", "instance has pending orders").
					WithMetadata(map[string]string{"count": strconv.Itoa(count)})
			}
		}
	}
	if req.Enabled != nil && !*req.Enabled && !isCryptoProviderKey(current.ProviderKey) && current.ProviderKey != payment.ProviderZhifuFM && current.ProviderKey != payment.ProviderJianPay {
		count, err := getPendingOrderCount()
		if err != nil {
			return nil, err
		}
		if count > 0 {
			return nil, infraerrors.Conflict("PENDING_ORDERS", "instance has pending orders").
				WithMetadata(map[string]string{"count": strconv.Itoa(count)})
		}
	}
	configToValidate := mergedConfig
	if configToValidate == nil {
		configToValidate, err = s.decryptConfig(current.Config)
		if err != nil {
			return nil, fmt.Errorf("decrypt existing config: %w", err)
		}
	}
	if err := validateGatewayFiatMethod(current.ProviderKey, configToValidate, nextSupportedTypes, nextEnabled); err != nil {
		return nil, err
	}
	if current.ProviderKey == payment.TypeEasyPay || current.ProviderKey == payment.ProviderZhifuFM {
		if err := validateEasyPayCustomMethods(configToValidate, nextSupportedTypes); err != nil {
			return nil, err
		}
	}
	if err := s.validateJianPayMerchantMethods(ctx, id, current.ProviderKey, configToValidate, nextSupportedTypes, nextEnabled); err != nil {
		return nil, err
	}
	// Validate merged config when the instance will end up enabled.
	// This surfaces provider-level errors (e.g. wxpay missing certSerial) at save time,
	// so admins see them in the dialog instead of only when an order is created.
	finalEnabled := current.Enabled
	if req.Enabled != nil {
		finalEnabled = *req.Enabled
	}
	if finalEnabled {
		if err := s.validateCryptoEnablement(ctx, id, current.ProviderKey, configToValidate, nextSupportedTypes); err != nil {
			return nil, err
		}
		if err := s.validateProviderConfig(current.ProviderKey, configToValidate); err != nil {
			return nil, err
		}
	}
	if (current.ProviderKey == payment.ProviderBepusdt || current.ProviderKey == payment.ProviderZhifuFM || current.ProviderKey == payment.ProviderJianPay) && ((req.RefundEnabled != nil && *req.RefundEnabled) || (req.AllowUserRefund != nil && *req.AllowUserRefund)) {
		return nil, infraerrors.BadRequest("REFUND_UNSUPPORTED", "this provider does not support refunds")
	}
	if (current.ProviderKey == payment.ProviderGatewayFiat || current.ProviderKey == payment.ProviderLoucer) && req.AllowUserRefund != nil && *req.AllowUserRefund {
		return nil, infraerrors.BadRequest("REFUND_UNSUPPORTED", "gateway fiat refunds require administrator approval")
	}
	u := s.entClient.PaymentProviderInstance.UpdateOneID(id)
	if req.Name != nil {
		u.SetName(*req.Name)
	}
	if mergedConfig != nil {
		enc, err := s.encryptConfig(mergedConfig)
		if err != nil {
			return nil, err
		}
		u.SetConfig(enc)
	}
	if req.SupportedTypes != nil {
		// Check pending orders before removing payment types
		count, err := getPendingOrderCount()
		if err != nil {
			return nil, err
		}
		if count > 0 && current.ProviderKey != payment.ProviderLoucer {
			// Platform orders retain their bound adapter after a method is disabled.
			oldTypes := strings.Split(current.SupportedTypes, ",")
			newTypes := req.SupportedTypes
			for _, ot := range oldTypes {
				ot = strings.TrimSpace(ot)
				if ot == "" {
					continue
				}
				found := false
				for _, nt := range newTypes {
					if strings.TrimSpace(nt) == ot {
						found = true
						break
					}
				}
				if !found {
					return nil, infraerrors.Conflict("PENDING_ORDERS", "cannot remove payment types while instance has pending orders").
						WithMetadata(map[string]string{"count": strconv.Itoa(count)})
				}
			}
		}
		u.SetSupportedTypes(joinTypes(req.SupportedTypes))
	}
	if req.Enabled != nil {
		u.SetEnabled(*req.Enabled)
	}
	if req.SortOrder != nil {
		u.SetSortOrder(*req.SortOrder)
	}
	if req.Limits != nil {
		u.SetLimits(*req.Limits)
	}
	if req.RefundEnabled != nil {
		u.SetRefundEnabled(*req.RefundEnabled)
		// Cascade: turning off refund_enabled also disables allow_user_refund
		if !*req.RefundEnabled {
			u.SetAllowUserRefund(false)
		}
	}
	if req.AllowUserRefund != nil {
		// Only allow enabling when refund_enabled is (or will be) true
		if *req.AllowUserRefund {
			refundEnabled := false
			if req.RefundEnabled != nil {
				refundEnabled = *req.RefundEnabled
			} else {
				refundEnabled = current.RefundEnabled
			}
			if refundEnabled {
				u.SetAllowUserRefund(true)
			}
		} else {
			u.SetAllowUserRefund(false)
		}
	}
	if req.PaymentMode != nil {
		u.SetPaymentMode(*req.PaymentMode)
	}
	return u.Save(ctx)
}

// GetUserRefundEligibleInstanceIDs returns provider instance IDs that allow user refund.
func (s *PaymentConfigService) GetUserRefundEligibleInstanceIDs(ctx context.Context) ([]string, error) {
	instances, err := s.entClient.PaymentProviderInstance.Query().
		Where(
			paymentproviderinstance.RefundEnabledEQ(true),
			paymentproviderinstance.AllowUserRefundEQ(true),
		).Select(paymentproviderinstance.FieldID).All(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(instances))
	for _, inst := range instances {
		ids = append(ids, strconv.FormatInt(int64(inst.ID), 10))
	}
	return ids, nil
}

func (s *PaymentConfigService) mergeConfig(ctx context.Context, id int64, newConfig map[string]string) (map[string]string, error) {
	inst, err := s.entClient.PaymentProviderInstance.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("load existing provider: %w", err)
	}
	existing, err := s.decryptConfig(inst.Config)
	if err != nil {
		return nil, fmt.Errorf("decrypt existing config for instance %d: %w", id, err)
	}
	if existing == nil {
		existing = map[string]string{}
	}
	for k, v := range newConfig {
		// Preserve existing secrets when the client submits an empty value
		// (admin UI omits the value to indicate "leave unchanged").
		if v == "" && isSensitiveProviderConfigField(inst.ProviderKey, k) {
			continue
		}
		existing[k] = v
	}
	return existing, nil
}

// decryptConfig parses a stored provider config. New records are AES-256-GCM
// ciphertext ("iv:authTag:ciphertext"); plaintext JSON is accepted as a legacy
// read-path shim so existing deployments can be migrated by re-saving configs.
func (s *PaymentConfigService) decryptConfig(stored string) (map[string]string, error) {
	if stored == "" {
		return nil, nil
	}
	var cfg map[string]string
	if err := json.Unmarshal([]byte(stored), &cfg); err == nil {
		return cfg, nil
	}
	if len(s.encryptionKey) == payment.AES256KeySize {
		if plaintext, err := payment.Decrypt(stored, s.encryptionKey); err == nil {
			if err := json.Unmarshal([]byte(plaintext), &cfg); err == nil {
				return cfg, nil
			}
		}
	}
	slog.Warn("payment provider config unreadable, treating as empty for re-entry",
		"stored_len", len(stored))
	return nil, nil
}

func (s *PaymentConfigService) DeleteProviderInstance(ctx context.Context, id int64) error {
	inst, loadErr := s.entClient.PaymentProviderInstance.Get(ctx, id)
	if loadErr != nil {
		return loadErr
	}
	if isCryptoProviderKey(inst.ProviderKey) || inst.ProviderKey == payment.ProviderJianPay || inst.ProviderKey == payment.ProviderGatewayFiat {
		tx, err := s.entClient.Tx(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err = lockCryptoProviderInstance(ctx, tx.Client(), id); err != nil {
			return err
		}
		copyService := *s
		copyService.entClient = tx.Client()
		count, err := copyService.countProviderHistory(ctx, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return infraerrors.Conflict("PROVIDER_HISTORY_FROZEN", "payment provider is referenced by historical orders and cannot be deleted; disable it instead")
		}
		if err = tx.PaymentProviderInstance.DeleteOneID(id).Exec(ctx); err != nil {
			return err
		}
		return tx.Commit()
	}
	count, err := s.countPendingOrders(ctx, id)
	if err != nil {
		return fmt.Errorf("check pending orders: %w", err)
	}
	if inst.ProviderKey == payment.ProviderZhifuFM {
		pending, queryErr := s.fmPendingReviews(ctx, id)
		if queryErr != nil {
			return queryErr
		}
		count += pending
	}
	if count > 0 {
		return infraerrors.Conflict("PENDING_ORDERS",
			fmt.Sprintf("this instance has %d in-progress orders and cannot be deleted — wait for orders to complete or disable the instance first", count))
	}
	return s.entClient.PaymentProviderInstance.DeleteOneID(id).Exec(ctx)
}

// encryptConfig serialises and encrypts a provider config for storage.
func (s *PaymentConfigService) encryptConfig(cfg map[string]string) (string, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("marshal config: %w", err)
	}
	if len(s.encryptionKey) != payment.AES256KeySize {
		return "", infraerrors.InternalServer("PAYMENT_CONFIG_ENCRYPTION_UNAVAILABLE", "payment config encryption key is not configured")
	}
	encrypted, err := payment.Encrypt(string(data), s.encryptionKey)
	if err != nil {
		return "", fmt.Errorf("encrypt config: %w", err)
	}
	return encrypted, nil
}
