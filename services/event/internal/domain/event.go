package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"tickketz/pkg/apperr"
)

const MaxSeats = 2000 // seluruh denah harus muat dalam satu pesan NATS

var (
	ErrNotFound         = apperr.NotFound("EVENT_NOT_FOUND", "Konser tidak ditemukan")
	ErrAlreadyPublished = apperr.Conflict("EVENT_ALREADY_PUBLISHED", "Konser sudah dipublikasikan")
	ErrAlreadyStarted   = apperr.Conflict("EVENT_ALREADY_STARTED", "Waktu mulai konser sudah lewat")
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
)

type Section struct {
	ID        uuid.UUID
	Name      string
	PriceIDR  int64
	SeatCount int
}

type Event struct {
	ID              uuid.UUID
	Title           string
	Venue           string
	StartsAt        time.Time
	SaleOpensAt     time.Time
	MaxSeatsPerUser int
	Status          Status
	Simulation      bool
	Sections        []Section
}

type Seat struct {
	ID        uuid.UUID
	SectionID uuid.UUID
	Label     string
	Row       int
	Col       int
	PriceIDR  int64
}

type SectionDraft struct {
	Name        string
	PriceIDR    int64
	Rows        int
	SeatsPerRow int
}

type Draft struct {
	Title           string
	Venue           string
	StartsAt        time.Time
	SaleOpensAt     time.Time
	MaxSeatsPerUser int
	Simulation      bool
	Sections        []SectionDraft
}

func invalid(format string, args ...any) error {
	return apperr.Invalid("INVALID_EVENT", fmt.Sprintf(format, args...))
}

func Build(d Draft, now time.Time) (Event, []Seat, error) {
	title, venue := strings.TrimSpace(d.Title), strings.TrimSpace(d.Venue)
	switch {
	case !validText(title, 3, 120):
		return Event{}, nil, invalid("Judul harus 3 sampai 120 karakter")
	case !validText(venue, 3, 120):
		return Event{}, nil, invalid("Tempat harus 3 sampai 120 karakter")
	case !d.StartsAt.After(now):
		return Event{}, nil, invalid("Waktu mulai harus di masa depan")
	case d.StartsAt.After(now.AddDate(3, 0, 0)):
		return Event{}, nil, invalid("Waktu mulai paling jauh 3 tahun lagi")
	case !d.SaleOpensAt.Before(d.StartsAt):
		return Event{}, nil, invalid("Penjualan harus dibuka sebelum konser mulai")
	case d.SaleOpensAt.Before(now.AddDate(-1, 0, 0)):
		return Event{}, nil, invalid("Waktu buka penjualan tidak masuk akal")
	case d.MaxSeatsPerUser < 1 || d.MaxSeatsPerUser > 10:
		return Event{}, nil, invalid("Batas kursi per orang harus 1 sampai 10")
	case len(d.Sections) < 1 || len(d.Sections) > 10:
		return Event{}, nil, invalid("Jumlah seksi harus 1 sampai 10")
	}

	event := Event{
		ID: newID(), Title: title, Venue: venue,
		StartsAt: d.StartsAt.UTC(), SaleOpensAt: d.SaleOpensAt.UTC(),
		MaxSeatsPerUser: d.MaxSeatsPerUser, Status: StatusDraft, Simulation: d.Simulation,
	}
	var seats []Seat
	names := map[string]bool{}
	row := 0
	for _, s := range d.Sections {
		name := strings.TrimSpace(s.Name)
		key := strings.ToLower(name)
		switch {
		case !validText(name, 1, 40):
			return Event{}, nil, invalid("Nama seksi harus 1 sampai 40 karakter")
		case names[key]:
			return Event{}, nil, invalid("Nama seksi %q dipakai dua kali", name)
		case s.PriceIDR < 1_000 || s.PriceIDR > 100_000_000:
			return Event{}, nil, invalid("Harga harus Rp1.000 sampai Rp100.000.000")
		case s.Rows < 1 || s.Rows > 100 || s.SeatsPerRow < 1 || s.SeatsPerRow > 60:
			return Event{}, nil, invalid("Seksi maksimal 100 baris dan 60 kursi per baris")
		case len(seats)+s.Rows*s.SeatsPerRow > MaxSeats:
			return Event{}, nil, invalid("Satu konser maksimal %d kursi", MaxSeats)
		}
		names[key] = true

		section := Section{ID: newID(), Name: name, PriceIDR: s.PriceIDR, SeatCount: s.Rows * s.SeatsPerRow}
		event.Sections = append(event.Sections, section)
		for range s.Rows {
			row++
			for col := 1; col <= s.SeatsPerRow; col++ {
				seats = append(seats, Seat{
					ID: newID(), SectionID: section.ID, Label: fmt.Sprintf("%s-%d", RowLabel(row), col),
					Row: row, Col: col, PriceIDR: s.PriceIDR,
				})
			}
		}
	}
	return event, seats, nil
}

// RowLabel: 1=A, 26=Z, 27=AA.
func RowLabel(n int) string {
	label := ""
	for n > 0 {
		n--
		label = string(rune('A'+n%26)) + label
		n /= 26
	}
	return label
}

func validText(s string, low, high int) bool {
	if !utf8.ValidString(s) {
		return false
	}
	n := utf8.RuneCountInString(s)
	if n < low || n > high {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) {
			return false // termasuk baris baru dan karakter kontrol
		}
	}
	return true
}

func newID() uuid.UUID { return uuid.Must(uuid.NewV7()) }
