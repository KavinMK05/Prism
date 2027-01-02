package admin

import (
	"encoding/json"
	"math"
	"net/http/httptest"
	"testing"
	"time"

	"ollama-proxy/internal/config"
	"ollama-proxy/internal/db"
)

func costFixtureIndex(t *testing.T) *modelsDevPricingIndex {
	t.Helper()
	providers := map[string]interface{}{
		"ollama-cloud": map[string]interface{}{
			"id":   "ollama-cloud",
			"name": "Ollama Cloud",
			"models": map[string]interface{}{
				"deepseek-v4.1-flash": map[string]interface{}{
					"id":   "deepseek-v4.1-flash",
					"name": "DeepSeek V4.1 Flash",
					"cost": map[string]interface{}{"input": 0.15, "output": 0.6, "cache_read": 0.003},
				},
				"deepseek-v4.1-flash:1017": map[string]interface{}{
					"id":   "deepseek-v4.1-flash:1017",
					"name": "DeepSeek V4.1 Flash 1017",
					"cost": map[string]interface{}{"input": 0.2, "output": 0.8, "cache_read": 0.01},
				},
				"gpt-oss": map[string]interface{}{
					"id":   "gpt-oss",
					"name": "gpt-oss",
					"cost": map[string]interface{}{"input": 5, "output": 5},
				},
				"gpt-oss:20b": map[string]interface{}{
					"id":   "gpt-oss:20b",
					"name": "gpt-oss:20b",
					"cost": map[string]interface{}{"input": 0.07, "output": 0.3, "cache_read": 0.035},
				},
				"muse-spark-1.2": map[string]interface{}{
					"id":   "muse-spark-1.2",
					"name": "Muse Spark 1.2",
					"cost": map[string]interface{}{"input": 1.25, "output": 4.25, "cache_read": 0.15},
				},
				"never-paid-free": map[string]interface{}{
					"id":   "never-paid-free",
					"name": "Never Paid Free",
					"cost": map[string]interface{}{"input": 0, "output": 0, "cache_read": 0},
				},
			},
		},
		"opencode": map[string]interface{}{
			"id":   "opencode",
			"name": "OpenCode",
			"models": map[string]interface{}{
				"mimo-v2.5-free": map[string]interface{}{
					"id":   "mimo-v2.5-free",
					"name": "MiMo V2.5 Free",
					"cost": map[string]interface{}{"input": 0, "output": 0, "cache_read": 0},
				},
			},
		},
		"openrouter": map[string]interface{}{
			"id":   "openrouter",
			"name": "OpenRouter",
			"models": map[string]interface{}{
				"mimo-v2.5": map[string]interface{}{
					"id":   "mimo-v2.5",
					"name": "MiMo V2.5",
					"cost": map[string]interface{}{"input": 0.1, "output": 0.3, "cache_read": 0.01},
				},
				"zero-listed": map[string]interface{}{
					"id":   "zero-listed",
					"name": "Zero Listed",
					"cost": map[string]interface{}{"input": 0, "output": 0, "cache_read": 0},
				},
			},
		},
		"xiaomi": map[string]interface{}{
			"id":   "xiaomi",
			"name": "Xiaomi",
			"models": map[string]interface{}{
				"mimo-v2.5": map[string]interface{}{
					"id":   "mimo-v2.5",
					"name": "MiMo V2.5",
					"cost": map[string]interface{}{"input": 0.1, "output": 0.3, "cache_read": 0.01},
				},
			},
		},
		"acme": map[string]interface{}{
			"id":   "acme",
			"name": "Acme",
			"models": map[string]interface{}{
				"mimo-v2.5": map[string]interface{}{
					"id":   "mimo-v2.5",
					"name": "MiMo V2.5",
					"cost": map[string]interface{}{"input": 0.9, "output": 1.9, "cache_read": 0.1},
				},
				"zero-listed": map[string]interface{}{
					"id":   "zero-listed",
					"name": "Zero Listed",
					"cost": map[string]interface{}{"input": 0.5, "output": 1.0, "cache_read": 0.05},
				},
			},
		},
		"openai": map[string]interface{}{
			"id":   "openai",
			"name": "OpenAI",
			"models": map[string]interface{}{
				"gpt-5.6-luna": map[string]interface{}{
					"id":   "gpt-5.6-luna",
					"name": "GPT-5.6 Luna",
					"cost": map[string]interface{}{
						"input":       0.2,
						"output":      1.2,
						"cache_read":  0.02,
						"cache_write": 0.25,
						"tiers": []map[string]interface{}{
							{
								"input": 0.4, "output": 1.8, "cache_read": 0.04,
								"tier": map[string]interface{}{"type": "context", "size": 272000},
							},
						},
					},
				},
			},
		},
		"deepseek": map[string]interface{}{
			"id":   "deepseek",
			"name": "DeepSeek",
			"models": map[string]interface{}{
				"deepseek-v4-flash": map[string]interface{}{
					"id":   "deepseek-v4-flash",
					"name": "DeepSeek V4 Flash",
					"cost": map[string]interface{}{"input": 0.15, "output": 0.6, "cache_read": 0.003},
				},
			},
		},
	}
	raw := map[string]json.RawMessage{}
	for k, v := range providers {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal %s: %v", k, err)
		}
		raw[k] = b
	}
	return buildModelsDevPricingIndex(raw, time.Unix(1700000000, 0))
}

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestPricingLookupScopedAndSuffixes(t *testing.T) {
	idx := costFixtureIndex(t)
	cfg := &config.Config{}

	keys := resolvePricingProviderKeys("ollama_cloud", cfg, idx)
	if len(keys) != 1 || keys[0] != "ollama-cloud" {
		t.Fatalf("ollama_cloud keys = %v, want [ollama-cloud]", keys)
	}

	m := idx.lookupModelPricing("deepseek-v4.1-flash:cloud", keys)
	if m == nil || m.MatchKind != "provider" || m.SourceModel != "deepseek-v4.1-flash" {
		t.Fatalf("deepseek-v4.1-flash:cloud match = %+v, want scoped deepseek-v4.1-flash", m)
	}
	if m.Pricing.Base.Input != 0.15 {
		t.Fatalf("input rate = %v, want 0.15", m.Pricing.Base.Input)
	}

	// Exact dated tag wins over stripping the tag to the base model.
	m = idx.lookupModelPricing("deepseek-v4.1-flash:1017", keys)
	if m == nil || m.SourceModel != "deepseek-v4.1-flash:1017" {
		t.Fatalf("dated tag match = %+v, want deepseek-v4.1-flash:1017", m)
	}

	// Size tag ":20b" must not be mistaken for a routing suffix.
	m = idx.lookupModelPricing("gpt-oss:20b-cloud", keys)
	if m == nil || m.SourceModel != "gpt-oss:20b" {
		t.Fatalf("gpt-oss:20b-cloud match = %+v, want gpt-oss:20b", m)
	}
}

