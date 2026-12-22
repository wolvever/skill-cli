package capability

import (
	"bytes"
	"encoding/json"
	"time"
)

// ValidateSearchMatch is shared by the CLI and the request execution paths.
func (req Request) ValidateSearchMatch() error {
	switch req.Match {
	case "", "ranked", "substring":
		return nil
	case "api":
		if req.Action != "search" || req.ProvidersOnly {
			return InvalidArgument("match api requires a search for operations")
		}
		return nil
	default:
		return InvalidArgument("match must be ranked, substring, or api")
	}
}

// Keep one derived index per Runtime. Each source must still be present in
// the public catalog cache with the exact snapshot used to build the index.
type apiSearchCache struct {
	target    string
	readOnly  bool
	snapshots map[string]uint64
	index     *APISearchIndex
}

// Caller holds r.mu.
func (r *Runtime) validAPISnapshots(snapshots map[string]uint64) bool {
	now := time.Now()
	for name, snapshot := range snapshots {
		entry, ok := r.catalogs[name]
		if !ok || entry.snapshot != snapshot || entry.generation != r.generations[name] || !now.Before(entry.expires) {
			return false
		}
	}
	return !r.closed
}

func (r *Runtime) cachedAPISearch(req Request) *APISearchIndex {
	r.mu.Lock()
	defer r.mu.Unlock()
	cache := r.apiSearchCache
	if cache.index == nil {
		return nil
	}
	if !r.validAPISnapshots(cache.snapshots) {
		r.apiSearchCache = apiSearchCache{}
		return nil
	}
	if cache.target == req.Target && cache.readOnly == req.ReadOnly {
		return cache.index
	}
	return nil
}

func (r *Runtime) cacheAPISearch(req Request, names []string, catalogs []catalogResult, index *APISearchIndex) {
	if r.options.CatalogTTL <= 0 || len(names) == 0 {
		return
	}
	snapshots := make(map[string]uint64, len(names))
	for i, name := range names {
		if catalogs[i].snapshot == 0 || catalogs[i].err != nil {
			return
		}
		snapshots[name] = catalogs[i].snapshot
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.validAPISnapshots(snapshots) {
		r.apiSearchCache = apiSearchCache{req.Target, req.ReadOnly, snapshots, index}
	}
}

func apiSearchResult(index *APISearchIndex, req Request, failures []DiscoveryFailure) (any, error) {
	hits := index.Search(req.Query, req.Limit)
	items := make([]Capability, 0, len(hits))
	for _, hit := range hits {
		item := compactCapability(hit, req.Full)
		// Copy the nested data still in the response. Embedders can mutate
		// their results without altering the shared index.
		if item.Annotations != nil || item.Security != nil {
			raw, err := json.Marshal(item)
			if err != nil {
				return nil, err
			}
			var copied Capability
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if err := dec.Decode(&copied); err != nil {
				return nil, err
			}
			item = copied
		}
		items = append(items, item)
	}
	if req.BestEffort {
		return DiscoveryResult{Items: items, Complete: len(failures) == 0, Failures: failures}, nil
	}
	return items, nil
}
