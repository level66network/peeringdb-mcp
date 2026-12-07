// Package peeringdb is a read-only client for the PeeringDB API. Every request
// carries the API key of its context, and answers are cached and requests
// limited separately for each key.
package peeringdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxResponseBytes = 16 << 20
	requestTimeout   = time.Minute
	// maxLoggedBytes is how much of the answer to a failed request is logged.
	maxLoggedBytes = 500
	asnBatch       = 150
)

var (
	ErrNoKey       = errors.New("no PeeringDB API key")
	ErrNotFound    = errors.New("not found in PeeringDB")
	ErrRateLimited = errors.New("PeeringDB rate limit reached")
	ErrKeyRejected = errors.New("PeeringDB rejected the API key")
)

type Options struct {
	// BaseURL is the address of PeeringDB, without the /api path.
	BaseURL   string
	UserAgent string
	// Now is the clock of the cache and the rate limit. Nil selects time.Now.
	Now func() time.Time
}

type Client struct {
	base      *url.URL
	userAgent string
	now       func() time.Time
	http      *http.Client
	cache     *cache
	limiter   *limiter
	rejected  *rejected
}

func New(options Options) (*Client, error) {
	base, err := url.Parse(options.BaseURL)
	// The URL is not quoted in errors: it may hold a credential.
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, errors.New("invalid PeeringDB URL: want http(s)://host[:port][/prefix]")
	}
	if base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("invalid PeeringDB URL: credentials, query and fragment are not allowed")
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return &Client{
		base:      base.JoinPath("api"),
		userAgent: options.UserAgent,
		now:       now,
		cache:     newCache(),
		limiter:   newLimiter(now),
		rejected:  newRejected(),
		http: &http.Client{
			Timeout: requestTimeout,
			// Following a redirect could carry the API key somewhere else.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *Client) Network(ctx context.Context, asn uint32) (Network, error) {
	return one[Network](ctx, c, "net", url.Values{"asn": {strconv.FormatUint(uint64(asn), 10)}})
}

// Networks fills in only AS number and name.
func (c *Client) Networks(ctx context.Context, asns []uint32) ([]Network, error) {
	var networks []Network
	for batch := range slices.Chunk(asns, asnBatch) {
		numbers := make([]string, len(batch))
		for i, asn := range batch {
			numbers[i] = strconv.FormatUint(uint64(asn), 10)
		}
		query := url.Values{"asn__in": {strings.Join(numbers, ",")}, "fields": {"asn,name"}}
		found, err := list[Network](ctx, c, "net", query)
		if err != nil {
			return nil, err
		}
		networks = append(networks, found...)
	}
	return networks, nil
}

func (c *Client) PortsByASN(ctx context.Context, asn uint32) ([]Port, error) {
	return list[Port](ctx, c, "netixlan", url.Values{"asn": {strconv.FormatUint(uint64(asn), 10)}})
}

// PortsOfPair lists the ports of two networks with one request.
func (c *Client) PortsOfPair(ctx context.Context, asn, other uint32) ([]Port, error) {
	return list[Port](ctx, c, "netixlan", url.Values{"asn__in": {pair(asn, other)}})
}

// FacilitiesOfPair lists the facilities of two networks with one request.
func (c *Client) FacilitiesOfPair(ctx context.Context, asn, other uint32) ([]Presence, error) {
	// netfac ignores a filter on local_asn and answers with every presence.
	query := url.Values{"net__asn__in": {pair(asn, other)}, "fields": {"fac_id,local_asn,name,city,country"}}
	return list[Presence](ctx, c, "netfac", query)
}

// pair is the value of a filter on two AS numbers. A fixed order lets the cache
// answer both ways of asking.
func pair(asn, other uint32) string {
	return fmt.Sprintf("%d,%d", min(asn, other), max(asn, other))
}

func (c *Client) PortsByIX(ctx context.Context, ixID int) ([]Port, error) {
	return list[Port](ctx, c, "netixlan", url.Values{"ix_id": {strconv.Itoa(ixID)}})
}

func (c *Client) Exchange(ctx context.Context, id int) (Exchange, error) {
	return one[Exchange](ctx, c, "ix", url.Values{"id": {strconv.Itoa(id)}})
}

// SearchNetworks fills in only AS number and name.
func (c *Client) SearchNetworks(ctx context.Context, text string) ([]Network, error) {
	return list[Network](ctx, c, "net", url.Values{"name_search": {text}, "fields": {"asn,name"}})
}

func (c *Client) SearchExchanges(ctx context.Context, text string) ([]Exchange, error) {
	return list[Exchange](ctx, c, "ix", url.Values{"name_search": {text}})
}

func (c *Client) Contacts(ctx context.Context, netID int) ([]Contact, error) {
	return list[Contact](ctx, c, "poc", url.Values{"net_id": {strconv.Itoa(netID)}})
}

func one[T any](ctx context.Context, c *Client, resource string, query url.Values) (T, error) {
	var none T
	found, err := fetch[T](ctx, c, resource, query)
	if err != nil {
		return none, err
	}
	if len(found) == 0 {
		return none, fmt.Errorf("peeringdb %s: %w", resource, ErrNotFound)
	}
	return found[0], nil
}

// list is fetch for queries where finding nothing is an answer.
func list[T any](ctx context.Context, c *Client, resource string, query url.Values) ([]T, error) {
	found, err := fetch[T](ctx, c, resource, query)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return found, err
}

func fetch[T any](ctx context.Context, c *Client, resource string, query url.Values) ([]T, error) {
	key, err := keyFrom(ctx)
	if err != nil {
		return nil, err
	}
	owner := identify(key)
	if c.rejected.has(owner, c.now()) {
		return nil, fmt.Errorf("peeringdb %s: %w", resource, ErrKeyRejected)
	}
	target := c.base.JoinPath(resource)
	target.RawQuery = query.Encode()
	entry := cacheKey{owner: owner, url: target.String()}
	body, cached := c.cache.get(entry, c.now())
	if !cached {
		if body, err = c.download(ctx, entry, key); err != nil {
			return nil, fmt.Errorf("peeringdb %s: %w", resource, err)
		}
	}
	var answer struct {
		Data []T `json:"data"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Data == nil {
		return nil, fmt.Errorf("peeringdb %s: invalid JSON in response (is the URL right?)", resource)
	}
	if !cached {
		c.cache.put(entry, body, c.now())
	}
	// Every text from PeeringDB passes here, whatever field it is in.
	clean(reflect.ValueOf(answer.Data))
	return answer.Data, nil
}

func (c *Client) download(ctx context.Context, entry cacheKey, key string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, entry.url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Api-Key "+key)
	request.Header.Set("User-Agent", c.userAgent)
	request.Header.Set("Accept", "application/json")
	if err := c.limiter.wait(ctx, entry.owner); err != nil {
		return nil, err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, unreachable(err)
	}
	defer func() { _ = response.Body.Close() }()
	if err := checkStatus(response.StatusCode); err != nil {
		c.noteFailure(err, response, entry.owner, key)
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, unreachable(err)
	}
	if len(body) > maxResponseBytes {
		return nil, errors.New("response too large")
	}
	return body, nil
}

// checkStatus leaves the body of a failed request out of the error, as it could
// repeat what was sent.
func checkStatus(status int) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status >= 300 && status < 400:
		return fmt.Errorf("unexpected redirect (HTTP %d), check the URL", status)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return ErrKeyRejected
	case status == http.StatusNotFound:
		return ErrNotFound
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	}
	return fmt.Errorf("HTTP %d %s", status, http.StatusText(status))
}

// noteFailure remembers a refused key and logs other failures. What PeeringDB
// says about a refused key is not logged.
func (c *Client) noteFailure(err error, response *http.Response, owner keyID, key string) {
	switch {
	case errors.Is(err, ErrKeyRejected):
		c.rejected.add(owner, c.now())
	case !errors.Is(err, ErrNotFound):
		logFailure(response, key)
	}
}

// logFailure keeps what PeeringDB said about a failure in the log, with the API
// key masked.
func logFailure(response *http.Response, key string) {
	// Reading past the cut lets a key that crosses it be recognised.
	body, err := io.ReadAll(io.LimitReader(response.Body, int64(maxLoggedBytes+len(key))))
	detail := strings.ReplaceAll(string(body), key, strings.Repeat("*", len(key)))
	detail = detail[:min(len(detail), maxLoggedBytes)]
	slog.Warn("peeringdb answered with an error", "status", response.StatusCode, "detail", detail, "read_error", err)
}

// unreachable describes a transport failure. The log gets the cause without the
// URL, which holds what was asked for.
func unreachable(err error) error {
	var urlError *url.Error
	cause := err
	if errors.As(err, &urlError) {
		cause = urlError.Err
	}
	var timeout interface{ Timeout() bool }
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.As(err, &timeout) && timeout.Timeout():
		return errors.New("timed out waiting for PeeringDB")
	}
	slog.Warn("peeringdb request failed", "error", cause)
	return errors.New("cannot reach PeeringDB (see the log of this server)")
}
