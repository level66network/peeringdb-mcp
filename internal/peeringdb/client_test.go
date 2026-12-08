package peeringdb_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// recorder is a fake PeeringDB that keeps the requests it received.
type recorder struct {
	mu       sync.Mutex
	requests []*http.Request
	status   int
	body     string
}

func (r *recorder) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requests = append(r.requests, request.Clone(context.Background()))
	if r.status != 0 {
		w.WriteHeader(r.status)
	}
	_, _ = w.Write([]byte(r.body))
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.requests)
}

func (r *recorder) answer(status int, body string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status, r.body = status, body
}

const oneNetwork = `{"data":[{"id":7,"asn":64500,"name":"Example","info_types":["NSP"],"info_prefixes4":10}],"meta":{}}`

func setup(t *testing.T, body string) (*peeringdb.Client, *recorder, *clock) {
	t.Helper()
	fake := &recorder{body: body}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	timer := &clock{now: time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)}
	client, err := peeringdb.New(peeringdb.Options{BaseURL: server.URL, UserAgent: "peeringdb-mcp/test", Now: timer.Now})
	if err != nil {
		t.Fatal(err)
	}
	return client, fake, timer
}

func keyed(key string) context.Context {
	return peeringdb.WithKey(context.Background(), key)
}

func TestSendsAPIKeyAndUserAgent(t *testing.T) {
	client, fake, _ := setup(t, oneNetwork)
	network, err := client.Network(keyed("k"), 64500)
	if err != nil {
		t.Fatal(err)
	}
	if network.ID != 7 || network.Name != "Example" || network.Prefixes4 != 10 || len(network.Types) != 1 {
		t.Errorf("network = %+v", network)
	}
	request := fake.requests[0]
	if request.Method != http.MethodGet || request.URL.Path != "/api/net" || request.URL.Query().Get("asn") != "64500" {
		t.Errorf("request = %s %s", request.Method, request.URL)
	}
	if got := request.Header.Get("Authorization"); got != "Api-Key k" {
		t.Errorf("Authorization = %q", got)
	}
	if got := request.Header.Get("User-Agent"); got != "peeringdb-mcp/test" {
		t.Errorf("User-Agent = %q", got)
	}
}

func TestNoKeyNoRequest(t *testing.T) {
	client, fake, _ := setup(t, oneNetwork)
	for _, ctx := range []context.Context{
		context.Background(), keyed(""), keyed("  "), keyed("{{PEERINGDB_API_KEY}}"), keyed("${PEERINGDB_API_KEY}"),
	} {
		if _, err := client.Network(ctx, 64500); !errors.Is(err, peeringdb.ErrNoKey) {
			t.Errorf("err = %v", err)
		}
	}
	if fake.count() != 0 {
		t.Errorf("requests = %d", fake.count())
	}
}

func TestMalformedKeyIsRejectedUnsent(t *testing.T) {
	client, fake, _ := setup(t, oneNetwork)
	for _, key := range []string{"se cret", "se\ncret", strings.Repeat("s", 300)} {
		_, err := client.Network(keyed(key), 64500)
		if !errors.Is(err, peeringdb.ErrKeyRejected) || strings.Contains(err.Error(), key) {
			t.Errorf("err = %v", err)
		}
	}
	if fake.count() != 0 {
		t.Errorf("requests = %d", fake.count())
	}
}

func TestKeysDoNotShareCacheOrBudget(t *testing.T) {
	client, fake, _ := setup(t, oneNetwork)
	for asn := range uint32(38) {
		if _, err := client.Network(keyed("first"), asn+1); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(keyed("second"), 5*time.Second)
	defer cancel()
	if _, err := client.Network(ctx, 1); err != nil {
		t.Fatalf("second key: %v", err)
	}
	if fake.count() != 39 {
		t.Errorf("requests = %d, the second key was served from the cache of the first", fake.count())
	}
	if got := fake.requests[38].Header.Get("Authorization"); got != "Api-Key second" {
		t.Errorf("Authorization = %q", got)
	}
}

func TestMapsStatusToErrors(t *testing.T) {
	for status, want := range map[int]error{
		http.StatusNotFound:        peeringdb.ErrNotFound,
		http.StatusTooManyRequests: peeringdb.ErrRateLimited,
		http.StatusUnauthorized:    peeringdb.ErrKeyRejected,
		http.StatusForbidden:       peeringdb.ErrKeyRejected,
	} {
		client, fake, _ := setup(t, "")
		fake.answer(status, `{"meta":{"error":"bad key s3cret"},"data":[]}`)
		_, err := client.Network(keyed("s3cret"), 64500)
		if !errors.Is(err, want) || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("status %d: err = %v", status, err)
		}
		if fake.count() != 1 {
			t.Errorf("status %d: requests = %d", status, fake.count())
		}
	}
}

