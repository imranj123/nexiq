// Command fakes3 serves an in-memory S3 for the browser suite
// (apps/admin/e2e): the cloud keeps media in it and browsers upload parts
// to it, so it answers CORS the way the real bucket is configured to.
//
//	fakes3 -addr 127.0.0.1:8789
package main

import (
	"errors"
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8789", "listen address")
	flag.Parse()
	s3 := gofakes3.New(s3mem.New(), gofakes3.WithAutoBucket(true)).Server()
	srv := &http.Server{
		Addr: *addr,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// gofakes3 exposes ETag on preflights only; a browser reads it
			// from the PUT's own response, as S3 sends it there.
			w.Header().Set("Access-Control-Expose-Headers", "ETag")
			s3.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("fakes3 on %s", *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
