package quotas

import (
	"context"
	"fmt"
)

// QuotaStatus provides Remaining/Consume operations for a single quota key.
type QuotaStatus struct {
	userID  int64
	key     string
	svc     *Service
	ctx     context.Context
}

// Remaining returns how many quota units the user has left today.
// Returns -1 if the quota is unlimited for their plan.
func (q *QuotaStatus) Remaining() (int64, error) {
	limit, err := q.svc.limit(q.ctx, q.userID, q.key)
	if err != nil {
		return 0, err
	}
	if limit < 0 {
		return -1, nil // unlimited
	}

	used, err := q.svc.used(q.ctx, q.userID, q.key)
	if err != nil {
		return 0, err
	}
	rem := limit - used
	if rem < 0 {
		rem = 0
	}
	return rem, nil
}

// Consume deducts n units. Returns (true, nil) on success, (false, nil) when
// the quota is exhausted, or (false, err) on a storage error.
func (q *QuotaStatus) Consume(n int64) (bool, error) {
	limit, err := q.svc.limit(q.ctx, q.userID, q.key)
	if err != nil {
		return false, err
	}
	if limit < 0 {
		return true, nil // unlimited plan
	}

	used, err := q.svc.used(q.ctx, q.userID, q.key)
	if err != nil {
		return false, err
	}
	if used+n > limit {
		return false, fmt.Errorf("quota %q exceeded (used=%d limit=%d)", q.key, used, limit)
	}
	if err := q.svc.add(q.ctx, q.userID, q.key, n); err != nil {
		return false, err
	}
	return true, nil
}