func TestRejectedKeyIsNotSentAgain(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		client, fake, timer := setup(t, "")
		fake.answer(status, "")
		for asn := range uint32(3) {
			if _, err := client.Network(keyed("bad"), asn+1); !errors.Is(err, peeringdb.ErrKeyRejected) {
				t.Errorf("status %d: err = %v", status, err)
			}
		}
		fake.answer(http.StatusOK, oneNetwork)
		if _, err := client.Network(keyed("good"), 1); err != nil || fake.count() != 2 {
			t.Errorf("status %d: another key: %v, requests = %d", status, err, fake.count())
		}
		timer.Advance(5 * time.Minute)
		if _, err := client.Network(keyed("bad"), 1); err != nil || fake.count() != 3 {
			t.Errorf("status %d: after a while: %v, requests = %d", status, err, fake.count())
		}
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	log := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return log
}

func TestRefusalsAreNotLoggedWithTheirBody(t *testing.T) {
	log := captureLog(t)
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		client, fake, _ := setup(t, "")
		fake.answer(status, "backend detail")
		if _, err := client.Network(keyed("k"), 64500); err == nil {
			t.Fatal("no error")
		}
	}
	if strings.Contains(log.String(), "backend detail") {
		t.Errorf("log = %s", log.String())
	}
}

