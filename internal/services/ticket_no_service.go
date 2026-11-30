package services

import (
	"errors"
	"fmt"
	"reply/internal/models"
	"reply/internal/repositories"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

var TicketNoSequenceService = newTicketNoSequenceService()

func newTicketNoSequenceService() *ticketNoSequenceService {
	return &ticketNoSequenceService{}
}

type ticketNoSequenceService struct{}

func (s *ticketNoSequenceService) Next(now time.Time) (string, error) {
	return s.nextWithRetry(sqls.DB(), now)
}

func (s *ticketNoSequenceService) nextWithRetry(tx *gorm.DB, now time.Time) (string, error) {
	dateKey := now.Format("20060102")
	for attempt := 0; attempt < 100; attempt++ {
		current, err := repositories.TicketNoSequenceRepository.GetByDateKeyForUpdate(tx, dateKey)
		if err != nil {
			if isRetriableTicketNoError(err) {
				sleepTicketNoRetry(attempt)
				continue
			}
			return "", err
		}
		if current == nil {
			item := &models.TicketNoSequence{
				DateKey:   dateKey,
				NextSeq:   2,
				CreatedAt: now,
				UpdatedAt: now,
			}
			err := repositories.TicketNoSequenceRepository.Create(tx, item)
			if err == nil {
				return formatTicketNo(dateKey, 1), nil
			}
			if !isRetriableTicketNoError(err) {
				return "", err
			}

			current, err = repositories.TicketNoSequenceRepository.GetByDateKeyForUpdate(tx, dateKey)
			if err != nil {
				if isRetriableTicketNoError(err) {
					sleepTicketNoRetry(attempt)
					continue
				}
				return "", err
			}
			if current == nil {
				sleepTicketNoRetry(attempt)
				continue
			}
		}
		allocated := current.NextSeq
		ok, err := repositories.TicketNoSequenceRepository.UpdateNextSeq(tx, current.ID, allocated, allocated+1, now)
		if err != nil {
			if isRetriableTicketNoError(err) {
				sleepTicketNoRetry(attempt)
				continue
			}
			return "", err
		}
		if ok {
			return formatTicketNo(dateKey, allocated), nil
		}
		sleepTicketNoRetry(attempt)
	}
	return "", fmt.Errorf("failed to allocate ticket number")
}

func sleepTicketNoRetry(attempt int) {
	delay := time.Duration(attempt+1) * 10 * time.Millisecond
	if delay > 200*time.Millisecond {
		delay = 200 * time.Millisecond
	}
	time.Sleep(delay)
}

func formatTicketNo(dateKey string, seq int64) string {
	return fmt.Sprintf("TK%s%05d", dateKey, seq)
}

func isRetriableTicketNoError(err error) bool {
	var mysqlErr *mysql.MySQLError
	if !errors.As(err, &mysqlErr) {
		return errors.Is(err, gorm.ErrDuplicatedKey)
	}
	switch mysqlErr.Number {
	case 1062, 1205, 1213: // Duplicate key, lock wait timeout, or deadlock.
		return true
	default:
		return false
	}
}
