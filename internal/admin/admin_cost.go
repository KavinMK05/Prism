package admin

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"ollama-proxy/internal/config"
	"ollama-proxy/internal/db"
)

// Cost tracking reuses the models.dev index (the same source behind model
// auto-fill) for per-model pricing. Usage comes from persisted request rows, so
// costs include prompt-cache discounts where models.dev publishes a cache_read
// rate and context-size tier rates where published.
//
// Costs are estimated with current models.dev rates at query time; historical
// requests are not repriced retroactively when providers change prices.

type costRates struct {
	Input      float64  `json:"input"`
	Output     float64  `json:"output"`
	CacheRead  *float64 `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write"`
}

// cacheReadRate falls back to the regular input rate when a provider lists no
// discounted cache-read rate (explicit cache_read: 0 stays free).
func (r costRates) cacheReadRate() float64 {
	if r.CacheRead != nil {
		return *r.CacheRead
	}
	return r.Input
}

type modelsDevCostTier struct {
	costRates
	Tier *struct {
		Type string `json:"type"`
		Size int64  `json:"size"`
	} `json:"tier"`
}

type modelsDevCost struct {
	costRates
	Tiers           []modelsDevCostTier `json:"tiers"`
	ContextOver200k *costRates          `json:"context_over_200k"`
}

type priceTier struct {
	Threshold int64 // prompt (input) token count above which the tier applies
	Rates     costRates
}

type modelPricing struct {
	Base  costRates
	Tiers []priceTier
}

func pricingFromDev(c *modelsDevCost) *modelPricing {
	if c == nil {
		return nil
	}
	p := &modelPricing{Base: c.costRates}
	for _, t := range c.Tiers {
		if t.Tier == nil || t.Tier.Size <= 0 {
			continue
		}
		if t.Tier.Type != "" && !strings.EqualFold(t.Tier.Type, "context") {
			continue
		}
		p.Tiers = append(p.Tiers, priceTier{Threshold: t.Tier.Size, Rates: t.costRates})
	}
	// Legacy context_over_200k shape when explicit tiers are absent.
	if len(p.Tiers) == 0 && c.ContextOver200k != nil {
		p.Tiers = append(p.Tiers, priceTier{Threshold: 200000, Rates: *c.ContextOver200k})
	}
	sort.Slice(p.Tiers, func(i, j int) bool { return p.Tiers[i].Threshold < p.Tiers[j].Threshold })
	return p
}

// ratesFor returns the applicable per-request rates based on total prompt size.
func (p *modelPricing) ratesFor(inputTokens int64) costRates {
	r := p.Base
	for _, t := range p.Tiers {
		if inputTokens > t.Threshold {
			r = t.Rates
		}
	}
	return r
}

type pricingRatesInfo struct {
	Input      float64  `json:"input"`
	Output     float64  `json:"output"`
	CacheRead  float64  `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write,omitempty"`
	Tiered     bool     `json:"tiered,omitempty"`
}

func pricingRatesInfoFromModel(p *modelPricing) *pricingRatesInfo {
	if p == nil {
		return nil
	}
	return &pricingRatesInfo{
		Input:      p.Base.Input,
		Output:     p.Base.Output,
		CacheRead:  p.Base.cacheReadRate(),
		CacheWrite: p.Base.CacheWrite,
		Tiered:     len(p.Tiers) > 0,
	}
}

type pricingModelEntry struct {
	ID      string
	Pricing *modelPricing
}

type pricingProviderEntry struct {
	Key    string
	ID     string
	Models map[string]*pricingModelEntry // lower model id -> entry
}

type modelsDevPricingIndex struct {
	FetchedAt time.Time
	// Providers is keyed by lower models.dev provider key.
	Providers map[string]*pricingProviderEntry
	keys      []string // sorted lower provider keys
}

func normalizeProviderToken(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.ReplaceAll(s, "_", "-")
}

