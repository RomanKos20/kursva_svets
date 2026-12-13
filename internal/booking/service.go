package booking

import (
	"context"
	"strings"
	"time"
)

// Service поєднує правила предметної області зі сховищем.
type Service struct {
	store Store
	now   func() time.Time
}

// NewService створює сервіс; now може бути nil (тоді використовується time.Now).
func NewService(s Store, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{store: s, now: now}
}

func (s *Service) Ready(ctx context.Context) error { return s.store.Ping(ctx) }

func (s *Service) CreateRoom(ctx context.Context, r Room) (Room, error) {
	r.Name = strings.TrimSpace(r.Name)
	if err := ValidateRoom(r); err != nil {
		return Room{}, err
	}
	return s.store.CreateRoom(ctx, r)
}

func (s *Service) Rooms(ctx context.Context) ([]Room, error)        { return s.store.ListRooms(ctx) }
func (s *Service) Room(ctx context.Context, id int64) (Room, error) { return s.store.GetRoom(ctx, id) }
func (s *Service) DeleteRoom(ctx context.Context, id int64) error   { return s.store.DeleteRoom(ctx, id) }

// Book створює бронювання після перевірки правил; перетин інтервалів - ErrConflict.
func (s *Service) Book(ctx context.Context, b Booking) (Booking, error) {
	b.Title = strings.TrimSpace(b.Title)
	b.Organizer = strings.TrimSpace(b.Organizer)
	b.Start, b.End = b.Start.UTC(), b.End.UTC()
	if err := ValidateBooking(b, s.now()); err != nil {
		return Booking{}, err
	}
	return s.store.CreateBooking(ctx, b)
}

// Schedule повертає бронювання кімнати (або всіх кімнат при roomID = 0) за добу day.
func (s *Service) Schedule(ctx context.Context, roomID int64, day time.Time) ([]Booking, error) {
	from := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
	return s.store.ListBookings(ctx, roomID, from, from.Add(24*time.Hour))
}

func (s *Service) Cancel(ctx context.Context, id int64) error { return s.store.DeleteBooking(ctx, id) }

// Counts повертає кількість кімнат і майбутніх бронювань (для метрик).
func (s *Service) Counts(ctx context.Context) (int, int, error) { return s.store.Counts(ctx, s.now()) }
