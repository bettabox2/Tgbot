package botapp

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/yourorg/botapp/billing"
	"github.com/yourorg/botapp/callbacks"
	"github.com/yourorg/botapp/commands"
	"github.com/yourorg/botapp/feature"
	"github.com/yourorg/botapp/flow"
	"github.com/yourorg/botapp/internal/bus"
	"github.com/yourorg/botapp/internal/mod"
	"github.com/yourorg/botapp/menu"
	"github.com/yourorg/botapp/messages"
	"github.com/yourorg/botapp/modules/quotas"
	"github.com/yourorg/botapp/modules/stats"
	"github.com/yourorg/botapp/modules/subscriptions"
	"github.com/yourorg/botapp/modules/users"
	"github.com/yourorg/botapp/payments"

	_ "github.com/lib/pq"
	tele "gopkg.in/telebot.v3"
)

// flowState is the internal representation of a user's active flow.
type flowState = flow.FlowState

// toInternalFlowState converts to the flow package type (it's already the same type).
func toInternalFlowState(fs *flowState) *flow.FlowState {
	return fs
}

// App is the central framework object. Create with New(), configure with
// registration methods, then call Run() to start the bot.
type App struct {
	cfg appConfig

	// Infrastructure
	db        *sql.DB
	bus       *bus.Bus

	// Middleware stacks
	globalMiddleware []MiddlewareFunc
	moduleMiddleware []MiddlewareFunc
	userMiddleware   []MiddlewareFunc

	// Module slots (nil = disabled)
	usersModule *users.Module
	subsModule  *subscriptions.Module
	quotasModule *quotas.Module
	statsModule *stats.Module

	// Registries
	commands  *commands.Registry
	callbacks *callbacks.Registry
	messages  *messages.Registry
	menu      *menu.Registry
	plans     *billing.PlanRegistry
	payment   *payments.Config

	// Features and Flows
	features    []*feature.Feature
	flows       []*flow.Flow
	flowsByName map[string]*flow.Flow
	flowStore   *flow.StateStore

	// Users module options captured before Init
	usersOpts []users.Option
	subsOpts  []subscriptions.Option
	statsOpts []stats.Option
}

// New creates a new App with the given options applied.
func New(opts ...Option) *App {
	cfg := defaultConfig()
	for _, o := range opts {
		o(&cfg)
	}
	return &App{
		cfg:         cfg,
		flowsByName: make(map[string]*flow.Flow),
	}
}

// --- Module registration ---

// Users enables the users module with the given options.
func (a *App) Users(opts ...users.Option) *App {
	a.usersOpts = append(a.usersOpts, opts...)
	if a.usersModule == nil {
		a.usersModule = users.NewModule()
	}
	return a
}

// Subscriptions enables the subscriptions module.
func (a *App) Subscriptions(opts ...subscriptions.Option) *App {
	a.subsOpts = append(a.subsOpts, opts...)
	if a.subsModule == nil {
		a.subsModule = subscriptions.NewModule()
	}
	return a
}

// Quotas enables the quotas module. Quota limits are defined via SubscriptionPlans.
func (a *App) Quotas() *App {
	if a.quotasModule == nil {
		a.quotasModule = quotas.NewModule()
	}
	return a
}

// Statistics enables the statistics module.
func (a *App) Statistics(opts ...stats.Option) *App {
	a.statsOpts = append(a.statsOpts, opts...)
	if a.statsModule == nil {
		a.statsModule = stats.NewModule()
	}
	return a
}

// --- Registry registration ---

// Commands configures the commands registry.
func (a *App) Commands(fn func(*commands.Registry)) *App {
	if a.commands == nil {
		a.commands = commands.NewRegistry()
	}
	fn(a.commands)
	return a
}

// Callbacks configures the callbacks registry.
func (a *App) Callbacks(fn func(*callbacks.Registry)) *App {
	if a.callbacks == nil {
		a.callbacks = callbacks.NewRegistry()
	}
	fn(a.callbacks)
	return a
}

// Messages configures the messages registry.
func (a *App) Messages(fn func(*messages.Registry)) *App {
	if a.messages == nil {
		a.messages = messages.NewRegistry()
	}
	fn(a.messages)
	return a
}