func TestFreeModelsUseReferencePricingWhileFlaggedFree(t *testing.T) {
	idx := costFixtureIndex(t)
	keys := resolvePricingProviderKeys("ollama_cloud", &config.Config{}, idx)

	// No free entry in the provider's catalog: priced from the provider's own
	// paid sibling while remaining flagged free.
	m := idx.lookupModelPricing("muse-spark-1.2-free", keys)
	if m == nil || m.MatchKind != "free" || !m.Free || m.SourceProvider != "ollama-cloud" || m.SourceModel != "muse-spark-1.2" {
		t.Fatalf("muse-spark-1.2-free match = %+v, want free match referencing ollama-cloud/muse-spark-1.2", m)
	}
	// non-cached 0.5M*1.25 + cached 0.5M*0.15 + output 0.1M*4.25 = 0.625 + 0.075 + 0.425
	inC, cacheC, outC, savings := requestCosts(1000000, 100000, 500000, m.Pricing)
	if !almostEqual(inC, 0.625) || !almostEqual(cacheC, 0.075) || !almostEqual(outC, 0.425) || !almostEqual(savings, 0.55) {
		t.Fatalf("free reference costs = %v/%v/%v savings %v, want 0.625/0.075/0.425 savings 0.55", inC, cacheC, outC, savings)
	}

	// Catalog free entry with no paid sibling in that provider: use the most
	// popular paid rate for the underlying model across providers.
	ocKeys := resolvePricingProviderKeys("custom_opencode_zen_u4bahg", &config.Config{
		CustomProviders: []*config.ProviderConfig{{
			ID: "custom_opencode_zen_u4bahg", Name: "Opencode Zen", BaseURL: "https://opencode.ai/zen/v1",
		}},
	}, idx)
	if len(ocKeys) != 1 || ocKeys[0] != "opencode" {
		t.Fatalf("opencode zen keys = %v, want [opencode]", ocKeys)
	}
	m = idx.lookupModelPricing("mimo-v2.5-free", ocKeys)
	if m == nil || m.MatchKind != "free" || !m.Free || m.SourceProvider != "openrouter" || m.SourceModel != "mimo-v2.5" {
		t.Fatalf("mimo-v2.5-free match = %+v, want free match referencing most popular openrouter/mimo-v2.5", m)
	}
	// Two providers list 0.1/0.3; one lists 0.9/1.9.
	if m.Pricing.Base.Input != 0.1 || m.Pricing.Base.Output != 0.3 {
		t.Fatalf("mimo-v2.5-free reference rates = %+v, want 0.1/0.3", m.Pricing.Base)
	}

	// No paid reference exists anywhere: free stays $0.
	m = idx.lookupModelPricing("never-paid-free", keys)
	if m == nil || m.MatchKind != "free" || !m.Free || m.SourceProvider != "" || !isZeroPricing(m.Pricing) {
		t.Fatalf("never-paid-free match = %+v, want free $0 match", m)
	}
	inC, cacheC, outC, _ = requestCosts(1000000, 100000, 500000, m.Pricing)
	if inC != 0 || cacheC != 0 || outC != 0 {
		t.Fatalf("never-paid-free costs = %v/%v/%v, want all 0", inC, cacheC, outC)
	}

	// A $0 catalog listing without a free suffix is also tracked as free and
	// estimated from the most popular paid listing (only acme lists it).
	z := idx.lookupModelPricing("zero-listed", []string{"openrouter"})
	if z == nil || z.MatchKind != "free" || !z.Free || z.SourceProvider != "acme" || z.SourceModel != "zero-listed" {
		t.Fatalf("zero-listed match = %+v, want free match referencing acme/zero-listed", z)
	}
	if z.Pricing.Base.Input != 0.5 || z.Pricing.Base.Output != 1.0 {
		t.Fatalf("zero-listed reference rates = %+v, want 0.5/1.0", z.Pricing.Base)
	}
}

