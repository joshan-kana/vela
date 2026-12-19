package ytcli

import (
	"strings"
	"sync"
	"testing"
)

func TestLocalAccountStateCannotCrossCredentialsOnSameServer(t *testing.T) {
	a, b := NewClient(), NewClient()
	a.SetCredentials("https://example.youtrack.cloud/", "account-a")
	b.SetCredentials("https://example.youtrack.cloud", "account-b")
	first, second := a.AccountStorageKey(), b.AccountStorageKey()
	if first == second || first == "" || second == "" {
		t.Fatal("credentials from different users share local storage")
	}
	if strings.Contains(first, "account-a") || strings.Contains(second, "account-b") {
		t.Fatal("private storage path includes credentials")
	}
}

func TestAccountCredentialsRemainRaceFreeWhenSnapshotting(t *testing.T) {
	client := NewClient()
	client.SetCredentials("https://example.test", "a")
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		for i := 0; i < 1000; i++ {
			client.SetCredentials("https://example.test", "alternate")
		}
	}()
	go func() {
		defer group.Done()
		for i := 0; i < 1000; i++ {
			_ = client.Snapshot()
			_ = client.GetConfiguredBaseURL()
			_ = client.AccountStorageKey()
		}
	}()
	group.Wait()
}
