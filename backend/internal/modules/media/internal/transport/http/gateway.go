package transport

import (
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/contract"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/media/internal/application/local"
)

type Gateway struct{ Local local.Gateway }

// Handler serves only the local signed object endpoint and its liveness probe.
func (g Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("/download/", g.DownloadHandler())
	mux.Handle("/", g.UploadHandler())
	return mux
}

func signedRequest(r *http.Request, prefix string) (local.Ticket, bool) {
	key, found := strings.CutPrefix(r.URL.Path, prefix)
	params, err := url.ParseQuery(r.URL.RawQuery)
	if r.TLS == nil || !found || err != nil || len(params) != 2 || len(params["expires"]) != 1 || len(params["sig"]) != 1 {
		return local.Ticket{}, false
	}
	expires, err := strconv.ParseInt(params.Get("expires"), 10, 64)
	sig, sigErr := hex.DecodeString(params.Get("sig"))
	return local.Ticket{Key: key, Expires: expires, Signature: sig}, err == nil && sigErr == nil
}

func (g Gateway) DownloadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		ticket, ok := signedRequest(r, "/download/")
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		data, err := g.Local.Download(r.Context(), ticket)
		if errors.Is(err, local.ErrForbidden) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if errors.Is(err, contract.ErrObjectMissing) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	})
}

func (g Gateway) UploadHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		ticket, ok := signedRequest(r, "/upload/")
		if !ok || len(r.Header.Values("Content-Type")) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		err := g.Local.Upload(r.Context(), ticket, r.Header.Get("Content-Type"), r.ContentLength, r.Body)
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, local.ErrForbidden):
			w.WriteHeader(http.StatusForbidden)
		case errors.Is(err, local.ErrBody):
			w.WriteHeader(http.StatusBadRequest)
		case errors.Is(err, local.ErrBusy):
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
}
