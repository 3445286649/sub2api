<template>
  <AppLayout>
    <div class="mx-auto space-y-6" :class="paymentPhase !== 'select' ? 'max-w-4xl' : activeTab === 'storefront' ? 'max-w-6xl' : activeTab === 'invoice' ? 'max-w-5xl' : 'max-w-4xl'">
      <div v-if="loading" class="flex items-center justify-center py-20">
        <div class="h-8 w-8 animate-spin rounded-full border-4 border-primary-500 border-t-transparent"></div>
      </div>
      <template v-else>
        <!-- Tab Switcher (hide during payment and subscription confirm) -->
        <div v-if="tabs.length > 1 && paymentPhase === 'select' && !selectedPlan" class="relative flex rounded-xl bg-gray-100 p-1 dark:bg-dark-800">
          <!-- 滑动底块：用 transform 移动，比每格切底色更能看清移动方向 -->
          <span
            class="cp-tab-indicator pointer-events-none absolute inset-y-1 left-1 rounded-lg bg-white shadow transition-transform duration-300 ease-out dark:bg-dark-700"
            :style="tabIndicatorStyle"
            aria-hidden="true"
          />
          <button v-for="tab in tabs" :key="tab.key"
            class="relative z-10 flex-1 rounded-lg px-4 py-2.5 text-sm font-medium transition-colors"
            :class="activeTab === tab.key ? 'text-gray-900 dark:text-white' : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-300'"
            @click="activeTab = tab.key">
            {{ tab.label }}
            <!-- 右上角角标：标明卡密充值是备用渠道 -->
            <span
              v-if="tab.badge"
              class="pointer-events-none absolute -right-1 -top-2 rounded-full sm:right-1.5 sm:top-0.5 bg-amber-100 px-1.5 text-[10px] font-semibold leading-4 text-amber-700 ring-1 ring-amber-200 dark:bg-amber-500/15 dark:text-amber-300 dark:ring-amber-500/30"
              data-testid="payment-tab-badge"
            >{{ tab.badge }}</span>
          </button>
        </div>
        <!-- Payment in progress (shared by recharge and subscription) -->
        <template v-if="paymentPhase === 'paying'">
          <PaymentStatusPanel
            :order-id="paymentState.orderId"
            :amount="paymentState.amount"
            :pay-amount="paymentState.payAmount"
            :qr-code="paymentState.qrCode"
            :expires-at="paymentState.expiresAt"
            :payment-type="paymentState.paymentType"
            :pay-url="paymentState.payUrl"
            :order-type="paymentState.orderType"
            :currency="paymentState.currency || selectedCurrency"
            :crypto-amount="paymentState.cryptoAmount"
            :crypto-currency="paymentState.cryptoCurrency"
            :crypto-network="paymentState.cryptoNetwork"
            :crypto-rate="paymentState.cryptoRate"
            :crypto-rate-source="paymentState.cryptoRateSource"
            :receive-address="paymentState.receiveAddress"
            :out-trade-no="paymentState.outTradeNo"
            :mobile-alipay-deep-link="paymentState.alipayMobilePrecreateDeepLink"
            :create-stage="paymentState.createStage"
            :gateway-status="paymentState.gatewayStatus"
            :confirmations="paymentState.confirmations"
            :required-confirmations="paymentState.requiredConfirmations"
            @done="onPaymentDone"
            @success="onPaymentSuccess"
            @settled="onPaymentSettled"
            @closed="onGatewayClosed"
          />
        </template>
        <!-- Tab content (select phase) -->
        <template v-else>
          <!-- Recharge Account Card（充值与卡密充值共用） -->
          <div v-if="showAccountCard" class="card flex items-center justify-between gap-4 px-5 py-3.5">
            <div class="flex min-w-0 items-center gap-3">
              <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-primary-100 text-sm font-semibold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">
                {{ accountInitial }}
              </div>
              <div class="min-w-0">
                <p class="truncate text-sm font-semibold text-gray-900 dark:text-white">{{ accountPrimaryName }}</p>
                <p class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.rechargeAccount') }}</p>
              </div>
            </div>
            <div class="shrink-0 text-right">
              <p class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.currentBalance') }}</p>
              <p class="text-base font-bold tabular-nums text-emerald-600 dark:text-emerald-400">
                ${{ balanceDisplay }}
              </p>
            </div>
          </div>
          <!-- Neither top-up nor subscriptions available (balance recharge disabled via API while subscriptions are off) -->
          <div v-if="tabs.length === 0" class="card py-16 text-center">
            <p class="text-gray-500 dark:text-gray-400">{{ t('payment.billingUnavailable') }}</p>
          </div>
          <!-- Top-up Tab -->
          <template v-else-if="activeTab === 'recharge'">
            <div v-if="enabledMethods.length === 0" class="card py-16 text-center">
              <p class="text-gray-500 dark:text-gray-400">{{ t('payment.notAvailable') }}</p>
            </div>
            <div v-else class="cp-cols">
              <!-- 左栏：选择金额与支付方式 -->
              <div class="cp-cols-main space-y-6">
                <div class="card cp-reveal p-6">
                  <div v-if="renderedBonusNotice" class="mb-5 rounded-xl bg-amber-50 p-3 text-sm text-amber-900 dark:bg-amber-500/10 dark:text-amber-100" data-testid="recharge-bonus-notice" v-html="renderedBonusNotice"></div>
                  <AmountInput
                    v-model="amount"
                    :amounts="[10, 20, 50, 100, 200, 500, 1000, 2000, 5000]"
                    :min="hasBonusTiers && rechargeBonusMode === 'discount' ? 0 : globalMinAmount"
                    :max="hasBonusTiers && rechargeBonusMode === 'discount' ? 0 : globalMaxAmount"
                    :bonus-enabled="rechargeBonusEnabled"
                    :bonus-tiers="rechargeBonusTiers"
                    :bonus-mode="rechargeBonusMode"
                    :multiplier="balanceRechargeMultiplier"
                    :credit-multiplier="balanceRechargeCreditMultiplier"
                    :bonus-threshold="bonusThreshold"
                    :credit-amount-for="creditedBalanceAmountFor"
                    :format-credit-amount="formatCreditedBalanceAmount"
                    :currency="selectedCurrency"
                    :bonus-percent="bonusPercent"
                    :format-amount="formatSelectedPaymentAmount"
                  />
                  <p v-if="amountError" class="mt-2 text-xs text-amber-600 dark:text-amber-300">{{ amountError }}</p>
                </div>
                <div class="card cp-reveal p-6">
                  <PaymentMethodSelector
                    :methods="methodOptions"
                    :selected="selectedMethod"
                    @select="selectedMethod = $event"
                  />
                  <CryptoNetworkSelector v-if="selectedMethod === 'usdt_gateway'" v-model="selectedCryptoNetwork" :networks="gatewayNetworks" name="recharge-network" />
                  <button
                    v-if="storefrontChannels.length > 0"
                    type="button"
                    class="mt-4 inline-flex items-center gap-1 text-xs text-gray-400 transition-colors hover:text-primary-600 dark:text-dark-400 dark:hover:text-primary-300"
                    data-testid="storefront-shortcut"
                    @click="activeTab = 'storefront'"
                  >
                    {{ t('payment.storefront.shortcut') }}
                    <span aria-hidden="true">→</span>
                  </button>
                </div>
              </div>
              <!-- 右栏：固定摘要，按钮位置不随选择跳动 -->
              <div class="cp-cols-side space-y-4">
                <PaymentSummaryCard
                  :amount="validAmount"
                  :fee-rate="feeRate"
                  :fee-amount="feeAmount"
                  :total-amount="totalAmount"
                  :credited-amount="creditedAmount"
                  :credit-multiplier="bonusRuleEnabled ? 1 : balanceRechargeMultiplier"
                  :discount-amount="discountAmount"
                  :bonus-mode="hasBonusTiers ? rechargeBonusMode : 'bonus'"
                  :bonus-enabled="rechargeBonusEnabled"
                  :bonus-percent="rechargeBonusPercent"
                  :bonus-active="bonusThresholdMet"
                  :bonus-pulse="bonusPulse"
                  :currency="selectedCurrency"
                  :format-amount="formatSelectedPaymentAmount"
                />
                <button
                  :class="['btn w-full py-3 text-base font-medium', paymentButtonClass]"
                  :disabled="!canSubmit || submitting"
                  @click="handleSubmitRecharge"
                >
                  <span v-if="submitting" class="flex items-center justify-center gap-2">
                    <span class="h-4 w-4 animate-spin rounded-full border-2 border-white border-t-transparent"></span>
                    {{ t('common.processing') }}
                  </span>
                  <span v-else>{{ submitButtonLabel }}</span>
                </button>
              </div>
            </div>
            <!-- 手机端底部固定支付栏 -->
            <div v-if="validAmount > 0" class="cp-mobile-bar">
              <div class="min-w-0">
                <p class="text-[11px] text-gray-400 dark:text-dark-400">{{ t('payment.actualPay') }}</p>
                <p class="truncate text-base font-bold tabular-nums text-gray-900 dark:text-white">
                  {{ formatSelectedPaymentAmount(totalAmount) }}
                </p>
              </div>
              <button
                :class="['btn shrink-0 px-6 py-2.5 text-sm font-medium', paymentButtonClass]"
                :disabled="!canSubmit || submitting"
                @click="handleSubmitRecharge"
              >
                <span v-if="submitting" class="flex items-center gap-2">
                  <span class="h-4 w-4 animate-spin rounded-full border-2 border-white border-t-transparent"></span>
                  {{ t('common.processing') }}
                </span>
                <span v-else>{{ t('payment.createOrder') }}</span>
              </button>
            </div>
          </template>
          <!-- Subscribe Tab -->
          <template v-else-if="activeTab === 'subscription'">
            <!-- Subscription confirm (inline, replaces plan list) -->
            <template v-if="selectedPlan">
              <div class="card p-5">
                <!-- Header: platform badge + plan name -->
                <div class="mb-3 flex flex-wrap items-center gap-2">
                  <span :class="['rounded-md border px-2 py-0.5 text-xs font-medium', planBadgeClass]">
                    {{ platformLabel(selectedPlan.group_platform || '') }}
                  </span>
                  <h3 class="text-lg font-bold text-gray-900 dark:text-white">{{ selectedPlan.name }}</h3>
                </div>
                <!-- Price -->
                <div class="flex items-baseline gap-2">
                  <span v-if="selectedPlan.original_price" class="text-sm text-gray-400 line-through dark:text-gray-500">
                    {{ formatSelectedSubscriptionPaymentAmount(selectedPlan.original_price) }}
                  </span>
                  <span :class="['text-3xl font-bold', planTextClass]">{{ formatSelectedSubscriptionPaymentAmount(selectedPlan.price) }}</span>
                  <span class="text-sm text-gray-500 dark:text-gray-400">/ {{ selectedPlanSuffix }}</span>
                </div>
                <!-- Description -->
                <p v-if="selectedPlan.description" class="mt-2 text-sm leading-relaxed text-gray-500 dark:text-gray-400">
                  {{ selectedPlan.description }}
                </p>
                <!-- Rate + Limits grid -->
                <div class="mt-3 grid grid-cols-2 gap-3">
                  <div v-if="isSelectedQuotaResetPlan" class="col-span-2 rounded-lg bg-amber-50 p-3 dark:bg-amber-900/20">
                    <span class="text-xs text-amber-700 dark:text-amber-300">{{ t('payment.quotaReset.resetValue') }}</span>
                    <div class="text-lg font-semibold text-amber-800 dark:text-amber-200">
                      ${{ selectedPlan.quota_reset_value || 0 }} / {{ quotaResetScopeLabel(selectedPlan.quota_reset_scope || 'daily') }}
                    </div>
                  </div>
                  <div>
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.rate') }}</span>
                    <div class="flex items-baseline">
                      <span :class="['text-lg font-bold', planTextClass]">×{{ selectedPlan.rate_multiplier ?? 1 }}</span>
                    </div>
                  </div>
                  <div v-if="planHasPeakRate(selectedPlan)">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.peakRate') }}</span>
                    <div class="text-sm font-semibold text-amber-700 dark:text-amber-300">
                      {{ planPeakRateLabel(selectedPlan) }}
                    </div>
                  </div>
                  <div v-if="selectedPlan.daily_limit_usd != null">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.dailyLimit') }}</span>
                    <div class="text-lg font-semibold text-gray-800 dark:text-gray-200">${{ selectedPlan.daily_limit_usd }}</div>
                  </div>
                  <div v-if="selectedPlan.weekly_limit_usd != null">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.weeklyLimit') }}</span>
                    <div class="text-lg font-semibold text-gray-800 dark:text-gray-200">${{ selectedPlan.weekly_limit_usd }}</div>
                  </div>
                  <div v-if="selectedPlan.monthly_limit_usd != null">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.monthlyLimit') }}</span>
                    <div class="text-lg font-semibold text-gray-800 dark:text-gray-200">${{ selectedPlan.monthly_limit_usd }}</div>
                  </div>
                  <div v-if="selectedPlan.daily_limit_usd == null && selectedPlan.weekly_limit_usd == null && selectedPlan.monthly_limit_usd == null">
                    <span class="text-xs text-gray-400 dark:text-gray-500">{{ t('payment.planCard.quota') }}</span>
                    <div class="text-lg font-semibold text-gray-800 dark:text-gray-200">{{ t('payment.planCard.unlimited') }}</div>
                  </div>
                </div>
              </div>
              <div
                v-if="selectedActiveSubscription"
                class="card bg-white p-6 dark:bg-dark-800"
                data-test="renewal-mode-selector"
              >
                <div class="mb-3">
                  <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('payment.renewalMode.title') }}</p>
                  <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
                    {{ t('payment.renewalMode.currentExpiry', { date: formatDateTimeToMinute(selectedActiveSubscription.expires_at) }) }}
                  </p>
                </div>
                <div class="grid grid-cols-2 gap-3" role="radiogroup" :aria-label="t('payment.renewalMode.title')">
                  <button
                    v-for="mode in (['extend', 'restart'] as const)"
                    :key="mode"
                    type="button"
                    role="radio"
                    :data-test="`renewal-mode-${mode}`"
                    :aria-checked="renewalMode === mode"
                    :class="[
                      'min-h-[60px] min-w-0 rounded-lg border px-3 py-2 text-sm font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 focus-visible:ring-offset-2',
                      renewalMode === mode
                        ? 'border-primary-500 bg-primary-50 text-primary-700 shadow-sm dark:bg-primary-900/30 dark:text-primary-300'
                        : 'border-gray-300 bg-white text-gray-700 hover:border-gray-400 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200'
                    ]"
                    @click="renewalMode = mode"
                  >
                    {{ t(`payment.renewalMode.${mode}`) }}
                  </button>
                </div>
                <p class="mt-3 text-xs leading-relaxed" :class="renewalMode === 'restart' ? 'text-amber-600 dark:text-amber-400' : 'text-gray-500 dark:text-gray-400'">
                  {{ t(`payment.renewalMode.${renewalMode}Hint`) }}
                </p>
              </div>
              <div v-if="enabledMethods.length >= 1" class="card p-6">
                <PaymentMethodSelector
                  :methods="subMethodOptions"
                  :selected="selectedMethod"
                  @select="selectedMethod = $event"
                />
                <CryptoNetworkSelector v-if="selectedMethod === 'usdt_gateway'" v-model="selectedCryptoNetwork" :networks="gatewayNetworks" name="subscription-network" />
                <p v-if="selectedMethod === 'usdt_gateway' && gatewayPlanPrice === null" class="mt-3 text-sm text-amber-700 dark:text-amber-300">{{ t('payment.gateway.planCurrencyUnavailable') }}</p>
              </div>
              <div v-if="feeRate > 0 && selectedPlan.price > 0" class="card p-6">
                <div class="space-y-2 text-sm">
                  <div class="flex justify-between">
                    <span class="text-gray-500 dark:text-gray-400">{{ t('payment.amountLabel') }}</span>
                    <span class="text-gray-900 dark:text-white">{{ formatSelectedPaymentAmount(subPaymentAmount) }}</span>
                  </div>
                  <div class="flex justify-between">
                    <span class="text-gray-500 dark:text-gray-400">{{ t('payment.fee') }} ({{ feeRate }}%)</span>
                    <span class="text-gray-900 dark:text-white">{{ formatSelectedPaymentAmount(subFeeAmount) }}</span>
                  </div>
                  <div class="flex justify-between border-t border-gray-200 pt-2 dark:border-dark-600">
                    <span class="font-medium text-gray-700 dark:text-gray-300">{{ t('payment.actualPay') }}</span>
                    <span class="text-lg font-bold text-primary-600 dark:text-primary-400">{{ formatSelectedPaymentAmount(subTotalAmount) }}</span>
                  </div>
                </div>
              </div>
              <button :class="['btn w-full py-3 text-base font-medium', paymentButtonClass]" :disabled="!canSubmitSubscription || submitting" @click="confirmSubscribe">
                <span v-if="submitting" class="flex items-center justify-center gap-2">
                  <span class="h-4 w-4 animate-spin rounded-full border-2 border-white border-t-transparent"></span>
                  {{ t('common.processing') }}
                </span>
                <span v-else>{{ t('payment.createOrder') }} {{ formatSelectedPaymentAmount(subTotalAmount) }}</span>
              </button>
              <button class="btn btn-secondary w-full" @click="selectedPlan = null">{{ t('common.cancel') }}</button>
            </template>
            <!-- Plan list -->
            <template v-else>
              <div v-if="subscriptionPlans.length === 0 && visibleQuotaResetPlans.length === 0" class="card py-16 text-center">
                <Icon name="gift" size="xl" class="mx-auto mb-3 text-gray-300 dark:text-dark-600" />
                <p class="text-gray-500 dark:text-gray-400">{{ t('payment.noPlans') }}</p>
              </div>
              <div v-else class="space-y-6">
                <section v-if="subscriptionPlans.length > 0 && purchaseMode !== 'reset'" class="space-y-3">
                  <div class="flex items-center justify-between">
                    <h2 class="text-sm font-semibold text-gray-800 dark:text-gray-200">{{ t('payment.subscriptionPlans') }}</h2>
                  </div>
                  <div :class="planGridClass(subscriptionPlans.length)">
                    <SubscriptionPlanCard v-for="plan in subscriptionPlans" :key="plan.id" :plan="plan" :active-subscriptions="activeSubscriptions" @select="selectPlan" />
                  </div>
                </section>
                <section v-if="visibleQuotaResetPlans.length > 0" class="space-y-3">
                  <div class="flex items-center justify-between">
                    <h2 class="text-sm font-semibold text-gray-800 dark:text-gray-200">{{ t('payment.quotaReset.sectionTitle') }}</h2>
                    <button v-if="purchaseMode === 'reset'" class="text-xs font-medium text-primary-600 hover:text-primary-700 dark:text-primary-400" @click="clearResetFilter">
                      {{ t('payment.quotaReset.showAll') }}
                    </button>
                  </div>
                  <div :class="planGridClass(visibleQuotaResetPlans.length)">
                    <SubscriptionPlanCard v-for="plan in visibleQuotaResetPlans" :key="plan.id" :plan="plan" :active-subscriptions="activeSubscriptions" @select="selectPlan" />
                  </div>
                </section>
                <div v-else-if="purchaseMode === 'reset'" class="card py-12 text-center">
                  <Icon name="refresh" size="xl" class="mx-auto mb-3 text-gray-300 dark:text-dark-600" />
                  <p class="text-gray-500 dark:text-gray-400">{{ t('payment.quotaReset.noAvailableResetPlans') }}</p>
                </div>
              </div>
              <!-- Active subscriptions (compact, below plan list) -->
              <div v-if="activeSubscriptions.length > 0">
                <p class="mb-2 text-xs font-medium text-gray-400 dark:text-gray-500">{{ t('payment.activeSubscription') }}</p>
                <div class="space-y-2">
                  <div v-for="sub in activeSubscriptions" :key="sub.id"
                    class="flex items-center gap-3 rounded-xl border border-gray-100 bg-white px-3 py-2 dark:border-dark-700 dark:bg-dark-800">
                    <div :class="['h-6 w-1 shrink-0 rounded-full', platformAccentBarClass(sub.group?.platform || '')]" />
                    <div class="min-w-0 flex-1">
                      <div class="flex items-center gap-1.5">
                        <span class="truncate text-xs font-semibold text-gray-900 dark:text-white">{{ sub.group?.name || t('payment.groupFallback', { id: sub.group_id }) }}</span>
                        <span :class="['shrink-0 rounded-full px-1.5 py-0.5 text-[9px] font-medium', platformBadgeLightClass(sub.group?.platform || '')]">{{ platformLabel(sub.group?.platform || '') }}</span>
                      </div>
                      <div class="flex flex-wrap gap-x-3 text-[11px] text-gray-400 dark:text-gray-500">
                        <span>{{ t('payment.planCard.rate') }}: ×{{ sub.group?.rate_multiplier ?? 1 }}</span>
                        <span v-if="subscriptionHasPeakRate(sub)">{{ t('payment.planCard.peakRate') }}: {{ subscriptionPeakRateLabel(sub) }}</span>
                        <span v-if="sub.group?.daily_limit_usd == null && sub.group?.weekly_limit_usd == null && sub.group?.monthly_limit_usd == null">{{ t('payment.planCard.quota') }}: {{ t('payment.planCard.unlimited') }}</span>
                        <span v-if="sub.expires_at">{{ t('userSubscriptions.daysRemaining', { days: getDaysRemaining(sub.expires_at) }) }}</span>
                        <span v-else>{{ t('userSubscriptions.noExpiration') }}</span>
                      </div>
                    </div>
                    <span class="badge badge-success shrink-0 text-[10px]">{{ t('userSubscriptions.status.active') }}</span>
                  </div>
                </div>
              </div>
            </template>
          </template>
          <!-- 发票开具 Tab：申请开票 + 开票记录 -->
          <template v-else-if="activeTab === 'invoice'">
            <InvoicePanel @go-recharge="activeTab = 'recharge'" />
          </template>
          <!-- Storefront Tab：外部卡网购买 + 站内兑换 -->
          <template v-else-if="activeTab === 'storefront'">
            <StorefrontPanel v-model:channel-id="storefrontChannelId" :channels="storefrontChannels" />
          </template>
          <!-- Points Shop Tab -->
          <template v-else-if="activeTab === 'points'">
            <div class="grid gap-3 sm:grid-cols-3">
              <div class="card p-4">
                <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('points.available') }}</p>
                <p class="mt-1 text-2xl font-bold text-emerald-600 dark:text-emerald-400">{{ pointsAccount.available_points }}</p>
              </div>
              <div class="card p-4">
                <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('points.frozen') }}</p>
                <p class="mt-1 text-2xl font-bold text-amber-600 dark:text-amber-400">{{ pointsAccount.frozen_points }}</p>
              </div>
              <div class="card p-4">
                <p class="text-xs text-gray-500 dark:text-dark-400">{{ t('points.inviteRule') }}</p>
                <p class="mt-1 text-sm font-semibold text-gray-800 dark:text-gray-200">
                  {{ t('points.inviteRuleValue', { amount: pointsConfig.invite_threshold_amount, points: pointsConfig.invite_reward_points }) }}
                </p>
              </div>
            </div>

            <div v-if="pointsStore.loading" class="flex justify-center py-16">
              <div class="h-8 w-8 animate-spin rounded-full border-4 border-emerald-500 border-t-transparent" />
            </div>
            <div v-else-if="pointsStore.products.length === 0" class="card py-16 text-center">
              <Icon name="gift" size="xl" class="mx-auto mb-3 text-gray-300 dark:text-dark-600" />
              <p class="text-gray-500 dark:text-dark-400">{{ t('points.noProducts') }}</p>
            </div>
            <div v-else :class="planGridClass(pointsStore.products.length)">
              <PointsProductCard
                v-for="product in pointsStore.products"
                :key="product.id"
                :product="product"
                :available-points="pointsAccount.available_points"
                :loading="pointsStore.redeemingProductId === product.id"
                @redeem="selectedPointsProduct = $event"
              />
            </div>
          </template>
        </template>
        <div v-if="activeTab !== 'points' && activeTab !== 'storefront' && activeTab !== 'invoice' && (checkout.help_text || checkout.help_image_url) && paymentPhase === 'select' && !selectedPlan" class="card p-4">
          <div class="flex flex-col items-center gap-3">
            <img v-if="checkout.help_image_url" :src="checkout.help_image_url" alt=""
              class="h-40 max-w-full cursor-pointer rounded-lg object-contain transition-opacity hover:opacity-80"
              @click="previewImage = checkout.help_image_url" />
            <div v-if="checkout.help_text" class="markdown-body w-full overflow-x-auto break-words" v-html="renderedHelpText"></div>
          </div>
        </div>
      </template>
    </div>
    <!-- Renewal Plan Selection Modal -->
    <Teleport to="body">
      <Transition name="modal">
        <div v-if="showRenewalModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm p-4" @click.self="closeRenewalModal">
          <div class="relative flex max-h-full w-full max-w-lg flex-col rounded-2xl border border-gray-200 bg-white p-6 shadow-2xl dark:border-dark-700 dark:bg-dark-900">
            <!-- Close button -->
            <button class="absolute right-4 top-4 rounded-lg p-1 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-200" @click="closeRenewalModal">
              <svg class="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2"><path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" /></svg>
            </button>
            <h3 class="mb-4 shrink-0 text-lg font-semibold text-gray-900 dark:text-white">{{ t('payment.selectPlan') }}</h3>
            <div class="min-h-0 space-y-4 overflow-y-auto">
              <SubscriptionPlanCard v-for="plan in renewalPlans" :key="plan.id" :plan="plan" :active-subscriptions="activeSubscriptions" @select="selectPlanFromModal" />
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
    <!-- Image Preview Overlay -->
    <Teleport to="body">
      <Transition name="modal">
        <div v-if="previewImage" class="fixed inset-0 z-[60] flex items-center justify-center bg-black/70 backdrop-blur-sm" @click="previewImage = ''">
          <img :src="previewImage" alt="" class="max-h-[85vh] max-w-[90vw] rounded-xl object-contain shadow-2xl" />
        </div>
      </Transition>
    </Teleport>
    <ConfirmDialog
      :show="selectedPointsProduct != null"
      :title="t('points.confirmTitle')"
      :message="selectedPointsProduct ? t('points.confirmMessage', { points: selectedPointsProduct.points_price, name: selectedPointsProduct.name, balance: selectedPointsProduct.balance_amount.toFixed(2) }) : ''"
      :confirm-text="t('points.redeemNow')"
      @confirm="confirmPointsRedemption"
      @cancel="selectedPointsProduct = null"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import '@/styles/announcement-markdown.css'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { usePaymentStore } from '@/stores/payment'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { useAppStore, usePointsStore } from '@/stores'
