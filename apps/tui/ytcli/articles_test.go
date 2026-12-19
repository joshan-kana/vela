package ytcli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestArticlesPaginationAndFieldProjection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/articles" {
			t.Errorf("unexpected resource %s", r.URL.Path)
		}
		if r.URL.Query().Get("$top") != "100" {
			t.Error("article list did not request explicit page size")
		}
		skip, err := strconv.Atoi(r.URL.Query().Get("$skip"))
		if err != nil {
			t.Fatal(err)
		}
		var page []Article
		for i := skip; i < min(skip+100, 103); i++ {
			page = append(page, Article{ID: fmt.Sprint(i), IDReadable: fmt.Sprintf("EX-A-%d", i), Summary: "Example"})
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(page); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	client := NewClient()
	client.SetCredentials(server.URL, "fixture")
	articles, err := client.ListArticles()
	if err != nil {
		t.Fatal(err)
	}
	if len(articles) != 103 || calls != 2 {
		t.Fatalf("pagination returned %d in %d calls", len(articles), calls)
	}
}
func TestArticleEditsAreNarrowAndRevisionChecked(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			_, _ = w.Write([]byte(`{"id":"226-10","idReadable":"EX-A-1","updated":4000,"summary":"Existing","content":"Original"}`))
			return
		}
		posts++
		var input map[string]any
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Fatal(err)
		}
		if len(input) != 2 || input["summary"] != "New title" || input["content"] != "New content" {
			t.Fatalf("article edit wrote extra fields: %+v", input)
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer server.Close()
	client := NewClient()
	client.SetCredentials(server.URL, "fixture")
	if err := client.UpdateArticle("EX-A-1", 4000, "New title", "New content"); err != nil {
		t.Fatal(err)
	}
	if err := client.UpdateArticle("EX-A-1", 3999, "Old", "Old"); err == nil {
		t.Fatal("stale edit succeeded")
	}
	if posts != 1 {
		t.Fatalf("expected one write, got %d", posts)
	}
}
