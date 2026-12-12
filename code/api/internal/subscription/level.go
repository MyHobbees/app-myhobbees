package subscription

import (
	"errors"
	"time"
)

const ChangeDeadlineDelay = 7 * 24 * time.Hour

var (
	ErrNoTheme        = errors.New("subscription has no theme")
	ErrInvalidLevel   = errors.New("level must be between 1 and 3")
	ErrDeadlinePassed = errors.New("change deadline passed")
)

func ChangeDeadline(currentPeriodEnd time.Time) time.Time {
	return currentPeriodEnd.Add(-ChangeDeadlineDelay)
}

func ValidateChange(theme *string, level *int, currentPeriodEnd, now time.Time) error {
	if theme == nil {
		return ErrNoTheme
	}
	if level != nil && (*level < 1 || *level > 3) {
		return ErrInvalidLevel
	}
	if !now.Before(ChangeDeadline(currentPeriodEnd)) {
		return ErrDeadlinePassed
	}
	return nil
}

// RenewalBoxLevel returns the level of the box to ship on renewal (#29). The
// override is consumed by the renewal (the caller resets it to NULL) and
// current_level only advances along the linear chain when no override applied.
func RenewalBoxLevel(currentLevel int, override *int) (boxLevel int, advanceChain bool) {
	if override != nil {
		return *override, false
	}
	return currentLevel, true
}