import { FeatureFlags, resolveFeatureFlag } from '@/utils/featureFlags'
import { resolveRechargeStorefrontChannels } from '@/utils/rechargeStorefront'
import { useCountUp } from '@/composables/useCountUp'
import { paymentAPI } from '@/api/payment'
import { extractApiErrorMessage, extractI18nErrorMessage } from '@/utils/apiError'
import { isMobileDevice } from '@/utils/device'
import { hasPeakRate, formatPeakRateWindow, serverTimezoneLabel, type PeakRateFields } from '@/utils/peak-rate'
import type { SubscriptionPlan, CheckoutInfoResponse, CreateOrderResult, OrderType, CryptoNetwork, SubscriptionRenewalMode } from '@/types/payment'
import { normalizeRechargeBonusTiers, normalizeRechargeBonusMode, quoteRechargeBonus } from '@/utils/rechargeBonus'
import { formatDateTimeToMinute } from '@/utils/format'
import type { PointsProduct } from '@/types/points'
import AppLayout from '@/components/layout/AppLayout.vue'
import AmountInput from '@/components/payment/AmountInput.vue'
import PaymentMethodSelector from '@/components/payment/PaymentMethodSelector.vue'
import CryptoNetworkSelector from '@/components/payment/CryptoNetworkSelector.vue'
import { clearCryptoPaymentIntent, clearFiatPaymentIntent, cryptoPaymentRequestId, fiatPaymentRequestId, gatewaySubscriptionPrice, supportedCryptoNetworks } from '@/components/payment/cryptoGateway'
import { METHOD_ORDER, getPaymentPopupFeatures } from '@/components/payment/providerConfig'
import {
  PAYMENT_RECOVERY_STORAGE_KEY,
  buildCreateOrderPayload,
  clearPaymentRecoverySnapshot,
  decidePaymentLaunch,
  getVisibleMethods,
  normalizeVisibleMethod,
  readPaymentRecoverySnapshot,
  type PaymentRecoverySnapshot,
  writePaymentRecoverySnapshot,
} from '@/components/payment/paymentFlow'
import { platformAccentBarClass, platformBadgeLightClass, platformBadgeClass, platformTextClass, platformLabel } from '@/utils/platformColors'
import SubscriptionPlanCard from '@/components/payment/SubscriptionPlanCard.vue'
import PointsProductCard from '@/components/payment/PointsProductCard.vue'
import PaymentStatusPanel from '@/components/payment/PaymentStatusPanel.vue'
import PaymentSummaryCard from '@/components/payment/PaymentSummaryCard.vue'
import StorefrontPanel from '@/components/payment/StorefrontPanel.vue'
import InvoicePanel from '@/components/invoice/InvoicePanel.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatPaymentAmount, normalizePaymentCurrency } from '@/components/payment/currency'
import { planValiditySuffix as validitySuffixOf } from '@/components/payment/validity'
import type { PaymentMethodOption } from '@/components/payment/PaymentMethodSelector.vue'
import { buildPaymentErrorToastMessage, describePaymentScenarioError } from './paymentUx'
import { hasWechatResumeQuery, parseWechatResumeRoute, stripWechatResumeQuery } from './paymentWechatResume'

