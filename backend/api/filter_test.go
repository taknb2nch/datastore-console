package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/datastore"
	store "datastore-console/backend/datastore"
)

const matchingURL = "http://127.0.0.1:8080/api/entities/delete-matching"
const matchBody = `{"namespace":"%s","kind":"Item","sort":"%s","direction":"asc","filters":%s}`
const condition = `{"name":"score","type":"Integer","operator":"%s","value":"%s"}`

func TestRejectMatching(t *testing.T) {
	handler := NewHandler("127.0.0.1:8080", deletionStore{})
	valid := fmt.Sprintf(condition, "=", "1")

	invalid := []string{
		"null", "[]", "[{}]",
		`[{"name":"x","type":"String","operator":"="}]`,
		`[{"name":"x","type":"String","operator":"=","value":null}]`,
		`[{"name":"x","type":"Boolean","operator":"=","value":"yes"}]`,
		"[" + valid + "," + fmt.Sprintf(condition, "=", "9223372036854775808") + "]",
		"[" + fmt.Sprintf(condition, "IN", "1") + "]",
		"[" + strings.Replace(valid, "score", "a.b", 1) + "]",
	}

	for _, bad := range invalid {
		response := entityRequest(handler, "POST", matchingURL, "application/json", fmt.Sprintf(matchBody, "", "__key__", bad))

		if response.Code != 400 {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestEmulatorFilters(t *testing.T) {
	host := os.Getenv("TEST_DATASTORE_EMULATOR_HOST")

	if host == "" {
		t.Skip("requires test emulator")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	client, err := store.NewClient(ctx, host, "datastore-console-test")

	if err != nil {
		t.Fatal(err)
	}

	defer client.Close()
	ns := fmt.Sprintf("phase19-%d", time.Now().UnixNano())
	keys := make([]*datastore.Key, 506)
	defer func() {
		if err := client.DeleteEntities(ctx, keys); err != nil {
			t.Error(err)
		}
	}()

	rows := make([]datastore.PropertyList, len(keys))

	for i := range keys {
		keys[i] = datastore.IDKey("Item", int64(i+1), nil)
		keys[i].Namespace = ns
		rows[i] = datastore.PropertyList{{Name: "score", Value: int64(i)}, {Name: "active", Value: i != 0}}
	}

	keys[504].Namespace += "-other"
	keys[505].Kind = "Other"

	for i := 0; i < len(keys); i += 500 {
		end := min(i+500, len(keys))

		if _, err := client.PutMulti(ctx, keys[i:end], rows[i:end]); err != nil {
			t.Fatal(err)
		}
	}

	handler := NewHandler("127.0.0.1:8080", client)
	list := func(filters, cursor string) EntityPage {
		t.Helper()
		target := "http://127.0.0.1:8080/api/entities?namespace=" + ns + "&kind=Item&limit=25&filters=" + url.QueryEscape(filters) + cursor
		res := entityRequest(handler, "GET", target, "", "")
		var page EntityPage

		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &page) != nil {
			t.Fatalf("%s: %d %s", filters, res.Code, res.Body)
		}

		return page
	}

	for op, count := range map[string]int{"=": 1, "<": 2, "<=": 3, ">": 25, ">=": 25, "!=": 25} {
		page := list("["+fmt.Sprintf(condition, op, "2")+"]", "")

		if len(page.Entities) != count {
			t.Errorf("%s: %d", op, len(page.Entities))
		}
	}

	filters := "[" + fmt.Sprintf(condition, "<", "503") + `,{"name":"active","type":"Boolean","operator":"=","value":"true"}]`
	first := list(filters, "")

	if first.NextCursor == nil || list(filters, "&cursor="+url.QueryEscape(*first.NextCursor)).Entities[0].Key == first.Entities[0].Key {
		t.Fatal("pagination")
	}

	res := entityRequest(handler, "POST", matchingURL, "application/json", fmt.Sprintf(matchBody, ns, "__key__", filters))

	if res.Code != 204 || len(list(filters, "").Entities) != 0 {
		t.Fatalf("matching deletion: %d %s", res.Code, res.Body)
	}

	for _, i := range []int{0, 503, 504, 505} {
		if err := client.Get(ctx, keys[i], new(datastore.PropertyList)); err != nil {
			t.Fatal(i, err)
		}
	}
}

func TestFilterCursorScope(t *testing.T) {
	raw := "kind=Item&filters=" + url.QueryEscape("["+fmt.Sprintf(condition, "=", "1")+"]")
	opts, err := entityListOptions(raw)

	if err != nil {
		t.Fatal(err)
	}

	cursor := filterPrefix(opts) + datastore.IDKey("Item", 1, nil).Encode()

	for _, changed := range []string{raw + "&direction=desc", raw + "&namespace=other", strings.Replace(raw, "Integer", "Double", 1)} {
		if _, err := entityListOptions(changed + "&cursor=" + url.QueryEscape(cursor)); err == nil {
			t.Error("accepted cursor for another query")
		}
	}
}
