package obs

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// NewRegistry returns a metrics registry with the Go runtime, process and
// build-info collectors registered.
func NewRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	b := BuildInfo()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name:        "nexiq_build_info",
			Help:        "Always 1; labelled with the running release.",
			ConstLabels: prometheus.Labels{"version": b.Version, "revision": b.Revision, "go_version": b.GoVersion},
		}, func() float64 { return 1 }),
	)
	return reg
}
