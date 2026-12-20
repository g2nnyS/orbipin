package store

import (
	"errors"

	"github.com/orbipin/orbipin/server/internal/billing"
	"github.com/orbipin/orbipin/server/internal/model"
)

// UseWidgetPolicy configures newly scoped stores. Call it at service startup,
// before issuing workspaces. An entitlement source can still change over time.
func (p *Postgres) UseWidgetPolicy(policy billing.WidgetPolicy) {
	p.widgetPolicy = policy
}

// This measures what a workspace has enabled, not WidgetKit placements.
// Match the presentation and preference on the same card. A grouped widget
// and Live Activity count once, irrespective of device and layout count.
func (tx *transaction) widgetCount(nowMs int64) (int, error) {
	var n int
	err := tx.QueryRow(`SELECT count(DISTINCT s.card_id)
 FROM surfaces s
 LEFT JOIN card_preferences c ON (c.workspace_id,c.card_id)=(s.workspace_id,s.card_id)
 LEFT JOIN programs p ON (p.workspace_id,p.id)=(s.workspace_id,s.program_id)
 WHERE s.workspace_id=? AND s.status='active' AND (s.expires_at IS NULL OR s.expires_at>?)
   AND coalesce(p.enabled,1)=1 AND coalesce(c.paused,0)=0 AND coalesce(c.removed,0)=0
   AND coalesce(nullif(s.presentations::jsonb,'null'::jsonb),'["widget"]'::jsonb) @> '["widget"]'::jsonb
   AND (c.locations IS NULL OR c.locations::jsonb @> '["widget"]'::jsonb)`, tx.db.scope, nowMs).Scan(&n)
	return n, err
}

func (s *Store) WidgetUsage() (billing.WidgetUsage, error) {
	if !s.hosted {
		return billing.WidgetUsage{}, errors.New("widget usage requires a hosted account")
	}
	tx, err := s.db.begin(false)
	if err != nil {
		return billing.WidgetUsage{}, err
	}
	defer tx.Rollback()
	used, err := tx.widgetCount(model.NowMs())
	if err != nil {
		return billing.WidgetUsage{}, err
	}
	return tx.db.widgetPolicy.Usage(tx.db.scope, used)
}

// The caller already holds the account's write lock. Compare the entire
// atomic batch at a single instant so a replacement works in either order.
// Returning an error keeps the transaction from committing state or delivery.
func (tx *transaction) changeWidgets(write func() error) error {
	policy := tx.db.widgetPolicy
	if tx.db.scope == "" || !policy.Restricted() {
		return write()
	}
	now := model.NowMs()
	before, err := tx.widgetCount(now)
	if err != nil {
		return err
	}
	if err = write(); err != nil {
		return err
	}
	after, err := tx.widgetCount(now)
	if err != nil {
		return err
	}
	return policy.CheckChange(tx.db.scope, before, after)
}
