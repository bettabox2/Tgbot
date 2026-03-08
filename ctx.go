package botapp

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/yourorg/botapp/internal/bus"
	"github.com/yourorg/botapp/modules/quotas"
	"github.com/yourorg/botapp/modules/stats"
	"github.com/yourorg/botapp/modules/users"
	tele "gopkg.in/telebot.v3"
)

// Data is a key-value map used for template interpolation and menu data.
type Data map[string]any

// HandlerFunc is the signature for all botapp request handlers.
type HandlerFunc func(*Ctx) error

// MiddlewareFunc is the signature for middleware. next is the next handler
// in the chain (the innermost being the actual HandlerFunc).
type MiddlewareFunc func(*Ctx, HandlerFunc) error

// FieldValue wraps a custom user field value and provides type conversions.
type FieldValue struct {
	val any
}

// String returns the value as a string.
func (f FieldValue) String() string {
	if f.val == nil {
		return ""
	}
	return fmt.Sprintf("%v", f.val)
}

// Int returns the value as int64.
func (f FieldValue) Int() int64 {
	switch v := f.val.(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	case int:
		return int64(v)
	}
	return 0
}

// Bool returns the value as bool.
func (f FieldValue) Bool() bool {
	if b, ok := f.val.(bool); ok {
		return b
	}
	return false
}

// UserProxy wraps a BotUser and provides the handler-facing API.
type UserProxy struct {
	raw  *users.BotUser
	app  *App
	db   *sql.DB
}

// Plan returns the user's current subscription plan ID.
func (u *UserProxy) Plan() string {
	if u.raw == nil {
		return "free"
	}
	return u.raw.Plan
}

// FirstName returns the user's Telegram first name.
func (u *UserProxy) FirstName() string {
	if u.raw == nil {
		return ""
	}
	return u.raw.FirstName
}

// HasFeatureFlag reports whether the user's plan grants the named feature flag.
func (u *UserProxy) HasFeatureFlag(flag string) bool {
	if u.app.plans == nil {
		return false
	}
	plan := u.app.plans.Get(u.raw.Plan)
	if plan == nil {
		return false
	}
	return plan.HasFlag(flag)
}

// Field returns the value of a custom user field.
func (u *UserProxy) Field(key string) FieldValue {
	if u.raw == nil || u.raw.Fields == nil {
		return FieldValue{}
	}
	return FieldValue{val: u.raw.Fields[key]}
}

// SetPlan updates the user's subscription plan in the database.
func (u *UserProxy) SetPlan(planID string) error {
	if u.app.usersModule == nil {
		return fmt.Errorf("botapp: users module not enabled")
	}
	if err := u.app.usersModule.Service().SetPlan(context.Background(), u.raw.ID, planID); err != nil {
		return err
	}
	u.raw.Plan = planID
	return nil
}

// Session provides Postgres-backed per-user key-value storage.
type Session struct {
	db     *sql.DB
	userID int64
}

const migrateSessionSQL = `
CREATE TABLE IF NOT EXISTS bot_sessions (
    user_id    BIGINT       NOT NULL,
    key        TEXT         NOT NULL,
    value      TEXT         NOT NULL,
    expires_at TIMESTAMPTZ,
    PRIMARY KEY (user_id, key)
);`

// Set stores a value for the session key (no expiry).
func (s *Session) Set(key, value string) error {
	_, err := s.db.ExecContext(context.Background(),
		`INSERT INTO bot_sessions (user_id, key, value)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (user_id, key) DO UPDATE SET value = EXCLUDED.value, expires_at = NULL`,
		s.userID, key, value)
	return err
}

// Get retrieves a session value. Returns "" if not found or expired.
func (s *Session) Get(key string) string {
	var value string
	err := s.db.QueryRowContext(context.Background(),
		`SELECT value FROM bot_sessions
		 WHERE user_id = $1 AND key = $2
		   AND (expires_at IS NULL OR expires_at > NOW())`,
		s.userID, key).Scan(&value)
	if err != nil {
		return ""
	}
	return value
}

// SetTTL stores a value with a TTL.
func (s *Session) SetTTL(key, value string, ttl time.Duration) error {
	expires := time.Now().Add(ttl)
	_, err := s.db.ExecContext(context.Background(),
		`INSERT INTO bot_sessions (user_id, key, value, expires_at)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id, key) DO UPDATE
		 SET value = EXCLUDED.value, expires_at = EXCLUDED.expires_at`,
		s.userID, key, value, expires)
	return err
}

// Del removes a session key.
func (s *Session) Del(key string) error {
	_, err := s.db.ExecContext(context.Background(),
		`DELETE FROM bot_sessions WHERE user_id = $1 AND key = $2`,
		s.userID, key)
	return err
}

// QuotaHandle provides quota operations for a single feature key.
type QuotaHandle struct {
	status *quotas.QuotaStatus
}

// Remaining returns the number of quota units left for today.
func (q *QuotaHandle) Remaining() (int64, error) {
	return q.status.Remaining()
}

// Consume deducts n units. Returns false if the quota would be exceeded.
func (q *QuotaHandle) Consume(n int64) (bool, error) {
	return q.status.Consume(n)
}