const i18n = useI18n()
const { t } = i18n
const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const paymentStore = usePaymentStore()
const subscriptionStore = useSubscriptionStore()
const appStore = useAppStore()
const pointsStore = usePointsStore()

const user = computed(() => authStore.user)
const activeSubscriptions = computed(() => subscriptionStore.activeSubscriptions)

function getDaysRemaining(expiresAt: string): number {
  const diff = new Date(expiresAt).getTime() - Date.now()
  return Math.max(0, Math.ceil(diff / (1000 * 60 * 60 * 24)))
}

function subscriptionHasPeakRate(sub: { group?: PeakRateFields | null }): boolean {
  return hasPeakRate(sub.group)
}

function subscriptionPeakRateLabel(sub: { group?: PeakRateFields | null }): string {
  return formatPeakRateWindow(sub.group, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
}

const loading = ref(true)
const submitting = ref(false)
const errorMessage = ref('')
const errorHintMessage = ref('')
type PaymentTabKey = 'recharge' | 'subscription' | 'points' | 'storefront' | 'invoice'
const activeTab = ref<PaymentTabKey>('recharge')
const purchaseMode = ref<'subscription' | 'reset'>('subscription')
const resetGroupId = ref<number | null>(null)
const amount = ref<number | null>(null)
const selectedMethod = ref('')
const selectedCryptoNetwork = ref<CryptoNetwork | ''>('')
const selectedPlan = ref<SubscriptionPlan | null>(null)
// 续费方式只在已有同分组订阅时展示；默认顺延，与后端缺省和历史订单语义一致
const renewalMode = ref<SubscriptionRenewalMode>('extend')
const previewImage = ref('')
const selectedPointsProduct = ref<PointsProduct | null>(null)

const emptyPointsAccount = { available_points: 0, frozen_points: 0, debt_points: 0, lifetime_earned: 0, lifetime_spent: 0 }
const emptyPointsConfig = { enabled: false, invite_threshold_amount: 50, invite_reward_points: 1, qualification_window_days: 30, freeze_hours: 168 }
const pointsAccount = computed(() => pointsStore.summary?.account ?? emptyPointsAccount)
const pointsConfig = computed(() => pointsStore.summary?.config ?? emptyPointsConfig)

async function confirmPointsRedemption() {
  const product = selectedPointsProduct.value
  if (!product) return
  try {
    const order = await pointsStore.redeem(product.id)
    selectedPointsProduct.value = null
    await authStore.refreshUser()
    appStore.showSuccess(t('points.redeemSuccess', { balance: order.balance_amount.toFixed(2) }))
  } catch (err: unknown) {
    appStore.showError(extractApiErrorMessage(err, t('common.error')))
  }
}

const paymentPhase = ref<'select' | 'paying'>('select')

interface CreateOrderOptions {
  openid?: string
  wechatResumeToken?: string
  paymentType?: string
  isResume?: boolean
  mobileQrFallbackAttempted?: boolean
  renewalMode?: SubscriptionRenewalMode
}

interface WeixinJSBridgeLike {
  invoke(
    action: string,
    payload: Record<string, unknown>,
    callback: (result: Record<string, unknown>) => void,
  ): void
}

function emptyPaymentState(): PaymentRecoverySnapshot {
  return {
    orderId: 0,
    amount: 0,
    qrCode: '',
    expiresAt: '',
    paymentType: '',
    payUrl: '',
    outTradeNo: '',
    clientSecret: '',
    intentId: '',
    currency: '',
    countryCode: '',
    paymentEnv: '',
    cryptoAmount: '',
    cryptoCurrency: '',
    cryptoNetwork: '',
    cryptoRate: '',
    cryptoRateSource: '',
    receiveAddress: '',
    payAmount: 0,
    orderType: '',
    paymentMode: '',
    resumeToken: '',
    alipayMobilePrecreateDeepLink: false,
    createdAt: 0,
  }
}

function getWeixinJSBridge(): WeixinJSBridgeLike | undefined {
  return (window as Window & { WeixinJSBridge?: WeixinJSBridgeLike }).WeixinJSBridge
}

function waitForWeixinJSBridge(timeoutMs = 4000): Promise<WeixinJSBridgeLike | null> {
  const existing = getWeixinJSBridge()
  if (existing) return Promise.resolve(existing)

  return new Promise((resolve) => {
    let settled = false
    const finish = (bridge: WeixinJSBridgeLike | null) => {
      if (settled) return
      settled = true
      document.removeEventListener('WeixinJSBridgeReady', handleReady)
      document.removeEventListener('onWeixinJSBridgeReady', handleReady)
      window.clearTimeout(timer)
      resolve(bridge)
    }
    const handleReady = () => finish(getWeixinJSBridge() ?? null)
    const timer = window.setTimeout(() => finish(getWeixinJSBridge() ?? null), timeoutMs)
    document.addEventListener('WeixinJSBridgeReady', handleReady, false)
    document.addEventListener('onWeixinJSBridgeReady', handleReady, false)
  })
}

async function invokeWechatJsapiPayment(payload: Record<string, unknown>): Promise<Record<string, unknown>> {
  const bridge = await waitForWeixinJSBridge()
  if (!bridge) {
    throw new Error('WECHAT_JSAPI_UNAVAILABLE')
  }
  return new Promise((resolve) => {
    bridge.invoke('getBrandWCPayRequest', payload, (result) => resolve(result || {}))
  })
}

const paymentState = ref<PaymentRecoverySnapshot>(emptyPaymentState())

function persistRecoverySnapshot(snapshot: PaymentRecoverySnapshot) {
  if (typeof window === 'undefined' || !snapshot.orderId) return
  writePaymentRecoverySnapshot(window.localStorage, snapshot, PAYMENT_RECOVERY_STORAGE_KEY)
}

function removeRecoverySnapshot() {
  if (typeof window === 'undefined') return
  clearPaymentRecoverySnapshot(window.localStorage, PAYMENT_RECOVERY_STORAGE_KEY)
}

function resetPayment() {
  paymentPhase.value = 'select'
  paymentState.value = emptyPaymentState()
  removeRecoverySnapshot()
}

async function redirectToPaymentResult(state: PaymentRecoverySnapshot): Promise<void> {
  const query: Record<string, string | undefined> = {}
  if (state.orderId > 0) {
    query.order_id = String(state.orderId)
  }
  if (state.outTradeNo) {
    query.out_trade_no = state.outTradeNo
  }
  if (state.resumeToken) {
    query.resume_token = state.resumeToken
  }
  await router.push({
    path: '/payment/result',
    query,
  })
}

function buildWechatOAuthAuthorizeUrl(
  authorizeUrl: string,
  context: { paymentType: string; orderType: OrderType; planId?: number; orderAmount: number; renewalMode?: SubscriptionRenewalMode },
): string {
  const normalizedUrl = authorizeUrl.trim()
  if (!normalizedUrl || typeof window === 'undefined') {
    return normalizedUrl
  }

  try {
    const targetUrl = new URL(normalizedUrl, window.location.origin)
    const redirectPath = targetUrl.searchParams.get('redirect') || '/purchase'
    const redirectUrl = new URL(redirectPath, window.location.origin)
    const paymentType = normalizeVisibleMethod(context.paymentType) || context.paymentType.trim() || 'wxpay'

    redirectUrl.searchParams.set('payment_type', paymentType)
    redirectUrl.searchParams.set('order_type', context.orderType)

    if (context.planId) {
      redirectUrl.searchParams.set('plan_id', String(context.planId))
    } else {
      redirectUrl.searchParams.delete('plan_id')
    }

    if (context.orderType === 'subscription' && context.renewalMode) {
      redirectUrl.searchParams.set('renewal_mode', context.renewalMode)
    } else {
      redirectUrl.searchParams.delete('renewal_mode')
    }

    if (context.orderAmount > 0) {
      redirectUrl.searchParams.set('amount', String(context.orderAmount))
    } else {
      redirectUrl.searchParams.delete('amount')
    }

    targetUrl.searchParams.set('redirect', `${redirectUrl.pathname}${redirectUrl.search}`)
    return targetUrl.toString()
  } catch {
    return normalizedUrl
  }
}

function onPaymentDone() {
  if (paymentState.value.paymentType === 'usdt_gateway' && user.value?.id) clearCryptoPaymentIntent(window.localStorage, user.value.id)
  if (user.value?.id) clearFiatPaymentIntent(window.localStorage, user.value.id)
  const wasSubscription = paymentState.value.orderType === 'subscription'
  resetPayment()
  selectedPlan.value = null
  if (wasSubscription) {
    subscriptionStore.fetchActiveSubscriptions(true).catch(() => {})
  }
}

async function onPaymentSuccess() {
  if (paymentState.value.paymentType === 'usdt_gateway' && user.value?.id) clearCryptoPaymentIntent(window.localStorage, user.value.id)
  if (user.value?.id) clearFiatPaymentIntent(window.localStorage, user.value.id)
  const completedPayment = { ...paymentState.value }
  removeRecoverySnapshot()
  authStore.refreshUser()
  if (paymentState.value.orderType === 'subscription') {
    subscriptionStore.fetchActiveSubscriptions(true).catch(() => {})
  }
  await redirectToPaymentResult(completedPayment)
}

function onPaymentSettled() {
  removeRecoverySnapshot()
}

// The gateway order is closed (expired, cancelled or rejected): drop the saved request ID so the next attempt gets a fresh order instead of the closed one.
function onGatewayClosed() {
  if (paymentState.value.paymentType === 'usdt_gateway' && user.value?.id) clearCryptoPaymentIntent(window.localStorage, user.value.id)
  if (user.value?.id) clearFiatPaymentIntent(window.localStorage, user.value.id)
}

// All checkout data from single API call
const checkout = ref<CheckoutInfoResponse>({
  methods: {}, global_min: 0, global_max: 0,
  plans: [], balance_disabled: false, balance_recharge_multiplier: 1, balance_recharge_bonus_display_enabled: false, recharge_fee_rate: 0, help_text: '', help_image_url: '', stripe_publishable_key: '',
})

const renderedHelpText = computed(() => DOMPurify.sanitize(
  marked.parse(checkout.value.help_text || '', { async: false, gfm: true, breaks: false }),
))

// 订阅功能开关（public settings 的 subscription_enabled，opt-out）。关闭后购买页只保留充值：
// 不再渲染「订阅」tab，只剩单个 tab 时顶部切换器也随之隐藏。
const subscriptionEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.subscription))

