package service

import (
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentproviderinstance"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	maxBalanceRechargeBonusPercent = 100.0
)

const (
	SettingPaymentEnabled                = "payment_enabled"
	SettingMinRechargeAmount             = "MIN_RECHARGE_AMOUNT"
	SettingMaxRechargeAmount             = "MAX_RECHARGE_AMOUNT"
	SettingDailyRechargeLimit            = "DAILY_RECHARGE_LIMIT"
	SettingOrderTimeoutMinutes           = "ORDER_TIMEOUT_MINUTES"
	SettingMaxPendingOrders              = "MAX_PENDING_ORDERS"
	SettingEnabledPaymentTypes           = "ENABLED_PAYMENT_TYPES"
	SettingLoadBalanceStrategy           = "LOAD_BALANCE_STRATEGY"
	SettingBalancePayDisabled            = "BALANCE_PAYMENT_DISABLED"
	SettingBalanceRechargeMult           = "BALANCE_RECHARGE_MULTIPLIER"
	SettingBalanceRechargeBonusDisplay   = "BALANCE_RECHARGE_BONUS_DISPLAY_ENABLED"
	SettingBalanceRechargeBonusEnabled   = "BALANCE_RECHARGE_BONUS_ENABLED"
	SettingBalanceRechargeBonusThreshold = "BALANCE_RECHARGE_BONUS_THRESHOLD"
	SettingBalanceRechargeBonusPercent   = "BALANCE_RECHARGE_BONUS_PERCENT"
	// SettingSubscriptionUSDToCNYRate is the optional subscription CNY conversion rate (1 USD = X CNY).
	// 0 or empty keeps the legacy behavior: subscription payments charge the plan price directly.
	SettingSubscriptionUSDToCNYRate      = "SUBSCRIPTION_USD_TO_CNY_RATE"
	SettingRechargeFeeRate               = "RECHARGE_FEE_RATE"
	SettingProductNamePrefix             = "PRODUCT_NAME_PREFIX"
	SettingProductNameSuffix             = "PRODUCT_NAME_SUFFIX"
	SettingHelpImageURL                  = "PAYMENT_HELP_IMAGE_URL"
	SettingHelpText                      = "PAYMENT_HELP_TEXT"
	SettingCancelRateLimitOn             = "CANCEL_RATE_LIMIT_ENABLED"
	SettingCancelRateLimitMax            = "CANCEL_RATE_LIMIT_MAX"
	SettingCancelWindowSize              = "CANCEL_RATE_LIMIT_WINDOW"
	SettingCancelWindowUnit              = "CANCEL_RATE_LIMIT_UNIT"
	SettingCancelWindowMode              = "CANCEL_RATE_LIMIT_WINDOW_MODE"
	SettingAlipayForceQRCode             = "ALIPAY_FORCE_QRCODE"
	SettingAlipayMobilePrecreateDeepLink = "ALIPAY_MOBILE_PRECREATE_DEEP_LINK"
)

// Default values for payment configuration settings.
const (
	defaultOrderTimeoutMin  = 30
	defaultMaxPendingOrders = 3
)

// PaymentConfig holds the payment system configuration.
type PaymentConfig struct {
	Enabled                            bool                `json:"enabled"`
	MinAmount                          float64             `json:"min_amount"`
	MaxAmount                          float64             `json:"max_amount"`
	DailyLimit                         float64             `json:"daily_limit"`
	OrderTimeoutMin                    int                 `json:"order_timeout_minutes"`
	MaxPendingOrders                   int                 `json:"max_pending_orders"`
	EnabledTypes                       []string            `json:"enabled_payment_types"`
	BalanceDisabled                    bool                `json:"balance_disabled"`
	BalanceRechargeMultiplier          float64             `json:"balance_recharge_multiplier"`
	BalanceRechargeBonusDisplayEnabled bool                `json:"balance_recharge_bonus_display_enabled"`
	BalanceRechargeBonusEnabled        bool                `json:"balance_recharge_bonus_enabled"`
	BalanceRechargeBonusThreshold      float64             `json:"balance_recharge_bonus_threshold"`
	BalanceRechargeBonusPercent        float64             `json:"balance_recharge_bonus_percent"`
	SubscriptionUSDToCNYRate           float64             `json:"subscription_usd_to_cny_rate"`
	RechargeFeeRate                    float64             `json:"recharge_fee_rate"`
	LoadBalanceStrategy                string              `json:"load_balance_strategy"`
	ProductNamePrefix                  string              `json:"product_name_prefix"`
	ProductNameSuffix                  string              `json:"product_name_suffix"`
	HelpImageURL                       string              `json:"help_image_url"`
	HelpText                           string              `json:"help_text"`
	StripePublishableKey               string              `json:"stripe_publishable_key,omitempty"`
	RechargeBonusTiers                 []RechargeBonusTier `json:"recharge_bonus_tiers"`
	RechargeBonusMode                  string              `json:"recharge_bonus_mode"`
	RechargeBonusNotice                string              `json:"recharge_bonus_notice"`

	VisibleMethodAlipaySource  string `json:"payment_visible_method_alipay_source"`
	VisibleMethodWxpaySource   string `json:"payment_visible_method_wxpay_source"`
	VisibleMethodAlipayEnabled bool   `json:"payment_visible_method_alipay_enabled"`
	VisibleMethodWxpayEnabled  bool   `json:"payment_visible_method_wxpay_enabled"`

	// Cancel rate limit settings
	CancelRateLimitEnabled bool   `json:"cancel_rate_limit_enabled"`
	CancelRateLimitMax     int    `json:"cancel_rate_limit_max"`
	CancelRateLimitWindow  int    `json:"cancel_rate_limit_window"`
	CancelRateLimitUnit    string `json:"cancel_rate_limit_unit"`
	CancelRateLimitMode    string `json:"cancel_rate_limit_window_mode"`

	// Force Alipay mobile users to use QR code instead of mobile redirect
	AlipayForceQRCode bool `json:"alipay_force_qrcode"`
	// Use Alipay face-to-face precreate and an app deep link on mobile clients.
	AlipayMobilePrecreateDeepLink bool `json:"alipay_mobile_precreate_deep_link"`
}

