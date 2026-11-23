// Package metrics menyediakan registry Prometheus dan metrik HTTP dasar.
package metrics

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/valyala/fasthttp/fasthttpadaptor"
)

// Metrics membungkus registry dan metrik yang dipakai aplikasi.
type Metrics struct {
	Registry *prometheus.Registry

	httpRequests *prometheus.CounterVec
	httpDuration *prometheus.HistogramVec
	httpInFlight prometheus.Gauge
}

// New membuat Metrics dengan collector Go & proses terdaftar.
func New() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	m := &Metrics{
		Registry: reg,
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "nalar_http_requests_total",
			Help: "Jumlah request HTTP berdasarkan method, route, dan status.",
		}, []string{"method", "route", "status"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "nalar_http_request_duration_seconds",
			Help:    "Durasi request HTTP.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}, []string{"method", "route"}),
		httpInFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "nalar_http_in_flight_requests",
			Help: "Jumlah request HTTP yang sedang diproses.",
		}),
	}
	reg.MustRegister(m.httpRequests, m.httpDuration, m.httpInFlight)
	return m
}

// Middleware mencatat metrik per request. Route memakai pola route Fiber
// (mis. "/admin/users/:id") agar label tidak meledak.
func (m *Metrics) Middleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		m.httpInFlight.Inc()
		defer m.httpInFlight.Dec()

		err := c.Next()

		// Method dan status harus dibaca setelah c.Next(): Fiber menimpa
		// method request saat routing internal (mis. HEAD -> GET), sehingga
		// membaca sebelum Next menghasilkan label terpotong seperti "POS".
		// Method diambil dari fasthttp langsung karena c.Method() bisa sudah
		// ditimpa oleh handler.
		method := string(c.Context().Request.Header.Method())
		route := c.Route().Path
		if route == "" {
			route = "unmatched"
		}
		status := c.Response().StatusCode()
		if err != nil {
			if fe, ok := err.(*fiber.Error); ok { //nolint:errorlint // fiber.Error tidak dibungkus di sini
				status = fe.Code
			} else {
				status = fiber.StatusInternalServerError
			}
		}
		m.httpRequests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
		m.httpDuration.WithLabelValues(method, route).Observe(time.Since(start).Seconds())
		return err
	}
}

// Handler mengembalikan handler HTTP Prometheus untuk registry ini.
func (m *Metrics) Handler() fiber.Handler {
	h := promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
	adapted := fasthttpadaptor.NewFastHTTPHandler(h)
	return func(c *fiber.Ctx) error {
		adapted(c.Context())
		return nil
	}
}
