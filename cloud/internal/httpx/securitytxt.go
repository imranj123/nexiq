package httpx

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// SecurityTxt serves RFC 9116's /.well-known/security.txt: where to report
// a vulnerability. contact is a mailto: or https: URI; policy, when set, is
// the disclosure policy's URL. expires is when readers should stop trusting
// the file (RFC 9116 asks for less than a year ahead).
func SecurityTxt(contact, policy string, expires time.Time) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			WriteProblem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Fetch it with GET.")
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Contact: %s\n", contact)
		fmt.Fprintf(&b, "Expires: %s\n", expires.UTC().Format(time.RFC3339))
		if policy != "" {
			fmt.Fprintf(&b, "Policy: %s\n", policy)
		}
		b.WriteString("Preferred-Languages: en\n")
		fmt.Fprintf(&b, "Canonical: https://%s/.well-known/security.txt\n", r.Host)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write([]byte(b.String()))
	})
}
