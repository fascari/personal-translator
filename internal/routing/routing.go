package routing

import "fmt"

const (
	Subscription BillingClass = "subscription"
	Free         BillingClass = "free"
	Local        BillingClass = "local"
	Metered      BillingClass = "metered"
)

type (
	BillingClass string

	Policy struct {
		AllowMetered bool
		LocalOnly    bool
	}
)

func (p Policy) Check(class BillingClass) error {
	if p.LocalOnly && class != Local {
		return fmt.Errorf("checking billing class %q: %w", class, ErrNotLocal)
	}
	switch class {
	case Subscription, Free, Local:
		return nil
	case Metered:
		if p.AllowMetered {
			return nil
		}
		return fmt.Errorf("checking billing class %q: %w", class, ErrMeteredBilling)
	default:
		return fmt.Errorf("checking billing class %q: %w", class, ErrUnknownBilling)
	}
}
