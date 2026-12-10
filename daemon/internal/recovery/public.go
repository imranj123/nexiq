package recovery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/nexiq/signage/daemon/internal/ota"
	"github.com/nexiq/signage/daemon/internal/slot"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Public repairs firmware after loss of a legacy software identity. It never
// authenticates as the old unit or requests organization configuration.
// Dir must be on DATA recreated with local consent (or technician storage).
func Public(ctx context.Context, o Options, channel string) error {
	origin, err := url.Parse(o.URL)
	if err != nil || origin == nil || origin.Host == "" || origin.User != nil {
		return errors.New("recovery: invalid firmware origin")
	}
	switch origin.Scheme {
	case "wss", "https":
		origin.Scheme = "https"
	case "ws", "http":
		if !o.AllowInsecure {
			return errors.New("recovery requires HTTPS")
		}
		origin.Scheme = "http"
	default:
		return errors.New("recovery: unsupported firmware origin")
	}
	if channel != "stable" && channel != "beta" && channel != "dev" {
		return errors.New("recovery: invalid firmware channel")
	}
	origin.Path, origin.RawQuery, origin.Fragment = "", "", ""
	base := origin.String()
	manager, err := ota.New(ota.Options{
		Dir: o.Dir, HTTP: o.HTTP, Updater: o.Updater, Compatible: o.Compatible,
		OSVersion: slot.Recovery, Slot: slot.Recovery, BootID: o.BootID, Reboot: o.Reboot, Log: o.Log,
		Source: func() (string, string) { return base, "" },
		BundleURL: func(base string, offer devicewire.OtaOffer) string {
			return base + "/v1/rescue/releases/" + url.PathEscape(offer.OfferID) + "/bundle"
		},
	})
	if err != nil {
		return err
	}
	workerCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); manager.Run(workerCtx) }()
	defer func() { stop(); <-done }()
	client := o.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	poll := o.Poll
	if poll <= 0 {
		poll = time.Minute
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
		if !manager.Busy() {
			func() {
				reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
				defer cancel()
				req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"/v1/rescue/"+url.PathEscape(o.Compatible)+"/"+channel+"/offer", nil)
				if err != nil {
					return
				}
				res, err := client.Do(req)
				if err != nil {
					return
				}
				defer res.Body.Close()
				if res.StatusCode != http.StatusOK {
					return
				}
				var offer devicewire.OtaOffer
				if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&offer) != nil || !offer.Recovery || offer.Channel != channel || offer.Compatible != o.Compatible {
					return
				}
				offer.Mandatory, offer.Window = true, nil
				manager.Offer(offer)
				manager.Online()
			}()
		}
		timer.Reset(poll)
	}
}
