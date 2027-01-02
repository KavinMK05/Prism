import { useEffect, useState, useCallback, useRef, memo } from 'react';
import { format } from 'date-fns';
import { api } from '../api';
import { useTheme } from '../ThemeContext';
import { DateTimePicker } from '@/components/ui/date-time-picker';
import { Button } from '@/components/ui/button';
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@/components/ui/select';
import {
  Chart as ChartJS, CategoryScale, LinearScale, BarController, LineController,
  BarElement, PointElement, LineElement, Filler, Tooltip, Legend,
} from 'chart.js';
import { Bar, Line } from 'react-chartjs-2';

ChartJS.register(CategoryScale, LinearScale, BarController, LineController, BarElement, PointElement, LineElement, Filler, Tooltip, Legend);

type ModelFilterOption = { model: string; provider: string };
type FilterOpts = { providers: { id: string; name: string }[]; models: ModelFilterOption[]; clients: string[] };

type CostTotals = {
  requests: number;
  input_tokens: number;
  cached_input_tokens: number;
  output_tokens: number;
  input_cost: number;
  cache_read_cost: number;
  output_cost: number;
  total_cost: number;
  cache_savings: number;
  priced_requests: number;
  unpriced_requests: number;
  free_requests: number;
  free_cost: number;
};

type CostSeriesPoint = {
  date?: string;
  month?: string;
  bucket?: number;
  requests: number;
  input_cost: number;
  cache_read_cost: number;
  output_cost: number;
  total_cost: number;
};

type ModelCostRow = CostTotals & {
  model: string;
  provider: string;
  priced: boolean;
  free: boolean;
  pricing_match?: string;
  pricing_provider?: string;
  pricing_model?: string;
  pricing?: { input: number; output: number; cache_read: number; tiered?: boolean } | null;
};

type ClientCostRow = CostTotals & { client: string };

type CostReport = {
  currency: string;
  source: string;
  pricing_fetched_at: number;
  total: CostTotals;
  daily: CostSeriesPoint[];
  monthly: CostSeriesPoint[];
  hourly: CostSeriesPoint[];
  has_hourly: boolean;
  by_model: ModelCostRow[];
  by_client: ClientCostRow[];
};

function formatNumber(n: number): string {
  if (n >= 1000000) return (n / 1000000).toFixed(1) + 'M';
  if (n >= 1000) return (n / 1000).toFixed(1) + 'K';
  return String(n);
}

