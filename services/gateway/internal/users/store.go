package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tickketz/pkg/apperr"
	"tickketz/pkg/dbx"
	"tickketz/services/gateway/internal/auth"
)

var (
	ErrEmailTaken = apperr.Conflict("EMAIL_TAKEN", "Email ini sudah terdaftar")
	ErrNotFound   = errors.New("pengguna tidak ditemukan")
)

type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
	Role         auth.Role
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Create(ctx context.Context, email, passwordHash string) (User, error) {
	u := User{ID: uuid.Must(uuid.NewV7()), Email: email, PasswordHash: passwordHash, Role: auth.RoleBuyer}
	_, err := s.pool.Exec(ctx, `INSERT INTO users (id, email, password_hash) VALUES ($1, $2, $3)`, u.ID, u.Email, u.PasswordHash)
	if dbx.ViolatesConstraint(err, "users_email") {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("menyimpan pengguna: %w", err)
	}
	return u, nil
}

func (s *Store) UpsertAdmin(ctx context.Context, email, passwordHash string) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO users (id, email, password_hash, role) VALUES ($1, $2, $3, 'admin')
ON CONFLICT (lower(email)) DO UPDATE SET password_hash = EXCLUDED.password_hash, role = 'admin'`,
		uuid.Must(uuid.NewV7()), email, passwordHash)
	if err != nil {
		return fmt.Errorf("menyimpan admin: %w", err)
	}
	return nil
}

func (s *Store) ByEmail(ctx context.Context, email string) (User, error) {
	return s.one(ctx, `lower(email) = lower($1)`, email)
}

func (s *Store) ByID(ctx context.Context, id uuid.UUID) (User, error) {
	return s.one(ctx, `id = $1`, id)
}

func (s *Store) one(ctx context.Context, where string, arg any) (User, error) {
	// where selalu konstanta dari dua fungsi di atas, bukan masukan pengguna.
	rows, _ := s.pool.Query(ctx, `SELECT id, email, password_hash, role::text FROM users WHERE `+where, arg)
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[User])
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("membaca pengguna: %w", err)
	}
	return u, nil
}

// CreateSimulated membuat akun yang tidak bisa dipakai login, karena isinya bukan
// hash password.
func (s *Store) CreateSimulated(ctx context.Context, n int) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.Must(uuid.NewV7())
	}
	_, err := s.pool.CopyFrom(ctx, pgx.Identifier{"users"}, []string{"id", "email", "password_hash", "role"},
		pgx.CopyFromSlice(n, func(i int) ([]any, error) {
			return []any{ids[i], "pembeli-" + ids[i].String() + "@simulasi.invalid", "!", string(auth.RoleSimulated)}, nil
		}))
	if err != nil {
		return nil, fmt.Errorf("membuat pembeli virtual: %w", err)
	}
	return ids, nil
}

func (s *Store) DeleteOldSimulated(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
DELETE FROM users WHERE id IN (
  SELECT id FROM users WHERE role = 'simulated' AND created_at < now() - interval '1 day' LIMIT 5000)`)
	if err != nil {
		return 0, fmt.Errorf("menghapus pembeli virtual: %w", err)
	}
	return tag.RowsAffected(), nil
}