func buildModelsDevPricingIndex(raw map[string]json.RawMessage, fetchedAt time.Time) *modelsDevPricingIndex {
	idx := &modelsDevPricingIndex{
		FetchedAt: fetchedAt,
		Providers: make(map[string]*pricingProviderEntry, len(raw)),
	}
	rawKeys := make([]string, 0, len(raw))
	for k := range raw {
		rawKeys = append(rawKeys, k)
	}
	sort.Strings(rawKeys)
	for _, key := range rawKeys {
		var prov modelsDevProviderInfo
		if json.Unmarshal(raw[key], &prov) != nil {
			continue
		}
		pk := strings.ToLower(key)
		if _, exists := idx.Providers[pk]; exists {
			continue
		}
		entry := &pricingProviderEntry{
			Key:    pk,
			ID:     prov.ID,
			Models: make(map[string]*pricingModelEntry, len(prov.Models)*2),
		}
		for mapKey, m := range prov.Models {
			id := m.ID
			if id == "" {
				id = mapKey
			}
			pm := &pricingModelEntry{ID: id, Pricing: pricingFromDev(m.Cost)}
			if lk := strings.ToLower(strings.TrimSpace(mapKey)); lk != "" {
				if _, exists := entry.Models[lk]; !exists {
					entry.Models[lk] = pm
				}
			}
			if lid := strings.ToLower(strings.TrimSpace(id)); lid != "" {
				if _, exists := entry.Models[lid]; !exists {
					entry.Models[lid] = pm
				}
			}
		}
		idx.Providers[pk] = entry
		idx.keys = append(idx.keys, pk)
	}
	sort.Strings(idx.keys)
	return idx
}

var (
	modelsDevPricingMu    sync.Mutex
	modelsDevPricingCache *modelsDevPricingIndex
)

// getModelsDevPricingIndex returns the parsed pricing index, refreshing the
// underlying models.dev download when stale or forced.
func getModelsDevPricingIndex(force bool) (*modelsDevPricingIndex, error) {
	raw, fetchedAt, err := getModelsDevAPI(force)
	if err != nil {
		return nil, err
	}
	modelsDevPricingMu.Lock()
	defer modelsDevPricingMu.Unlock()
	if modelsDevPricingCache != nil && modelsDevPricingCache.FetchedAt.Equal(fetchedAt) {
		return modelsDevPricingCache, nil
	}
	idx := buildModelsDevPricingIndex(raw, fetchedAt)
	modelsDevPricingCache = idx
	return idx, nil
}

// exactProvider returns the canonical lower provider key matching an exact
// (normalized) provider id, or "".
func (idx *modelsDevPricingIndex) exactProvider(candidate string) string {
	nc := normalizeProviderToken(candidate)
	if nc == "" {
		return ""
	}
	for _, k := range idx.keys {
		p := idx.Providers[k]
		if normalizeProviderToken(p.Key) == nc || (p.ID != "" && normalizeProviderToken(p.ID) == nc) {
			return k
		}
	}
	return ""
}

func (idx *modelsDevPricingIndex) containsProviders(candidate string) []string {
	nc := normalizeProviderToken(candidate)
	if len(nc) < 3 {
		return nil
	}
	var out []string
	for _, k := range idx.keys {
		pk := normalizeProviderToken(k)
		if len(pk) < 3 {
			continue
		}
		if strings.Contains(pk, nc) || strings.Contains(nc, pk) {
			out = append(out, k)
		}
	}
	return out
}

var customProviderIDSlugRe = regexp.MustCompile(`^custom_(.+)_[a-z0-9]{6}$`)

func customProviderSlug(providerID string) string {
	m := customProviderIDSlugRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(providerID)))
	if len(m) != 2 {
		return ""
	}
	return m[1]
}

type providerCandidate struct {
	text          string
	allowContains bool
}

var nonProviderHostLabels = map[string]bool{
	"www": true, "api": true, "ai": true, "com": true, "net": true, "org": true,
	"io": true, "sh": true, "dev": true, "app": true, "co": true, "cloud": true,
	"gateway": true, "backend": true, "openai-api": true,
}

func hostLabelCandidates(rawURL string) []string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return nil
	}
	var out []string
	for _, label := range strings.Split(strings.ToLower(u.Hostname()), ".") {
		if len(label) >= 3 && !nonProviderHostLabels[label] {
			out = append(out, label)
		}
	}
	return out
}

