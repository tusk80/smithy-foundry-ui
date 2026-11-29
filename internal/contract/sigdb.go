package contract

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// SigDB names 4-byte selectors and event topics that no verified ABI covers. It asks the
// Sourcify signature database (the successor of OpenChain's), falls back to 4byte.directory, and
// remembers every answer, misses included, for the life of the process.
type SigDB struct {
	HTTP        *http.Client
	SourcifyURL string // default https://api.4byte.sourcify.dev
	FourByteURL string // default https://www.4byte.directory; "" after Offline
	Offline     bool   // only the built-in signatures

	mu     sync.Mutex
	funcs  map[string]string // selector -> signature, "" for a known miss
	events map[string]string
}

// NewSigDB is a SigDB with the public endpoints.
func NewSigDB() *SigDB {
	return &SigDB{
		HTTP:        &http.Client{Timeout: 8 * time.Second},
		SourcifyURL: "https://api.4byte.sourcify.dev",
		FourByteURL: "https://www.4byte.directory",
	}
}

// Funcs names selectors (functions and custom errors). Unknown ones are left out of the map.
func (d *SigDB) Funcs(ctx context.Context, selectors []string) map[string]string {
	return d.lookup(ctx, selectors, false)
}

// Events names event topics. Unknown ones are left out of the map.
func (d *SigDB) Events(ctx context.Context, topics []string) map[string]string {
	return d.lookup(ctx, topics, true)
}

func (d *SigDB) lookup(ctx context.Context, ids []string, events bool) map[string]string {
	known := knownFuncs
	if events {
		known = knownEvents
	}
	out := map[string]string{}
	var ask []string
	d.mu.Lock()
	if d.funcs == nil {
		d.funcs, d.events = map[string]string{}, map[string]string{}
	}
	cache := d.funcs
	if events {
		cache = d.events
	}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.ToLower(id)
		if seen[id] {
			continue
		}
		seen[id] = true
		if s, ok := known[id]; ok {
			out[id] = s
		} else if s, ok := cache[id]; ok {
			if s != "" {
				out[id] = s
			}
		} else {
			ask = append(ask, id)
		}
	}
	d.mu.Unlock()
	if len(ask) == 0 || d.Offline {
		return out
	}
	found, ok := d.sourcify(ctx, ask, events)
	if !ok && !events && d.FourByteURL != "" {
		found, ok = d.fourByte(ctx, ask)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, id := range ask {
		if s := found[id]; s != "" {
			out[id] = s
			cache[id] = s
		} else if ok {
			cache[id] = "" // asked and not known: don't ask again
		}
	}
	return out
}

// sourcify asks the Sourcify signature database, up to 50 ids a request. ok is false when the
// service could not be reached, so a miss is not remembered.
func (d *SigDB) sourcify(ctx context.Context, ids []string, events bool) (map[string]string, bool) {
	if d.SourcifyURL == "" {
		return nil, false
	}
	kind := "function"
	if events {
		kind = "event"
	}
	out := map[string]string{}
	for len(ids) > 0 {
		n := min(len(ids), 50)
		q := url.Values{kind: {strings.Join(ids[:n], ",")}, "filter": {"true"}}
		var body struct {
			OK     bool `json:"ok"`
			Result map[string]map[string][]struct {
				Name     string `json:"name"`
				Filtered bool   `json:"filtered"`
			} `json:"result"`
		}
		if err := d.getJSON(ctx, d.SourcifyURL+"/signature-database/v1/lookup?"+q.Encode(), &body); err != nil || !body.OK {
			return out, false
		}
		for id, list := range body.Result[kind] {
			for _, s := range list {
				if !s.Filtered && s.Name != "" {
					out[strings.ToLower(id)] = s.Name
					break
				}
			}
		}
		ids = ids[n:]
	}
	return out, true
}

// fourByte asks 4byte.directory one selector at a time (it has no batch lookup); the oldest
// entry for a selector is usually the real one, later ones are often collisions.
func (d *SigDB) fourByte(ctx context.Context, ids []string) (map[string]string, bool) {
	out := map[string]string{}
	for _, id := range ids {
		var body struct {
			Results []struct {
				ID   int    `json:"id"`
				Text string `json:"text_signature"`
			} `json:"results"`
		}
		if err := d.getJSON(ctx, d.FourByteURL+"/api/v1/signatures/?hex_signature="+id, &body); err != nil {
			return out, false
		}
		sort.Slice(body.Results, func(i, j int) bool { return body.Results[i].ID < body.Results[j].ID })
		if len(body.Results) > 0 {
			out[id] = body.Results[0].Text
		}
	}
	return out, true
}

func (d *SigDB) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "smithy")
	resp, err := d.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &httpError{resp.StatusCode}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

type httpError struct{ code int }

func (e *httpError) Error() string { return "HTTP " + http.StatusText(e.code) }
