package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"tickketz/services/event/internal/domain"
)

type Store interface {
	Create(ctx context.Context, e domain.Event, seats []domain.Seat) error
	Publish(ctx context.Context, id uuid.UUID) error
	List(ctx context.Context, includeDrafts bool) ([]domain.Event, error)
	Get(ctx context.Context, id uuid.UUID, includeDrafts bool) (domain.Event, error)
	ListSeats(ctx context.Context, eventID uuid.UUID) ([]domain.Seat, error)
}

type Service struct{ Store }

func NewService(store Store) *Service { return &Service{store} }

func (s *Service) CreateDraft(ctx context.Context, d domain.Draft) (domain.Event, error) {
	event, seats, err := domain.Build(d, time.Now())
	if err != nil {
		return domain.Event{}, err
	}
	if err := s.Create(ctx, event, seats); err != nil {
		return domain.Event{}, err
	}
	return event, nil
}