func TestPricingProviderResolutionForCodexAndLocal(t *testing.T) {
	idx := costFixtureIndex(t)
	cfg := &config.Config{
		OAuthAccounts: []*config.OAuthAccount{{ID: "codex_A1eIng", Provider: "codex"}},
		CustomProviders: []*config.ProviderConfig{
			{ID: "custom_local_abc123", Name: "Local Ollama", BaseURL: "http://127.0.0.1:11434/v1"},
		},
	}

	codexKeys := resolvePricingProviderKeys("codex_A1eIng", cfg, idx)
	if len(codexKeys) != 1 || codexKeys[0] != "openai" {
		t.Fatalf("codex keys = %v, want [openai]", codexKeys)
	}
	// Removed OAuth accounts referenced in historical stats still price via openai.
	removedKeys := resolvePricingProviderKeys("codex_removed123", cfg, idx)
	if len(removedKeys) != 1 || removedKeys[0] != "openai" {
		t.Fatalf("removed codex keys = %v, want [openai]", removedKeys)
	}
	m := idx.lookupModelPricing("openai/gpt-5.6-luna", codexKeys)
	if m == nil || m.SourceProvider != "openai" || m.SourceModel != "gpt-5.6-luna" {
		t.Fatalf("openai/gpt-5.6-luna match = %+v, want openai/gpt-5.6-luna", m)
	}

	report := computeCostReport([]db.UsageRecord{{
		Timestamp: time.Now().Unix(), Provider: "custom_local_abc123", Model: "llama3", Client: "cli",
		InputTokens: 100000, OutputTokens: 5000,
	}}, idx, cfg, costReportOptions{})
	if report.Total.TotalCost != 0 || report.Total.PricedRequests != 1 || report.Total.UnpricedRequests != 0 {
		t.Fatalf("local provider report total = %+v, want priced zero cost", report.Total)
	}
	if len(report.ByModel) != 1 || report.ByModel[0].PricingMatch != "local" {
		t.Fatalf("local pricing match = %+v, want pricing_match=local", report.ByModel)
	}
}

func TestTieredPricingAndCacheDiscount(t *testing.T) {
	idx := costFixtureIndex(t)
	m := idx.lookupModelPricing("gpt-5.6-luna", []string{"openai"})
	if m == nil {
		t.Fatal("expected gpt-5.6-luna pricing")
	}

	// 300k input tokens crosses the 272k context tier; 100k of them are cached.
	inCost, cacheCost, outCost, savings := requestCosts(300000, 10000, 100000, m.Pricing)
	if !almostEqual(inCost, 0.08) || !almostEqual(cacheCost, 0.004) || !almostEqual(outCost, 0.018) {
		t.Fatalf("tiered costs = %v/%v/%v, want 0.08/0.004/0.018", inCost, cacheCost, outCost)
	}
	if !almostEqual(savings, 0.036) {
		t.Fatalf("cache savings = %v, want 0.036", savings)
	}

	// Below the threshold uses base rates (cache_read 0.02).
	inCost, cacheCost, outCost, _ = requestCosts(100000, 10000, 50000, m.Pricing)
	if !almostEqual(inCost, 0.01) || !almostEqual(cacheCost, 0.001) || !almostEqual(outCost, 0.012) {
		t.Fatalf("base tier costs = %v/%v/%v, want 0.01/0.001/0.012", inCost, cacheCost, outCost)
	}
}