function formatUSD(n: number): string {
  if (!Number.isFinite(n) || n === 0) return '$0.00';
  const abs = Math.abs(n);
  if (abs < 0.0001) return (n < 0 ? '-<$0.0001' : '<$0.0001');
  if (abs < 0.01) return '$' + n.toFixed(4);
  if (abs < 1) return '$' + n.toFixed(3);
  return '$' + n.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

function formatRate(rate: number | undefined): string {
  if (rate == null) return '—';
  if (rate === 0) return '$0';
  if (rate < 0.001) return '<$0.001';
  const s = rate >= 1 ? rate.toFixed(2) : rate.toFixed(3);
  return '$' + s.replace(/\.?0+$/, '');
}

function fmtLocalDate(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

function fmtLocalDateTime(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}T${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`;
}

function parseStoredDate(s: string): Date | undefined {
  if (!s) return undefined;
  return s.includes('T') ? new Date(s) : new Date(s + 'T00:00:00');
}

const CostFilterBar = memo(function CostFilterBar({
  filterOpts, timeRange, onTimeRangeChange,
  filterProvider, setFilterProvider,
  filterModel, setFilterModel,
  filterClient, setFilterClient,
  showCustomDate, filterFrom, setFilterFrom, filterTo, setFilterTo,
  refreshAll,
}: {
  filterOpts: FilterOpts;
  timeRange: string;
  onTimeRangeChange: (val: string) => void;
  filterProvider: string;
  setFilterProvider: (v: string) => void;
  filterModel: string;
  setFilterModel: (v: string) => void;
  filterClient: string;
  setFilterClient: (v: string) => void;
  showCustomDate: boolean;
  filterFrom: string;
  setFilterFrom: (v: string) => void;
  filterTo: string;
  setFilterTo: (v: string) => void;
  refreshAll: () => void;
}) {
  const providerNames = new Map(filterOpts.providers.map(p => [p.id, p.name]));
  const modelGroups: Record<string, ModelFilterOption[]> = {};
  filterOpts.models.forEach((m) => {
    const group = m.provider || '__unknown__';
    if (!modelGroups[group]) modelGroups[group] = [];
    modelGroups[group].push(m);
  });

  return (
    <div className="flex flex-col gap-3 mb-5 items-center w-full">
      <div className="grid grid-cols-2 md:grid-cols-4 gap-3 w-full">
        <div className="flex flex-col gap-1.5"><div className="text-xs text-muted-foreground font-medium">Time Range</div>
          <Select value={timeRange} onValueChange={onTimeRangeChange}>
            <SelectTrigger className="w-full"><SelectValue placeholder="Time Range" /></SelectTrigger>
            <SelectContent>
              <SelectItem value="today">Today</SelectItem>
              <SelectItem value="1h">Last Hour</SelectItem>
              <SelectItem value="6h">Last 6 Hours</SelectItem>
              <SelectItem value="12h">Last 12 Hours</SelectItem>
              <SelectItem value="7">Last 7 Days</SelectItem>
              <SelectItem value="30">Last 30 Days</SelectItem>
              <SelectItem value="90">Last 90 Days</SelectItem>
              <SelectItem value="all">All Time</SelectItem>
              <SelectItem value="custom">Custom</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="flex flex-col gap-1.5"><div className="text-xs text-muted-foreground font-medium">Provider</div>
          <Select value={filterProvider} onValueChange={setFilterProvider}>
            <SelectTrigger className="w-full"><SelectValue placeholder="All Providers" /></SelectTrigger>
            <SelectContent>
              <SelectItem value="">All Providers</SelectItem>
              {filterOpts.providers.map((p) => <SelectItem key={p.id} value={p.id}>{p.name}</SelectItem>)}
            </SelectContent>
          </Select>
        </div>
        <div className="flex flex-col gap-1.5"><div className="text-xs text-muted-foreground font-medium">Model</div>
          <Select value={filterModel} onValueChange={setFilterModel}>
            <SelectTrigger className="w-full"><SelectValue placeholder="All Models" /></SelectTrigger>
            <SelectContent>
              <SelectItem value="">All Models</SelectItem>
              {Object.entries(modelGroups).map(([provider, models]) => (
                <SelectGroup key={provider}>
                  <SelectLabel>{provider === '__unknown__' ? 'Unknown Provider' : (providerNames.get(provider) || provider)}</SelectLabel>
                  {models.map((m) => <SelectItem key={`${m.provider}/${m.model}`} value={m.model}>{m.model}</SelectItem>)}
                </SelectGroup>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="flex flex-col gap-1.5"><div className="text-xs text-muted-foreground font-medium">Client</div>
          <Select value={filterClient} onValueChange={setFilterClient}>
            <SelectTrigger className="w-full"><SelectValue placeholder="All Clients" /></SelectTrigger>
            <SelectContent>
              <SelectItem value="">All Clients</SelectItem>
              {filterOpts.clients.map((c) => <SelectItem key={c} value={c}>{c}</SelectItem>)}
            </SelectContent>
          </Select>
        </div>
      </div>
      {showCustomDate && (
        <div className="flex gap-3 items-center w-full justify-between">
          <div className="flex gap-3 items-center">
            <div className="flex items-center gap-1.5"><div className="text-xs text-muted-foreground font-medium">From</div><DateTimePicker triggerClassName="w-[200px]" value={parseStoredDate(filterFrom)} onValueChange={(d) => setFilterFrom(d ? fmtLocalDateTime(d) : '')} /></div>
            <div className="flex items-center gap-1.5"><div className="text-xs text-muted-foreground font-medium">To</div><DateTimePicker triggerClassName="w-[200px]" value={parseStoredDate(filterTo)} onValueChange={(d) => setFilterTo(d ? fmtLocalDateTime(d) : '')} /></div>
          </div>
          <Button variant="outline" onClick={refreshAll} title="Refresh costs">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><polyline points="23 4 23 10 17 10"/><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/></svg>
          </Button>
        </div>
      )}
    </div>
  );
});

function modelPricingLabel(m: ModelCostRow): string {
  if (!m.priced) return 'No models.dev pricing found';
  if (m.free) {
    if (m.pricing_provider) return `Free model · estimated at ${m.pricing_provider}/${m.pricing_model}`;
    return 'Free model (no paid reference found, $0)';
  }
  switch (m.pricing_match) {
    case 'free': return 'Free tier model';
    case 'local': return 'Local/self-hosted provider ($0)';
    case 'global': return `Estimated using ${m.pricing_provider}/${m.pricing_model}`;
    default: return `Priced as ${m.pricing_provider}/${m.pricing_model}`;
  }
}

export default function CostPanel() {
  const { theme } = useTheme();
  const [data, setData] = useState<CostReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshingPricing, setRefreshingPricing] = useState(false);
  const [showPricingNotes, setShowPricingNotes] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [filterOpts, setFilterOpts] = useState<FilterOpts>({ providers: [], models: [], clients: [] });
  const [timeRange, setTimeRange] = useState('7');
  const [showCustomDate, setShowCustomDate] = useState(false);
  const [filterFrom, setFilterFrom] = useState('');
  const [filterTo, setFilterTo] = useState('');
  const [filterProvider, setFilterProvider] = useState('');
  const [filterModel, setFilterModel] = useState('');
  const [filterClient, setFilterClient] = useState('');
  const costInterval = useRef<ReturnType<typeof setInterval> | null>(null);

  const chartTheme = {
    grid: theme === 'dark' ? 'rgba(255,255,255,0.06)' : 'rgba(0,0,0,0.06)',
    text: theme === 'dark' ? '#a3a3a3' : '#737373',
  };

  const loadCosts = useCallback(async (refreshPricing = false) => {
    try {
      const qs = new URLSearchParams({ from: filterFrom, to: filterTo, provider: filterProvider, model: filterModel, client: filterClient });
      if (refreshPricing) qs.set('refresh', '1');
      const res: CostReport = await api('/cost?' + qs.toString());
      setData(res);
      setError(null);
    } catch (e) {
      setError((e as Error).message || 'Failed to load cost data');
    } finally {
      setLoading(false);
      if (refreshPricing) setRefreshingPricing(false);
    }
  }, [filterFrom, filterTo, filterProvider, filterModel, filterClient]);

  const loadFilterOpts = useCallback(async () => {
    try {
      const opts = await api('/stats/filters');
      setFilterOpts({ providers: opts.providers || [], models: opts.models || [], clients: opts.clients || [] });
    } catch { /* ignore */ }
  }, []);

  useEffect(() => {
    const now = new Date();
    const sevenDaysAgo = new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000);
    setFilterFrom(fmtLocalDate(sevenDaysAgo));
    setFilterTo(fmtLocalDate(now));
  }, []);

  useEffect(() => {
    if (!filterFrom || !filterTo) return;
    setLoading(true);
    loadCosts();
    loadFilterOpts();
    costInterval.current = setInterval(() => loadCosts(), 15000);
    return () => { if (costInterval.current) clearInterval(costInterval.current); };
  }, [loadCosts, loadFilterOpts, filterFrom, filterTo]);

  const onTimeRangeChange = useCallback((val: string) => {
    setTimeRange(val);
    if (val === 'custom') { setShowCustomDate(true); return; }
    setShowCustomDate(false);
    const now = new Date();
    let fromStr: string, toStr: string;
    switch (val) {
      case 'today':
        fromStr = fmtLocalDateTime(new Date(now.getFullYear(), now.getMonth(), now.getDate(), 0, 0));
        toStr = fmtLocalDateTime(now);
        break;
      case '1h':
        fromStr = fmtLocalDateTime(new Date(now.getTime() - 60 * 60 * 1000));
        toStr = fmtLocalDateTime(now);
        break;
      case '6h':
        fromStr = fmtLocalDateTime(new Date(now.getTime() - 6 * 60 * 60 * 1000));
        toStr = fmtLocalDateTime(now);
        break;
      case '12h':
        fromStr = fmtLocalDateTime(new Date(now.getTime() - 12 * 60 * 60 * 1000));
        toStr = fmtLocalDateTime(now);
        break;
      case 'all':
        fromStr = '1970-01-01';
        toStr = fmtLocalDate(now);
        break;
      default: {
        const days = parseInt(val, 10);
        fromStr = fmtLocalDate(new Date(now.getTime() - days * 24 * 60 * 60 * 1000));
        toStr = fmtLocalDate(now);
      }
    }
    setFilterFrom(fromStr);
    setFilterTo(toStr);
  }, []);

  const refreshAll = useCallback(() => { loadCosts(); loadFilterOpts(); }, [loadCosts, loadFilterOpts]);

  const refreshPricingData = async () => {
    setRefreshingPricing(true);
    await loadCosts(true);
  };

  const total = data?.total;
  const daily = data?.daily || [];
  const monthly = data?.monthly || [];
  const hourly = data?.hourly || [];
  const byModel = data?.by_model || [];
  const byClient = data?.by_client || [];
  const isHourly = !!data?.has_hourly;
  const providerNameMap: Record<string, string> = {};
  (filterOpts.providers || []).forEach((p) => { providerNameMap[p.id] = p.name; });

  const cacheHitRate = total && total.input_tokens > 0 ? (total.cached_input_tokens / total.input_tokens) * 100 : 0;
  const avgCostPerRequest = total && total.requests > 0 ? total.total_cost / total.requests : 0;
  const clientTotalCost = byClient.reduce((s, c) => s + c.total_cost, 0);

  const costDatasets = (points: CostSeriesPoint[]) => [
    { label: 'Input', data: points.map(p => p.input_cost), backgroundColor: 'rgba(139,92,246,0.65)', borderColor: '#8b5cf6', borderWidth: 1, borderRadius: 4, barPercentage: 0.65 },
    { label: 'Cache Read', data: points.map(p => p.cache_read_cost), backgroundColor: 'rgba(34,197,94,0.65)', borderColor: '#22c55e', borderWidth: 1, borderRadius: 4, barPercentage: 0.65 },
    { label: 'Output', data: points.map(p => p.output_cost), backgroundColor: 'rgba(245,158,11,0.65)', borderColor: '#f59e0b', borderWidth: 1, borderRadius: 4, barPercentage: 0.65 },
  ];

  const barOptions = (maxTicks: number) => ({
    responsive: true,
    maintainAspectRatio: false,
    plugins: {
      legend: { display: true, labels: { color: chartTheme.text, boxWidth: 12, boxHeight: 12, font: { size: 11 } } },
      tooltip: {
        mode: 'index' as const,
        intersect: false,
        callbacks: {
          footer: (items: any[]) => 'Total: ' + formatUSD(items.reduce((s: number, i: any) => s + (i.parsed?.y || 0), 0)),
          label: (ctx: any) => `${ctx.dataset.label}: ${formatUSD(ctx.parsed?.y || 0)}`,
        },
      },
    },
    scales: {
      x: { stacked: true, grid: { display: false }, ticks: { color: chartTheme.text, font: { size: 11 }, maxTicksLimit: maxTicks } },
      y: { stacked: true, grid: { color: chartTheme.grid }, ticks: { color: chartTheme.text, font: { size: 11 }, maxTicksLimit: 6, callback: (v: any) => formatUSD(Number(v)) } },
    },
  });

  return (
    <>
      <CostFilterBar
        filterOpts={filterOpts}
        timeRange={timeRange}
        onTimeRangeChange={onTimeRangeChange}
        filterProvider={filterProvider}
        setFilterProvider={setFilterProvider}
        filterModel={filterModel}
        setFilterModel={setFilterModel}
        filterClient={filterClient}
        setFilterClient={setFilterClient}
        showCustomDate={showCustomDate}
        filterFrom={filterFrom}
        setFilterFrom={setFilterFrom}
        filterTo={filterTo}
        setFilterTo={setFilterTo}
        refreshAll={refreshAll}
      />

      {error && (
        <div className="mb-5 rounded-xl border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm text-foreground flex items-center justify-between gap-4">
          <span>Couldn&apos;t load cost data: {error}</span>
          <Button variant="outline" size="sm" onClick={refreshAll}>Retry</Button>
        </div>
      )}

      {loading && !data ? (
        <div className="rounded-xl border border-border bg-card p-10 text-center text-sm text-muted-foreground">
          Loading token usage and fetching model pricing from models.dev…
        </div>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {/* Summary cards */}
          <div className="col-span-1 lg:col-span-2 grid grid-cols-2 lg:grid-cols-5 gap-3">
            <div className="rounded-xl border border-border bg-card p-5">
              <div className="text-xs font-medium text-muted-foreground">Estimated Total Cost</div>
              <div className="text-2xl font-bold text-foreground tracking-tight mt-2">{formatUSD(total?.total_cost || 0)}</div>
              <div className="text-[11px] text-muted-foreground mt-1.5">{formatNumber(total?.requests || 0)} requests · {formatUSD(avgCostPerRequest)} avg</div>
            </div>
            <div className="rounded-xl border border-border bg-card p-5">
              <div className="text-xs font-medium text-muted-foreground">Input Cost</div>
              <div className="text-2xl font-bold tracking-tight mt-2 text-purple-500">{formatUSD(total?.input_cost || 0)}</div>
              <div className="text-[11px] text-muted-foreground mt-1.5">{formatNumber(Math.max(0, (total?.input_tokens || 0) - (total?.cached_input_tokens || 0)))} non-cached in</div>
            </div>
            <div className="rounded-xl border border-border bg-card p-5">
              <div className="text-xs font-medium text-muted-foreground">Cache Read Cost</div>
              <div className="text-2xl font-bold tracking-tight mt-2 text-green-500">{formatUSD(total?.cache_read_cost || 0)}</div>
              <div className="text-[11px] text-muted-foreground mt-1.5">{cacheHitRate.toFixed(1)}% of input cached</div>
            </div>
            <div className="rounded-xl border border-border bg-card p-5">
              <div className="text-xs font-medium text-muted-foreground">Output Cost</div>
              <div className="text-2xl font-bold tracking-tight mt-2 text-amber-500">{formatUSD(total?.output_cost || 0)}</div>
              <div className="text-[11px] text-muted-foreground mt-1.5">{formatNumber(total?.output_tokens || 0)} output tokens</div>
            </div>
            <div className="rounded-xl border border-border bg-card p-5 col-span-2 lg:col-span-1">
              <div className="text-xs font-medium text-muted-foreground">Cache Savings</div>
              <div className="text-2xl font-bold tracking-tight mt-2 text-emerald-500">{formatUSD(total?.cache_savings || 0)}</div>
              <div className="text-[11px] text-muted-foreground mt-1.5">{formatNumber(total?.cached_input_tokens || 0)} cached tokens</div>
            </div>
          </div>

          {(total?.unpriced_requests || 0) > 0 && (
            <div className="col-span-1 lg:col-span-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-4 py-2.5 text-xs text-amber-700 dark:text-amber-300">
              {formatNumber(total?.unpriced_requests || 0)} of {formatNumber(total?.requests || 0)} requests ran on models without models.dev pricing. They are counted in token totals but add $0 to the estimated costs below.
            </div>
          )}

          {(total?.free_requests || 0) > 0 && (
            <div className="col-span-1 lg:col-span-2 rounded-lg border border-sky-500/30 bg-sky-500/10 px-4 py-2.5 text-xs text-sky-700 dark:text-sky-300">
              {formatNumber(total?.free_requests || 0)} free-model request{(total?.free_requests || 0) === 1 ? '' : 's'} flagged free. They are included in the estimate above at the most popular paid rate for the same model (est. {formatUSD(total?.free_cost || 0)}) and marked Free in the table below.
            </div>
          )}

          {/* Cost over time */}
          {isHourly ? (
            <div className="rounded-xl border border-border bg-card p-6 col-span-1 lg:col-span-2">
              <div className="flex items-center justify-between mb-3"><span className="text-[13px] font-semibold text-foreground">Cost Per Hour</span></div>
              <div className="text-2xl font-bold text-foreground tracking-tight leading-tight mb-3">{formatUSD(hourly.reduce((s, d) => s + d.total_cost, 0))}<span className="text-xs font-medium text-muted-foreground ml-1.5">Total</span></div>
              <div className="relative h-[220px] w-full"><Bar data={{ labels: hourly.map(d => format(new Date((d.bucket || 0) * 1000), 'HH:mm')), datasets: costDatasets(hourly) }} options={barOptions(12)} /></div>
            </div>
          ) : (
            <>
              <div className="rounded-xl border border-border bg-card p-6">
                <div className="flex items-center justify-between mb-3"><span className="text-[13px] font-semibold text-foreground">Cost Per Day</span></div>
                <div className="text-2xl font-bold text-foreground tracking-tight leading-tight mb-3">{formatUSD(daily.reduce((s, d) => s + d.total_cost, 0))}<span className="text-xs font-medium text-muted-foreground ml-1.5">Total</span></div>
                <div className="relative h-[220px] w-full"><Bar data={{ labels: daily.map(d => (d.date || '').slice(5)), datasets: costDatasets(daily) }} options={barOptions(10)} /></div>
              </div>

              <div className="rounded-xl border border-border bg-card p-6">
                <div className="flex items-center justify-between mb-3"><span className="text-[13px] font-semibold text-foreground">Cost Per Month</span></div>
                <div className="text-2xl font-bold text-foreground tracking-tight leading-tight mb-3">{formatUSD(monthly.reduce((s, d) => s + d.total_cost, 0))}<span className="text-xs font-medium text-muted-foreground ml-1.5">Total</span></div>
                <div className="relative h-[220px] w-full">
                  <Line
                    data={{ labels: monthly.map(d => d.month), datasets: [{ label: 'Total Cost', data: monthly.map(d => d.total_cost), fill: true, backgroundColor: 'rgba(139,92,246,0.12)', borderColor: '#8b5cf6', borderWidth: 2, pointBackgroundColor: '#8b5cf6', pointRadius: 3, pointHoverRadius: 5, tension: 0.4 }] }}
                    options={{
                      responsive: true,
                      maintainAspectRatio: false,
                      plugins: {
                        legend: { display: false },
                        tooltip: { mode: 'index', intersect: false, callbacks: { label: (ctx: any) => 'Total: ' + formatUSD(ctx.parsed?.y || 0) } },
                      },
                      scales: {
                        x: { grid: { display: false }, ticks: { color: chartTheme.text, font: { size: 11 } } },
                        y: { grid: { color: chartTheme.grid }, ticks: { color: chartTheme.text, font: { size: 11 }, maxTicksLimit: 6, callback: (v: any) => formatUSD(Number(v)) } },
                      },
                    }}
                  />
                </div>
              </div>
            </>
          )}

          {/* Cost by Model */}
          <div className="rounded-xl border border-border bg-card p-6 col-span-1 lg:col-span-2 overflow-x-auto">
            <div className="mb-4">
              <div className="text-sm font-semibold text-foreground tracking-tight">Cost by Model</div>
              <div className="text-xs text-muted-foreground mt-1">Token usage priced with models.dev input, output and cache-read rates per 1M tokens.</div>
            </div>
            {byModel.length === 0 ? (
              <div className="text-muted-foreground text-[13px] italic">No data in this range.</div>
            ) : (
              <table className="w-full border-collapse text-[13px]">
                <thead>
                  <tr className="text-left text-xs text-muted-foreground">
                    <th className="py-2.5 pr-3 font-medium border-b border-border">Model</th>
                    <th className="py-2.5 px-3 font-medium border-b border-border">Provider</th>
                    <th className="py-2.5 px-3 font-medium border-b border-border text-right">Requests</th>
                    <th className="py-2.5 px-3 font-medium border-b border-border text-right">Tokens (in / cached / out)</th>
                    <th className="py-2.5 px-3 font-medium border-b border-border text-right">Input $</th>
                    <th className="py-2.5 px-3 font-medium border-b border-border text-right">Cache $</th>
                    <th className="py-2.5 px-3 font-medium border-b border-border text-right">Output $</th>
                    <th className="py-2.5 px-3 font-medium border-b border-border text-right">Total</th>
                    <th className="py-2.5 pl-3 font-medium border-b border-border text-right whitespace-nowrap">Rates /1M (in / out / cache)</th>
                  </tr>
                </thead>
                <tbody>
                  {byModel.map((m, i) => (
                    <tr key={`${m.provider}/${m.model}/${i}`} className="border-b border-border last:border-b-0">
                      <td className="py-3 pr-3 align-top">
                        <div className="font-medium text-foreground break-all">
                          {m.model}
                          {m.free && <span className="ml-2 inline-flex items-center rounded-full border border-sky-500/40 bg-sky-500/10 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-sky-600 dark:text-sky-400 align-middle">Free</span>}
                        </div>
                        <div className={`text-[11px] mt-0.5 ${m.priced ? 'text-muted-foreground' : 'text-amber-600 dark:text-amber-400'}`}>
                          {modelPricingLabel(m)}
                        </div>
                      </td>
                      <td className="py-3 px-3 align-top text-muted-foreground whitespace-nowrap">{providerNameMap[m.provider] || m.provider}</td>
                      <td className="py-3 px-3 align-top text-right tabular-nums">{formatNumber(m.requests)}</td>
                      <td className="py-3 px-3 align-top text-right tabular-nums text-xs whitespace-nowrap">
                        {formatNumber(m.input_tokens)} <span className="text-muted-foreground">/</span> <span className="text-green-500">{formatNumber(m.cached_input_tokens)}</span> <span className="text-muted-foreground">/</span> {formatNumber(m.output_tokens)}
                      </td>
                      <td className="py-3 px-3 align-top text-right tabular-nums">{formatUSD(m.input_cost)}</td>
                      <td className="py-3 px-3 align-top text-right tabular-nums text-green-600 dark:text-green-400">{formatUSD(m.cache_read_cost)}</td>
                      <td className="py-3 px-3 align-top text-right tabular-nums">{formatUSD(m.output_cost)}</td>
                      <td className="py-3 px-3 align-top text-right tabular-nums font-semibold whitespace-nowrap">
                        {m.priced ? formatUSD(m.total_cost) : <span className="text-amber-600 dark:text-amber-400" title="Pricing unavailable">N/A</span>}
                      </td>
                      <td className="py-3 pl-3 align-top text-right tabular-nums text-xs text-muted-foreground whitespace-nowrap">
                        {m.pricing ? `${formatRate(m.pricing.input)} / ${formatRate(m.pricing.output)} / ${formatRate(m.pricing.cache_read)}${m.pricing.tiered ? '*' : ''}` : '—'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            {byModel.some(m => m.pricing?.tiered) && (
              <div className="text-[11px] text-muted-foreground mt-3">* Context-size tiers apply: requests above the provider&apos;s context threshold are billed at the tier&apos;s rates.</div>
            )}
          </div>

          {/* Cost by Client */}
          <div className="rounded-xl border border-border bg-card p-6 col-span-1 lg:col-span-2">
            <div className="text-sm font-semibold text-foreground tracking-tight mb-4">Cost by Client</div>
            {byClient.length === 0 ? (
              <div className="text-muted-foreground text-[13px] italic">No data in this range.</div>
            ) : (
              <div className="flex flex-col">
                <div className="grid grid-cols-[1.5fr_1fr_1fr_1fr] gap-3 py-2 text-[11px] text-muted-foreground font-medium border-b border-border">
                  <div>Client</div><div className="text-right">Requests</div><div className="text-right">Total Cost</div><div className="text-right">% of Cost</div>
                </div>
                {byClient.map((c) => {
                  const pct = clientTotalCost > 0 ? (c.total_cost / clientTotalCost) * 100 : 0;
                  return (
                    <div key={c.client} className="grid grid-cols-[1.5fr_1fr_1fr_1fr] gap-3 py-2.5 border-b border-border last:border-b-0 items-center">
                      <div className="text-[13px] font-medium text-foreground truncate" title={c.client}>{c.client}</div>
                      <div className="text-[13px] text-right tabular-nums">{formatNumber(c.requests)}</div>
                      <div className="text-[13px] font-semibold text-right tabular-nums">{formatUSD(c.total_cost)}</div>
                      <div className="text-right">
                        <div className="text-[13px] tabular-nums">{clientTotalCost > 0 ? pct.toFixed(1) + '%' : '—'}</div>
                        <div className="w-full h-1 bg-muted rounded-sm overflow-hidden mt-1"><div className="h-full bg-purple-500 rounded-sm" style={{ width: `${Math.min(100, pct)}%` }} /></div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* Pricing source (compact footer; notes expand on demand) */}
          <div className="rounded-xl border border-border bg-card px-4 py-2.5 col-span-1 lg:col-span-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted-foreground min-w-0">
                <span className="font-semibold text-foreground">Pricing</span>
                <span>from <a href="https://models.dev" target="_blank" rel="noreferrer" className="text-purple-500 hover:underline">models.dev</a> · USD / 1M tokens</span>
                {data?.pricing_fetched_at ? (
                  <>
                    <span className="text-border hidden sm:inline">•</span>
                    <span>Updated {new Date(data.pricing_fetched_at * 1000).toLocaleString()}</span>
                  </>
                ) : null}
                <button
                  type="button"
                  onClick={() => setShowPricingNotes((v) => !v)}
                  className="text-purple-500 hover:underline cursor-pointer"
                  aria-expanded={showPricingNotes}
                >
                  {showPricingNotes ? 'Hide notes' : 'Notes'}
                </button>
              </div>
              <Button variant="outline" size="sm" onClick={refreshPricingData} disabled={refreshingPricing} className="shrink-0">
                {refreshingPricing ? 'Refreshing…' : 'Refresh Pricing'}
              </Button>
            </div>
            {showPricingNotes && (
              <div className="mt-2 pt-2 border-t border-border text-[11px] text-muted-foreground leading-relaxed max-w-3xl">
                Rates are applied to stored token usage. Cached input tokens use each model&apos;s cache-read rate when published (otherwise the regular input rate). Models marked free (<code>:free</code> / <code>-free</code> or a $0 catalog listing) stay flagged free but are estimated at the provider&apos;s paid sibling or the most popular paid rate for the same model across providers, falling back to $0 when no paid reference exists. Historical costs use current rates and may differ from invoices. Codex OAuth usage is shown at equivalent OpenAI API rates; subscription fees are not included. Local providers cost $0.
              </div>
            )}
          </div>
        </div>
      )}
    </>
  );
}