// Menu configures the menu registry.
func (a *App) Menu(fn func(*menu.Registry)) *App {
	if a.menu == nil {
		a.menu = menu.NewRegistry()
	}
	fn(a.menu)
	return a
}

// SubscriptionPlans configures the billing plan registry.
func (a *App) SubscriptionPlans(fn func(*billing.PlanRegistry)) *App {
	if a.plans == nil {
		a.plans = billing.NewPlanRegistry()
	}
	fn(a.plans)
	return a
}

// Payments configures the payment provider.
func (a *App) Payments(cfg payments.Config) *App {
	a.payment = &cfg
	return a
}

// --- Feature & Flow registration ---

// Feature registers a named feature unit.
func (a *App) Feature(name string, fn func(*feature.Builder)) *App {
	b := feature.NewBuilder(name)
	fn(b)
	a.features = append(a.features, b.Build())
	return a
}

// Flow registers a named multi-step conversational flow.
func (a *App) Flow(name string, fn func(*flow.Builder)) *App {
	b := flow.NewBuilder(name)
	fn(b)
	f := b.Build()
	a.flows = append(a.flows, f)
	a.flowsByName[name] = f
	return a
}

// --- Middleware ---

// Use appends middleware to the user-defined middleware layer.
// These run after global and module middleware, before feature middleware.
func (a *App) Use(mws ...MiddlewareFunc) *App {
	a.userMiddleware = append(a.userMiddleware, mws...)
	return a
}

// --- Run ---

// Run assembles all components and starts the bot. This call blocks until the
// bot is stopped.
func (a *App) Run() {
	ctx := context.Background()

	// 1. Resolve configuration
	token, err := a.cfg.resolveToken()
	if err != nil {
		log.Fatalf("botapp: %v", err)
	}

	postgresURL, err := a.cfg.resolvePostgresURL()
	if err != nil {
		log.Fatalf("botapp: %v", err)
	}

	// 2. Open database
	db, err := sql.Open("postgres", postgresURL)
	if err != nil {
		log.Fatalf("botapp: open postgres: %v", err)
	}
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("botapp: ping postgres: %v", err)
	}
	a.db = db

	// 3. Create EventBus
	a.bus = newEventBus()

	// 4. Migrate core framework tables
	if err := a.migrateCore(ctx); err != nil {
		log.Fatalf("botapp: core migrations: %v", err)
	}

	// 5. Apply stored options to modules before wiring
	if a.usersModule != nil {
		a.usersModule = users.NewModule(a.usersOpts...)
	}
	if a.subsModule != nil {
		a.subsModule = subscriptions.NewModule(a.subsOpts...)
	}
	if a.statsModule != nil {
		a.statsModule = stats.NewModule(a.statsOpts...)
	}
	if a.plans == nil {
		a.plans = billing.NewPlanRegistry()
	}
	if a.messages == nil {
		a.messages = messages.NewRegistry()
	}

	deps := mod.Deps{
		DB:       db,
		Bus:      a.bus,
		Plans:    a.plans,
		Messages: a.messages,
	}

	// 6. Migrate, register events, and init each module
	for _, m := range a.modules() {
		if err := m.Migrate(ctx, db); err != nil {
			log.Fatalf("botapp: module %s migrate: %v", m.Name(), err)
		}
		m.RegisterEvents(a.bus)
		if err := m.Init(deps); err != nil {
			log.Fatalf("botapp: module %s init: %v", m.Name(), err)
		}
	}

	// 7. Wire quota user-plan lookup after users module is ready
	if a.quotasModule != nil && a.usersModule != nil {
		svc := a.usersModule.Service()
		a.quotasModule.SetUserPlanFn(func(ctx context.Context, userID int64) (string, error) {
			u, err := svc.Get(ctx, userID)
			if err != nil {
				return "free", err
			}
			if u == nil {
				return "free", nil
			}
			return u.Plan, nil
		})
	}

	// 8. Set up flow state store
	if len(a.flows) > 0 {
		store, err := flow.NewStateStore(ctx, db)
		if err != nil {
			log.Fatalf("botapp: flow store: %v", err)
		}
		a.flowStore = store
	}

	// 9. Build global middleware (Logger + Recovery + BanCheck always first)
	a.globalMiddleware = []MiddlewareFunc{Logger(), Recovery(), BanCheck()}
	// If users module is enabled, add RequireAuth to module middleware
	if a.usersModule != nil {
		a.moduleMiddleware = append(a.moduleMiddleware, RequireAuth())
	}

	// 10. Build the telebot bot
	pref := tele.Settings{Token: token}
	if a.cfg.transport == "webhook" {
		pref.Poller = &tele.Webhook{
			Listen:   a.cfg.webhookListen,
			Endpoint: &tele.WebhookEndpoint{PublicURL: a.cfg.webhookURL},
		}
	} else {
		pref.Poller = &tele.LongPoller{Timeout: a.cfg.pollTimeout}
	}

	bot, err := tele.NewBot(pref)
	if err != nil {
		log.Fatalf("botapp: create bot: %v", err)
	}

	if a.cfg.botName != "" {
		log.Printf("[botapp] starting %s", a.cfg.botName)
	}

	// 11. Register all handlers
	a.registerHandlers(bot)

	// 12. Start (blocks)
	bot.Start()
}