// UpdatePaymentConfigRequest contains fields to update payment configuration.
type UpdatePaymentConfigRequest struct {
	Enabled                            *bool                `json:"enabled"`
	MinAmount                          *float64             `json:"min_amount"`
	MaxAmount                          *float64             `json:"max_amount"`
	DailyLimit                         *float64             `json:"daily_limit"`
	OrderTimeoutMin                    *int                 `json:"order_timeout_minutes"`
	MaxPendingOrders                   *int                 `json:"max_pending_orders"`
	EnabledTypes                       []string             `json:"enabled_payment_types"`
	BalanceDisabled                    *bool                `json:"balance_disabled"`
	BalanceRechargeMultiplier          *float64             `json:"balance_recharge_multiplier"`
	BalanceRechargeBonusDisplayEnabled *bool                `json:"balance_recharge_bonus_display_enabled"`
	BalanceRechargeBonusEnabled        *bool                `json:"balance_recharge_bonus_enabled"`
	BalanceRechargeBonusThreshold      *float64             `json:"balance_recharge_bonus_threshold"`
	BalanceRechargeBonusPercent        *float64             `json:"balance_recharge_bonus_percent"`
	SubscriptionUSDToCNYRate           *float64             `json:"subscription_usd_to_cny_rate"`
	RechargeFeeRate                    *float64             `json:"recharge_fee_rate"`
	LoadBalanceStrategy                *string              `json:"load_balance_strategy"`
	ProductNamePrefix                  *string              `json:"product_name_prefix"`
	ProductNameSuffix                  *string              `json:"product_name_suffix"`
	HelpImageURL                       *string              `json:"help_image_url"`
	HelpText                           *string              `json:"help_text"`
	RechargeBonusTiers                 *[]RechargeBonusTier `json:"recharge_bonus_tiers"`
	RechargeBonusMode                  *string              `json:"recharge_bonus_mode"`
	RechargeBonusNotice                *string              `json:"recharge_bonus_notice"`

	// Cancel rate limit settings
	CancelRateLimitEnabled *bool   `json:"cancel_rate_limit_enabled"`
	CancelRateLimitMax     *int    `json:"cancel_rate_limit_max"`
	CancelRateLimitWindow  *int    `json:"cancel_rate_limit_window"`
	CancelRateLimitUnit    *string `json:"cancel_rate_limit_unit"`
	CancelRateLimitMode    *string `json:"cancel_rate_limit_window_mode"`

	// Force Alipay mobile users to use QR code instead of mobile redirect
	AlipayForceQRCode *bool `json:"alipay_force_qrcode"`
	// Use Alipay face-to-face precreate and an app deep link on mobile clients.
	AlipayMobilePrecreateDeepLink *bool `json:"alipay_mobile_precreate_deep_link"`

	VisibleMethodAlipaySource  *string `json:"payment_visible_method_alipay_source"`
	VisibleMethodWxpaySource   *string `json:"payment_visible_method_wxpay_source"`
	VisibleMethodAlipayEnabled *bool   `json:"payment_visible_method_alipay_enabled"`
	VisibleMethodWxpayEnabled  *bool   `json:"payment_visible_method_wxpay_enabled"`
}

