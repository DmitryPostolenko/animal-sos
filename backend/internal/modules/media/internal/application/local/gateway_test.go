package local

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestGateway(t *testing.T) {
	ctx := t.Context()
	now := time.Unix(100, 0)
	writes, reads := 0, 0
	g := Gateway{
		Now:      func() time.Time { return now },
		ReadMAC:  func(string, int64) []byte { return []byte{1} },
		WriteMAC: func(string, string, int64, int64) []byte { return []byte{2} },
		Read:     func(context.Context, string, int64) ([]byte, error) { reads++; return []byte{1}, nil },
		Write:    func(context.Context, string, []byte, int64) error { writes++; return nil },
		Slots:    make(chan struct{}, 1),
	}
	put := Ticket{Key: "quarantine/demo", Expires: 110, Signature: []byte{2}}
	upload := func(body string) error { return g.Upload(ctx, put, "image/png", 1, strings.NewReader(body)) }
	if err := upload("ab"); !errors.Is(err, ErrBody) || writes != 0 {
		t.Fatal("unexpected size accepted")
	}
	g.Slots <- struct{}{}
	if err := upload("a"); !errors.Is(err, ErrBusy) || writes != 0 {
		t.Fatal("buffer bound bypassed")
	}
	<-g.Slots
	if err := upload("a"); err != nil || writes != 1 {
		t.Fatal("signed upload denied")
	}
	if _, err := g.Download(ctx, put); !errors.Is(err, ErrForbidden) || reads != 0 {
		t.Fatal("quarantine disclosed")
	}
	get := Ticket{Key: "preview/demo", Expires: 160, Signature: []byte{1}}
	if b, err := g.Download(ctx, get); err != nil || len(b) != 1 || reads != 1 {
		t.Fatal("verified variant unavailable")
	}
	get.Expires++
	if _, err := g.Download(ctx, get); !errors.Is(err, ErrForbidden) || reads != 1 {
		t.Fatal("overlong read authorized")
	}
	now = now.Add(10 * time.Second)
	if err := upload("a"); !errors.Is(err, ErrForbidden) || writes != 1 {
		t.Fatal("expired upload replaced content")
	}
}
