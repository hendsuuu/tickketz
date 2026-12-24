package inbox_test

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"tickketz/pkg/inbox"
	"tickketz/pkg/testkit"
)

var schema = fstest.MapFS{"00001_init.sql": &fstest.MapFile{Data: []byte(`-- +goose Up
CREATE TABLE inbox (msg_id text PRIMARY KEY, consumed_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE dead_letters (msg_id text PRIMARY KEY, subject text NOT NULL, payload bytea NOT NULL, error text NOT NULL);
`)}}

// eager mengirim semua pesannya sebelum Consume selesai, seperti saat antrean sudah penuh.
type eager struct {
	jetstream.Consumer
	msgs []*message
}

func (e *eager) Consume(handle jetstream.MessageHandler, _ ...jetstream.PullConsumeOpt) (jetstream.ConsumeContext, error) {
	go func() {
		for _, m := range e.msgs {
			handle(m)
		}
	}()
	return stopped{}, nil
}

type stopped struct{ jetstream.ConsumeContext }

func (stopped) Drain() {}

func (stopped) Closed() <-chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}

type message struct {
	jetstream.Msg
	id       string
	attempt  uint64
	answered chan string
}

func newMessage(id string, attempt uint64) *message {
	return &message{id: id, attempt: attempt, answered: make(chan string, 1)}
}

func (m *message) Subject() string      { return "payment.succeeded" }
func (m *message) Data() []byte         { return []byte(`{}`) }
func (m *message) Headers() nats.Header { return nats.Header{jetstream.MsgIDHeader: {m.id}} }
func (m *message) Ack() error           { m.answered <- "ack"; return nil }
func (m *message) Term() error          { m.answered <- "term"; return nil }
func (m *message) NakWithDelay(time.Duration) error {
	m.answered <- "ulang"
	return nil
}

func (m *message) Metadata() (*jetstream.MsgMetadata, error) {
	return &jetstream.MsgMetadata{NumDelivered: m.attempt}, nil
}

// Pesan yang datang saat Consume masih bersiap memakai variabel yang sama dengan
// goroutine lain, jadi test ini paling berguna dengan -race.
func TestConsume(t *testing.T) {
	pool := testkit.Postgres(t, schema)
	same := uuid.NewString()
	first, twice := newMessage(same, 1), newMessage(same, 2)
	broken, hopeless := newMessage("rusak", 1), newMessage("rusak", 10)
	anonymous := newMessage("", 1)

	handled := 0 // hanya disentuh goroutine pengirim, dibaca setelah semua pesan dijawab
	handle := func(_ context.Context, _ pgx.Tx, _ string, _ []byte) error {
		handled++
		return nil
	}
	fail := func(ctx context.Context, tx pgx.Tx, subject string, data []byte) error {
		var id string
		if err := tx.QueryRow(ctx, `SELECT msg_id FROM inbox WHERE msg_id = 'rusak'`).Scan(&id); err == nil {
			return errors.New("isi rusak")
		}
		return handle(ctx, tx, subject, data)
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- inbox.Consume(ctx, &eager{msgs: []*message{first, twice, broken, hopeless, anonymous}}, pool, fail)
	}()

	for _, want := range []struct {
		msg    *message
		answer string
	}{{first, "ack"}, {twice, "ack"}, {broken, "ulang"}, {hopeless, "term"}, {anonymous, "ulang"}} {
		select {
		case got := <-want.msg.answered:
			if got != want.answer {
				t.Errorf("pesan %q percobaan %d dijawab %s, seharusnya %s", want.msg.id, want.msg.attempt, got, want.answer)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("pesan %q tidak dijawab", want.msg.id)
		}
	}
	if handled != 1 {
		t.Errorf("pesan yang sama diproses %d kali", handled)
	}
	var dead int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM dead_letters WHERE msg_id = 'rusak'`).Scan(&dead); err != nil || dead != 1 {
		t.Errorf("dead letter: %d (%v)", dead, err)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Consume tidak berhenti")
	}
}