// modules returns all enabled modules in a consistent order.
func (a *App) modules() []mod.Module {
	var out []mod.Module
	if a.usersModule != nil {
		out = append(out, a.usersModule)
	}
	if a.subsModule != nil {
		out = append(out, a.subsModule)
	}
	if a.quotasModule != nil {
		out = append(out, a.quotasModule)
	}
	if a.statsModule != nil {
		out = append(out, a.statsModule)
	}
	return out
}

// migrateCore runs migrations for framework-level tables (sessions, throttle).
func (a *App) migrateCore(ctx context.Context) error {
	stmts := []string{
		migrateSessionSQL,
		`CREATE TABLE IF NOT EXISTS bot_throttle (
		    id       BIGSERIAL    PRIMARY KEY,
		    user_key TEXT         NOT NULL,
		    ts       TIMESTAMPTZ  NOT NULL DEFAULT NOW()
		 );
		 CREATE INDEX IF NOT EXISTS bot_throttle_key_ts_idx ON bot_throttle(user_key, ts);`,
	}
	for _, sql := range stmts {
		if _, err := a.db.ExecContext(ctx, sql); err != nil {
			return fmt.Errorf("migrate core: %w", err)
		}
	}
	return nil
}

// handleFlowStep processes a user's input for the current flow step.
func (a *App) handleFlowStep(ctx *Ctx, state *flow.FlowState) error {
	fl, ok := a.flowsByName[state.FlowName]
	if !ok {
		_ = a.flowStore.Del(ctx.teleCtx, ctx._userID)
		return nil
	}

	step := fl.StepByName(state.StepName)
	if step == nil {
		_ = a.flowStore.Del(ctx.teleCtx, ctx._userID)
		return nil
	}

	// Save input if configured
	input := ctx.tele.Text()
	if step.SaveKey != "" && input != "" {
		if state.Data == nil {
			state.Data = make(map[string]string)
		}
		state.Data[step.SaveKey] = input
	}

	// Advance to next step
	if step.NextStep != "" {
		state.StepName = step.NextStep
		if err := a.flowStore.Set(ctx.teleCtx, state, 30*time.Minute); err != nil {
			return err
		}
		// Send next step's message
		nextStep := fl.StepByName(step.NextStep)
		if nextStep != nil && nextStep.SendText != "" {
			sendText := nextStep.SendText
			// Interpolate saved data
			for k, v := range state.Data {
				sendText = replaceAll(sendText, "{"+k+"}", v)
			}
			return ctx.tele.Send(sendText)
		}
		return nil
	}

	// Final step
	_ = a.flowStore.Del(ctx.teleCtx, ctx._userID)
	if step.ThenFn != nil {
		if fn, ok := step.ThenFn.(func(*Ctx) error); ok {
			return fn(ctx)
		}
	}
	return nil
}

// replaceAll is a simple string replacement helper.
func replaceAll(s, old, new string) string {
	result := s
	for i := 0; i < len(result); i++ {
		idx := indexStr(result[i:], old)
		if idx < 0 {
			break
		}
		result = result[:i+idx] + new + result[i+idx+len(old):]
		i += idx + len(new) - 1
	}
	return result
}

func indexStr(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

// menuBuilder is a package-level helper to create a menu.Builder,
// avoiding the need for ctx.go to import the menu package directly.
func menuBuilder() *menu.Builder {
	return menu.NewBuilder()
}
