package stats

// statsConfig holds configuration built from Option values.
type statsConfig struct {
	prometheusAddr string
	customCounters []string
}

// Option is a functional option for the stats Module.
type Option func(*statsConfig)

// WithPrometheus enables a Prometheus metrics endpoint on the given address (e.g. ":9090").
func WithPrometheus(addr string) Option {
	return func(c *statsConfig) { c.prometheusAddr = addr }
}

// TrackCustom registers a custom counter that can be incremented via ctx.Stats().Increment(key).
func TrackCustom(key string) Option {
	return func(c *statsConfig) { c.customCounters = append(c.customCounters, key) }
}
