// Package billing defines account entitlements. Resource safety limits remain
// independent of whether an account has a commercial allowance.
package billing

import (
	"errors"
	"strconv"
	"strings"
)

const WidgetLimitCode = "widget_limit"

var (
	ErrWidgetLimit            = errors.New("widget limit reached. Pause a card or turn off its widget location before enabling another")
	ErrEntitlementUnavailable = errors.New("cannot verify widget allowance")
)

// PaidLookup resolves only a trusted, server-assigned workspace ID. Implement
// it with verified local entitlements, never a client claim or a network call
// while a workspace transaction is locked. A nil lookup selects the free rule.
type PaidLookup func(workspaceID string) (bool, error)

// WidgetPolicy's zero value imposes no commercial restriction.
type WidgetPolicy struct {
	free, paid *int
	isPaid     PaidLookup
}

// NewWidgetPolicy distinguishes an unset limit from an explicit zero.
func NewWidgetPolicy(free, paid string, lookup PaidLookup) (WidgetPolicy, error) {
	parse := func(s string) (*int, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil, nil
		}
		n, err := strconv.ParseUint(s, 10, 31)
		if err != nil {
			return nil, errors.New("widget limit must be empty or a nonnegative integer")
		}
		v := int(n)
		return &v, nil
	}
	f, err := parse(free)
	if err != nil {
		return WidgetPolicy{}, err
	}
	p, err := parse(paid)
	if err != nil {
		return WidgetPolicy{}, err
	}
	return WidgetPolicy{free: f, paid: p, isPaid: lookup}, nil
}

func (p WidgetPolicy) Restricted() bool {
	return p.free != nil || (p.isPaid != nil && p.paid != nil)
}

type WidgetUsage struct {
	Used  int  `json:"used"`
	Limit *int `json:"limit"`
}

func (p WidgetPolicy) Usage(workspaceID string, used int) (WidgetUsage, error) {
	limit := p.free
	if p.isPaid != nil && p.Restricted() {
		paid, err := p.isPaid(workspaceID)
		if err != nil {
			return WidgetUsage{}, ErrEntitlementUnavailable
		}
		if paid {
			limit = p.paid
		}
	}
	u := WidgetUsage{Used: used}
	if limit != nil {
		n := *limit
		u.Limit = &n
	}
	return u, nil
}

// CheckChange protects net growth only. After a downgrade, an account can
// still refresh, replace or release its existing widgets without paying.
func (p WidgetPolicy) CheckChange(workspaceID string, before, after int) error {
	if after <= before {
		return nil
	}
	u, err := p.Usage(workspaceID, after)
	if err != nil {
		return err
	}
	if u.Limit != nil && after > *u.Limit {
		return ErrWidgetLimit
	}
	return nil
}
