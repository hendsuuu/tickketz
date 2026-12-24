package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"tickketz/pkg/apperr"
	"tickketz/services/booking/internal/domain"
)

var holds = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "booking_holds_total",
	Help: "Percobaan menahan kursi, per hasil.",
}, []string{"result"})

type CreateCommand struct {
	UserID         uuid.UUID
	EventID        uuid.UUID
	ContactEmail   string
	SeatIDs        []uuid.UUID
	IdempotencyKey string
}

type Store interface {
	FindByIdempotencyKey(ctx context.Context, userID uuid.UUID, key string) (b domain.Booking, found bool, err error)
	HoldSeats(ctx context.Context, cmd CreateCommand, holdFor time.Duration) (domain.Booking, error)
	Cancel(ctx context.Context, bookingID, userID uuid.UUID) error
	Get(ctx context.Context, bookingID, userID uuid.UUID) (domain.Booking, error)
	List(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error)
	Sale(ctx context.Context, eventID uuid.UUID) (domain.Sale, error)
	SeatStates(ctx context.Context, eventID uuid.UUID) ([]domain.SeatState, error)
	Tickets(ctx context.Context, bookingID, userID uuid.UUID) ([]domain.Ticket, error)
	Ticket(ctx context.Context, code string) (domain.Ticket, error)
	Stats(ctx context.Context, eventID uuid.UUID) (domain.Stats, error)
}

type Queue interface {
	Join(ctx context.Context, eventID, userID uuid.UUID) (admittedUntil time.Time, position int64, err error)
	IsAdmitted(ctx context.Context, eventID, userID uuid.UUID) (bool, error)
	Leave(ctx context.Context, eventID, userID uuid.UUID) error
	Size(ctx context.Context, eventID uuid.UUID) (waiting, active int64, err error)
}

type Service struct {
	Store
	queue   Queue
	holdFor time.Duration

	mu    sync.Mutex
	sales map[uuid.UUID]cachedSale
}

type cachedSale struct {
	domain.Sale
	until time.Time
}

func NewService(store Store, queue Queue, holdFor time.Duration) *Service {
	return &Service{Store: store, queue: queue, holdFor: holdFor, sales: map[uuid.UUID]cachedSale{}}
}

type QueueTurn struct {
	AdmittedUntil  time.Time // nol berarti masih menunggu
	Position       int64
	SeatsAvailable int
}

func (s *Service) JoinQueue(ctx context.Context, eventID, userID uuid.UUID) (QueueTurn, error) {
	sale, err := s.recentSale(ctx, eventID)
	if err != nil {
		return QueueTurn{}, err
	}
	if err := sale.CheckOpen(time.Now()); err != nil {
		return QueueTurn{}, err
	}
	until, position, err := s.queue.Join(ctx, eventID, userID)
	if err != nil {
		return QueueTurn{}, err
	}
	return QueueTurn{AdmittedUntil: until, Position: position, SeatsAvailable: sale.SeatsAvailable}, nil
}

func (s *Service) LeaveQueue(ctx context.Context, eventID, userID uuid.UUID) error {
	return s.queue.Leave(ctx, eventID, userID)
}

// recentSale boleh basi satu detik, karena semua orang di antrean menanyakannya berulang kali.
func (s *Service) recentSale(ctx context.Context, eventID uuid.UUID) (domain.Sale, error) {
	now := time.Now()
	s.mu.Lock()
	cached, ok := s.sales[eventID]
	s.mu.Unlock()
	if ok && now.Before(cached.until) {
		return cached.Sale, nil
	}

	sale, err := s.Sale(ctx, eventID)
	if err != nil {
		return domain.Sale{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.sales, func(_ uuid.UUID, c cachedSale) bool { return now.After(c.until) })
	s.sales[eventID] = cachedSale{sale, now.Add(time.Second)}
	return sale, nil
}

func (s *Service) CreateBooking(ctx context.Context, cmd CreateCommand) (domain.Booking, error) {
	b, err := s.createBooking(ctx, cmd)
	result := "ok"
	if err != nil {
		result = "error"
		if known, ok := errors.AsType[*apperr.Error](err); ok {
			result = known.Reason
		}
	}
	holds.WithLabelValues(result).Inc()
	return b, err
}

func (s *Service) createBooking(ctx context.Context, cmd CreateCommand) (domain.Booking, error) {
	if err := domain.ValidateSelection(cmd.SeatIDs); err != nil {
		return domain.Booking{}, err
	}

	// Percobaan ulang dijawab lebih dulu, sebab gilirannya sudah dilepas setelah sukses.
	if b, found, err := s.findSame(ctx, cmd); err != nil || found {
		return b, err
	}

	admitted, err := s.queue.IsAdmitted(ctx, cmd.EventID, cmd.UserID)
	if err != nil {
		return domain.Booking{}, fmt.Errorf("memeriksa giliran: %w", err)
	}
	if !admitted {
		return domain.Booking{}, domain.ErrNotAdmitted
	}

	b, err := s.HoldSeats(ctx, cmd, s.holdFor)
	if errors.Is(err, domain.ErrActiveBooking) {
		// Klik ganda yang tiba bersamaan: request kembarannya baru saja menang.
		if twin, found, findErr := s.findSame(ctx, cmd); findErr == nil && found {
			return twin, nil
		}
	}
	if err != nil {
		return domain.Booking{}, err
	}

	// Gagal melepas giliran tidak membatalkan booking; giliran akan habis sendiri.
	if err := s.queue.Leave(ctx, cmd.EventID, cmd.UserID); err != nil {
		slog.WarnContext(ctx, "gagal melepas giliran", "error", err)
	}
	return b, nil
}

func (s *Service) findSame(ctx context.Context, cmd CreateCommand) (domain.Booking, bool, error) {
	b, found, err := s.FindByIdempotencyKey(ctx, cmd.UserID, cmd.IdempotencyKey)
	if err == nil && found && !b.Matches(cmd.EventID, cmd.SeatIDs) {
		return domain.Booking{}, false, domain.ErrKeyReused
	}
	return b, found, err
}

func (s *Service) Stats(ctx context.Context, eventID uuid.UUID) (domain.Stats, error) {
	st, err := s.Store.Stats(ctx, eventID)
	if err != nil {
		return domain.Stats{}, err
	}
	st.Waiting, st.Active, err = s.queue.Size(ctx, eventID)
	return st, err
}
