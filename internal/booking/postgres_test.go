//go:build integration

package booking

// Інтеграційні тести з реальною PostgreSQL. Запуск:
//   DATABASE_URL=postgres://... go test -tags integration ./internal/booking/

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

func pgStore(t *testing.T) *PostgresStore {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is not set")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, dsn, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, "TRUNCATE bookings, rooms RESTART IDENTITY CASCADE"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestPostgresMigrationIsIdempotent(t *testing.T) {
	s := pgStore(t)
	if _, err := s.pool.Exec(context.Background(), schemaSQL); err != nil {
		t.Fatalf("second migration run: %v", err)
	}
}

func TestPostgresRoomsAndBookings(t *testing.T) {
	s := pgStore(t)
	ctx := context.Background()
	room, err := s.CreateRoom(ctx, Room{Name: "Зал 1", Floor: 2, Capacity: 8})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRoom(ctx, Room{Name: "зал 1", Floor: 1, Capacity: 3}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate name (case-insensitive): %v", err)
	}
	start := time.Now().UTC().Truncate(time.Hour).Add(48 * time.Hour)
	b, err := s.CreateBooking(ctx, Booking{RoomID: room.ID, Title: "Огляд", Organizer: "М", Start: start, End: start.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.ListBookings(ctx, room.ID, start.Add(-time.Hour), start.Add(3*time.Hour))
	if err != nil || len(list) != 1 || !list[0].Start.Equal(start) {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if _, err := s.CreateBooking(ctx, Booking{RoomID: 999, Title: "x", Organizer: "y", Start: start, End: start.Add(time.Hour)}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown room: %v", err)
	}
	rooms, upcoming, err := s.Counts(ctx, time.Now())
	if err != nil || rooms != 1 || upcoming != 1 {
		t.Fatalf("counts = %d, %d, %v", rooms, upcoming, err)
	}
	if err := s.DeleteBooking(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteBooking(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

// Перевіряє, що перетин блокує сама БД навіть за одночасних запитів.
func TestPostgresExclusionConstraintUnderConcurrency(t *testing.T) {
	s := pgStore(t)
	ctx := context.Background()
	room, _ := s.CreateRoom(ctx, Room{Name: "Зал 2", Floor: 1, Capacity: 4})
	start := time.Now().UTC().Truncate(time.Hour).Add(72 * time.Hour)
	const n = 10
	var wg sync.WaitGroup
	results := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			off := time.Duration(i) * 5 * time.Minute
			_, err := s.CreateBooking(ctx, Booking{RoomID: room.ID, Title: "race", Organizer: "t",
				Start: start.Add(off), End: start.Add(off + time.Hour)})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	ok, conflicts := 0, 0
	for err := range results {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrConflict):
			conflicts++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || conflicts != n-1 {
		t.Fatalf("ok=%d conflicts=%d, want exactly one successful booking", ok, conflicts)
	}
}
