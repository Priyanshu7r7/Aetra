package billing

import (
	"errors"
	"fmt"
	"time"

	"exim-backend/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	// ErrSeatLimitReached is returned when adding a user would exceed the firm's effective seat cap.
	ErrSeatLimitReached = errors.New("seat limit reached: upgrade your plan to add more team members")
	// ErrSubscriptionReadOnly is returned when a suspended/expired firm attempts a write mutation.
	ErrSubscriptionReadOnly = errors.New("subscription is inactive or expired: account is in read-only grace mode")
)

// WithSeatLock runs fn inside a DB transaction while holding a row lock on firm_subscriptions
// (SELECT ... FOR UPDATE on PostgreSQL), verifying the firm is writable and strictly under
// its active seat limit before creating the new user.
func WithSeatLock(db *gorm.DB, firmID uint, fn func(tx *gorm.DB) error) error {
	if firmID == 0 {
		return ErrSubscriptionReadOnly
	}
	return db.Transaction(func(tx *gorm.DB) error {
		q := tx.Preload("Plan").Where("firm_id = ?", firmID)
		if tx.Dialector.Name() == "postgres" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var sub models.FirmSubscription
		if err := q.First(&sub).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSubscriptionReadOnly
			}
			return err
		}
		if sub.Plan == nil {
			return ErrSubscriptionReadOnly
		}

		// Fail closed if suspended/expired or past trial expiry.
		switch sub.Status {
		case StatusTrial:
			if sub.TrialEndsAt != nil && time.Now().UTC().After(*sub.TrialEndsAt) {
				return ErrSubscriptionReadOnly
			}
		case StatusActive, StatusPastDue:
		default:
			return ErrSubscriptionReadOnly
		}

		maxSeats := sub.Plan.MaxSeats
		if sub.CustomMaxSeats != nil && *sub.CustomMaxSeats >= 1 {
			maxSeats = *sub.CustomMaxSeats
		}
		isUnlimited := sub.Plan.IsUnlimitedSeats
		if sub.CustomIsUnlimitedSeats != nil {
			isUnlimited = *sub.CustomIsUnlimitedSeats
		}

		if !isUnlimited {
			activeSeats, err := CountActiveSeats(tx, firmID)
			if err != nil {
				return err
			}
			if activeSeats >= maxSeats {
				return fmt.Errorf("%w (%d/%d seats used)", ErrSeatLimitReached, activeSeats, maxSeats)
			}
		}

		return fn(tx)
	})
}