func TestGlobalFallbackForRetiredProviderModels(t *testing.T) {
	idx := costFixtureIndex(t)
	keys := resolvePricingProviderKeys("ollama_cloud", nil, idx)

	m := idx.lookupModelPricing("deepseek-v4-flash:cloud", keys)
	if m == nil || m.MatchKind != "global" || m.SourceProvider != "deepseek" || m.SourceModel != "deepseek-v4-flash" {
		t.Fatalf("global fallback match = %+v, want global deepseek/deepseek-v4-flash", m)
	}
	if got := idx.lookupModelPricing("stealth/ox-alpha", nil); got != nil {
		t.Fatalf("unknown model unexpectedly matched: %+v", got)
	}
}

func TestModelInfoIncludesPricing(t *testing.T) {
	var prov modelsDevProviderInfo
	fixture := `{
		"id": "ollama-cloud", "name": "Ollama Cloud",
		"models": {
			"deepseek-v4.1-flash": {
				"id": "deepseek-v4.1-flash", "name": "DeepSeek V4.1 Flash",
				"cost": {"input": 0.15, "output": 0.6, "cache_read": 0.003}
			},
			"gpt-5.6-luna": {
				"id": "gpt-5.6-luna", "name": "GPT-5.6 Luna",
				"cost": {
					"input": 0.2, "output": 1.2, "cache_read": 0.02, "cache_write": 0.25,
					"tiers": [{"input": 0.4, "output": 1.8, "cache_read": 0.04, "tier": {"type": "context", "size": 272000}}]
				}
			},
			"mimo-v2.5-free": {
				"id": "mimo-v2.5-free", "name": "MiMo V2.5 Free",
				"cost": {"input": 0, "output": 0, "cache_read": 0}
			}
		}
	}`
	if err := json.Unmarshal([]byte(fixture), &prov); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	res := modelsDevResultFromModel(prov.Models["deepseek-v4.1-flash"], "ollama-cloud", "deepseek-v4.1-flash")
	if res.Pricing == nil || res.Pricing.Input != 0.15 || res.Pricing.Output != 0.6 || res.Pricing.CacheRead != 0.003 {
		t.Fatalf("pricing = %+v, want 0.15/0.6/0.003", res.Pricing)
	}
	if res.Free || res.PricingMatch != "provider" || res.PricingProvider != "ollama-cloud" || res.PricingModel != "deepseek-v4.1-flash" {
		t.Fatalf("pricing metadata = free:%v match:%q provider:%q model:%q", res.Free, res.PricingMatch, res.PricingProvider, res.PricingModel)
	}

	tiered := modelsDevResultFromModel(prov.Models["gpt-5.6-luna"], "ollama-cloud", "gpt-5.6-luna")
	if tiered.Pricing == nil || !tiered.Pricing.Tiered || tiered.Pricing.CacheWrite == nil || *tiered.Pricing.CacheWrite != 0.25 {
		t.Fatalf("tiered pricing = %+v, want tiered with cache_write 0.25", tiered.Pricing)
	}

	free := modelsDevResultFromModel(prov.Models["mimo-v2.5-free"], "ollama-cloud", "mimo-v2.5-free")
	if !free.Free || free.Pricing == nil || free.Pricing.Input != 0 {
		t.Fatalf("free pricing = %+v (free=%v), want flagged free with catalog rates", free.Pricing, free.Free)
	}

	// Ollama /api/show merge keeps the models.dev pricing fields.
	merged := mergeOllamaShowResult("gpt-5.6-luna", &ollamaShowInfo{}, tiered)
	if merged.Pricing != tiered.Pricing || !merged.Pricing.Tiered {
		t.Fatalf("mergeOllamaShowResult dropped pricing: %+v", merged.Pricing)
	}

	rec := httptest.NewRecorder()
	WriteModelsDevResult(rec, res)
	var out map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	pricing, ok := out["pricing"].(map[string]interface{})
	if !ok || pricing["input"] != 0.15 || pricing["output"] != 0.6 || pricing["cache_read"] != 0.003 {
		t.Fatalf("response pricing = %#v, want input/output/cache_read", out["pricing"])
	}
	if out["pricing_provider"] != "ollama-cloud" || out["pricing_model"] != "deepseek-v4.1-flash" {
		t.Fatalf("response pricing metadata = %#v", out)
	}
}