// 卡密充值：后台配置的外部卡网渠道，放在最后并挂「备用」角标
const storefrontChannels = computed(() => resolveRechargeStorefrontChannels(appStore.cachedPublicSettings))
const storefrontChannelId = ref(typeof route.query.channel === 'string' ? route.query.channel : '')

// 在线支付关闭时页面仍可能因卡密渠道而开放，此时只保留不依赖在线支付的标签
const paymentEnabled = computed(() => resolveFeatureFlag(appStore.cachedPublicSettings, FeatureFlags.payment))

const tabs = computed(() => {
	const result: { key: PaymentTabKey; label: string; badge?: string }[] = []
	if (paymentEnabled.value && !checkout.value.balance_disabled) result.push({ key: 'recharge', label: t('payment.tabTopUp') })
	if (paymentEnabled.value && subscriptionEnabled.value) result.push({ key: 'subscription', label: t('payment.tabSubscribe') })
	if (pointsConfig.value.enabled) result.push({ key: 'points', label: t('points.shop') })
	// 发票开具只针对在线实付订单，依附于充值/订阅入口存在；卡密渠道保持在最后
	if (result.some((tab) => tab.key === 'recharge' || tab.key === 'subscription')) result.push({ key: 'invoice', label: t('payment.tabInvoice') })
	if (storefrontChannels.value.length > 0) result.push({ key: 'storefront', label: t('payment.tabStorefront'), badge: t('payment.storefront.badge') })
	return result
})

