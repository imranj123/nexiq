package db

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// PoolCollector exports connection pool statistics. Waiting acquires
// (nexiq_db_pool_empty_acquire_total) are the first sign of a pool that is
// too small.
type PoolCollector struct {
	pool *pgxpool.Pool

	acquired, idle, total, maxConns                   *prometheus.Desc
	acquires, acquireSeconds, emptyAcquires, canceled *prometheus.Desc
}

// NewPoolCollector returns a collector for pool.
func NewPoolCollector(pool *pgxpool.Pool) *PoolCollector {
	d := func(name, help string) *prometheus.Desc {
		return prometheus.NewDesc("nexiq_db_pool_"+name, help, nil, nil)
	}
	return &PoolCollector{
		pool:           pool,
		acquired:       d("acquired_conns", "Connections currently in use."),
		idle:           d("idle_conns", "Idle connections."),
		total:          d("total_conns", "Open connections."),
		maxConns:       d("max_conns", "The pool's size limit."),
		acquires:       d("acquire_total", "Connections acquired from the pool."),
		acquireSeconds: d("acquire_seconds_total", "Time spent acquiring connections."),
		emptyAcquires:  d("empty_acquire_total", "Acquires that had to wait for a connection."),
		canceled:       d("canceled_acquire_total", "Acquires canceled while waiting."),
	}
}

// Describe implements prometheus.Collector.
func (c *PoolCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{
		c.acquired, c.idle, c.total, c.maxConns,
		c.acquires, c.acquireSeconds, c.emptyAcquires, c.canceled,
	} {
		ch <- d
	}
}

// Collect implements prometheus.Collector.
func (c *PoolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.pool.Stat()
	gauge := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v)
	}
	counter := func(d *prometheus.Desc, v float64) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.CounterValue, v)
	}
	gauge(c.acquired, float64(s.AcquiredConns()))
	gauge(c.idle, float64(s.IdleConns()))
	gauge(c.total, float64(s.TotalConns()))
	gauge(c.maxConns, float64(s.MaxConns()))
	counter(c.acquires, float64(s.AcquireCount()))
	counter(c.acquireSeconds, s.AcquireDuration().Seconds())
	counter(c.emptyAcquires, float64(s.EmptyAcquireCount()))
	counter(c.canceled, float64(s.CanceledAcquireCount()))
}
