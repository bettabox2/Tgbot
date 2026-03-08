package billing

// WithDailyQuota sets a daily quota limit for the given feature key.
// Set limit to -1 for unlimited.
func WithDailyQuota(key string, limit int64) PlanOption {
	return func(p *Plan) {
		if p.DailyQuotas == nil {
			p.DailyQuotas = make(map[string]int64)
		}
		p.DailyQuotas[key] = limit
	}
}

// WithMonthlyPrice sets the monthly subscription price.
func WithMonthlyPrice(price, currency string) PlanOption {
	return func(p *Plan) {
		p.MonthlyPrice = price
		p.Currency = currency
	}
}

// WithFeatureFlag grants the named feature flag to users on this plan.
func WithFeatureFlag(flag string) PlanOption {
	return func(p *Plan) {
		p.FeatureFlags = append(p.FeatureFlags, flag)
	}
}

// Unlimited marks the plan as having no quota restrictions.
func Unlimited() PlanOption {
	return func(p *Plan) {
		p.IsUnlimited = true
	}
}
