package domain

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

func draft() Draft {
	return Draft{
		Title: "Senja di Pelabuhan", Venue: "Dermaga Lama",
		StartsAt: now.AddDate(0, 1, 0), SaleOpensAt: now, MaxSeatsPerUser: 4,
		Sections: []SectionDraft{
			{Name: "VIP", PriceIDR: 1_500_000, Rows: 2, SeatsPerRow: 5},
			{Name: "Reguler", PriceIDR: 500_000, Rows: 3, SeatsPerRow: 10},
		},
	}
}

func TestBuild(t *testing.T) {
	event, seats, err := Build(draft(), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(seats) != 40 || len(event.Sections) != 2 || event.Sections[1].SeatCount != 30 {
		t.Fatalf("denah salah: %d kursi, seksi %+v", len(seats), event.Sections)
	}
	labels, positions := map[string]bool{}, map[[2]int]bool{}
	for _, s := range seats {
		if labels[s.Label] || positions[[2]int{s.Row, s.Col}] {
			t.Fatalf("kursi %s dobel", s.Label)
		}
		labels[s.Label], positions[[2]int{s.Row, s.Col}] = true, true
	}
	if seats[0].Label != "A-1" || seats[10].Label != "C-1" || seats[10].PriceIDR != 500_000 {
		t.Fatalf("label atau harga salah: %+v", seats[10])
	}
}

func TestBuildMenolak(t *testing.T) {
	cases := map[string]func(*Draft){
		"judul kosong":          func(d *Draft) { d.Title = "  " },
		"judul dua baris":       func(d *Draft) { d.Title = "Konser\r\nBcc: korban@example.test" },
		"judul terlalu panjang": func(d *Draft) { d.Title = strings.Repeat("a", 121) },
		"sudah mulai":           func(d *Draft) { d.StartsAt = now },
		"terlalu jauh":          func(d *Draft) { d.StartsAt = now.AddDate(4, 0, 0) },
		"jual setelah mulai":    func(d *Draft) { d.SaleOpensAt = d.StartsAt },
		"waktu jual kosong":     func(d *Draft) { d.SaleOpensAt = time.Time{} },
		"batas nol":             func(d *Draft) { d.MaxSeatsPerUser = 0 },
		"tanpa seksi":           func(d *Draft) { d.Sections = nil },
		"seksi kembar":          func(d *Draft) { d.Sections[1].Name = "vip" },
		"harga negatif":         func(d *Draft) { d.Sections[0].PriceIDR = -1 },
		"baris negatif":         func(d *Draft) { d.Sections[0].Rows = -5 },
		"terlalu banyak kursi":  func(d *Draft) { d.Sections[0].Rows, d.Sections[0].SeatsPerRow = 100, 60 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			d := draft()
			change(&d)
			if _, _, err := Build(d, now); err == nil {
				t.Fatal("seharusnya ditolak")
			}
		})
	}
}

func TestRowLabel(t *testing.T) {
	for n, want := range map[int]string{1: "A", 26: "Z", 27: "AA", 52: "AZ", 53: "BA", 702: "ZZ", 703: "AAA"} {
		if got := RowLabel(n); got != want {
			t.Errorf("RowLabel(%d) = %s, seharusnya %s", n, got, want)
		}
	}
}