// pricingProviderCandidates builds ordered hints for locating a Prism provider
// in the models.dev catalog. Exact matches run before fuzzy contains matches,
// and raw Prism provider IDs only match exactly (so "ollama" does not get priced
// at "ollama-cloud" rates).
func pricingProviderCandidates(providerID string, cfg *config.Config) []providerCandidate {
	var out []providerCandidate
	switch providerID {
	case "ollama_cloud":
		out = append(out, providerCandidate{"ollama-cloud", false})
	case "opencode_go":
		out = append(out, providerCandidate{"opencode-go", false})
	}

	matchedOAuth := false
	if cfg != nil {
		for _, a := range cfg.OAuthAccounts {
			if a != nil && a.ID == providerID {
				matchedOAuth = true
				if a.Provider == "codex" {
					// Codex OAuth models are OpenAI models; models.dev prices them
					// under "openai" (API-rate equivalent, not subscription cost).
					out = append(out, providerCandidate{"openai", false})
				} else if a.Provider != "" {
					out = append(out, providerCandidate{a.Provider, true})
				}
			}
		}
		for _, p := range cfg.CustomProviders {
			if p == nil || p.ID != providerID {
				continue
			}
			if slug := customProviderSlug(p.ID); slug != "" {
				out = append(out, providerCandidate{slug, true})
			}
			if p.Name != "" {
				out = append(out, providerCandidate{p.Name, true})
			}
			for _, h := range hostLabelCandidates(p.BaseURL) {
				out = append(out, providerCandidate{h, true})
			}
		}
	}
	if !matchedOAuth && strings.HasPrefix(strings.ToLower(providerID), "codex_") {
		// Historical stats may reference a removed OAuth account; config's own
		// IsCodexProviderID treats the codex_ prefix as Codex for the same reason.
		out = append(out, providerCandidate{"openai", false})
	}
	if providerID != "ollama_cloud" && providerID != "opencode_go" {
		// Even for removed custom providers still present in historical stats,
		// custom_<slug>_<rand> recovers the vendor name.
		if slug := customProviderSlug(providerID); slug != "" {
			out = append(out, providerCandidate{slug, true})
		}
		out = append(out, providerCandidate{providerID, false})
	}
	return out
}

func resolvePricingProviderKeys(providerID string, cfg *config.Config, idx *modelsDevPricingIndex) []string {
	cands := pricingProviderCandidates(providerID, cfg)
	for _, c := range cands {
		if k := idx.exactProvider(c.text); k != "" {
			return []string{k}
		}
	}
	for _, c := range cands {
		if !c.allowContains {
			continue
		}
		if keys := idx.containsProviders(c.text); len(keys) > 0 {
			return keys
		}
	}
	return nil
}

func isLocalBaseURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return true
	}
	return false
}

func isLocalPricingProvider(providerID string, cfg *config.Config) bool {
	if cfg == nil {
		return false
	}
	for _, p := range cfg.CustomProviders {
		if p != nil && p.ID == providerID && isLocalBaseURL(p.BaseURL) {
			return true
		}
	}
	return false
}

func isFreeModelID(modelID string) bool {
	m := strings.ToLower(strings.TrimSpace(modelID))
	return strings.HasSuffix(m, ":free") || strings.HasSuffix(m, "-free")
}