func TestComputeCostReportAggregations(t *testing.T) {
	idx := costFixtureIndex(t)
	cfg := &config.Config{}
	day1 := time.Date(2026, 12, 30, 10, 0, 0, 0, time.Local).Unix()
	day2 := time.Date(2027, 1, 2, 10, 0, 0, 0, time.Local).Unix()
	records := []db.UsageRecord{
		{Timestamp: day1, Provider: "ollama_cloud", Model: "deepseek-v4.1-flash:cloud", Client: "claude", InputTokens: 1000000, CachedInputTokens: 800000, OutputTokens: 100000},
		{Timestamp: day1 + 60, Provider: "custom_openrouter_si52g9", Model: "stealth/ox-alpha", Client: "claude", InputTokens: 10000, OutputTokens: 500},
		{Timestamp: day2, Provider: "ollama_cloud", Model: "muse-spark-1.2-free", Client: "codex", InputTokens: 50000, CachedInputTokens: 20000, OutputTokens: 1000},
	}
	report := computeCostReport(records, idx, cfg, costReportOptions{HasHourly: true, BucketMinutes: 60})

	if report.Total.Requests != 3 || report.Total.PricedRequests != 2 || report.Total.UnpricedRequests != 1 {
		t.Fatalf("total request counts = %+v, want 3 total / 2 priced / 1 unpriced", report.Total)
	}
	// deepseek cost: 0.2M*0.15 + 0.8M*0.003 + 0.1M*0.6 = 0.03 + 0.0024 + 0.06 = 0.0924
	// muse-spark-1.2-free is flagged free but estimated at ollama-cloud/muse-spark-1.2:
	// 0.03M*1.25 + 0.02M*0.15 + 0.001M*4.25 = 0.0375 + 0.003 + 0.00425 = 0.04475
	if !almostEqual(report.Total.TotalCost, 0.13715) {
		t.Fatalf("total cost = %v, want 0.13715", report.Total.TotalCost)
	}
	// cache savings: 0.8M*(0.15-0.003)=0.1176 plus 0.02M*(1.25-0.15)=0.022
	if !almostEqual(report.Total.CacheSavings, 0.1396) {
		t.Fatalf("cache savings = %v, want 0.1396", report.Total.CacheSavings)
	}
	if report.Total.FreeRequests != 1 || !almostEqual(report.Total.FreeCost, 0.04475) {
		t.Fatalf("free totals = %d / %v, want 1 / 0.04475", report.Total.FreeRequests, report.Total.FreeCost)
	}
	if len(report.ByModel) != 3 || report.ByModel[0].Model != "deepseek-v4.1-flash:cloud" {
		t.Fatalf("by_model order = %+v, want highest cost first", report.ByModel)
	}
	for _, m := range report.ByModel {
		if m.Model == "stealth/ox-alpha" && m.Priced {
			t.Fatalf("unpriced model marked priced: %+v", m)
		}
		if m.Model == "muse-spark-1.2-free" {
			if !m.Free || !m.Priced || m.PricingMatch != "free" || m.PricingProvider != "ollama-cloud" || !almostEqual(m.FreeCost, 0.04475) || !almostEqual(m.TotalCost, 0.04475) {
				t.Fatalf("free model aggregate = %+v, want free-flagged reference cost 0.04475", m)
			}
		}
	}
	if len(report.Daily) != 2 || len(report.Monthly) != 2 {
		t.Fatalf("daily/monthly points = %d/%d, want 2/2", len(report.Daily), len(report.Monthly))
	}
	if len(report.Hourly) != 2 || report.Hourly[0].Bucket > report.Hourly[1].Bucket {
		t.Fatalf("hourly points = %+v, want 2 ascending buckets", report.Hourly)
	}
	for _, c := range report.ByClient {
		if c.Client == "claude" && (c.Requests != 2 || c.UnpricedRequests != 1 || !almostEqual(c.TotalCost, 0.0924)) {
			t.Fatalf("client aggregate for claude = %+v", c)
		}
		if c.Client == "codex" && (c.FreeRequests != 1 || !almostEqual(c.FreeCost, 0.04475) || !almostEqual(c.TotalCost, 0.04475)) {
			t.Fatalf("client aggregate for codex = %+v", c)
		}
	}
}
