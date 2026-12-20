package billing

import (
	"errors"
	"testing"
)

func TestWidgetPolicy(t *testing.T) {
	if err := (WidgetPolicy{}).CheckChange("unconfigured", 0, 100); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"-1", "free", "1.5", "4294967296"} {
		if _, err := NewWidgetPolicy(invalid, "", nil); err == nil {
			t.Fatal("accepted invalid free limit")
		}
		if _, err := NewWidgetPolicy("", invalid, nil); err == nil {
			t.Fatal("accepted invalid paid limit")
		}
	}
	for _, tt := range []struct {
		name, free, paid string
		resolve          PaidLookup
		before, after    int
		want             error
	}{
		{"no entitlement source", "1", "5", nil, 1, 2, ErrWidgetLimit},
		{"zero free allowance", "0", "", nil, 0, 1, ErrWidgetLimit},
		{"verified paid", "1", "2", func(id string) (bool, error) { return id == "account", nil }, 1, 2, nil},
		{"paid allowance exceeded", "1", "2", func(string) (bool, error) { return true, nil }, 2, 3, ErrWidgetLimit},
		{"unlimited paid", "1", "", func(string) (bool, error) { return true, nil }, 100, 101, nil},
		{"paid tier unavailable", "1", "2", func(string) (bool, error) { return true, errors.New("internal") }, 0, 1, ErrEntitlementUnavailable},
		{"over allowance refresh", "0", "1", nil, 2, 2, nil},
		{"downgrade releases", "0", "", nil, 2, 1, nil},
		{"releases during outage", "0", "", func(string) (bool, error) { panic("not needed") }, 2, 1, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewWidgetPolicy(tt.free, tt.paid, tt.resolve)
			if err != nil {
				t.Fatal(err)
			}
			if err = p.CheckChange("account", tt.before, tt.after); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUsageIsACopy(t *testing.T) {
	p, err := NewWidgetPolicy("1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	u, err := p.Usage("account", 1)
	if err != nil || u.Limit == nil || u.Used != 1 || *u.Limit != 1 {
		t.Fatal("invalid usage")
	}
	*u.Limit = 100
	if !errors.Is(p.CheckChange("account", 1, 2), ErrWidgetLimit) {
		t.Fatal("usage response changed policy")
	}
}
