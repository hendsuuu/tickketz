package domain

import "testing"

func TestSettle(t *testing.T) {
	cases := []struct {
		from    Status
		success bool
		want    Status
		changed bool
	}{
		{StatusPending, true, StatusSucceeded, true},
		{StatusPending, false, StatusFailed, true},
		{StatusVoided, true, StatusSucceeded, true}, // uang telat, nanti dikembalikan
		{StatusVoided, false, StatusVoided, false},
		{StatusFailed, true, StatusSucceeded, true},
		{StatusFailed, false, StatusFailed, false},
		{StatusSucceeded, false, StatusSucceeded, false}, // kabar gagal tidak membatalkan uang masuk
		{StatusSucceeded, true, StatusSucceeded, false},
		{StatusRefundPending, true, StatusRefundPending, false},
		{StatusRefunded, true, StatusRefunded, false},
	}
	for _, c := range cases {
		next, changed := Payment{Status: c.from}.Settle(c.success)
		if next != c.want || changed != c.changed {
			t.Errorf("%s dengan sukses=%v menjadi %s (%v)", c.from, c.success, next, changed)
		}
	}
}
