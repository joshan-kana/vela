package ytcli

import "testing"

func TestRequestSnapshotRetainsOriginalAccount(t *testing.T) {
	client := &Client{baseURL: "https://old.example", token: "first-token"}
	client.choiceCache = &schemaCache{fields: map[string][]ChoiceField{"OLD": {{Name: "Workflow"}}}}
	snapshot := client.Snapshot()
	client.SetCredentials("https://new.example", "second-token")
	if snapshot.baseURL != "https://old.example" || snapshot.token != "first-token" {
		t.Fatal("request snapshot switched accounts after dispatch")
	}
	if len(snapshot.choiceCache.fields["OLD"]) != 1 || snapshot.choiceCache.fields["OLD"][0].Name != "Workflow" {
		t.Fatal("snapshot lost cached schema")
	}
	client.choiceCache = &schemaCache{fields: map[string][]ChoiceField{"NEW": {{Name: "Kind"}}}}
	if len(snapshot.choiceCache.fields["NEW"]) != 0 {
		t.Fatal("request and mutable clients share cache ownership")
	}
}
