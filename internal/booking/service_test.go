package booking

import (
	"context"
	"errors"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)

func newSvc(t *testing.T) (*Service, Room) {
	t.Helper()
	svc := NewService(NewMemoryStore(), func() time.Time { return now })
	r, err := svc.CreateRoom(context.Background(), Room{Name: "Аудиторія 301", Floor: 3, Capacity: 12})
	if err != nil {
		t.Fatal(err)
	}
	return svc, r
}

func at(h, m int) time.Time { return time.Date(2026, 11, 2, h, m, 0, 0, time.UTC) }

func TestValidateRoom(t *testing.T) {
	cases := []struct {
		name string
		room Room
		ok   bool
	}{
		{"valid", Room{Name: "Зал А", Floor: 1, Capacity: 10}, true},
		{"short name", Room{Name: "A", Floor: 1, Capacity: 10}, false},
		{"zero capacity", Room{Name: "Зал Б", Floor: 1, Capacity: 0}, false},
		{"bad floor", Room{Name: "Зал В", Floor: 99, Capacity: 5}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateRoom(tc.room); (err == nil) != tc.ok {
				t.Fatalf("ValidateRoom(%+v) = %v, want ok=%v", tc.room, err, tc.ok)
			}
		})
	}
}

func TestValidateBooking(t *testing.T) {
	base := Booking{RoomID: 1, Title: "Планування", Organizer: "Мирослав", Start: at(10, 0), End: at(11, 0)}
	mutate := func(f func(*Booking)) Booking { b := base; f(&b); return b }
	cases := []struct {
		name string
		b    Booking
		ok   bool
	}{
		{"valid", base, true},
		{"end before start", mutate(func(b *Booking) { b.End = at(9, 30) }), false},
		{"too short", mutate(func(b *Booking) { b.End = at(10, 10) }), false},
		{"too long", mutate(func(b *Booking) { b.End = at(19, 0) }), false},
		{"not aligned", mutate(func(b *Booking) { b.Start = at(10, 3) }), false},
		{"in the past", mutate(func(b *Booking) { b.Start, b.End = at(7, 0), at(8, 0) }), false},
		{"no title", mutate(func(b *Booking) { b.Title = " " }), false},
		{"no organizer", mutate(func(b *Booking) { b.Organizer = "" }), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateBooking(tc.b, now); (err == nil) != tc.ok {
				t.Fatalf("ValidateBooking = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestBookingConflicts(t *testing.T) {
	svc, room := newSvc(t)
	ctx := context.Background()
	first := Booking{RoomID: room.ID, Title: "Стендап", Organizer: "Анна", Start: at(10, 0), End: at(11, 0)}
	if _, err := svc.Book(ctx, first); err != nil {
		t.Fatal(err)
	}
	overlap := first
	overlap.Start, overlap.End = at(10, 30), at(11, 30)
	if _, err := svc.Book(ctx, overlap); !errors.Is(err, ErrConflict) {
		t.Fatalf("overlapping booking: got %v, want ErrConflict", err)
	}
	adjacent := first
	adjacent.Start, adjacent.End = at(11, 0), at(12, 0)
	if _, err := svc.Book(ctx, adjacent); err != nil {
		t.Fatalf("adjacent booking must be allowed: %v", err)
	}
	other, _ := svc.CreateRoom(ctx, Room{Name: "Аудиторія 302", Floor: 3, Capacity: 6})
	same := first
	same.RoomID = other.ID
	if _, err := svc.Book(ctx, same); err != nil {
		t.Fatalf("same time in another room must be allowed: %v", err)
	}
}

func TestDuplicateRoomName(t *testing.T) {
	svc, _ := newSvc(t)
	if _, err := svc.CreateRoom(context.Background(), Room{Name: "  аудиторія 301 ", Floor: 3, Capacity: 4}); !errors.Is(err, ErrConflict) {
		t.Fatalf("got %v, want ErrConflict", err)
	}
}

func TestScheduleAndCancel(t *testing.T) {
	svc, room := newSvc(t)
	ctx := context.Background()
	b, err := svc.Book(ctx, Booking{RoomID: room.ID, Title: "Демо", Organizer: "Олег", Start: at(14, 0), End: at(15, 0)})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := svc.Schedule(ctx, room.ID, now)
	if len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("schedule = %+v", list)
	}
	next, _ := svc.Schedule(ctx, room.ID, now.Add(24*time.Hour))
	if len(next) != 0 {
		t.Fatalf("next day must be empty, got %d", len(next))
	}
	rooms, upcoming, _ := svc.Counts(ctx)
	if rooms != 1 || upcoming != 1 {
		t.Fatalf("counts = %d, %d", rooms, upcoming)
	}
	if err := svc.Cancel(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second cancel: %v", err)
	}
}

func TestBookUnknownRoom(t *testing.T) {
	svc, _ := newSvc(t)
	_, err := svc.Book(context.Background(), Booking{RoomID: 42, Title: "X", Organizer: "Y", Start: at(10, 0), End: at(11, 0)})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestDeleteRoomRemovesBookings(t *testing.T) {
	svc, room := newSvc(t)
	ctx := context.Background()
	if _, err := svc.Book(ctx, Booking{RoomID: room.ID, Title: "Т", Organizer: "О", Start: at(12, 0), End: at(13, 0)}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteRoom(ctx, room.ID); err != nil {
		t.Fatal(err)
	}
	if _, up, _ := svc.Counts(ctx); up != 0 {
		t.Fatalf("bookings of a deleted room must be removed, got %d", up)
	}
}