// modelIDCandidates returns lowercased exact-match candidates in priority order.
// Full IDs come first (so size tags like "gpt-oss:20b" and dated snapshots like
// "deepseek-v4.1-flash:1017" never degrade to a sibling entry), then known
// Prism routing suffixes (":cloud", "-cloud", "[...]"), generic ":variant"
// suffixes and vendor prefixes. ":free"/"-free" are never stripped.
func modelIDCandidates(modelID string) []string {
	base := strings.ToLower(strings.TrimSpace(modelID))
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(base)

	cur := base
	for {
		next := ""
		for _, suf := range []string{":cloud", "-cloud"} {
			if strings.HasSuffix(cur, suf) && len(cur) > len(suf) {
				next = strings.TrimSuffix(cur, suf)
				break
			}
		}
		if next == "" && strings.HasSuffix(cur, "]") {
			if i := strings.LastIndex(cur, "["); i > 0 {
				next = cur[:i]
			}
		}
		if next == "" || next == cur {
			break
		}
		add(next)
		cur = next
	}

	snapshot := append([]string(nil), out...)
	for _, c := range snapshot {
		if strings.HasSuffix(c, ":free") || strings.HasSuffix(c, "-free") {
			continue
		}
		if i := strings.LastIndex(c, ":"); i > 0 {
			add(c[:i])
		}
	}

	snapshot = append([]string(nil), out...)
	for _, c := range snapshot {
		if i := strings.LastIndex(c, "/"); i >= 0 && i+1 < len(c) {
			add(c[i+1:])
		}
	}
	return out
}

// vendorProviderHints prefers first-party providers when falling back to a
// model listed by several other models.dev providers.
var vendorProviderHints = map[string]string{
	"anthropic": "anthropic",
	"claude":    "anthropic",
	"deepseek":  "deepseek",
	"gemini":    "google",
	"glm":       "zai",
	"gpt":       "openai",
	"grok":      "xai",
	"kimi":      "moonshotai",
	"minimax":   "minimax",
	"mistral":   "mistral",
	"openai":    "openai",
	"qwen":      "alibaba",
	"zai":       "zai",
}

func (idx *modelsDevPricingIndex) globalProviderOrder(modelID string) []string {
	m := strings.ToLower(strings.TrimSpace(modelID))
	vendor := ""
	if i := strings.Index(m, "/"); i > 0 {
		vendor = strings.ReplaceAll(m[:i], "-", "")
	} else if i := strings.Index(m, "-"); i > 0 {
		vendor = m[:i]
	}
	hintKey := ""
	if h := vendorProviderHints[vendor]; h != "" {
		hintKey = normalizeProviderToken(h)
	}
	keys := append([]string(nil), idx.keys...)
	rank := func(k string) int {
		kn := strings.ReplaceAll(normalizeProviderToken(k), "-", "")
		if hintKey != "" && k == hintKey {
			return 0
		}
		if vendor != "" && len(vendor) >= 3 && kn == vendor {
			return 1
		}
		return 2
	}
	sort.SliceStable(keys, func(i, j int) bool {
		ri, rj := rank(keys[i]), rank(keys[j])
		if ri != rj {
			return ri < rj
		}
		return keys[i] < keys[j]
	})
	return keys
}

type pricingMatch struct {
	Pricing        *modelPricing
	MatchKind      string // "provider", "global", "free", "local"
	SourceProvider string
	SourceModel    string
}

var zeroModelPricing = &modelPricing{}

func (idx *modelsDevPricingIndex) lookupModelPricing(modelID string, providerKeys []string) *pricingMatch {
	cands := modelIDCandidates(modelID)

	if len(providerKeys) > 0 {
		// Candidate-priority within the selected provider(s).
		for _, cand := range cands {
			for _, pk := range providerKeys {
				p := idx.Providers[pk]
				if p == nil {
					continue
				}
				if m, ok := p.Models[cand]; ok && m != nil && m.Pricing != nil {
					return &pricingMatch{Pricing: m.Pricing, MatchKind: "provider", SourceProvider: pk, SourceModel: m.ID}
				}
			}
		}
	}
	// A free-tier model not listed by the provider's current models.dev catalog
	// costs $0 rather than inheriting a paid sibling's rates.
	if isFreeModelID(modelID) {
		return &pricingMatch{Pricing: zeroModelPricing, MatchKind: "free"}
	}
	// Fall back to exact matches in other providers (e.g. retired Ollama Cloud
	// tags that models.dev still lists under a first-party provider). Prefer a
	// first-party provider's stripped ID over a third-party's prefixed listing.
	ordered := idx.globalProviderOrder(modelID)
	for _, pk := range ordered {
		p := idx.Providers[pk]
		if p == nil {
			continue
		}
		for _, cand := range cands {
			if m, ok := p.Models[cand]; ok && m != nil && m.Pricing != nil {
				return &pricingMatch{Pricing: m.Pricing, MatchKind: "global", SourceProvider: pk, SourceModel: m.ID}
			}
		}
	}
	return nil
}

