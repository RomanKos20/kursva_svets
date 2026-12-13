// Package booking містить предметну логіку системи бронювання переговорних кімнат.
package booking

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Room - переговорна кімната.
type Room struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Floor    int    `json:"floor"`
	Capacity int    `json:"capacity"`
}

// Booking - бронювання кімнати на проміжок часу [Start, End).
type Booking struct {
	ID        int64     `json:"id"`
	RoomID    int64     `json:"room_id"`
	Title     string    `json:"title"`
	Organizer string    `json:"organizer"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	CreatedAt time.Time `json:"created_at"`
}

// Overlaps повідомляє, чи перетинаються два напіввідкриті інтервали.
func (b Booking) Overlaps(o Booking) bool {
	return b.RoomID == o.RoomID && b.Start.Before(o.End) && o.Start.Before(b.End)
}

var (
	// ErrNotFound - кімнату або бронювання не знайдено.
	ErrNotFound = errors.New("not found")
	// ErrConflict - кімната вже заброньована на цей час або назва кімнати зайнята.
	ErrConflict = errors.New("conflict")
)

// ValidationError містить перелік порушених правил.
type ValidationError struct{ Problems []string }

func (e *ValidationError) Error() string {
	return "validation failed: " + strings.Join(e.Problems, "; ")
}

const (
	minDuration = 15 * time.Minute
	maxDuration = 8 * time.Hour
	slot        = 5 * time.Minute
)

// ValidateRoom перевіряє дані кімнати.
func ValidateRoom(r Room) error {
	var p []string
	name := strings.TrimSpace(r.Name)
	if len([]rune(name)) < 2 || len([]rune(name)) > 60 {
		p = append(p, "name: від 2 до 60 символів")
	}
	if r.Capacity < 1 || r.Capacity > 200 {
		p = append(p, "capacity: від 1 до 200 місць")
	}
	if r.Floor < -2 || r.Floor > 50 {
		p = append(p, "floor: від -2 до 50")
	}
	if len(p) > 0 {
		return &ValidationError{Problems: p}
	}
	return nil
}

// ValidateBooking перевіряє бронювання; now - поточний час (для тестованості).
func ValidateBooking(b Booking, now time.Time) error {
	var p []string
	if strings.TrimSpace(b.Title) == "" || len([]rune(b.Title)) > 120 {
		p = append(p, "title: від 1 до 120 символів")
	}
	if strings.TrimSpace(b.Organizer) == "" {
		p = append(p, "organizer: обов'язкове поле")
	}
	d := b.End.Sub(b.Start)
	switch {
	case !b.End.After(b.Start):
		p = append(p, "end має бути пізніше за start")
	case d < minDuration || d > maxDuration:
		p = append(p, fmt.Sprintf("тривалість: від %v до %v", minDuration, maxDuration))
	}
	if b.Start.Truncate(slot) != b.Start || b.End.Truncate(slot) != b.End {
		p = append(p, "start і end мають бути кратні 5 хвилинам")
	}
	if b.End.Before(now) {
		p = append(p, "не можна бронювати час, що вже минув")
	}
	if len(p) > 0 {
		return &ValidationError{Problems: p}
	}
	return nil
}