const showAccountCard = computed(() =>
  tabs.value.length > 0 && (activeTab.value === 'recharge' || activeTab.value === 'storefront')
)

// tab 列表随 checkout（balance_disabled）与订阅开关变化。当前 tab 不在列表里时收敛到第一个可用 tab，
// 两个方向都覆盖：关闭订阅 → 回到充值；仅订阅站点重新打开订阅 → 进入订阅。列表为空时模板展示不可用提示。
// immediate：在线支付关闭、只剩卡密充值时，列表从一开始就不含默认的充值 tab。
watch(tabs, (available) => {
  if (available.some((tab) => tab.key === activeTab.value)) return
  const leavingSubscription = activeTab.value === 'subscription'
  activeTab.value = available[0]?.key ?? 'recharge'
  if (leavingSubscription) selectedPlan.value = null
}, { immediate: true })

const visibleMethods = computed(() => getVisibleMethods(checkout.value.methods))
const enabledMethods = computed(() => Object.keys(visibleMethods.value))
const validAmount = computed(() => amount.value ?? 0)
const balanceRechargeMultiplier = computed(() => {
  const multiplier = checkout.value.balance_recharge_multiplier
  return Number.isFinite(multiplier) && multiplier > 0 ? multiplier : 1
})
const rechargeBonusTiers = computed(() => normalizeRechargeBonusTiers(checkout.value.recharge_bonus_tiers))
const rechargeBonusMode = computed(() => normalizeRechargeBonusMode(checkout.value.recharge_bonus_mode))
const hasBonusTiers = computed(() => rechargeBonusTiers.value.length > 0)
const renderedBonusNotice = computed(() => DOMPurify.sanitize(marked.parse(checkout.value.recharge_bonus_notice || '', { async: false, gfm: true, breaks: true })))
const bonusRuleEnabled = computed(() =>
  !hasBonusTiers.value &&
  checkout.value.balance_recharge_bonus_enabled === true
  && Number(checkout.value.balance_recharge_bonus_threshold || 0) > 0
  && Number(checkout.value.balance_recharge_bonus_percent || 0) > 0
)
const bonusThreshold = computed(() => Number(checkout.value.balance_recharge_bonus_threshold || 0))
const bonusPercent = computed(() => Number(checkout.value.balance_recharge_bonus_percent || 0))
const balanceRechargeCreditMultiplier = computed(() => {
  if (bonusRuleEnabled.value) {
    if (validAmount.value >= bonusThreshold.value) {
      return 1 + (bonusPercent.value / 100)
    }
    return 1
  }
  return balanceRechargeMultiplier.value
})
function tierQuoteFor(value: number, currency = selectedCurrency.value) {
  return quoteRechargeBonus(rechargeBonusTiers.value, value, { multiplier: balanceRechargeMultiplier.value, mode: rechargeBonusMode.value, currencyDigits: currencyFractionDigits(currency) })
}
const bonusQuote = computed(() => tierQuoteFor(validAmount.value))
const payBaseAmount = computed(() => hasBonusTiers.value ? bonusQuote.value.payBase : validAmount.value)
const discountAmount = computed(() => hasBonusTiers.value ? roundPaymentAmount(validAmount.value - payBaseAmount.value, selectedCurrency.value) : 0)
const creditedAmount = computed(() => hasBonusTiers.value ? bonusQuote.value.credited : Math.round((validAmount.value * balanceRechargeCreditMultiplier.value) * 100) / 100)
const rechargeBonusEnabled = computed(() =>
  hasBonusTiers.value || checkout.value.balance_recharge_bonus_display_enabled === true &&
  (
    bonusRuleEnabled.value
    || (!bonusRuleEnabled.value && balanceRechargeMultiplier.value > 1)
  )
)
const rechargeBonusPercent = computed(() => {
  const percent = hasBonusTiers.value ? bonusQuote.value.percent : bonusRuleEnabled.value
    ? Math.round(bonusPercent.value * 100) / 100
    : Math.round((balanceRechargeMultiplier.value - 1) * 10000) / 100
  return Number.isInteger(percent) ? String(percent) : percent.toFixed(2).replace(/\.?0+$/, '')
})

function isQuotaResetPlan(plan: SubscriptionPlan): boolean {
  return plan.plan_type === 'quota_reset'
}

const subscriptionPlans = computed(() => checkout.value.plans.filter(plan => !isQuotaResetPlan(plan)))
const quotaResetPlans = computed(() => checkout.value.plans.filter(isQuotaResetPlan))
const selectedActiveSubscription = computed(() =>
  selectedPlan.value && !isQuotaResetPlan(selectedPlan.value) ? activeSubscriptionForPlan(selectedPlan.value) : undefined,
)

function activeSubscriptionForPlan(plan: SubscriptionPlan) {
  return activeSubscriptions.value.find(sub => sub.status === 'active' && sub.group_id === plan.group_id)
}

function canUseQuotaResetPlan(plan: SubscriptionPlan): boolean {
  const resetValue = plan.quota_reset_value || 0
  if (resetValue <= 0) return false
  const exactSub = activeSubscriptionForPlan(plan)
  if (exactSub?.group?.daily_limit_usd && resetValue <= exactSub.group.daily_limit_usd) return true
  return activeSubscriptions.value.some(sub =>
    sub.status === 'active'
    && !!sub.group?.daily_limit_usd
    && resetValue <= sub.group.daily_limit_usd
  )
}

const visibleQuotaResetPlans = computed(() => {
  const plans = quotaResetPlans.value.filter(canUseQuotaResetPlan)
  if (purchaseMode.value !== 'reset' || resetGroupId.value == null) return plans
  const currentSub = activeSubscriptions.value.find(sub => sub.status === 'active' && sub.group_id === resetGroupId.value)
  const currentDailyLimit = currentSub?.group?.daily_limit_usd || 0
  if (currentDailyLimit <= 0) return []
  return plans.filter(plan => (plan.quota_reset_value || 0) <= currentDailyLimit)
})

// Adaptive grid: center single card, 2-col for 2 plans, 3-col for 3+
function planGridClass(count: number): string {
  const n = count
  if (n <= 2) return 'grid grid-cols-1 gap-5 sm:grid-cols-2'
  return 'grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3'
}

// Check if an amount fits a method's [min, max]. 0 = no limit.
function amountFitsMethod(amt: number, methodType: string): boolean {
  if (amt <= 0) return true
  const ml = visibleMethods.value[methodType]
  if (!ml) return false
  if (ml.single_min > 0 && amt < ml.single_min) return false
  if (ml.single_max > 0 && amt > ml.single_max) return false
  return true
}

// Visible methods decide the amount range shown to users.
const globalMinAmount = computed(() => {
  const limits = Object.values(visibleMethods.value)
  if (limits.length === 0) return 0
  if (limits.some(limit => limit.single_min <= 0)) return 0
  return Math.min(...limits.map(limit => limit.single_min))
})
const globalMaxAmount = computed(() => {
  const limits = Object.values(visibleMethods.value)
  if (limits.length === 0) return 0
  if (limits.some(limit => limit.single_max <= 0)) return 0
  return Math.max(...limits.map(limit => limit.single_max))
})

// Selected method's limits (for validation and error messages)
const selectedLimit = computed(() => visibleMethods.value[selectedMethod.value])
const gatewayNetworks = computed(() => supportedCryptoNetworks(visibleMethods.value.usdt_gateway?.networks))
const networkSelected = computed(() => selectedMethod.value !== 'usdt_gateway' || gatewayNetworks.value.includes(selectedCryptoNetwork.value as CryptoNetwork))
watch(gatewayNetworks, networks => {
  if (!networks.includes(selectedCryptoNetwork.value as CryptoNetwork)) selectedCryptoNetwork.value = networks[0] || ''
}, { immediate: true })
const selectedCurrency = computed(() => normalizePaymentCurrency(selectedLimit.value?.currency))
const localeCode = computed(() => {
  const raw = i18n.locale as unknown
  if (typeof raw === 'string') return raw
  if (raw && typeof raw === 'object' && 'value' in raw) {
    return String((raw as { value?: string }).value || '')
  }
  return undefined
})

function currencyFractionDigits(currency: string): number {
  try {
    return new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency,
    }).resolvedOptions().maximumFractionDigits ?? 2
  } catch {
    return 2
  }
}

function roundPaymentAmount(value: number, currency: string): number {
  if (!Number.isFinite(value)) return 0
  const factor = 10 ** currencyFractionDigits(currency)
  return Math.round(value * factor) / factor
}

function ceilPaymentAmount(value: number, currency: string): number {
  if (!Number.isFinite(value)) return 0
  const factor = 10 ** currencyFractionDigits(currency)
  return Math.ceil(value * factor) / factor
}

