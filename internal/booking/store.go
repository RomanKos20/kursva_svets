package booking

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store - сховище кімнат і бронювань.
type Store interface {
	Ping(ctx context.Context) error
	CreateRoom(ctx context.Context, r Room) (Room, error)
	ListRooms(ctx context.Context) ([]Room, error)
	GetRoom(ctx context.Context, id int64) (Room, error)
	DeleteRoom(ctx context.Context, id int64) error
	CreateBooking(ctx context.Context, b Booking) (Booking, error)
	ListBookings(ctx context.Context, roomID int64, from, to time.Time) ([]Booking, error)
	DeleteBooking(ctx context.Context, id int64) error
	Counts(ctx context.Context, now time.Time) (rooms, upcoming int, err error)
}

// MemoryStore - реалізація в пам'яті (тести, локальний запуск без БД).
type MemoryStore struct {
	mu       sync.Mutex
	rooms    map[int64]Room
	bookings map[int64]Booking
	nextRoom int64
	nextBook int64
}

// NewMemoryStore створює порожнє сховище.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{rooms: map[int64]Room{}, bookings: map[int64]Booking{}, nextRoom: 1, nextBook: 1}
}

func (m *MemoryStore) Ping(context.Context) error { return nil }

func (m *MemoryStore) CreateRoom(_ context.Context, r Room) (Room, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.rooms {
		if strings.EqualFold(x.Name, r.Name) {
			return Room{}, ErrConflict
		}
	}
	r.ID = m.nextRoom
	m.nextRoom++
	m.rooms[r.ID] = r
	return r, nil
}

func (m *MemoryStore) ListRooms(context.Context) ([]Room, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Room, 0, len(m.rooms))
	for _, r := range m.rooms {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *MemoryStore) GetRoom(_ context.Context, id int64) (Room, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rooms[id]
	if !ok {
		return Room{}, ErrNotFound
	}
	return r, nil
}

func (m *MemoryStore) DeleteRoom(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rooms[id]; !ok {
		return ErrNotFound
	}
	delete(m.rooms, id)
	for bid, b := range m.bookings {
		if b.RoomID == id {
			delete(m.bookings, bid)
		}
	}
	return nil
}

func (m *MemoryStore) CreateBooking(_ context.Context, b Booking) (Booking, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rooms[b.RoomID]; !ok {
		return Booking{}, ErrNotFound
	}
	for _, x := range m.bookings {
		if x.Overlaps(b) {
			return Booking{}, ErrConflict
		}
	}
	b.ID = m.nextBook
	m.nextBook++
	b.CreatedAt = time.Now().UTC()
	m.bookings[b.ID] = b
	return b, nil
}

func (m *MemoryStore) ListBookings(_ context.Context, roomID int64, from, to time.Time) ([]Booking, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Booking{}
	for _, b := range m.bookings {
		if roomID != 0 && b.RoomID != roomID {
			continue
		}
		if b.End.After(from) && b.Start.Before(to) {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

func (m *MemoryStore) DeleteBooking(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.bookings[id]; !ok {
		return ErrNotFound
	}
	delete(m.bookings, id)
	return nil
}

func (m *MemoryStore) Counts(_ context.Context, now time.Time) (int, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	up := 0
	for _, b := range m.bookings {
		if b.End.After(now) {
			up++
		}
	}
	return len(m.rooms), up, nil
}