// Ctx is the request context passed to every handler and middleware.
// It wraps the underlying telebot context and provides access to all
// framework services.
type Ctx struct {
	teleCtx context.Context
	tele    tele.Context
	app     *App
	bus     *bus.Bus  // per-request clone
	_user   *UserProxy // lazily loaded
	_userID int64
}

// UserID returns the Telegram user ID of the sender.
func (c *Ctx) UserID() int64 {
	return c._userID
}

// User returns a proxy to the current user's data.
// Panics if the users module is not enabled. Use after RequireAuth middleware.
func (c *Ctx) User() *UserProxy {
	if c._user == nil {
		panic("botapp: ctx.User() called before RequireAuth middleware; enable the users module")
	}
	return c._user
}

// rawUser is an internal helper that returns the user proxy or nil (no panic).
func (c *Ctx) rawUser() *UserProxy {
	return c._user
}

// Reply sends a plain-text message to the user.
func (c *Ctx) Reply(text string, opts ...any) error {
	return c.tele.Send(text, opts...)
}

// ReplyMD sends a message formatted with Markdown V2.
func (c *Ctx) ReplyMD(text string, opts ...any) error {
	sendOpts := append([]any{tele.ModeMarkdownV2}, opts...)
	return c.tele.Send(text, sendOpts...)
}

// ReplyT looks up a message template by key, interpolates data, and sends it.
func (c *Ctx) ReplyT(key string, data ...Data) error {
	if c.app.messages == nil {
		return fmt.Errorf("botapp: messages registry not configured")
	}
	var d map[string]any
	if len(data) > 0 {
		d = map[string]any(data[0])
	}
	text, err := c.app.messages.Interpolate(key, d)
	if err != nil {
		return err
	}
	return c.tele.Send(text)
}

// ShowMenu renders the named menu and sends it to the user.
func (c *Ctx) ShowMenu(name string, data ...Data) error {
	if c.app.menu == nil {
		return fmt.Errorf("botapp: menu registry not configured")
	}
	fn, ok := c.app.menu.Get(name)
	if !ok {
		return fmt.Errorf("botapp: menu %q not registered", name)
	}
	mb := menuBuilder()
	fn(mb)

	text, markup := mb.Build(c)
	if text == "" {
		text = "\u200B" // zero-width space if no text set
	}
	return c.tele.Send(text, markup)
}

// EditMessage edits the current message with new text.
func (c *Ctx) EditMessage(text string, opts ...any) error {
	return c.tele.Edit(text, opts...)
}

// AnswerCallback acknowledges an inline keyboard callback.
func (c *Ctx) AnswerCallback(text string) error {
	return c.tele.Respond(&tele.CallbackResponse{Text: text})
}

// Quota returns a handle for checking and consuming quota for feature key.
// Returns a no-op handle if the quotas module is not enabled.
func (c *Ctx) Quota(key string) *QuotaHandle {
	if c.app.quotasModule == nil {
		return &QuotaHandle{status: nil}
	}
	status := c.app.quotasModule.Service().Status(c.teleCtx, c._userID, key)
	return &QuotaHandle{status: status}
}

// Session returns the Postgres-backed session store for the current user.
func (c *Ctx) Session() *Session {
	return &Session{db: c.app.db, userID: c._userID}
}

// StartFlow begins a named multi-step flow for the current user.
func (c *Ctx) StartFlow(name string) error {
	if c.app.flowStore == nil {
		return fmt.Errorf("botapp: no flows registered")
	}
	fl, ok := c.app.flowsByName[name]
	if !ok {
		return fmt.Errorf("botapp: flow %q not registered", name)
	}
	if len(fl.Steps) == 0 {
		return fmt.Errorf("botapp: flow %q has no steps", name)
	}
	firstStep := fl.Steps[0]
	state := &flowState{
		UserID:   c._userID,
		FlowName: name,
		StepName: firstStep.Name,
		Data:     make(map[string]string),
	}
	if err := c.app.flowStore.Set(c.teleCtx, toInternalFlowState(state), 30*time.Minute); err != nil {
		return err
	}
	// Send the first step's message
	if firstStep.SendText != "" {
		return c.tele.Send(firstStep.SendText)
	}
	return nil
}

// AbortFlow clears any active flow state for the current user.
func (c *Ctx) AbortFlow() error {
	if c.app.flowStore == nil {
		return nil
	}
	return c.app.flowStore.Del(c.teleCtx, c._userID)
}

// Stats returns a recorder for emitting custom statistics.
func (c *Ctx) Stats() *stats.Recorder {
	if c.app.statsModule == nil {
		return nil
	}
	return c.app.statsModule.Service().RecorderFor(c._userID)
}

// Update returns the raw telebot update.
func (c *Ctx) Update() *tele.Update {
	u := c.tele.Update(); return &u
}

// Context returns the Go context associated with this request.
func (c *Ctx) Context() context.Context {
	return c.teleCtx
}

// Enqueue schedules an event for delivery after the handler returns.
func (c *Ctx) Enqueue(event string, payload any) {
	c.bus.Enqueue(event, payload)
}