function formatSelectedPaymentAmount(value: number): string {
  return formatPaymentAmount(value, selectedCurrency.value, localeCode.value)
}

function formatCreditedBalanceAmount(value: number): string {
  return value.toFixed(2)
}

function creditedBalanceAmountFor(inputAmount: number): number {
  if (hasBonusTiers.value) return tierQuoteFor(inputAmount).credited
  if (!Number.isFinite(inputAmount) || inputAmount <= 0) return 0
  const multiplier = bonusRuleEnabled.value
    ? (inputAmount >= bonusThreshold.value ? 1 + (bonusPercent.value / 100) : 1)
    : balanceRechargeMultiplier.value
  return Math.round((inputAmount * multiplier) * 100) / 100
}

function formatSelectedSubscriptionPaymentAmount(value: number): string {
  if (selectedMethod.value === 'usdt_gateway') {
    const converted = gatewaySubscriptionPrice(value, selectedPlan.value?.currency, checkout.value.subscription_usd_to_cny_rate)
    if (converted === null) return formatPaymentAmount(value, selectedPlan.value?.currency || 'USD', localeCode.value)
    return formatSelectedPaymentAmount(roundPaymentAmount(converted, 'CNY'))
  }
  return formatSelectedPaymentAmount(roundPaymentAmount(value, selectedCurrency.value))
}

const methodOptions = computed<PaymentMethodOption[]>(() =>
  enabledMethods.value.map((type) => {
    const ml = visibleMethods.value[type]
    return {
      type,
      fee_rate: ml?.fee_rate ?? 0,
      available: ml?.available !== false && amountFitsMethod(payBaseAmount.value, type),
    }
  })
)

const feeRate = computed(() => checkout.value?.recharge_fee_rate ?? 0)
const feeAmount = computed(() =>
  feeRate.value > 0 && payBaseAmount.value > 0
    ? Math.ceil(((payBaseAmount.value * feeRate.value) / 100) * 100) / 100
    : 0
)
const totalAmount = computed(() =>
  feeRate.value > 0 && payBaseAmount.value > 0
    ? Math.round((payBaseAmount.value + feeAmount.value) * 100) / 100
    : payBaseAmount.value
)

const amountError = computed(() => {
  if (payBaseAmount.value <= 0) return ''
  // No method can handle this amount
  if (!enabledMethods.value.some((m) => amountFitsMethod(payBaseAmount.value, m))) {
    return t('payment.amountNoMethod')
  }
  // Selected method can't handle this amount (but others can)
  const ml = selectedLimit.value
  if (ml) {
    if (ml.single_min > 0 && payBaseAmount.value < ml.single_min) return t('payment.amountTooLow', { min: formatSelectedPaymentAmount(ml.single_min) })
    if (ml.single_max > 0 && payBaseAmount.value > ml.single_max) return t('payment.amountTooHigh', { max: formatSelectedPaymentAmount(ml.single_max) })
  }
  return ''
})

const canSubmit = computed(() =>
  payBaseAmount.value > 0
    && amountFitsMethod(payBaseAmount.value, selectedMethod.value)
    && selectedLimit.value?.available !== false
    && networkSelected.value
)

// 标签滑块：按标签数量平分宽度，用 translateX 移到选中项，避免逐格重排
const activeTabIndex = computed(() => {
  const index = tabs.value.findIndex((tab) => tab.key === activeTab.value)
  return index === -1 ? 0 : index
})

const tabIndicatorStyle = computed(() => {
  const count = tabs.value.length || 1
  return {
    width: `calc((100% - 0.5rem) / ${count})`,
    transform: `translateX(calc(${activeTabIndex.value} * 100%))`,
  }
})

// 充值账户条：没设用户名的账号回退到邮箱，避免出现空行和「?」头像
const accountPrimaryName = computed(() => {
  const username = (user.value?.username || '').trim()
  if (username) return username
  return (user.value?.email || '').trim()
})

const accountInitial = computed(() => {
  const name = accountPrimaryName.value
  return name ? name.charAt(0).toUpperCase() : '?'
})

// 余额变化时滚动到新值（卡密兑换成功后刷新用户信息会触发）
const { display: animatedBalance } = useCountUp(computed(() => {
  const balance = user.value?.balance ?? 0
  return Number.isFinite(balance) ? balance : 0
}))

const balanceDisplay = computed(() => {
  const safe = animatedBalance.value
  const [intPart, decPart] = safe.toFixed(2).split('.')
  return `${Number(intPart).toLocaleString('en-US')}.${decPart}`
})

// 赠送门槛是否已跨过：跨过时高亮一次赠送说明
const bonusThresholdMet = computed(() =>
  rechargeBonusEnabled.value && (hasBonusTiers.value ? bonusQuote.value.percent > 0 : validAmount.value > 0 && validAmount.value >= bonusThreshold.value)
)

// 上升沿计数：每次金额从门槛以下跨到门槛以上就加一，摘要卡用它当 key 重挂载，
// 从而重放高亮动画。只绑布尔值的话，反复上下横跳时动画不会重放。
const bonusPulse = ref(0)
watch(bonusThresholdMet, (met, wasMet) => {
  if (met && !wasMet) bonusPulse.value += 1
})

// 按钮文案直接说明为什么点不了，而不是只把按钮置灰
const submitButtonLabel = computed(() => {
  if (validAmount.value <= 0) return t('payment.submitSelectAmount')
  if (amountError.value) return amountError.value
  if (selectedLimit.value?.available === false) return t('payment.submitMethodUnavailable')
  return `${t('payment.createOrder')} ${formatSelectedPaymentAmount(totalAmount.value)}`
})

const gatewayPlanPrice = computed(() => gatewaySubscriptionPrice(selectedPlan.value?.price || 0, selectedPlan.value?.currency, checkout.value.subscription_usd_to_cny_rate))
const subPaymentAmount = computed(() => {
  const price = selectedPlan.value?.price ?? 0
  return roundPaymentAmount(selectedMethod.value === 'usdt_gateway' ? gatewayPlanPrice.value || 0 : price, selectedCurrency.value)
})

const subFeeAmount = computed(() => {
  if (feeRate.value <= 0 || subPaymentAmount.value <= 0) return 0
  return ceilPaymentAmount((subPaymentAmount.value * feeRate.value) / 100, selectedCurrency.value)
})

const subTotalAmount = computed(() => {
  if (feeRate.value <= 0 || subPaymentAmount.value <= 0) return subPaymentAmount.value
  return roundPaymentAmount(subPaymentAmount.value + subFeeAmount.value, selectedCurrency.value)
})

function subscriptionTotalAmountForCurrency(value: number, currency: string, method?: string): number {
  const paymentAmount = roundPaymentAmount(method === 'usdt_gateway' ? gatewayPlanPrice.value || 0 : value, currency)
  if (feeRate.value <= 0 || paymentAmount <= 0) return paymentAmount
  const fee = ceilPaymentAmount((paymentAmount * feeRate.value) / 100, currency)
  return roundPaymentAmount(paymentAmount + fee, currency)
}

// Subscription-specific: method options based on gateway pay amount
const subMethodOptions = computed<PaymentMethodOption[]>(() => {
  const price = selectedPlan.value?.price ?? 0
  return enabledMethods.value.map((type) => {
    const ml = visibleMethods.value[type]
    const currency = normalizePaymentCurrency(ml?.currency)
    return {
      type,
      fee_rate: ml?.fee_rate ?? 0,
      available: ml?.available !== false && (type !== 'usdt_gateway' || gatewayPlanPrice.value !== null) && amountFitsMethod(subscriptionTotalAmountForCurrency(price, currency, type), type),
    }
  })
})

const canSubmitSubscription = computed(() =>
  selectedPlan.value !== null
    && amountFitsMethod(subTotalAmount.value, selectedMethod.value)
    && selectedLimit.value?.available !== false
    && networkSelected.value
    && (selectedMethod.value !== 'usdt_gateway' || gatewayPlanPrice.value !== null)
)

// Auto-switch to first available method when current selection can't handle the amount
watch(() => [payBaseAmount.value, selectedMethod.value] as const, ([amt, method]) => {
  if (amt <= 0 || amountFitsMethod(amt, method)) return
  const available = enabledMethods.value.find((m) => amountFitsMethod(amt, m))
  if (available) selectedMethod.value = available
})

// Payment button class: follows selected payment method color
const paymentButtonClass = computed(() => {
  const m = selectedMethod.value
  if (!m) return 'btn-primary'
  if (m.includes('alipay')) return 'btn-alipay'
  if (m.includes('wxpay')) return 'btn-wxpay'
  if (m === 'stripe') return 'btn-stripe'
  if (m === 'airwallex') return 'btn-airwallex'
  return 'btn-primary'
})

// Subscription confirm: platform accent colors (clean card, no gradient)
const planBadgeClass = computed(() => platformBadgeClass(selectedPlan.value?.group_platform || ''))
const planTextClass = computed(() => platformTextClass(selectedPlan.value?.group_platform || ''))
const isSelectedQuotaResetPlan = computed(() => selectedPlan.value?.plan_type === 'quota_reset')

// Renewal modal state
const showRenewalModal = ref(false)
const renewGroupId = ref<number | null>(null)
const renewalPlans = computed(() => {
  if (renewGroupId.value == null) return []
  return subscriptionPlans.value.filter(p => p.group_id === renewGroupId.value)
})

const planValiditySuffix = computed(() => {
  if (!selectedPlan.value) return ''
  return validitySuffixOf(selectedPlan.value, t)
})
const selectedPlanSuffix = computed(() => isSelectedQuotaResetPlan.value ? t('payment.quotaReset.once') : planValiditySuffix.value)

function quotaResetScopeLabel(scope: string): string {
  if (scope === 'weekly') return t('payment.quotaReset.weekly')
  if (scope === 'monthly') return t('payment.quotaReset.monthly')
  if (scope === 'all') return t('payment.quotaReset.all')
  return t('payment.quotaReset.daily')
}

function planHasPeakRate(plan: SubscriptionPlan): boolean {
  return hasPeakRate(plan)
}

