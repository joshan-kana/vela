package ytcli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestConcurrentAccountChangesKeepRequestsOnTheirAuthenticatedServer(t *testing.T) {
	server := func(account string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/users/me" || r.Header.Get("Authorization") != "Bearer "+account {
				t.Errorf("sent a request for %s with another account's credentials", account)
				http.Error(w, "incorrect account", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"login":%q}`, account)
		}))
	}
	a, b := server("a"), server("b")
	defer a.Close()
	defer b.Close()

	client := NewClient()
	client.SetCredentials(a.URL, "a")
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 200 {
			client.SetCredentials(a.URL, "a")
			client.SetCredentials(b.URL, "b")
		}
	}()
	go func() {
		defer wg.Done()
		for range 200 {
			authenticated, err := client.CheckAuth()
			if err != nil || !authenticated {
				t.Errorf("account snapshot was not a valid authenticated request: authenticated=%v, err=%v", authenticated, err)
			}
		}
	}()
	wg.Wait()
}
