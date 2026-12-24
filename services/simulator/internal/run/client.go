// Package run menjalankan pembeli virtual lewat REST publik, sama seperti browser.
package run

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
)

var ErrSeatTaken = errors.New("kursi sudah diambil")

const maxAttempts = 4

type apiError struct {
	status int
	code   string
}

func (e *apiError) Error() string { return fmt.Sprintf("status %d %s", e.status, e.code) }

type Client struct {
	http   *http.Client
	base   string
	cookie string
}

// do mengulang permintaan yang gagal karena server terganggu. Semua permintaan di
// sini aman diulang: penahanan kursi selalu membawa Idempotency-Key yang sama.
func (c *Client) do(ctx context.Context, method, path string, in, out any, headers map[string]string) (int, error) {
	for attempt := 1; ; attempt++ {
		code, err := c.once(ctx, method, path, in, out, headers)
		if err == nil || attempt == maxAttempts || (code != 0 && code < http.StatusInternalServerError) {
			return code, err
		}
		if waitErr := sleep(ctx, time.Duration(attempt)*500*time.Millisecond); waitErr != nil {
			return code, err
		}
	}
}

func (c *Client) once(ctx context.Context, method, path string, in, out any, headers map[string]string) (int, error) {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return 0, err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cookie != "" {
		req.Header.Set("Cookie", c.cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return res.StatusCode, err
	}
	if res.StatusCode/100 != 2 {
		var e struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		return res.StatusCode, &apiError{res.StatusCode, e.Error.Code}
	}
	if out != nil && len(raw) > 0 {
		return res.StatusCode, json.Unmarshal(raw, out)
	}
	return res.StatusCode, nil
}

func (c *Client) JoinQueue(ctx context.Context, eventID string) (admitted bool, err error) {
	var out struct {
		Admitted bool `json:"admitted"`
	}
	_, err = c.do(ctx, http.MethodPost, "/v1/events/"+eventID+"/queue", nil, &out, nil)
	return out.Admitted, err
}

func (c *Client) LeaveQueue(ctx context.Context, eventID string) error {
	_, err := c.do(ctx, http.MethodDelete, "/v1/events/"+eventID+"/queue", nil, nil, nil)
	return err
}

func (c *Client) AvailableSeats(ctx context.Context, eventID string) ([]string, error) {
	var seats []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if _, err := c.do(ctx, http.MethodGet, "/v1/events/"+eventID+"/seats", nil, &seats, nil); err != nil {
		return nil, err
	}
	var free []string
	for _, s := range seats {
		if s.Status == "available" {
			free = append(free, s.ID)
		}
	}
	return free, nil
}

type booking struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Seats  []struct {
		SeatID string `json:"seat_id"`
	} `json:"seats"`
}

func (c *Client) HoldSeats(ctx context.Context, eventID string, seatIDs []string) (string, error) {
	var out booking
	_, err := c.do(ctx, http.MethodPost, "/v1/bookings",
		map[string]any{"event_id": eventID, "seat_ids": seatIDs}, &out,
		map[string]string{"Idempotency-Key": uuid.NewString()})
	if apiErr, ok := errors.AsType[*apiError](err); ok && apiErr.code == "SEAT_TAKEN" {
		return "", ErrSeatTaken
	}
	return out.ID, err
}

func (c *Client) Pay(ctx context.Context, bookingID string, success bool) error {
	for {
		code, err := c.do(ctx, http.MethodGet, "/v1/bookings/"+bookingID+"/payment", nil, nil, nil)
		if err != nil {
			return err
		}
		if code == http.StatusOK {
			break
		}
		if err := sleep(ctx, 300*time.Millisecond); err != nil {
			return err
		}
	}
	_, err := c.do(ctx, http.MethodPost, "/v1/mock-payments/"+bookingID, map[string]bool{"success": success}, nil, nil)
	return err
}

func (c *Client) Settled(ctx context.Context, bookingID string) (booking, error) {
	for {
		var b booking
		if _, err := c.do(ctx, http.MethodGet, "/v1/bookings/"+bookingID, nil, &b, nil); err != nil {
			return booking{}, err
		}
		if b.Status != "pending_payment" {
			return b, nil
		}
		if err := sleep(ctx, 500*time.Millisecond); err != nil {
			return booking{}, err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