function planPeakRateLabel(plan: SubscriptionPlan): string {
  return formatPeakRateWindow(plan, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
}

function selectPlan(plan: SubscriptionPlan) {
  selectedPlan.value = plan
  renewalMode.value = 'extend'
  errorMessage.value = ''
}

function selectPlanFromModal(plan: SubscriptionPlan) {
  showRenewalModal.value = false
  renewGroupId.value = null
  selectedPlan.value = plan
  renewalMode.value = 'extend'
  errorMessage.value = ''
}

function closeRenewalModal() {
  showRenewalModal.value = false
  renewGroupId.value = null
}

function clearResetFilter() {
  purchaseMode.value = 'subscription'
  resetGroupId.value = null
  router.replace({ path: route.path, query: { ...route.query, mode: undefined, group: undefined } }).catch(() => {})
}

async function handleSubmitRecharge() {
  if (!canSubmit.value || submitting.value) return
  await createOrder(validAmount.value, 'balance')
}

async function confirmSubscribe() {
  if (!selectedPlan.value || submitting.value) return
  await createOrder(selectedPlan.value.price, 'subscription', selectedPlan.value.id, { renewalMode: renewalMode.value })
}

async function createOrder(orderAmount: number, orderType: OrderType, planId?: number, options: CreateOrderOptions = {}) {
  if (submitting.value) return
  submitting.value = true
  errorMessage.value = ''
  errorHintMessage.value = ''
  const requestType = normalizeVisibleMethod(options.paymentType || selectedMethod.value) || options.paymentType || selectedMethod.value
  const reserveWindow = !isMobileDevice() && !options.isResume && ['alipay', 'wxpay', 'usdt_gateway'].includes(requestType)
  let reservedPopup: Window | null = null
  let popupUsed = false
  try {
    const payload = buildCreateOrderPayload({
      amount: orderAmount,
      paymentType: requestType,
      orderType,
      planId,
      renewalMode: orderType === 'subscription' ? (options.renewalMode ?? renewalMode.value) : undefined,
      origin: typeof window !== 'undefined' ? window.location.origin : '',
      isMobile: isMobileDevice(),
      isWechatBrowser: typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
      forceQRCode: !!(checkout.value.alipay_force_qrcode && normalizeVisibleMethod(requestType) === 'alipay'),
      mobilePrecreateDeepLink: checkout.value.alipay_mobile_precreate_deep_link === true,
      ...(requestType === 'usdt_gateway' && selectedCryptoNetwork.value && user.value?.id ? {
        cryptoNetwork: selectedCryptoNetwork.value,
        clientRequestId: cryptoPaymentRequestId(window.localStorage, user.value.id, {
          amount: orderAmount, orderType, planId, network: selectedCryptoNetwork.value,
        }),
      } : {}),
      ...(['alipay', 'wxpay'].includes(normalizeVisibleMethod(requestType) || requestType) && user.value?.id ? {
        clientRequestId: fiatPaymentRequestId(window.localStorage, user.value.id, {
          amount: orderAmount, paymentType: requestType, orderType, planId,
          renewalMode: orderType === 'subscription' ? (options.renewalMode ?? renewalMode.value) : undefined,
        }),
      } : {}),
    })
    if (options.openid) {
      payload.openid = options.openid
    }
    if (options.wechatResumeToken) {
      payload.wechat_resume_token = options.wechatResumeToken
    }

    // Keep the browser's click activation: preparing the order can take longer
    // than the popup allowance. QR/error paths close this unused window below.
    if (reserveWindow) {
      try {
        reservedPopup = window.open('about:blank', '_blank', getPaymentPopupFeatures())
        if (reservedPopup && !reservedPopup.closed) {
          reservedPopup.document.title = t('common.loading')
          reservedPopup.document.body.textContent = t('common.loading')
        }
      } catch { /* The current tab remains a usable fallback. */ }
    }
    const result = await paymentStore.createOrder(payload) as CreateOrderResult & { resume_token?: string }
    const openWindow = (url: string) => {
      try {
        const win = reserveWindow ? reservedPopup : window.open(url, 'paymentPopup', getPaymentPopupFeatures())
        if (win && !win.closed) {
          if (reserveWindow) {
            if (new URL(url, window.location.href).origin !== window.location.origin) win.opener = null
            win.location.replace(url)
            popupUsed = true
          }
          return
        }
      } catch { /* A closed or inaccessible window must not strand the order. */ }
      window.location.href = url
    }
    const visibleMethod = normalizeVisibleMethod(requestType) || requestType
    // When user clicks the dedicated Stripe button, leave method blank so the
    // landing page renders Stripe's full Payment Element (card/link/alipay/wxpay).
    const stripeMethod = visibleMethod === 'stripe'
      ? ''
      : visibleMethod === 'wxpay' ? 'wechat_pay' : 'alipay'
    const stripeRouteUrl = result.client_secret && visibleMethod !== 'airwallex'
      ? router.resolve({
        path: '/payment/stripe',
        query: {
          order_id: String(result.order_id),
          method: stripeMethod || undefined,
          resume_token: result.resume_token || undefined,
        },
      }).href
      : ''
    const airwallexRouteUrl = result.client_secret && result.intent_id
      ? router.resolve({
        path: '/payment/airwallex',
        query: {
          order_id: String(result.order_id),
          out_trade_no: result.out_trade_no || undefined,
          resume_token: result.resume_token || undefined,
        },
      }).href
      : ''
    const decision = decidePaymentLaunch(result, {
      visibleMethod,
      orderType,
      isMobile: isMobileDevice(),
      isWechatBrowser: typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
      forceQRCode: !!(checkout.value.alipay_force_qrcode && visibleMethod === 'alipay'),
      mobilePrecreateDeepLink: checkout.value.alipay_mobile_precreate_deep_link === true,
      stripePopupUrl: stripeRouteUrl,
      stripeRouteUrl,
      airwallexRouteUrl,
    })

    if (decision.kind === 'wechat_oauth' && decision.oauth?.authorize_url) {
      window.location.href = buildWechatOAuthAuthorizeUrl(decision.oauth.authorize_url, {
        paymentType: visibleMethod,
        orderType,
        planId,
        orderAmount,
        renewalMode: orderType === 'subscription' ? (options.renewalMode ?? renewalMode.value) : undefined,
      })
      return
    }

    if (decision.kind === 'unhandled') {
      applyScenarioError({ reason: 'UNHANDLED_PAYMENT_SCENARIO' }, visibleMethod)
      return
    }

    if (requestType === 'usdt_gateway') {
      decision.paymentState.ownerUserId = user.value?.id
      decision.recovery.ownerUserId = user.value?.id
    }
    paymentState.value = decision.paymentState
    paymentPhase.value = 'paying'
    persistRecoverySnapshot(decision.recovery)

    if (decision.kind === 'stripe_popup') {
      openWindow(decision.paymentState.payUrl)
      return
    }
    if (decision.kind === 'stripe_route') {
      window.location.href = decision.paymentState.payUrl
      return
    }
    if (decision.kind === 'airwallex_route') {
      window.location.href = decision.paymentState.payUrl
      return
    }
    if (decision.kind === 'wechat_jsapi' && decision.jsapi) {
      try {
        const jsapiResult = await invokeWechatJsapiPayment(decision.jsapi as Record<string, unknown>)
        const errMsg = String(jsapiResult.err_msg || '').toLowerCase()
        if (errMsg.includes('cancel')) {
          appStore.showInfo(t('payment.qr.cancelled'))
          resetPayment()
        } else if (errMsg && !errMsg.includes('ok')) {
          resetPayment()
          const fallbackApplied = await attemptMobileQrFallback(
            { reason: 'WECHAT_JSAPI_FAILED', message: errMsg },
            {
              orderAmount,
              orderType,
              planId,
              paymentType: visibleMethod,
              attempted: options.mobileQrFallbackAttempted === true,
            },
          )
          if (!fallbackApplied) {
            applyScenarioError({ reason: 'WECHAT_JSAPI_FAILED', message: errMsg }, visibleMethod)
          }
        } else {
          const resultState = { ...decision.paymentState }
          resetPayment()
          await redirectToPaymentResult(resultState)
        }
      } catch (err: unknown) {
        resetPayment()
        const fallbackApplied = await attemptMobileQrFallback(err, {
          orderAmount,
          orderType,
          planId,
          paymentType: visibleMethod,
          attempted: options.mobileQrFallbackAttempted === true,
        })
        if (!fallbackApplied) {
          throw err
        }
      }
      return
    }
    if (decision.kind === 'redirect_waiting' && decision.paymentState.payUrl) {
      if (isMobileDevice()) {
        window.location.href = decision.paymentState.payUrl
        return
      }
      openWindow(decision.paymentState.payUrl)
    }
  } catch (err: unknown) {
    const apiErr = err as Record<string, unknown>
    if (apiErr.reason === 'TOO_MANY_PENDING') {
      const metadata = apiErr.metadata as Record<string, unknown> | undefined
      errorMessage.value = t('payment.errors.tooManyPending', { max: metadata?.max || '' })
      errorHintMessage.value = ''
    } else if (apiErr.reason === 'CANCEL_RATE_LIMITED') {
      errorMessage.value = t('payment.errors.cancelRateLimited')
      errorHintMessage.value = ''
    } else if (await attemptMobileQrFallback(err, {
      orderAmount,
      orderType,
      planId,
      paymentType: requestType,
      attempted: options.mobileQrFallbackAttempted === true,
    })) {
      return
    } else {
      const handled = applyScenarioError(
        err,
        normalizeVisibleMethod(options.paymentType || selectedMethod.value) || selectedMethod.value,
      )
      if (!handled) {
        errorMessage.value = extractI18nErrorMessage(err, t, 'payment.errors', extractApiErrorMessage(err, t('payment.result.failed')))
        errorHintMessage.value = ''
      }
      if (handled) {
        return
      }
    }
    appStore.showError(buildPaymentErrorToastMessage(errorMessage.value, errorHintMessage.value))
  } finally {
    if (reservedPopup && !popupUsed) {
      try { reservedPopup.close() } catch { /* It may already have been closed. */ }
    }
    submitting.value = false
  }
}

interface MobileQrFallbackContext {
  orderAmount: number
  orderType: OrderType
  planId?: number
  paymentType: string
  attempted: boolean
}

function shouldFallbackToDesktopQr(err: unknown, paymentMethod: string, attempted: boolean): boolean {
  if (attempted || !isMobileDevice()) {
    return false
  }

  const normalizedMethod = normalizeVisibleMethod(paymentMethod) || paymentMethod
  const reason = typeof err === 'object' && err && 'reason' in err && typeof err.reason === 'string'
    ? err.reason
    : ''
  const message = err instanceof Error
    ? err.message
    : (typeof err === 'object' && err && 'message' in err && typeof err.message === 'string'
      ? err.message
      : '')
  const normalizedMessage = message.toLowerCase()

  if (normalizedMethod === 'wxpay') {
    return reason === 'WECHAT_H5_NOT_AUTHORIZED'
      || reason === 'WECHAT_PAYMENT_MP_NOT_CONFIGURED'
      || reason === 'WECHAT_JSAPI_FAILED'
      || reason === 'PAYMENT_GATEWAY_ERROR'
      || reason === 'UNHANDLED_PAYMENT_SCENARIO'
      || normalizedMessage.includes('weixinjsbridge is unavailable')
      || normalizedMessage.includes('wechat_jsapi_unavailable')
  }

  if (normalizedMethod === 'alipay') {
    return reason === 'PAYMENT_GATEWAY_ERROR' || reason === 'UNHANDLED_PAYMENT_SCENARIO'
  }

  return false
}

async function attemptMobileQrFallback(err: unknown, context: MobileQrFallbackContext): Promise<boolean> {
  if (!shouldFallbackToDesktopQr(err, context.paymentType, context.attempted)) {
    return false
  }

  try {
    const visibleMethod = normalizeVisibleMethod(context.paymentType) || context.paymentType
    const payload = buildCreateOrderPayload({
      amount: context.orderAmount,
      paymentType: visibleMethod,
      orderType: context.orderType,
      planId: context.planId,
      origin: typeof window !== 'undefined' ? window.location.origin : '',
      isMobile: false,
      isWechatBrowser: false,
    })
    const result = await paymentStore.createOrder(payload) as CreateOrderResult & { resume_token?: string }
    const stripeMethod = visibleMethod === 'wxpay' ? 'wechat_pay' : 'alipay'
    const stripeRouteUrl = result.client_secret
      ? router.resolve({
        path: '/payment/stripe',
        query: {
          order_id: String(result.order_id),
          method: stripeMethod,
          resume_token: result.resume_token || undefined,
        },
      }).href
      : ''
    const decision = decidePaymentLaunch(result, {
      visibleMethod,
      orderType: context.orderType,
      isMobile: false,
      isWechatBrowser: false,
      stripePopupUrl: stripeRouteUrl,
      stripeRouteUrl,
    })

    if (decision.kind !== 'qr_waiting' || !decision.paymentState.qrCode) {
      return false
    }

    errorMessage.value = ''
    errorHintMessage.value = ''
    paymentState.value = decision.paymentState
    paymentPhase.value = 'paying'
    persistRecoverySnapshot(decision.recovery)
    appStore.showWarning(t('payment.errors.mobilePaymentFallbackToQr'))
    return true
  } catch {
    return false
  }
}

function applyScenarioError(err: unknown, paymentMethod: string): boolean {
  const descriptor = describePaymentScenarioError(err, {
    paymentMethod,
    isMobile: isMobileDevice(),
    isWechatBrowser: typeof window !== 'undefined' && /MicroMessenger/i.test(window.navigator.userAgent),
  })
  if (!descriptor) {
    errorMessage.value = ''
    errorHintMessage.value = ''
    return false
  }
  errorMessage.value = t(descriptor.messageKey)
  errorHintMessage.value = descriptor.hintKey ? t(descriptor.hintKey) : ''
  appStore.showError(buildPaymentErrorToastMessage(errorMessage.value, errorHintMessage.value))
  return true
}

async function resumeWechatPaymentFromQuery() {
  const resume = parseWechatResumeRoute(route.query, checkout.value.plans, validAmount.value)
  if (!resume) {
    return
  }

  selectedMethod.value = resume.paymentType
  if (resume.orderType === 'balance' && resume.orderAmount > 0) {
    amount.value = resume.orderAmount
  }
  if (resume.orderType === 'subscription' && resume.planId) {
    selectedPlan.value = checkout.value.plans.find(plan => plan.id === resume.planId) ?? null
    renewalMode.value = resume.renewalMode ?? 'extend'
  }

  await router.replace({ path: route.path, query: stripWechatResumeQuery(route.query) })

  if (resume.wechatResumeToken) {
    await createOrder(0, resume.orderType, resume.planId, {
      wechatResumeToken: resume.wechatResumeToken,
      paymentType: resume.paymentType,
      isResume: true,
    })
    return
  }

  if (resume.orderAmount > 0 && resume.openid) {
    await createOrder(resume.orderAmount, resume.orderType, resume.planId, {
      openid: resume.openid,
      paymentType: resume.paymentType,
      isResume: true,
    })
  }
}

onMounted(async () => {
	let loadedActiveSubscriptionsForReset = false
	const pointsLoad = pointsStore.load().catch(() => {})
  try {
    if (paymentEnabled.value) {
      const res = await paymentAPI.getCheckoutInfo()
      checkout.value = res.data
    }
    if (enabledMethods.value.length) {
      const order: readonly string[] = METHOD_ORDER
      const sorted = [...enabledMethods.value].sort((a, b) => {
        const ai = order.indexOf(a)
        const bi = order.indexOf(b)
        return (ai === -1 ? 999 : ai) - (bi === -1 ? 999 : bi)
      })
      selectedMethod.value = sorted[0]
    }
    if (typeof window !== 'undefined') {
      if (hasWechatResumeQuery(route.query)) {
        removeRecoverySnapshot()
      }
      const routeResumeToken = typeof route.query.resume_token === 'string'
        ? route.query.resume_token
        : typeof route.query.wechat_resume_token === 'string'
          ? route.query.wechat_resume_token
          : undefined
      const restored = readPaymentRecoverySnapshot(
        window.localStorage.getItem(PAYMENT_RECOVERY_STORAGE_KEY),
        { resumeToken: routeResumeToken },
      )
      if (restored && (restored.paymentType !== 'usdt_gateway' || !!user.value?.id && restored.ownerUserId === user.value.id)) {
        paymentState.value = restored
        paymentPhase.value = 'paying'
        const restoredMethod = normalizeVisibleMethod(restored.paymentType)
        if (restoredMethod) {
          selectedMethod.value = restoredMethod
        }
      } else {
        removeRecoverySnapshot()
      }
    }
    await resumeWechatPaymentFromQuery()
    if (route.query.tab === 'subscription' && route.query.mode === 'reset' && subscriptionEnabled.value) {
      await subscriptionStore.fetchActiveSubscriptions(true)
      loadedActiveSubscriptionsForReset = true
    }
    // balance_disabled → the tabs watcher above moves activeTab to the subscription tab (when enabled).
    // Handle renewal navigation: ?tab=subscription&group=123 (ignored when subscriptions are disabled)
    if (route.query.tab === 'subscription' && subscriptionEnabled.value) {
      activeTab.value = 'subscription'
      purchaseMode.value = route.query.mode === 'reset' ? 'reset' : 'subscription'
      if (route.query.group) {
        const groupId = Number(route.query.group)
        if (purchaseMode.value === 'reset') {
          resetGroupId.value = Number.isFinite(groupId) ? groupId : null
        } else {
          const groupPlans = subscriptionPlans.value.filter(p => p.group_id === groupId)
          if (groupPlans.length === 1) {
            selectedPlan.value = groupPlans[0]
          } else if (groupPlans.length > 1) {
            renewGroupId.value = groupId
            showRenewalModal.value = true
          }
        }
      }
		}
		await pointsLoad
		if (route.query.tab === 'points' && pointsConfig.value.enabled) {
			activeTab.value = 'points'
		}
		if (route.query.tab === 'storefront' && storefrontChannels.value.length > 0) {
			activeTab.value = 'storefront'
		}
		if (route.query.tab === 'invoice' && tabs.value.some((tab) => tab.key === 'invoice')) {
			activeTab.value = 'invoice'
		}
	} catch (err: unknown) { appStore.showError(extractI18nErrorMessage(err, t, 'payment.errors', t('common.error'))) }
  finally { loading.value = false }
  if (subscriptionEnabled.value && !loadedActiveSubscriptionsForReset) {
    subscriptionStore.fetchActiveSubscriptions().catch(() => {})
  }
})
</script>

<style scoped>
/* ============ 左右两栏：桌面端摘要固定在右侧 ============ */
.cp-cols {
  display: grid;
  gap: 1.5rem;
  align-items: start;
}

@media (min-width: 1024px) {
  .cp-cols {
    grid-template-columns: minmax(0, 1fr) 20rem;
  }
}

/* 摘要栏只在桌面端吸附，窄屏保持普通文档流 */
@media (min-width: 1024px) {
  .cp-cols-side {
    position: sticky;
    top: 1.5rem;
  }
}

/* ============ 进入页面时卡片依次淡入 ============ */
.cp-reveal {
  animation: cp-reveal-in 320ms ease-out both;
}

.cp-reveal:nth-child(2) {
  animation-delay: 70ms;
}

@keyframes cp-reveal-in {
  from {
    opacity: 0;
    transform: translateY(8px);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

/* ============ 手机端底部固定支付栏 ============ */
.cp-mobile-bar {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 30;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0.75rem 1rem calc(0.75rem + env(safe-area-inset-bottom, 0px));
  border-top: 1px solid rgb(229 231 235);
  background: rgba(255, 255, 255, 0.94);
  backdrop-filter: blur(8px);
}

.dark .cp-mobile-bar {
  border-top-color: rgb(51 65 85);
  background: rgba(15, 23, 32, 0.94);
}

/* 只在小屏出现；大屏摘要栏已经包含按钮 */
@media (min-width: 1024px) {
  .cp-mobile-bar {
    display: none;
  }
}

/* 底部栏会盖住最后一屏内容，给它留出空间 */
@media (max-width: 1023px) {
  .cp-cols {
    padding-bottom: 5rem;
  }
}

@media (prefers-reduced-motion: reduce) {
  .cp-reveal {
    animation: none;
  }
}
</style>
