// Program beban keluar dengan status 1 bila ada kursi terjual ganda atau pembeli yang gagal.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type simulation struct {
	Status     string         `json:"status"`
	StartedAt  time.Time      `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at"`
	Stages     map[string]int `json:"stages"`
	Outcomes   map[string]int `json:"outcomes"`
	LostRaces  int            `json:"lost_races"`
	SeatsSold  int            `json:"seats_sold"`
	DoubleSold int            `json:"double_sold"`
	HoldP95MS  float64        `json:"hold_p95_ms"`
}

func main() {
	url := flag.String("url", "http://localhost:8088/api", "alamat API")
	buyers := flag.Int("pembeli", 1000, "jumlah pembeli virtual")
	flag.Parse()
	if err := run(*url, *buyers); err != nil {
		fmt.Fprintln(os.Stderr, "gagal:", err)
		os.Exit(1)
	}
}

func run(url string, buyers int) error {
	client := &http.Client{Timeout: 15 * time.Second}
	body, err := json.Marshal(map[string]int{"buyers": buyers})
	if err != nil {
		return err
	}
	s, err := call(client, http.MethodPost, url+"/v1/simulations", body)
	if err != nil {
		return err
	}
	for deadline := time.Now().Add(2 * time.Minute); s.FinishedAt == nil; {
		if time.Now().After(deadline) {
			return errors.New("simulasi tidak selesai dalam 2 menit")
		}
		time.Sleep(time.Second)
		if s, err = call(client, http.MethodGet, url+"/v1/simulations/current", nil); err != nil {
			return err
		}
		fmt.Printf("antre %4d  memilih %3d  membayar %3d  selesai %4d\n", s.Stages["queue"], s.Stages["pick"], s.Stages["pay"], s.Stages["done"])
	}

	fmt.Printf("\nLama simulasi       %s\n", s.FinishedAt.Sub(s.StartedAt).Round(100*time.Millisecond))
	fmt.Printf("Dapat tiket         %d\n", s.Outcomes["paid"])
	fmt.Printf("Kehabisan kursi     %d\n", s.Outcomes["sold_out"])
	fmt.Printf("Pembayaran gagal    %d\n", s.Outcomes["payment_failed"])
	fmt.Printf("Pergi tanpa bayar   %d\n", s.Outcomes["abandoned"])
	fmt.Printf("Kalah cepat         %d kali\n", s.LostRaces)
	fmt.Printf("p95 menahan kursi   %.1f ms\n", s.HoldP95MS)
	fmt.Printf("Kursi terjual       %d\n", s.SeatsSold)
	fmt.Printf("Terjual ganda       %d\n", s.DoubleSold)

	switch {
	case s.Status != "done":
		return fmt.Errorf("simulasi berakhir dengan status %s", s.Status)
	case s.DoubleSold > 0:
		return fmt.Errorf("%d kursi terjual ganda", s.DoubleSold)
	case s.Outcomes["error"] > 0:
		return fmt.Errorf("%d pembeli berhenti karena error", s.Outcomes["error"])
	}
	return nil
}

func call(client *http.Client, method, url string, body []byte) (simulation, error) {
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		return simulation{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return simulation{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return simulation{}, err
	}
	if res.StatusCode/100 != 2 {
		return simulation{}, fmt.Errorf("%s %s: %d %s", method, url, res.StatusCode, raw)
	}
	var s simulation
	return s, json.Unmarshal(raw, &s)
}
