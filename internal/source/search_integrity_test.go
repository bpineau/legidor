package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bpineau/legidor/internal/cache"
	"github.com/bpineau/legidor/internal/model"
	"github.com/bpineau/legidor/internal/reference"
)

func writeFixture(t *testing.T, w http.ResponseWriter, response string) {
	t.Helper()
	if _, err := fmt.Fprint(w, response); err != nil {
		t.Errorf("write fixture: %v", err)
	}
}

func TestUnreadableResultsDoNotEstablishAbsence(t *testing.T) {
	for _, tc := range []struct{ corpus, response string }{
		{"bofip", `{"total_count":1,"results":[]}`},
		{"bofip", `{"total_count":1,"results":[{}]}`},
		{"cetat", `{"totalResultNumber":1,"results":[{}]}`},
		{"judilibre", `{"total":1,"results":[{}]}`},
	} {
		t.Run(tc.corpus, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/token" {
					writeFixture(t, w, `{"access_token":"fake","expires_in":3600}`)
					return
				}
				writeFixture(t, w, tc.response)
			}))
			defer s.Close()
			c := NewClient(Config{ClientID: "example", ClientSecret: "example"}, cache.New(t.TempDir()))
			c.TokenURL = s.URL + "/token"
			c.BOFIURL, c.LFURL, c.JudiURL = s.URL, s.URL, s.URL
			_, e := c.Search(context.Background(), "example", tc.corpus, "", "", 10)
			if problem, ok := e.(*model.Error); !ok || problem.Exit != 3 {
				t.Errorf("search accepted unreadable result: %v", e)
			}
			if tc.corpus == "bofip" {
				_, e = c.Get(context.Background(), reference.Reference{Kind: "bofip", Number: "BOI-EXAMPLE"})
				if problem, ok := e.(*model.Error); !ok || problem.Exit != 3 {
					t.Errorf("get treated unreadable results as legal evidence: %v", e)
				}
			}
		})
	}
}

func TestDoctrineSearchFiltersNoticesBeforePagination(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.Contains(r.URL.Query().Get("where"), `startswith(identifiant_juridique, "BOI-")`) {
			writeFixture(t, w, `{"total_count":2,"results":[{"identifiant_juridique":"ACTU-2030-00001"}]}`)
			return
		}
		writeFixture(t, w, `{"total_count":1,"results":[{"identifiant_juridique":"BOI-EXAMPLE"}]}`)
	}))
	defer s.Close()
	c := NewClient(Config{}, cache.New(t.TempDir()))
	c.BOFIURL = s.URL
	page, err := c.Search(context.Background(), "example", "bofip", "", "", 1)
	if err != nil || page.Total != 1 || page.Cursor != "" || len(page.Hits) != 1 || page.Hits[0].ID != "BOI-EXAMPLE" {
		t.Fatalf("unreadable doctrine result: %+v %v", page, err)
	}
}