// MethodLimits holds per-payment-type limits.
type MethodLimits struct {
	Networks    []string `json:"networks,omitempty"`
	PaymentType string   `json:"payment_type"`
	DisplayName string   `json:"display_name,omitempty"`
	Currency    string   `json:"currency"`
	FeeRate     float64  `json:"fee_rate"`
	DailyLimit  float64  `json:"daily_limit"`
	SingleMin   float64  `json:"single_min"`
	SingleMax   float64  `json:"single_max"`
}

// MethodLimitsResponse is the full response for the user-facing /limits API.
// It includes per-method limits and the global widest range (union of all methods).
type MethodLimitsResponse struct {
	Methods   map[string]MethodLimits `json:"methods"`
	GlobalMin float64                 `json:"global_min"` // 0 = no minimum
	GlobalMax float64                 `json:"global_max"` // 0 = no maximum
}

type CreateProviderInstanceRequest struct {
	ProviderKey     string            `json:"provider_key"`
	Name            string            `json:"name"`
	Config          map[string]string `json:"config"`
	SupportedTypes  []string          `json:"supported_types"`
	Enabled         bool              `json:"enabled"`
	PaymentMode     string            `json:"payment_mode"`
	SortOrder       int               `json:"sort_order"`
	Limits          string            `json:"limits"`
	RefundEnabled   bool              `json:"refund_enabled"`
	AllowUserRefund bool              `json:"allow_user_refund"`
}

