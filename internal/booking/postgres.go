package booking

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/001_init.sql
var schemaSQL string

// PostgresStore - сховище на PostgreSQL.
type PostgresStore struct{ pool *pgxpool.Pool }

// NewPostgresStore підключається до БД і застосовує схему (ідемпотентно).
// Підключення повторюється до timeout: під час розгортання контейнер БД може стартувати пізніше.
func NewPostgresStore(ctx context.Context, dsn string, timeout time.Duration) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	deadline := time.Now().Add(timeout)
	for {
		err = pool.Ping(ctx)
		if err == nil || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Second)
	}
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect: %w", err)
	}
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

func (p *PostgresStore) Close() { p.pool.Close() }

func (p *PostgresStore) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

// mapErr перетворює коди помилок PostgreSQL на помилки предметної області.
func mapErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505", "23P01": // unique_violation, exclusion_violation
			return ErrConflict
		case "23503": // foreign_key_violation
			return ErrNotFound
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (p *PostgresStore) CreateRoom(ctx context.Context, r Room) (Room, error) {
	err := p.pool.QueryRow(ctx,
		`INSERT INTO rooms (name, floor, capacity) VALUES ($1, $2, $3) RETURNING id`,
		r.Name, r.Floor, r.Capacity).Scan(&r.ID)
	return r, mapErr(err)
}

func (p *PostgresStore) ListRooms(ctx context.Context) ([]Room, error) {
	rows, err := p.pool.Query(ctx, `SELECT id, name, floor, capacity FROM rooms ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Room{}
	for rows.Next() {
		var r Room
		if err := rows.Scan(&r.ID, &r.Name, &r.Floor, &r.Capacity); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetRoom(ctx context.Context, id int64) (Room, error) {
	var r Room
	err := p.pool.QueryRow(ctx, `SELECT id, name, floor, capacity FROM rooms WHERE id = $1`, id).
		Scan(&r.ID, &r.Name, &r.Floor, &r.Capacity)
	return r, mapErr(err)
}

func (p *PostgresStore) DeleteRoom(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM rooms WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func tsRange(from, to time.Time) pgtype.Range[pgtype.Timestamptz] {
	return pgtype.Range[pgtype.Timestamptz]{
		Lower: pgtype.Timestamptz{Time: from, Valid: true}, LowerType: pgtype.Inclusive,
		Upper: pgtype.Timestamptz{Time: to, Valid: true}, UpperType: pgtype.Exclusive,
		Valid: true,
	}
}

func (p *PostgresStore) CreateBooking(ctx context.Context, b Booking) (Booking, error) {
	err := p.pool.QueryRow(ctx,
		`INSERT INTO bookings (room_id, title, organizer, during) VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`,
		b.RoomID, b.Title, b.Organizer, tsRange(b.Start, b.End)).Scan(&b.ID, &b.CreatedAt)
	return b, mapErr(err)
}

func (p *PostgresStore) ListBookings(ctx context.Context, roomID int64, from, to time.Time) ([]Booking, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, room_id, title, organizer, lower(during), upper(during), created_at
		   FROM bookings
		  WHERE during && $1 AND ($2 = 0 OR room_id = $2)
		  ORDER BY lower(during)`, tsRange(from, to), roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Booking{}
	for rows.Next() {
		var b Booking
		if err := rows.Scan(&b.ID, &b.RoomID, &b.Title, &b.Organizer, &b.Start, &b.End, &b.CreatedAt); err != nil {
			return nil, err
		}
		b.Start, b.End, b.CreatedAt = b.Start.UTC(), b.End.UTC(), b.CreatedAt.UTC()
		out = append(out, b)
	}
	return out, rows.Err()
}

func (p *PostgresStore) DeleteBooking(ctx context.Context, id int64) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM bookings WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (p *PostgresStore) Counts(ctx context.Context, now time.Time) (int, int, error) {
	var rooms, upcoming int
	err := p.pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM rooms), (SELECT count(*) FROM bookings WHERE upper(during) > $1)`,
		now).Scan(&rooms, &upcoming)
	return rooms, upcoming, err
}
