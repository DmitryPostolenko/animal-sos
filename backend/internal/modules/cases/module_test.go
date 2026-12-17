package cases_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/model"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/application/query"
	"github.com/DmitryPostolenko/animal-sos/backend/internal/value"
	"github.com/gin-gonic/gin"
)

type memorySearch struct {
	query.SearchReader
	first, second query.Match
	cursor        query.SearchPosition
}

func (s *memorySearch) Recent(_ context.Context, f query.Filter, position query.SearchPosition, limit int) ([]query.Match, error) {
	s.cursor = position
	if f.AnimalType != "dog" || limit != 2 {
		return nil, nil
	}
	if position.ID.Valid {
		return []query.Match{s.second}, nil
	}
	return []query.Match{s.first, s.second}, nil
}

func TestCasesWithoutDatabase(t *testing.T) {
	first := value.ParseID("11111111-1111-4111-8111-111111111111")
	second := value.ParseID("22222222-2222-4222-8222-222222222222")
	updated := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	store := &memorySearch{
		first:  query.Match{PublicCase: model.PublicCase{ID: first, AnimalType: "dog", UpdatedAt: updated}},
		second: query.Match{PublicCase: model.PublicCase{ID: second, AnimalType: "dog", UpdatedAt: updated.Add(-time.Minute)}},
	}
	module, err := cases.New(cases.Work{Search: store}, cases.Config{CreateKey: [32]byte{1}})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	module.Register(router.Group("/api/v1"))
	const path = "/api/v1/cases?limit=1&animal_type=dog"
	list := func(path string) (string, *string) {
		t.Helper()
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
		var page struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
			Next *string `json:"next_cursor"`
		}
		if resp.Code != 200 || resp.Header().Get("Cache-Control") != "no-store" ||
			json.Unmarshal(resp.Body.Bytes(), &page) != nil || len(page.Items) != 1 {
			t.Fatalf("portable search did not return one public case: status=%d", resp.Code)
		}
		return page.Items[0].ID, page.Next
	}
	got, token := list(path)
	if got != first.String() || token == nil || store.cursor.ID.Valid {
		t.Fatal("first public page changed")
	}
	got, next := list(path + "&cursor=" + url.QueryEscape(*token))
	if got != second.String() || next != nil || store.cursor.ID != first || !store.cursor.UpdatedAt.Equal(updated) {
		t.Fatal("portable route did not decode and pass the original public cursor to its read port")
	}
}