type UpdateProviderInstanceRequest struct {
	Name            *string           `json:"name"`
	Config          map[string]string `json:"config"`
	SupportedTypes  []string          `json:"supported_types"`
	Enabled         *bool             `json:"enabled"`
	PaymentMode     *string           `json:"payment_mode"`
	SortOrder       *int              `json:"sort_order"`
	Limits          *string           `json:"limits"`
	RefundEnabled   *bool             `json:"refund_enabled"`
	AllowUserRefund *bool             `json:"allow_user_refund"`
}
type CreatePlanRequest struct {
	GroupID         int64    `json:"group_id"`
	PlanType        string   `json:"plan_type"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Price           float64  `json:"price"`
	OriginalPrice   *float64 `json:"original_price"`
	Currency        string   `json:"currency"`
	ValidityDays    int      `json:"validity_days"`
	ValidityUnit    string   `json:"validity_unit"`
	Features        string   `json:"features"`
	ProductName     string   `json:"product_name"`
	QuotaResetScope string   `json:"quota_reset_scope"`
	QuotaResetValue float64  `json:"quota_reset_value"`
	ForSale         bool     `json:"for_sale"`
	SortOrder       int      `json:"sort_order"`
}

type UpdatePlanRequest struct {
	GroupID         *int64   `json:"group_id"`
	PlanType        *string  `json:"plan_type"`
	Name            *string  `json:"name"`
	Description     *string  `json:"description"`
	Price           *float64 `json:"price"`
	OriginalPrice   *float64 `json:"original_price"`
	Currency        *string  `json:"currency"`
	ValidityDays    *int     `json:"validity_days"`
	ValidityUnit    *string  `json:"validity_unit"`
	Features        *string  `json:"features"`
	ProductName     *string  `json:"product_name"`
	QuotaResetScope *string  `json:"quota_reset_scope"`
	QuotaResetValue *float64 `json:"quota_reset_value"`
	ForSale         *bool    `json:"for_sale"`
	SortOrder       *int     `json:"sort_order"`
}

// PaymentConfigService manages payment configuration and CRUD for
// provider instances, channels, and subscription plans.
type PaymentConfigService struct {
	entClient     *dbent.Client
	settingRepo   SettingRepository
	encryptionKey []byte
	returnOrigins []string
}

// NewPaymentConfigService creates a new PaymentConfigService.
func NewPaymentConfigService(entClient *dbent.Client, settingRepo SettingRepository, encryptionKey []byte) *PaymentConfigService {
	return &PaymentConfigService{entClient: entClient, settingRepo: settingRepo, encryptionKey: encryptionKey}
}

// IsPaymentEnabled returns whether the payment system is enabled.
func (s *PaymentConfigService) IsPaymentEnabled(ctx context.Context) bool {
	val, err := s.settingRepo.GetValue(ctx, SettingPaymentEnabled)
	if err != nil {
		return false
	}
	return val == "true"
}

// GetPaymentConfig returns the full payment configuration.
func (s *PaymentConfigService) GetPaymentConfig(ctx context.Context) (*PaymentConfig, error) {
	keys := []string{
		SettingPaymentEnabled, SettingMinRechargeAmount, SettingMaxRechargeAmount,
		SettingDailyRechargeLimit, SettingOrderTimeoutMinutes, SettingMaxPendingOrders,
		SettingEnabledPaymentTypes, SettingBalancePayDisabled, SettingBalanceRechargeMult, SettingBalanceRechargeBonusDisplay,
		SettingBalanceRechargeBonusEnabled, SettingBalanceRechargeBonusThreshold, SettingBalanceRechargeBonusPercent,
		SettingSubscriptionUSDToCNYRate, SettingRechargeFeeRate, SettingLoadBalanceStrategy,
		SettingRechargeBonusTiers, SettingRechargeBonusMode, SettingRechargeBonusNotice,
		SettingProductNamePrefix, SettingProductNameSuffix,
		SettingHelpImageURL, SettingHelpText,
		SettingCancelRateLimitOn, SettingCancelRateLimitMax,
		SettingCancelWindowSize, SettingCancelWindowUnit, SettingCancelWindowMode,
		SettingAlipayForceQRCode, SettingAlipayMobilePrecreateDeepLink,
		SettingPaymentVisibleMethodAlipayEnabled, SettingPaymentVisibleMethodAlipaySource,
		SettingPaymentVisibleMethodWxpayEnabled, SettingPaymentVisibleMethodWxpaySource,
	}
	vals, err := s.settingRepo.GetMultiple(ctx, keys)
	if err != nil {
		return nil, fmt.Errorf("get payment config settings: %w", err)
	}
	cfg := s.parsePaymentConfig(vals)
	// Load Stripe publishable key from the first enabled Stripe provider instance
	cfg.StripePublishableKey = s.getStripePublishableKey(ctx)
	return cfg, nil
}

func (s *PaymentConfigService) parsePaymentConfig(vals map[string]string) *PaymentConfig {
	cfg := &PaymentConfig{
		Enabled:                            vals[SettingPaymentEnabled] == "true",
		MinAmount:                          pcParseFloat(vals[SettingMinRechargeAmount], 1),
		MaxAmount:                          pcParseFloat(vals[SettingMaxRechargeAmount], 0),
		DailyLimit:                         pcParseFloat(vals[SettingDailyRechargeLimit], 0),
		OrderTimeoutMin:                    pcParseInt(vals[SettingOrderTimeoutMinutes], defaultOrderTimeoutMin),
		MaxPendingOrders:                   pcParseInt(vals[SettingMaxPendingOrders], defaultMaxPendingOrders),
		BalanceDisabled:                    vals[SettingBalancePayDisabled] == "true",
		BalanceRechargeMultiplier:          normalizeBalanceRechargeMultiplier(pcParseFloat(vals[SettingBalanceRechargeMult], defaultBalanceRechargeMultiplier)),
		BalanceRechargeBonusDisplayEnabled: vals[SettingBalanceRechargeBonusDisplay] == "true",
		BalanceRechargeBonusEnabled:        vals[SettingBalanceRechargeBonusEnabled] == "true",
		BalanceRechargeBonusThreshold:      pcParseFloat(vals[SettingBalanceRechargeBonusThreshold], 0),
		BalanceRechargeBonusPercent:        pcParseFloat(vals[SettingBalanceRechargeBonusPercent], 0),
		SubscriptionUSDToCNYRate:           normalizeSubscriptionUSDToCNYRate(pcParseFloat(vals[SettingSubscriptionUSDToCNYRate], 0)),
		RechargeFeeRate:                    pcParseFloat(vals[SettingRechargeFeeRate], 0),
		LoadBalanceStrategy:                vals[SettingLoadBalanceStrategy],
		ProductNamePrefix:                  vals[SettingProductNamePrefix],
		ProductNameSuffix:                  vals[SettingProductNameSuffix],
		HelpImageURL:                       vals[SettingHelpImageURL],
		HelpText:                           vals[SettingHelpText],
		RechargeBonusTiers:                 parseRechargeBonusTiers(vals[SettingRechargeBonusTiers]),
		RechargeBonusNotice:                vals[SettingRechargeBonusNotice],

		CancelRateLimitEnabled: vals[SettingCancelRateLimitOn] == "true",
		CancelRateLimitMax:     pcParseInt(vals[SettingCancelRateLimitMax], 10),
		CancelRateLimitWindow:  pcParseInt(vals[SettingCancelWindowSize], 1),
		CancelRateLimitUnit:    vals[SettingCancelWindowUnit],
		CancelRateLimitMode:    vals[SettingCancelWindowMode],

		AlipayForceQRCode:             vals[SettingAlipayForceQRCode] == "true",
		AlipayMobilePrecreateDeepLink: vals[SettingAlipayMobilePrecreateDeepLink] == "true",
	}
	cfg.RechargeBonusMode, _ = NormalizeRechargeBonusMode(vals[SettingRechargeBonusMode])
	cfg.AlipayMobilePrecreateDeepLink = pcEnvBoolOverride(
		SettingAlipayMobilePrecreateDeepLink,
		cfg.AlipayMobilePrecreateDeepLink,
	)
	if cfg.LoadBalanceStrategy == "" {
		cfg.LoadBalanceStrategy = payment.DefaultLoadBalanceStrategy
	}
	if raw := vals[SettingEnabledPaymentTypes]; raw != "" {
		types := make([]string, 0, len(strings.Split(raw, ",")))
		for _, t := range strings.Split(raw, ",") {
			t = strings.TrimSpace(t)
			if t != "" {
				types = append(types, t)
			}
		}
		cfg.EnabledTypes = NormalizeVisibleMethods(types)
	}
	cfg.VisibleMethodAlipaySource = NormalizeVisibleMethodSource(payment.TypeAlipay, vals[SettingPaymentVisibleMethodAlipaySource])
	cfg.VisibleMethodWxpaySource = NormalizeVisibleMethodSource(payment.TypeWxpay, vals[SettingPaymentVisibleMethodWxpaySource])
	cfg.VisibleMethodAlipayEnabled = !isFalseSettingValue(vals[SettingPaymentVisibleMethodAlipayEnabled])
	cfg.VisibleMethodWxpayEnabled = !isFalseSettingValue(vals[SettingPaymentVisibleMethodWxpayEnabled])
	return cfg
}

func pcEnvBoolOverride(key string, fallback bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return value
}

// getStripePublishableKey finds the publishable key from the first enabled Stripe provider instance.
func (s *PaymentConfigService) getStripePublishableKey(ctx context.Context) string {
	if s.entClient == nil {
		return ""
	}
	instances, err := s.entClient.PaymentProviderInstance.Query().
		Where(
			paymentproviderinstance.EnabledEQ(true),
			paymentproviderinstance.ProviderKeyEQ(payment.TypeStripe),
		).Limit(1).All(ctx)
	if err != nil || len(instances) == 0 {
		return ""
	}
	cfg, err := s.decryptConfig(instances[0].Config)
	if err != nil || cfg == nil {
		return ""
	}
	return cfg[payment.ConfigKeyPublishableKey]
}

// UpdatePaymentConfig updates the payment configuration settings.
// NOTE: This function exceeds 30 lines because each field requires an independent
// nil-check before serialisation — this is inherent to patch-style update patterns
// and cannot be meaningfully decomposed without introducing unnecessary abstraction.
func (s *PaymentConfigService) UpdatePaymentConfig(ctx context.Context, req UpdatePaymentConfigRequest) error {
	if req.VisibleMethodAlipaySource != nil {
		source, err := normalizeVisibleMethodSettingSource(payment.TypeAlipay, *req.VisibleMethodAlipaySource, boolPtrEnabled(req.VisibleMethodAlipayEnabled))
		if err != nil {
			return err
		}
		req.VisibleMethodAlipaySource = &source
	}
	if req.VisibleMethodWxpaySource != nil {
		source, err := normalizeVisibleMethodSettingSource(payment.TypeWxpay, *req.VisibleMethodWxpaySource, boolPtrEnabled(req.VisibleMethodWxpayEnabled))
		if err != nil {
			return err
		}
		req.VisibleMethodWxpaySource = &source
	}
	if req.BalanceRechargeMultiplier != nil {
		v := *req.BalanceRechargeMultiplier
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return infraerrors.BadRequest("INVALID_BALANCE_RECHARGE_MULTIPLIER", "balance recharge multiplier must be greater than 0")
		}
		// 6 位小数可容纳实时汇率（如 1 USD = 7.100000 CNY → 0.140845），
		// 到账金额仍按结算币种精度取整，余额不会被放大精度。
		if balanceRechargeMultiplierHasExcessPrecision(v) {
			return infraerrors.BadRequest("INVALID_BALANCE_RECHARGE_MULTIPLIER", "balance recharge multiplier allows at most 6 decimal places")
		}
	}
	bonusRuleEnabled := boolPtrEnabled(req.BalanceRechargeBonusEnabled)
	bonusRuleExplicitlyDisabled := req.BalanceRechargeBonusEnabled != nil && !*req.BalanceRechargeBonusEnabled
	if req.BalanceRechargeBonusThreshold != nil {
		value := *req.BalanceRechargeBonusThreshold
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || (value == 0 && !bonusRuleExplicitlyDisabled) {
			return infraerrors.BadRequest("INVALID_BALANCE_RECHARGE_BONUS_THRESHOLD", "balance recharge bonus threshold must be greater than 0")
		}
	}
	if req.BalanceRechargeBonusPercent != nil {
		value := *req.BalanceRechargeBonusPercent
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > maxBalanceRechargeBonusPercent || (value == 0 && !bonusRuleExplicitlyDisabled) {
			return infraerrors.BadRequest("INVALID_BALANCE_RECHARGE_BONUS_PERCENT", "balance recharge bonus percent must be between 0 and 100")
		}
	}
	if bonusRuleEnabled {
		if req.BalanceRechargeBonusThreshold == nil || req.BalanceRechargeBonusPercent == nil {
			return infraerrors.BadRequest("INVALID_BALANCE_RECHARGE_BONUS_RULE", "balance recharge bonus threshold and percent are required when bonus rule is enabled")
		}
	}
	if req.RechargeFeeRate != nil {
		v := *req.RechargeFeeRate
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
			return infraerrors.BadRequest("INVALID_RECHARGE_FEE_RATE", "recharge fee rate must be between 0 and 100")
		}
		// Enforce max 2 decimal places
		if math.Round(v*100) != v*100 {
			return infraerrors.BadRequest("INVALID_RECHARGE_FEE_RATE", "recharge fee rate allows at most 2 decimal places")
		}
	}
	rechargeBonusTiersValue, rechargeBonusModeValue, err := s.resolveRechargeBonusUpdate(ctx, req)
	if err != nil {
		return err
	}
	if req.RechargeBonusNotice != nil {
		if err := validateRechargeBonusNotice(*req.RechargeBonusNotice); err != nil {
			return infraerrors.BadRequest("INVALID_RECHARGE_BONUS_NOTICE", err.Error())
		}
	}
	m := make(map[string]string)
	if req.Enabled != nil {
		m[SettingPaymentEnabled] = formatBoolOrEmpty(req.Enabled)
	}
	if req.MinAmount != nil {
		m[SettingMinRechargeAmount] = formatPositiveFloat(req.MinAmount)
	}
	if req.MaxAmount != nil {
		m[SettingMaxRechargeAmount] = formatPositiveFloat(req.MaxAmount)
	}
	if req.DailyLimit != nil {
		m[SettingDailyRechargeLimit] = formatPositiveFloat(req.DailyLimit)
	}
	if req.OrderTimeoutMin != nil {
		m[SettingOrderTimeoutMinutes] = formatPositiveInt(req.OrderTimeoutMin)
	}
	if req.MaxPendingOrders != nil {
		m[SettingMaxPendingOrders] = formatPositiveInt(req.MaxPendingOrders)
	}
	if req.EnabledTypes != nil {
		m[SettingEnabledPaymentTypes] = strings.Join(req.EnabledTypes, ",")
	}
	if req.BalanceDisabled != nil {
		m[SettingBalancePayDisabled] = formatBoolOrEmpty(req.BalanceDisabled)
	}
	if req.BalanceRechargeMultiplier != nil {
		m[SettingBalanceRechargeMult] = formatBalanceRechargeMultiplier(req.BalanceRechargeMultiplier)
	}
	if req.BalanceRechargeBonusDisplayEnabled != nil {
		m[SettingBalanceRechargeBonusDisplay] = formatBoolOrEmpty(req.BalanceRechargeBonusDisplayEnabled)
	}
	if req.BalanceRechargeBonusEnabled != nil {
		m[SettingBalanceRechargeBonusEnabled] = formatBoolOrEmpty(req.BalanceRechargeBonusEnabled)
	}
	if req.BalanceRechargeBonusThreshold != nil {
		m[SettingBalanceRechargeBonusThreshold] = formatPositiveFloatExact(req.BalanceRechargeBonusThreshold)
	}
	if req.BalanceRechargeBonusPercent != nil {
		m[SettingBalanceRechargeBonusPercent] = formatPositiveFloatExact(req.BalanceRechargeBonusPercent)
	}
	if req.SubscriptionUSDToCNYRate != nil {
		m[SettingSubscriptionUSDToCNYRate] = formatPositiveFloatExact(req.SubscriptionUSDToCNYRate)
	}
	if req.RechargeFeeRate != nil {
		m[SettingRechargeFeeRate] = formatNonNegativeFloat(req.RechargeFeeRate)
	}
	if req.RechargeBonusTiers != nil {
		m[SettingRechargeBonusTiers] = rechargeBonusTiersValue
	}
	if req.RechargeBonusMode != nil {
		m[SettingRechargeBonusMode] = rechargeBonusModeValue
	}
	if req.RechargeBonusNotice != nil {
		m[SettingRechargeBonusNotice] = strings.TrimSpace(*req.RechargeBonusNotice)
	}
	if req.LoadBalanceStrategy != nil {
		m[SettingLoadBalanceStrategy] = derefStr(req.LoadBalanceStrategy)
	}
	if req.ProductNamePrefix != nil {
		m[SettingProductNamePrefix] = derefStr(req.ProductNamePrefix)
	}
	if req.ProductNameSuffix != nil {
		m[SettingProductNameSuffix] = derefStr(req.ProductNameSuffix)
	}
	if req.HelpImageURL != nil {
		m[SettingHelpImageURL] = derefStr(req.HelpImageURL)
	}
	if req.HelpText != nil {
		m[SettingHelpText] = derefStr(req.HelpText)
	}
	if req.CancelRateLimitEnabled != nil {
		m[SettingCancelRateLimitOn] = formatBoolOrEmpty(req.CancelRateLimitEnabled)
	}
	if req.CancelRateLimitMax != nil {
		m[SettingCancelRateLimitMax] = formatPositiveInt(req.CancelRateLimitMax)
	}
	if req.CancelRateLimitWindow != nil {
		m[SettingCancelWindowSize] = formatPositiveInt(req.CancelRateLimitWindow)
	}
	if req.CancelRateLimitUnit != nil {
		m[SettingCancelWindowUnit] = derefStr(req.CancelRateLimitUnit)
	}
	if req.CancelRateLimitMode != nil {
		m[SettingCancelWindowMode] = derefStr(req.CancelRateLimitMode)
	}
	if req.AlipayForceQRCode != nil {
		m[SettingAlipayForceQRCode] = formatBoolOrEmpty(req.AlipayForceQRCode)
	}
	if req.AlipayMobilePrecreateDeepLink != nil {
		m[SettingAlipayMobilePrecreateDeepLink] = formatBoolOrEmpty(req.AlipayMobilePrecreateDeepLink)
	}
	if req.VisibleMethodAlipaySource != nil {
		m[SettingPaymentVisibleMethodAlipaySource] = derefStr(req.VisibleMethodAlipaySource)
	}
	if req.VisibleMethodWxpaySource != nil {
		m[SettingPaymentVisibleMethodWxpaySource] = derefStr(req.VisibleMethodWxpaySource)
	}
	if req.VisibleMethodAlipayEnabled != nil {
		m[SettingPaymentVisibleMethodAlipayEnabled] = formatBoolOrEmpty(req.VisibleMethodAlipayEnabled)
	}
	if req.VisibleMethodWxpayEnabled != nil {
		m[SettingPaymentVisibleMethodWxpayEnabled] = formatBoolOrEmpty(req.VisibleMethodWxpayEnabled)
	}
	return s.settingRepo.SetMultiple(ctx, m)
}

func formatBoolOrEmpty(v *bool) string {
	if v == nil {
		return ""
	}
	return strconv.FormatBool(*v)
}

func boolPtrEnabled(v *bool) bool {
	return v != nil && *v
}

func formatPositiveFloat(v *float64) string {
	if v == nil || *v <= 0 {
		return "" // empty → parsePaymentConfig uses default
	}
	return strconv.FormatFloat(*v, 'f', 2, 64)
}

const balanceRechargeMultiplierMaxDecimals = 6

func balanceRechargeMultiplierHasExcessPrecision(v float64) bool {
	scaled := v * math.Pow(10, balanceRechargeMultiplierMaxDecimals)
	return math.Abs(scaled-math.Round(scaled)) > 1e-6
}

func formatBalanceRechargeMultiplier(v *float64) string {
	if v == nil || *v <= 0 {
		return "" // empty → parsePaymentConfig uses default
	}
	rounded := math.Round(*v*math.Pow(10, balanceRechargeMultiplierMaxDecimals)) / math.Pow(10, balanceRechargeMultiplierMaxDecimals)
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// formatPositiveFloatExact 保留完整精度，用于汇率等对小数位敏感的配置。
func formatPositiveFloatExact(v *float64) string {
	if v == nil || *v < 0 {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func formatNonNegativeFloat(v *float64) string {
	if v == nil || *v < 0 {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', 2, 64)
}

func formatPositiveInt(v *int) string {
	if v == nil || *v <= 0 {
		return ""
	}
	return strconv.Itoa(*v)
}

func derefStr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func splitTypes(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

func joinTypes(types []string) string {
	return strings.Join(types, ",")
}

func pcParseFloat(s string, defaultVal float64) float64 {
	if s == "" {
		return defaultVal
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return defaultVal
	}
	return v
}

func pcParseInt(s string, defaultVal int) int {
	if s == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return defaultVal
	}
	return v
}

func buildVisibleMethodSourceAvailability(instances []*dbent.PaymentProviderInstance) map[string]bool {
	available := make(map[string]bool, 4)
	for _, inst := range instances {
		switch inst.ProviderKey {
		case payment.TypeAlipay:
			if inst.SupportedTypes == "" || payment.InstanceSupportsType(inst.SupportedTypes, payment.TypeAlipay) || payment.InstanceSupportsType(inst.SupportedTypes, payment.TypeAlipayDirect) {
				available[VisibleMethodSourceOfficialAlipay] = true
			}
		case payment.TypeWxpay:
			if inst.SupportedTypes == "" || payment.InstanceSupportsType(inst.SupportedTypes, payment.TypeWxpay) || payment.InstanceSupportsType(inst.SupportedTypes, payment.TypeWxpayDirect) {
				available[VisibleMethodSourceOfficialWechat] = true
			}
		case payment.ProviderZhifuFM:
			for _, t := range splitTypes(inst.SupportedTypes) {
				if NormalizeVisibleMethod(t) == payment.TypeAlipay {
					available[VisibleMethodSourceFMAlipay] = true
				}
				if NormalizeVisibleMethod(t) == payment.TypeWxpay {
					available[VisibleMethodSourceFMWechat] = true
				}
			}
		case payment.ProviderJianPay:
			if payment.InstanceSupportsType(inst.SupportedTypes, payment.TypeAlipay) {
				available[VisibleMethodSourceJianPayAlipay] = true
			}
			if payment.InstanceSupportsType(inst.SupportedTypes, payment.TypeWxpay) {
				available[VisibleMethodSourceJianPayWechat] = true
			}
		case payment.ProviderLoucer:
			if strings.TrimSpace(inst.SupportedTypes) != "" {
				for _, method := range []string{payment.TypeAlipay, payment.TypeWxpay} {
					if payment.InstanceSupportsType(inst.SupportedTypes, method) {
						available[payment.ProviderLoucer+":"+method] = true
					}
				}
			}
		case payment.ProviderGatewayFiat:
			if payment.InstanceSupportsType(inst.SupportedTypes, payment.TypeAlipay) {
				available[VisibleMethodSourceGatewayAlipay] = true
			}
			if payment.InstanceSupportsType(inst.SupportedTypes, payment.TypeWxpay) {
				available[VisibleMethodSourceGatewayWechat] = true
			}
		case payment.TypeEasyPay:
			for _, supportedType := range splitTypes(inst.SupportedTypes) {
				switch NormalizeVisibleMethod(supportedType) {
				case payment.TypeAlipay:
					available[VisibleMethodSourceEasyPayAlipay] = true
				case payment.TypeWxpay:
					available[VisibleMethodSourceEasyPayWechat] = true
				}
			}
		}
	}
	return available
}

func applyVisibleMethodRoutingToEnabledTypes(base []string, vals map[string]string, available map[string]bool) []string {
	shouldExpose := map[string]bool{
		payment.TypeAlipay: visibleMethodShouldBeExposed(payment.TypeAlipay, vals, available),
		payment.TypeWxpay:  visibleMethodShouldBeExposed(payment.TypeWxpay, vals, available),
	}

	seen := make(map[string]struct{}, len(base)+2)
	out := make([]string, 0, len(base)+2)
	appendType := func(paymentType string) {
		paymentType = NormalizeVisibleMethod(paymentType)
		if paymentType == "" {
			return
		}
		if _, ok := seen[paymentType]; ok {
			return
		}
		seen[paymentType] = struct{}{}
		out = append(out, paymentType)
	}

	for _, paymentType := range base {
		visibleMethod := NormalizeVisibleMethod(paymentType)
		switch visibleMethod {
		case payment.TypeAlipay, payment.TypeWxpay:
			if shouldExpose[visibleMethod] {
				appendType(visibleMethod)
			}
		default:
			appendType(visibleMethod)
		}
	}

	for _, visibleMethod := range []string{payment.TypeAlipay, payment.TypeWxpay} {
		if shouldExpose[visibleMethod] {
			appendType(visibleMethod)
		}
	}
	return out
}

func visibleMethodShouldBeExposed(method string, vals map[string]string, available map[string]bool) bool {
	enabledKey := visibleMethodEnabledSettingKey(method)
	sourceKey := visibleMethodSourceSettingKey(method)
	if enabledKey == "" || sourceKey == "" || vals[enabledKey] != "true" {
		return false
	}
	source := NormalizeVisibleMethodSource(method, vals[sourceKey])
	if source == payment.ProviderLoucer {
		return available[payment.ProviderLoucer+":"+method]
	}
	return source != "" && available[source]
}
