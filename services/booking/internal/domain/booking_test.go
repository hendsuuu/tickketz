package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func ids(n int) []uuid.UUID {
	out := make([]uuid.UUID, n)
	for i := range out {
		out[i] = uuid.New()
	}
	return out
}

func TestValidateSelection(t *testing.T) {
	twin := ids(2)
	twin[1] = twin[0]
	cases := []struct {
		name  string
		seats []uuid.UUID
		want  error
	}{
		{"satu kursi", ids(1), nil},
		{"batas atas", ids(maxSelection), nil},
		{"kosong", nil, ErrInvalidSelection},
		{"berlebihan", ids(maxSelection + 1), ErrInvalidSelection},
		{"kembar", twin, ErrInvalidSelection},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ValidateSelection(c.seats); !errors.Is(got, c.want) {
				t.Fatalf("hasil %v, seharusnya %v", got, c.want)
			}
		})
	}
}

func TestMatches(t *testing.T) {
	seats, event := ids(2), uuid.New()
	b := Booking{EventID: event, Seats: []Seat{{ID: seats[0]}, {ID: seats[1]}}}
	if !b.Matches(event, []uuid.UUID{seats[1], seats[0]}) {
		t.Error("urutan kursi seharusnya tidak berpengaruh")
	}
	if b.Matches(event, seats[:1]) || b.Matches(event, ids(2)) || b.Matches(uuid.New(), seats) {
		t.Error("permintaan berbeda dianggap sama")
	}
}

func TestCheckOpen(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		opens, starts time.Duration
		want          error
	}{
		{-time.Hour, time.Hour, nil},
		{time.Second, time.Hour, ErrSaleNotOpen},
		{-time.Hour, 0, ErrSaleClosed},
		{0, time.Hour, nil},
	} {
		s := Sale{OpensAt: now.Add(c.opens), StartsAt: now.Add(c.starts)}
		if err := s.CheckOpen(now); !errors.Is(err, c.want) {
			t.Errorf("buka %s mulai %s: %v, seharusnya %v", c.opens, c.starts, err, c.want)
		}
	}
}