func TestOtherFailures(t *testing.T) {
	for name, answer := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"server error": {http.StatusBadGateway, "s3cret", "HTTP 502"},
		"not JSON":     {http.StatusOK, "<html>", "invalid JSON"},
		"too large":    {http.StatusOK, strings.Repeat(" ", 16<<20+1), "too large"},
	} {
		client, fake, _ := setup(t, "")
		fake.answer(answer.status, answer.body)
		_, err := client.Network(keyed("s3cret"), 64500)
		if err == nil || !strings.Contains(err.Error(), answer.want) || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestFailureDetailsGoToTheLogOnly(t *testing.T) {
	log := captureLog(t)
	client, fake, _ := setup(t, "")
	fake.answer(http.StatusInternalServerError, "backend detail for s3cret-key"+strings.Repeat("x", 5000)+"END")
	_, err := client.Network(keyed("s3cret-key"), 64500)
	if err == nil || strings.Contains(err.Error(), "backend detail") {
		t.Errorf("err = %v", err)
	}
	text := log.String()
	if !strings.Contains(text, "backend detail") || len(text) > 1000 {
		t.Errorf("log of %d bytes: %.200s", len(text), text)
	}
	if strings.Contains(text, "s3cret") || strings.Contains(text, "END") {
		t.Errorf("log holds the key or the whole body: %s", text)
	}
}

// The key must not survive in part where the log is cut off.
func TestKeyAtTheCutIsNotLogged(t *testing.T) {
	log := captureLog(t)
	client, fake, _ := setup(t, "")
	fake.answer(http.StatusBadGateway, strings.Repeat("x", 495)+"s3cret-key")
	if _, err := client.Network(keyed("s3cret-key"), 64500); err == nil {
		t.Fatal("no error")
	}
	if strings.Contains(log.String(), "s3cr") {
		t.Errorf("log = %s", log.String())
	}
}

func TestUnreachableDoesNotNameTheAddress(t *testing.T) {
	client, err := peeringdb.New(peeringdb.Options{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Network(keyed("k"), 64500)
	if err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("err = %v", err)
	}
}

func TestEmptyAnswerIsNotFound(t *testing.T) {
	client, _, _ := setup(t, `{"data":[]}`)
	if _, err := client.Network(keyed("k"), 64500); !errors.Is(err, peeringdb.ErrNotFound) {
		t.Errorf("network: %v", err)
	}
	if _, err := client.Exchange(keyed("k"), 31); !errors.Is(err, peeringdb.ErrNotFound) {
		t.Errorf("exchange: %v", err)
	}
}

func TestDoesNotCacheErrors(t *testing.T) {
	client, fake, _ := setup(t, "")
	for _, status := range []int{http.StatusTooManyRequests, http.StatusOK} {
		fake.answer(status, "<html>")
		if _, err := client.Network(keyed("k"), 64500); err == nil {
			t.Fatal("no error")
		}
	}
	fake.answer(http.StatusOK, oneNetwork)
	if _, err := client.Network(keyed("k"), 64500); err != nil {
		t.Fatal(err)
	}
	if fake.count() != 3 {
		t.Errorf("requests = %d", fake.count())
	}
}

func TestCachesUntilExpiry(t *testing.T) {
	client, fake, timer := setup(t, oneNetwork)
	for _, step := range []struct {
		wait     time.Duration
		requests int
	}{{0, 1}, {14 * time.Minute, 1}, {time.Minute, 2}} {
		timer.Advance(step.wait)
		if _, err := client.Network(keyed("k"), 64500); err != nil {
			t.Fatal(err)
		}
		if fake.count() != step.requests {
			t.Errorf("after %s: requests = %d, want %d", step.wait, fake.count(), step.requests)
		}
	}
}

func TestBatchesASNLookups(t *testing.T) {
	client, fake, _ := setup(t, oneNetwork)
	asns := make([]uint32, 151)
	for i := range asns {
		asns[i] = uint32(i + 1)
	}
	networks, err := client.Networks(keyed("k"), asns)
	if err != nil {
		t.Fatal(err)
	}
	if fake.count() != 2 || len(networks) != 2 {
		t.Fatalf("requests = %d, networks = %d", fake.count(), len(networks))
	}
	query := fake.requests[1].URL.Query()
	if query.Get("asn__in") != "151" || query.Get("fields") != "asn,name" {
		t.Errorf("query = %v", query)
	}
	if got := len(strings.Split(fake.requests[0].URL.Query().Get("asn__in"), ",")); got != 150 {
		t.Errorf("first batch = %d", got)
	}
}

func TestQueries(t *testing.T) {
	client, fake, _ := setup(t, `{"data":[{"id":31,"ix_id":31,"name":"Example IX","speed":10000,"is_rs_peer":true,"role":"NOC"}]}`)
	ctx := keyed("k")
	calls := []struct {
		want string
		call func() (int, error)
	}{
		{"/api/netixlan?asn=64500", func() (int, error) { v, err := client.PortsByASN(ctx, 64500); return len(v), err }},
		{"/api/netixlan?ix_id=31", func() (int, error) { v, err := client.PortsByIX(ctx, 31); return len(v), err }},
		{"/api/ix?id=31", func() (int, error) { v, err := client.Exchange(ctx, 31); return v.ID / 31, err }},
		{"/api/net?fields=asn%2Cname&name_search=a+%26+b", func() (int, error) { v, err := client.SearchNetworks(ctx, "a & b"); return len(v), err }},
		{"/api/ix?name_search=example", func() (int, error) { v, err := client.SearchExchanges(ctx, "example"); return len(v), err }},
		{"/api/poc?net_id=7", func() (int, error) { v, err := client.Contacts(ctx, 7); return len(v), err }},
	}
	for i, c := range calls {
		n, err := c.call()
		if err != nil || n != 1 {
			t.Errorf("%s: %d, %v", c.want, n, err)
		}
		if got := fake.requests[i].URL.String(); got != c.want {
			t.Errorf("url = %s, want %s", got, c.want)
		}
	}
}

func TestKeepsPathPrefix(t *testing.T) {
	fake := &recorder{body: oneNetwork}
	server := httptest.NewServer(fake)
	defer server.Close()
	client, err := peeringdb.New(peeringdb.Options{BaseURL: server.URL + "/mirror/"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Network(keyed("k"), 1); err != nil {
		t.Fatal(err)
	}
	if got := fake.requests[0].URL.Path; got != "/mirror/api/net" {
		t.Errorf("path = %s", got)
	}
}

func TestRefusesRedirect(t *testing.T) {
	target := &recorder{body: oneNetwork}
	other := httptest.NewServer(target)
	defer other.Close()
	redirect := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer redirect.Close()
	client, err := peeringdb.New(peeringdb.Options{BaseURL: redirect.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Network(keyed("k"), 64500)
	if err == nil || !strings.Contains(err.Error(), "redirect") || target.count() != 0 {
		t.Errorf("err = %v, followed = %d", err, target.count())
	}
}

func TestRejectsBadURL(t *testing.T) {
	for _, url := range []string{"", "www.peeringdb.com", "ftp://x", "https://user:pass@x", "https://x?a=b", "https://x#a", "://"} {
		_, err := peeringdb.New(peeringdb.Options{BaseURL: url})
		if err == nil {
			t.Errorf("%q accepted", url)
		} else if strings.Contains(fmt.Sprint(err), "pass") {
			t.Errorf("%q: error quotes the credentials: %v", url, err)
		}
	}
}

func TestPortsOfPairAsksOnceForBothNetworks(t *testing.T) {
	client, fake, _ := setup(t, `{"data":[{"ix_id":1,"asn":64500},{"ix_id":1,"asn":64501}]}`)
	for _, pair := range [][2]uint32{{64501, 64500}, {64500, 64501}} {
		ports, err := client.PortsOfPair(keyed("k"), pair[0], pair[1])
		if err != nil || len(ports) != 2 {
			t.Fatalf("%v: %d ports, %v", pair, len(ports), err)
		}
	}
	if fake.count() != 1 {
		t.Fatalf("requests = %d", fake.count())
	}
	request := fake.requests[0]
	if request.URL.Path != "/api/netixlan" || request.URL.RawQuery != "asn__in=64500%2C64501" {
		t.Errorf("request = %s", request.URL)
	}
}

func TestFacilitiesOfPairAsksOnceForBothNetworks(t *testing.T) {
	client, fake, _ := setup(t, `{"data":[{"fac_id":3,"local_asn":64500,"name":"Example DC","city":"Berlin","country":"DE"}]}`)
	for _, pair := range [][2]uint32{{64501, 64500}, {64500, 64501}} {
		found, err := client.FacilitiesOfPair(keyed("k"), pair[0], pair[1])
		want := peeringdb.Presence{FacilityID: 3, ASN: 64500, Name: "Example DC", City: "Berlin", Country: "DE"}
		if err != nil || len(found) != 1 || found[0] != want {
			t.Fatalf("%v: %+v, %v", pair, found, err)
		}
	}
	if fake.count() != 1 {
		t.Fatalf("requests = %d", fake.count())
	}
	request := fake.requests[0]
	// PeeringDB ignores local_asn__in here and answers with every presence.
	want := "fields=fac_id%2Clocal_asn%2Cname%2Ccity%2Ccountry&net__asn__in=64500%2C64501"
	if request.URL.Path != "/api/netfac" || request.URL.RawQuery != want {
		t.Errorf("request = %s", request.URL)
	}
}

func TestFacilityQueries(t *testing.T) {
	client, fake, _ := setup(t, `{"data":[{"id":1,"carrier_id":3,"ix_id":3,"local_asn":64500,"name":"x"}]}`)
	ctx := keyed("k")
	_, err1 := client.Facilities(ctx, peeringdb.FacilityQuery{Name: "ex", City: "Berlin", Country: "DE"})
	_, err2 := client.NetworksAt(ctx, 4)
	_, err3 := client.CarriersAt(ctx, 4)
	_, err4 := client.FacilitiesOfNetwork(ctx, 64500)
	_, err5 := client.FacilitiesOfExchange(ctx, 31)
	_, err6 := client.ExchangesAt(ctx, 60)
	if err := errors.Join(err1, err2, err3, err4, err5, err6); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, request := range fake.requests {
		query := request.URL.Query()
		query.Del("fields")
		got = append(got, request.URL.Path+"?"+query.Encode())
	}
	want := []string{
		"/api/fac?city__contains=Berlin&country=DE&name_search=ex",
		"/api/netfac?fac_id=4",
		"/api/carrierfac?fac_id=4",
		"/api/carrier?id__in=3",
		"/api/netfac?net__asn=64500",
		"/api/ixfac?ix_id=31",
		"/api/ixfac?fac_id=60",
		"/api/ix?id__in=3",
	}
	if !slices.Equal(got, want) {
		t.Errorf("requests = %q", got)
	}
}