// costTotals is the token/cost breakdown shared by summary and grouped rows.
type costTotals struct {
	Requests          int     `json:"requests"`
	InputTokens       int64   `json:"input_tokens"`
	CachedInputTokens int64   `json:"cached_input_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	InputCost         float64 `json:"input_cost"`
	CacheReadCost     float64 `json:"cache_read_cost"`
	OutputCost        float64 `json:"output_cost"`
	TotalCost         float64 `json:"total_cost"`
	CacheSavings      float64 `json:"cache_savings"`
	PricedRequests    int     `json:"priced_requests"`
	UnpricedRequests  int     `json:"unpriced_requests"`
}

func (t *costTotals) add(r db.UsageRecord, inputCost, cacheReadCost, outputCost, savings float64, priced bool) {
	cached := r.CachedInputTokens
	if cached < 0 {
		cached = 0
	}
	if cached > r.InputTokens {
		cached = r.InputTokens
	}
	t.Requests++
	t.InputTokens += r.InputTokens
	t.CachedInputTokens += cached
	t.OutputTokens += r.OutputTokens
	t.InputCost += inputCost
	t.CacheReadCost += cacheReadCost
	t.OutputCost += outputCost
	t.TotalCost += inputCost + cacheReadCost + outputCost
	t.CacheSavings += savings
	if priced {
		t.PricedRequests++
	} else {
		t.UnpricedRequests++
	}
}

type costSeriesPoint struct {
	Date              string  `json:"date,omitempty"`
	Month             string  `json:"month,omitempty"`
	Bucket            int64   `json:"bucket,omitempty"`
	Requests          int     `json:"requests"`
	InputTokens       int64   `json:"input_tokens"`
	CachedInputTokens int64   `json:"cached_input_tokens"`
	OutputTokens      int64   `json:"output_tokens"`
	InputCost         float64 `json:"input_cost"`
	CacheReadCost     float64 `json:"cache_read_cost"`
	OutputCost        float64 `json:"output_cost"`
	TotalCost         float64 `json:"total_cost"`
}

func (p *costSeriesPoint) add(r db.UsageRecord, inCost, cacheCost, outCost float64) {
	cached := r.CachedInputTokens
	if cached < 0 {
		cached = 0
	}
	if cached > r.InputTokens {
		cached = r.InputTokens
	}
	p.Requests++
	p.InputTokens += r.InputTokens
	p.CachedInputTokens += cached
	p.OutputTokens += r.OutputTokens
	p.InputCost += inCost
	p.CacheReadCost += cacheCost
	p.OutputCost += outCost
	p.TotalCost += inCost + cacheCost + outCost
}

type modelCostEntry struct {
	Model    string `json:"model"`
	Provider string `json:"provider"`
	costTotals
	Priced          bool              `json:"priced"`
	PricingMatch    string            `json:"pricing_match,omitempty"`
	PricingProvider string            `json:"pricing_provider,omitempty"`
	PricingModel    string            `json:"pricing_model,omitempty"`
	Pricing         *pricingRatesInfo `json:"pricing,omitempty"`
}

type clientCostEntry struct {
	Client string `json:"client"`
	costTotals
}

type costReport struct {
	Currency         string            `json:"currency"`
	Source           string            `json:"source"`
	PricingFetchedAt int64             `json:"pricing_fetched_at"`
	Total            costTotals        `json:"total"`
	Daily            []costSeriesPoint `json:"daily"`
	Monthly          []costSeriesPoint `json:"monthly"`
	Hourly           []costSeriesPoint `json:"hourly"`
	HasHourly        bool              `json:"has_hourly"`
	ByModel          []modelCostEntry  `json:"by_model"`
	ByClient         []clientCostEntry `json:"by_client"`
}

// requestCosts computes USD costs for one request. Cached input tokens are a
// subset of input tokens (see stats.RecordRequest), so only non-cached input is
// billed at the full input rate.
func requestCosts(in, out, cached int64, p *modelPricing) (inCost, cacheCost, outCost, savings float64) {
	if in < 0 {
		in = 0
	}
	if out < 0 {
		out = 0
	}
	if cached < 0 {
		cached = 0
	}
	if cached > in {
		cached = in
	}
	rates := p.ratesFor(in)
	cacheReadRate := rates.cacheReadRate()
	const perMillion = 1e6
	inCost = float64(in-cached) * rates.Input / perMillion
	cacheCost = float64(cached) * cacheReadRate / perMillion
	outCost = float64(out) * rates.Output / perMillion
	savings = float64(cached) * (rates.Input - cacheReadRate) / perMillion
	return
}

type costReportOptions struct {
	HasHourly     bool
	BucketMinutes int
}

type modelCostAggregate struct {
	entry modelCostEntry
}

func computeCostReport(records []db.UsageRecord, idx *modelsDevPricingIndex, cfg *config.Config, opts costReportOptions) costReport {
	report := costReport{
		Currency:  "USD",
		Source:    "models.dev",
		Daily:     []costSeriesPoint{},
		Monthly:   []costSeriesPoint{},
		Hourly:    []costSeriesPoint{},
		ByModel:   []modelCostEntry{},
		ByClient:  []clientCostEntry{},
		HasHourly: opts.HasHourly,
	}

	type providerInfoCache struct {
		keys  []string
		local bool
	}
	provCache := map[string]providerInfoCache{}
	resolveProvider := func(providerID string) providerInfoCache {
		if pc, ok := provCache[providerID]; ok {
			return pc
		}
		pc := providerInfoCache{local: isLocalPricingProvider(providerID, cfg)}
		if !pc.local {
			pc.keys = resolvePricingProviderKeys(providerID, cfg, idx)
		}
		provCache[providerID] = pc
		return pc
	}

	type pricingCacheEntry struct {
		match *pricingMatch
		local bool
	}
	pricingCache := map[string]pricingCacheEntry{}
	lookupPricing := func(providerID, modelID string) pricingCacheEntry {
		k := providerID + "\x00" + modelID
		if pe, ok := pricingCache[k]; ok {
			return pe
		}
		pc := resolveProvider(providerID)
		pe := pricingCacheEntry{}
		if pc.local {
			pe = pricingCacheEntry{match: &pricingMatch{Pricing: zeroModelPricing, MatchKind: "local"}, local: true}
		} else {
			pe.match = idx.lookupModelPricing(modelID, pc.keys)
		}
		pricingCache[k] = pe
		return pe
	}

	dailyMap := map[string]*costSeriesPoint{}
	monthlyMap := map[string]*costSeriesPoint{}
	hourlyMap := map[int64]*costSeriesPoint{}
	modelMap := map[string]*modelCostAggregate{}
	clientMap := map[string]*clientCostEntry{}

	var bucketSec int64
	if opts.HasHourly && opts.BucketMinutes > 0 {
		bucketSec = int64(opts.BucketMinutes) * 60
	}

	for _, rec := range records {
		pe := lookupPricing(rec.Provider, rec.Model)
		priced := pe.match != nil
		var inCost, cacheCost, outCost, savings float64
		if priced {
			inCost, cacheCost, outCost, savings = requestCosts(rec.InputTokens, rec.OutputTokens, rec.CachedInputTokens, pe.match.Pricing)
		}
		report.Total.add(rec, inCost, cacheCost, outCost, savings, priced)

		t := time.Unix(rec.Timestamp, 0).In(time.Local)
		dateKey := t.Format("2006-01-02")
		dp := dailyMap[dateKey]
		if dp == nil {
			dp = &costSeriesPoint{Date: dateKey}
			dailyMap[dateKey] = dp
		}
		dp.add(rec, inCost, cacheCost, outCost)

		monthKey := t.Format("2006-01")
		mp := monthlyMap[monthKey]
		if mp == nil {
			mp = &costSeriesPoint{Month: monthKey}
			monthlyMap[monthKey] = mp
		}
		mp.add(rec, inCost, cacheCost, outCost)

		if bucketSec > 0 {
			b := (rec.Timestamp / bucketSec) * bucketSec
			hp := hourlyMap[b]
			if hp == nil {
				hp = &costSeriesPoint{Bucket: b}
				hourlyMap[b] = hp
			}
			hp.add(rec, inCost, cacheCost, outCost)
		}

		mk := rec.Provider + "\x00" + rec.Model
		ma := modelMap[mk]
		if ma == nil {
			entry := modelCostEntry{Model: rec.Model, Provider: rec.Provider, Priced: priced}
			if pe.match != nil {
				entry.PricingMatch = pe.match.MatchKind
				entry.PricingProvider = pe.match.SourceProvider
				entry.PricingModel = pe.match.SourceModel
				entry.Pricing = pricingRatesInfoFromModel(pe.match.Pricing)
			}
			ma = &modelCostAggregate{entry: entry}
			modelMap[mk] = ma
		}
		ma.entry.costTotals.add(rec, inCost, cacheCost, outCost, savings, priced)

		ca := clientMap[rec.Client]
		if ca == nil {
			ca = &clientCostEntry{Client: rec.Client}
			clientMap[rec.Client] = ca
		}
		ca.costTotals.add(rec, inCost, cacheCost, outCost, savings, priced)
	}

	for _, dp := range dailyMap {
		report.Daily = append(report.Daily, *dp)
	}
	sort.Slice(report.Daily, func(i, j int) bool { return report.Daily[i].Date < report.Daily[j].Date })

	for _, mp := range monthlyMap {
		report.Monthly = append(report.Monthly, *mp)
	}
	sort.Slice(report.Monthly, func(i, j int) bool { return report.Monthly[i].Month < report.Monthly[j].Month })

	for _, hp := range hourlyMap {
		report.Hourly = append(report.Hourly, *hp)
	}
	sort.Slice(report.Hourly, func(i, j int) bool { return report.Hourly[i].Bucket < report.Hourly[j].Bucket })

	for _, ma := range modelMap {
		report.ByModel = append(report.ByModel, ma.entry)
	}
	sort.Slice(report.ByModel, func(i, j int) bool {
		a, b := report.ByModel[i], report.ByModel[j]
		if a.TotalCost != b.TotalCost {
			return a.TotalCost > b.TotalCost
		}
		if a.Requests != b.Requests {
			return a.Requests > b.Requests
		}
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		return a.Provider < b.Provider
	})

	for _, ca := range clientMap {
		report.ByClient = append(report.ByClient, *ca)
	}
	sort.Slice(report.ByClient, func(i, j int) bool {
		a, b := report.ByClient[i], report.ByClient[j]
		if a.TotalCost != b.TotalCost {
			return a.TotalCost > b.TotalCost
		}
		if a.Requests != b.Requests {
			return a.Requests > b.Requests
		}
		return a.Client < b.Client
	})

	return report
}

func handleCost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	refreshParam := strings.ToLower(r.URL.Query().Get("refresh"))
	forceRefresh := refreshParam == "1" || refreshParam == "true"

	idx, err := getModelsDevPricingIndex(forceRefresh)
	if err != nil {
		writeJSONError(w, "failed to fetch models.dev pricing: "+err.Error(), 502)
		return
	}

	now := time.Now()
	rng := parseStatsRange(r, now)
	records, err := db.GetUsageRecords(rng.FromUnix, rng.ToUnix, rng.Provider, rng.Model, rng.Client)
	if err != nil {
		writeJSONError(w, err.Error(), 500)
		return
	}

	spanMin := int((rng.ToUnix - rng.FromUnix) / 60)
	opts := costReportOptions{}
	if spanMin > 0 && spanMin <= 24*60 {
		opts.HasHourly = true
		opts.BucketMinutes = 60
		switch {
		case spanMin <= 90:
			opts.BucketMinutes = 5
		case spanMin <= 6*60:
			opts.BucketMinutes = 30
		}
	}

	cfg := config.Current()
	if cfg == nil {
		cfg = config.Load()
	}
	report := computeCostReport(records, idx, cfg, opts)
	report.PricingFetchedAt = idx.FetchedAt.Unix()
	encodeJSON(w, report)
}
