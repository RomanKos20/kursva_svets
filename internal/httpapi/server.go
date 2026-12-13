// Package httpapi - REST API, веб-інтерфейс і метрики сервісу бронювання.
package httpapi

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/RomanKos20/kursva_svets/internal/booking"
)

//go:embed web
var webFS embed.FS

// Info - відомості про збірку, що віддаються на /version.
type Info struct {
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	Environment string `json:"environment"`
}

// Server - HTTP-обробник сервісу.
type Server struct {
	svc      *booking.Service
	info     Info
	mux      *http.ServeMux
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	latency  *prometheus.HistogramVec
}

// New будує обробник з усіма маршрутами.
func New(svc *booking.Service, info Info) *Server {
	s := &Server{svc: svc, info: info, mux: http.NewServeMux(), registry: prometheus.NewRegistry()}
	s.requests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "roombook_http_requests_total", Help: "HTTP-запити за маршрутом і кодом відповіді.",
	}, []string{"route", "method", "code"})
	s.latency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "roombook_http_request_duration_seconds", Help: "Тривалість обробки запиту.",
		Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1},
	}, []string{"route"})
	buildInfo := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "roombook_build_info", Help: "Версія розгорнутої збірки.",
	}, []string{"version", "commit", "environment"})
	buildInfo.WithLabelValues(info.Version, info.Commit, info.Environment).Set(1)
	s.registry.MustRegister(s.requests, s.latency, buildInfo, &domainCollector{svc: svc},
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	s.handle("GET /healthz", s.healthz)
	s.handle("GET /readyz", s.readyz)
	s.handle("GET /version", s.version)
	s.mux.Handle("GET /metrics", promhttp.HandlerFor(s.registry, promhttp.HandlerOpts{}))
	s.handle("GET /api/rooms", s.listRooms)
	s.handle("POST /api/rooms", s.createRoom)
	s.handle("GET /api/rooms/{id}", s.getRoom)
	s.handle("DELETE /api/rooms/{id}", s.deleteRoom)
	s.handle("GET /api/bookings", s.listBookings)
	s.handle("POST /api/bookings", s.createBooking)
	s.handle("DELETE /api/bookings/{id}", s.deleteBooking)
	static, _ := fs.Sub(webFS, "web")
	s.mux.Handle("GET /", http.FileServerFS(static))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(code int) { w.code = code; w.ResponseWriter.WriteHeader(code) }

// handle реєструє маршрут і обгортає його збором метрик (мітка route - шаблон, а не URL).
func (s *Server) handle(pattern string, h func(http.ResponseWriter, *http.Request) error) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: http.StatusOK}
		if err := h(sw, r); err != nil {
			writeError(sw, err)
		}
		s.requests.WithLabelValues(pattern, r.Method, strconv.Itoa(sw.code)).Inc()
		s.latency.WithLabelValues(pattern).Observe(time.Since(start).Seconds())
	})
}

type apiError struct {
	Error   string   `json:"error"`
	Details []string `json:"details,omitempty"`
}

func writeJSON(w http.ResponseWriter, code int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	return json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	var ve *booking.ValidationError
	var be badRequest
	switch {
	case errors.As(err, &ve):
		_ = writeJSON(w, http.StatusUnprocessableEntity, apiError{Error: "validation failed", Details: ve.Problems})
	case errors.As(err, &be):
		_ = writeJSON(w, http.StatusBadRequest, apiError{Error: be.Error()})
	case errors.Is(err, booking.ErrNotFound):
		_ = writeJSON(w, http.StatusNotFound, apiError{Error: "not found"})
	case errors.Is(err, booking.ErrConflict):
		_ = writeJSON(w, http.StatusConflict, apiError{Error: "conflict: the room is already booked or the name is taken"})
	default:
		_ = writeJSON(w, http.StatusInternalServerError, apiError{Error: "internal error"})
	}
}

type badRequest struct{ msg string }

func (b badRequest) Error() string { return b.msg }

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, badRequest{"invalid id"}
	}
	return id, nil
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<16))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return badRequest{"invalid JSON: " + err.Error()}
	}
	return nil
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) error {
	return writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.svc.Ready(ctx); err != nil {
		return writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db unavailable"})
	}
	return writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) version(w http.ResponseWriter, _ *http.Request) error {
	return writeJSON(w, http.StatusOK, s.info)
}

func (s *Server) listRooms(w http.ResponseWriter, r *http.Request) error {
	rooms, err := s.svc.Rooms(r.Context())
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, rooms)
}

func (s *Server) createRoom(w http.ResponseWriter, r *http.Request) error {
	var in booking.Room
	if err := decode(r, &in); err != nil {
		return err
	}
	room, err := s.svc.CreateRoom(r.Context(), in)
	if err != nil {
		return err
	}
	w.Header().Set("Location", "/api/rooms/"+strconv.FormatInt(room.ID, 10))
	return writeJSON(w, http.StatusCreated, room)
}

func (s *Server) getRoom(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	room, err := s.svc.Room(r.Context(), id)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, room)
}

func (s *Server) deleteRoom(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.svc.DeleteRoom(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listBookings(w http.ResponseWriter, r *http.Request) error {
	day := time.Now().UTC()
	if d := r.URL.Query().Get("date"); d != "" {
		parsed, err := time.Parse("2006-01-02", d)
		if err != nil {
			return badRequest{"date: expected YYYY-MM-DD"}
		}
		day = parsed
	}
	var roomID int64
	if v := r.URL.Query().Get("room"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return badRequest{"room: expected number"}
		}
		roomID = id
	}
	list, err := s.svc.Schedule(r.Context(), roomID, day)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, list)
}

func (s *Server) createBooking(w http.ResponseWriter, r *http.Request) error {
	var in booking.Booking
	if err := decode(r, &in); err != nil {
		return err
	}
	b, err := s.svc.Book(r.Context(), in)
	if err != nil {
		return err
	}
	w.Header().Set("Location", "/api/bookings/"+strconv.FormatInt(b.ID, 10))
	return writeJSON(w, http.StatusCreated, b)
}

func (s *Server) deleteBooking(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.svc.Cancel(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// domainCollector віддає бізнес-метрики під час кожного опитування Prometheus.
type domainCollector struct{ svc *booking.Service }

var (
	roomsDesc    = prometheus.NewDesc("roombook_rooms", "Кількість переговорних кімнат.", nil, nil)
	upcomingDesc = prometheus.NewDesc("roombook_upcoming_bookings", "Кількість майбутніх бронювань.", nil, nil)
	dbUpDesc     = prometheus.NewDesc("roombook_db_up", "Чи доступна база даних (1/0).", nil, nil)
)

func (c *domainCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- roomsDesc
	ch <- upcomingDesc
	ch <- dbUpDesc
}

func (c *domainCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rooms, upcoming, err := c.svc.Counts(ctx)
	if err != nil {
		ch <- prometheus.MustNewConstMetric(dbUpDesc, prometheus.GaugeValue, 0)
		return
	}
	ch <- prometheus.MustNewConstMetric(dbUpDesc, prometheus.GaugeValue, 1)
	ch <- prometheus.MustNewConstMetric(roomsDesc, prometheus.GaugeValue, float64(rooms))
	ch <- prometheus.MustNewConstMetric(upcomingDesc, prometheus.GaugeValue, float64(upcoming))
}
