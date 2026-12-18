<script lang="ts">
  import {
    type AuthState,
    type ClickSummary,
    type ClickEvent,
    type TimingStats,
    type LinkHealthResult,
    fetchClickSummary,
    fetchRecentClicks,
    fetchTimingStats,
    fetchLinkHealth,
  } from "../lib/api";
  import { connectSSE } from "../lib/sse";

  let { auth }: { auth: AuthState | null } = $props();

  let summary = $state<ClickSummary | null>(null);
  let clicks = $state<ClickEvent[]>([]);
  let timing = $state<TimingStats | null>(null);
  let linkHealth = $state<LinkHealthResult[]>([]);
  let loading = $state(true);
  let sseConnected = $state(false);
  let newClickIds = $state<Set<number>>(new Set());

  function relativeTime(iso: string): string {
    const diff = Date.now() - new Date(iso).getTime();
    const secs = Math.floor(diff / 1000);
    if (secs < 5) return "just now";
    if (secs < 60) return `${secs}s ago`;
    const mins = Math.floor(secs / 60);
    if (mins < 60) return `${mins}m ago`;
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return `${hrs}h ago`;
    const days = Math.floor(hrs / 24);
    if (days < 30) return `${days}d ago`;
    return new Date(iso).toLocaleDateString();
  }

  function shortenUA(ua: string): string {
    if (!ua) return "";
    if (ua.includes("bot") || ua.includes("Bot")) return "Bot";
    if (ua.includes("Chrome") && !ua.includes("Edg")) return "Chrome";
    if (ua.includes("Edg")) return "Edge";
    if (ua.includes("Firefox")) return "Firefox";
    if (ua.includes("Safari") && !ua.includes("Chrome")) return "Safari";
    if (ua.includes("curl")) return "curl";
    return ua.length > 20 ? ua.slice(0, 20) + "…" : ua;
  }

  function shortenRef(ref: string): string {
    if (!ref || ref === "(direct)") return "(direct)";
    try {
      return new URL(ref).hostname;
    } catch {
      return ref.length > 30 ? ref.slice(0, 30) + "…" : ref;
    }
  }

  function shortenRoute(route: string): string {
    return route.replace(/^(GET|POST|PUT|DELETE|OPTIONS)\s+/, "").replace(/^\/api\/v1\//, "");
  }

  function truncateTarget(s: string, len = 35): string {
    try {
      const u = new URL(s);
      const display = u.hostname + u.pathname;
      return display.length > len ? display.slice(0, len) + "…" : display;
    } catch {
      return s.length > len ? s.slice(0, len) + "…" : s;
    }
  }

  function latencyClass(ms: number, threshold: "p95" | "p99"): string {
    if (threshold === "p95") {
      if (ms > 500) return "latency-bad";
      if (ms > 100) return "latency-warn";
    } else {
      if (ms > 1000) return "latency-bad";
      if (ms > 300) return "latency-warn";
    }
    return "";
  }

  async function loadInitial() {
    try {
      const [s, c] = await Promise.all([
        fetchClickSummary(),
        fetchRecentClicks(50),
      ]);
      summary = s;
      clicks = c;
    } catch {}
    loading = false;
  }

  async function loadTiming() {
    try {
      timing = await fetchTimingStats();
    } catch {}
  }

  async function loadHealth() {
    try {
      linkHealth = await fetchLinkHealth();
    } catch {}
  }

  $effect(() => {
    loadInitial();
    loadTiming();
    loadHealth();

    const timingTimer = setInterval(loadTiming, 30_000);
    const healthTimer = setInterval(loadHealth, 60_000);
    const summaryTimer = setInterval(() => {
      if (document.visibilityState === "visible") loadInitial();
    }, 30_000);

    const disconnect = connectSSE(
      (evt) => {
        if (evt.type === "click" && summary) {
          summary = {
            ...summary,
            totalClicks: summary.totalClicks + 1,
            today: summary.today + 1,
            thisWeek: summary.thisWeek + 1,
          };
          const click: ClickEvent = {
            id: Date.now(),
            slug: evt.data.slug ?? "",
            clickedAt: evt.data.clickedAt ?? new Date().toISOString(),
            referrer: evt.data.referrer,
            country: evt.data.country,
            ua: evt.data.ua,
            target: evt.data.target,
          };
          newClickIds = new Set([click.id, ...newClickIds]);
          clicks = [click, ...clicks].slice(0, 50);
          setTimeout(() => {
            newClickIds = new Set([...newClickIds].filter((id) => id !== click.id));
          }, 2000);
        }
        if (evt.type === "health") {
          const h = evt.data as LinkHealthResult;
          linkHealth = linkHealth.map((lh) =>
            lh.slug === h.slug ? h : lh,
          );
        }
      },
      (connected) => {
        sseConnected = connected;
      },
    );

    return () => {
      clearInterval(timingTimer);
      clearInterval(healthTimer);
      clearInterval(summaryTimer);
      disconnect();
    };
  });

  const maxDayCount = $derived(
    summary ? Math.max(1, ...summary.clicksByDay.map((d) => d.count)) : 1,
  );
  const maxRefCount = $derived(
    summary && summary.topReferrers.length > 0
      ? summary.topReferrers[0].count
      : 1,
  );
  const sortedRoutes = $derived(
    timing
      ? Object.entries(timing).sort((a, b) => b[1].count - a[1].count)
      : [],
  );
  const healthyCount = $derived(linkHealth.filter((h) => h.healthy).length);
  const unhealthyCount = $derived(linkHealth.filter((h) => !h.healthy).length);
</script>

<div class="analytics">
  <!-- Header -->
  <div class="live-header">
    <h2>Live Analytics</h2>
    <div class="live-indicator" class:connected={sseConnected}>
      <span class="live-dot"></span>
      {sseConnected ? "Live" : "Reconnecting…"}
    </div>
  </div>

  {#if loading}
    <p class="muted">Loading analytics…</p>
  {:else if !summary}
    <p class="muted">Could not load analytics.</p>
  {:else}
    <!-- Summary cards -->
    <div class="stats-row">
      <div class="stat-card card">
        <div class="stat-value">{summary.totalClicks.toLocaleString()}</div>
        <div class="stat-label">Total Clicks</div>
      </div>
      <div class="stat-card card">
        <div class="stat-value">{summary.today.toLocaleString()}</div>
        <div class="stat-label">Today</div>
      </div>
      <div class="stat-card card">
        <div class="stat-value">{summary.thisWeek.toLocaleString()}</div>
        <div class="stat-label">This Week</div>
      </div>
      <div class="stat-card card">
        <div class="stat-value">{summary.uniqueVisitors.toLocaleString()}</div>
        <div class="stat-label">Unique Visitors</div>
      </div>
    </div>

    <div class="two-col">
      <div class="left-col">
        <!-- Live Click Feed -->
        <div class="card">
          <div class="spread" style="margin-bottom:0.75rem">
            <h3>Live Click Feed</h3>
            <span class="chip">{clicks.length} recent</span>
          </div>
          {#if clicks.length === 0}
            <p class="muted small">No clicks recorded yet. Clicks will appear here in real-time.</p>
          {:else}
            <div class="clicks-list">
              {#each clicks as click (click.id)}
                <div class="click-item" class:click-new={newClickIds.has(click.id)}>
                  <div class="click-main">
                    <div class="click-slug-row">
                      <span class="mono click-slug">/{click.slug}</span>
                      {#if click.target}
                        <span class="click-arrow">→</span>
                        <a href={click.target} target="_blank" rel="noopener" class="click-target small" title={click.target}>{truncateTarget(click.target, 40)}</a>
                      {/if}
                    </div>
                    <span class="muted small">{relativeTime(click.clickedAt)}</span>
                  </div>
                  <div class="click-meta">
                    {#if click.country}
                      <span class="chip chip-country">{click.country}</span>
                    {/if}
                    {#if click.referrer && click.referrer !== "(direct)"}
                      <a href={click.referrer} target="_blank" rel="noopener" class="chip chip-ref chip-ref-link" title={click.referrer}>{shortenRef(click.referrer)}</a>
                    {:else}
                      <span class="chip chip-ref">(direct)</span>
                    {/if}
                    {#if click.ua}
                      <span class="muted small">{shortenUA(click.ua)}</span>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <!-- Clicks by day chart -->
        <div class="card">
          <h3 style="margin-bottom:0.75rem">Clicks (Last 30 Days)</h3>
          {#if summary.clicksByDay.length === 0}
            <p class="muted small">No click data yet.</p>
          {:else}
            <div class="day-chart">
              {#each summary.clicksByDay as day (day.day)}
                <div class="day-bar-wrap" title="{day.day}: {day.count} clicks">
                  <div
                    class="day-bar"
                    style="height:{Math.max(2, (day.count / maxDayCount) * 100)}%"
                  ></div>
                  <span class="day-label">{day.day.slice(5)}</span>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>

      <div class="right-col">
        <!-- API Performance -->
        <div class="card">
          <h3 style="margin-bottom:0.75rem">API Performance</h3>
          {#if sortedRoutes.length === 0}
            <p class="muted small">No timing data yet. Performance metrics appear after the first requests.</p>
          {:else}
            <div class="timing-table">
              <div class="timing-header">
                <span>Route</span>
                <span class="mono">p50</span>
                <span class="mono">p95</span>
                <span class="mono">p99</span>
                <span class="mono">Reqs</span>
              </div>
              {#each sortedRoutes as [route, stats] (route)}
                <div class="timing-row">
                  <span class="timing-route small">{shortenRoute(route)}</span>
                  <span class="mono small">{stats.p50.toFixed(0)}ms</span>
                  <span class="mono small {latencyClass(stats.p95, 'p95')}">{stats.p95.toFixed(0)}ms</span>
                  <span class="mono small {latencyClass(stats.p99, 'p99')}">{stats.p99.toFixed(0)}ms</span>
                  <span class="mono small muted">{stats.count}</span>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <!-- Link Health -->
        <div class="card">
          <div class="spread" style="margin-bottom:0.75rem">
            <h3>Link Health</h3>
            {#if linkHealth.length > 0}
              <div class="health-summary">
                {#if healthyCount > 0}
                  <span class="chip chip-healthy">{healthyCount} up</span>
                {/if}
                {#if unhealthyCount > 0}
                  <span class="chip chip-unhealthy">{unhealthyCount} down</span>
                {/if}
              </div>
            {/if}
          </div>
          {#if linkHealth.length === 0}
            <p class="muted small">No health data yet. Health checks run automatically.</p>
          {:else}
            <div class="health-list">
              {#each linkHealth as lh (lh.slug)}
                <div class="health-item">
                  <div class="health-status-dot" class:healthy={lh.healthy} class:unhealthy={!lh.healthy}></div>
                  <div class="health-info">
                    <div class="health-top">
                      <span class="mono small" style="color:var(--accent)">/{lh.slug}</span>
                      <span class="mono small {lh.healthy ? '' : 'latency-bad'}">{lh.latency}ms</span>
                    </div>
                    <div class="health-bottom">
                      <span class="muted small">{truncateTarget(lh.target)}</span>
                      {#if lh.checkedAt}
                        <span class="muted small">{relativeTime(lh.checkedAt)}</span>
                      {/if}
                    </div>
                    {#if lh.error}
                      <div class="health-error small">{lh.error}</div>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <!-- Top referrers -->
        <div class="card">
          <h3 style="margin-bottom:0.75rem">Top Referrers</h3>
          {#if summary.topReferrers.length === 0}
            <p class="muted small">No referrer data yet.</p>
          {:else}
            <div class="ref-list">
              {#each summary.topReferrers as ref (ref.referrer)}
                <div class="ref-item">
                  <div class="ref-info">
                    {#if ref.referrer && ref.referrer !== "(direct)"}
                      <a href={ref.referrer} target="_blank" rel="noopener" class="ref-link small" title={ref.referrer}>{shortenRef(ref.referrer)}</a>
                    {:else}
                      <span class="small">(direct)</span>
                    {/if}
                    <span class="muted small">{ref.count}</span>
                  </div>
                  <div class="ref-bar-bg">
                    <div
                      class="ref-bar-fill"
                      style="width:{Math.max(2, (ref.count / maxRefCount) * 100)}%"
                    ></div>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </div>

        <!-- Top countries -->
        <div class="card">
          <h3 style="margin-bottom:0.75rem">Top Countries</h3>
          {#if summary.topCountries.length === 0}
            <p class="muted small">No country data yet.</p>
          {:else}
            <div class="country-list">
              {#each summary.topCountries as cnt (cnt.country)}
                <div class="country-item">
                  <span class="small">{cnt.country}</span>
                  <span class="mono small">{cnt.count}</span>
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    </div>
  {/if}
</div>

<style>
  .analytics {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  /* Live header */
  .live-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .live-header h2 {
    margin: 0;
  }
  .live-indicator {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.78rem;
    font-weight: 600;
    color: var(--fg-muted);
    padding: 0.25rem 0.65rem;
    border-radius: 999px;
    background: var(--bg-card);
    border: 1px solid var(--border);
  }
  .live-indicator.connected {
    color: var(--success);
    border-color: color-mix(in srgb, var(--success) 30%, transparent);
    background: color-mix(in srgb, var(--success) 6%, var(--bg-card));
  }
  .live-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  .live-indicator.connected .live-dot {
    background: var(--success);
    animation: pulse 2s ease-in-out infinite;
  }
  @keyframes pulse {
    0%, 100% { opacity: 1; box-shadow: 0 0 0 0 var(--success); }
    50% { opacity: 0.7; box-shadow: 0 0 0 4px transparent; }
  }

  /* Stats row */
  .stats-row {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 0.75rem;
  }
  .stat-card {
    text-align: center;
    padding: 1rem 0.5rem;
  }
  .stat-value {
    font-size: 1.75rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    line-height: 1.2;
  }
  .stat-label {
    font-size: 0.78rem;
    color: var(--fg-muted);
    margin-top: 0.25rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  /* Layout */
  .two-col {
    display: grid;
    grid-template-columns: 1.4fr 1fr;
    gap: 0.75rem;
    align-items: start;
  }
  .left-col, .right-col {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .spread {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  /* Live click feed */
  .clicks-list {
    display: flex;
    flex-direction: column;
    max-height: 400px;
    overflow-y: auto;
  }
  .click-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.4rem 0;
    border-bottom: 1px solid var(--border);
    gap: 0.5rem;
    transition: background 0.3s ease;
  }
  .click-item:last-child {
    border-bottom: none;
  }
  .click-item.click-new {
    animation: slideIn 0.3s ease-out;
    background: color-mix(in srgb, var(--accent) 8%, transparent);
  }
  @keyframes slideIn {
    from {
      opacity: 0;
      transform: translateY(-8px);
    }
    to {
      opacity: 1;
      transform: translateY(0);
    }
  }
  .click-main {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
    min-width: 0;
    flex: 1;
  }
  .click-slug-row {
    display: flex;
    align-items: baseline;
    gap: 0.3rem;
    min-width: 0;
  }
  .click-slug {
    color: var(--accent);
    font-size: 0.85rem;
    flex-shrink: 0;
  }
  .click-arrow {
    color: var(--fg-muted);
    font-size: 0.75rem;
    flex-shrink: 0;
  }
  .click-target {
    color: var(--fg-muted);
    text-decoration: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .click-target:hover {
    color: var(--fg);
    text-decoration: underline;
  }
  .click-meta {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    flex-shrink: 0;
    flex-wrap: wrap;
    justify-content: flex-end;
  }
  .chip-country {
    background: color-mix(in srgb, var(--accent) 12%, transparent);
    color: var(--accent);
    font-size: 0.68rem;
    font-weight: 600;
    padding: 0.1rem 0.4rem;
    border-radius: 999px;
    font-family: var(--mono);
    text-transform: uppercase;
  }
  .chip-ref {
    background: var(--bg-hover);
    color: var(--fg-muted);
    font-size: 0.68rem;
    padding: 0.1rem 0.4rem;
    border-radius: 999px;
  }
  .chip-ref-link {
    text-decoration: none;
    cursor: pointer;
  }
  .chip-ref-link:hover {
    background: color-mix(in srgb, var(--accent) 15%, transparent);
    color: var(--accent);
  }

  /* Day chart */
  .day-chart {
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 120px;
    padding-bottom: 1.2rem;
    position: relative;
  }
  .day-bar-wrap {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    height: 100%;
    justify-content: flex-end;
    position: relative;
  }
  .day-bar {
    width: 100%;
    min-width: 4px;
    background: var(--accent);
    border-radius: 2px 2px 0 0;
    transition: height 0.3s ease;
  }
  .day-label {
    font-size: 0.55rem;
    color: var(--fg-muted);
    position: absolute;
    bottom: -1rem;
    white-space: nowrap;
  }
  .day-bar-wrap:nth-child(odd) .day-label {
    display: none;
  }

  /* API Performance */
  .timing-table {
    display: flex;
    flex-direction: column;
  }
  .timing-header {
    display: grid;
    grid-template-columns: 1fr 3.2rem 3.2rem 3.5rem 2.5rem;
    gap: 0.3rem;
    padding: 0.3rem 0;
    border-bottom: 1px solid var(--border);
    font-size: 0.7rem;
    font-weight: 600;
    text-transform: uppercase;
    color: var(--fg-muted);
    letter-spacing: 0.04em;
  }
  .timing-row {
    display: grid;
    grid-template-columns: 1fr 3.2rem 3.2rem 3.5rem 2.5rem;
    gap: 0.3rem;
    padding: 0.35rem 0;
    border-bottom: 1px solid var(--border);
    align-items: center;
  }
  .timing-row:last-child {
    border-bottom: none;
  }
  .timing-route {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .latency-warn {
    color: var(--warning) !important;
  }
  .latency-bad {
    color: var(--danger) !important;
  }

  /* Link Health */
  .health-summary {
    display: flex;
    gap: 0.3rem;
  }
  .chip-healthy {
    color: var(--success);
    background: color-mix(in srgb, var(--success) 12%, transparent);
    font-size: 0.68rem;
    font-weight: 600;
    padding: 0.1rem 0.4rem;
    border-radius: 999px;
  }
  .chip-unhealthy {
    color: var(--danger);
    background: color-mix(in srgb, var(--danger) 12%, transparent);
    font-size: 0.68rem;
    font-weight: 600;
    padding: 0.1rem 0.4rem;
    border-radius: 999px;
  }
  .health-list {
    display: flex;
    flex-direction: column;
  }
  .health-item {
    display: flex;
    gap: 0.5rem;
    align-items: flex-start;
    padding: 0.45rem 0;
    border-bottom: 1px solid var(--border);
  }
  .health-item:last-child {
    border-bottom: none;
  }
  .health-status-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    flex-shrink: 0;
    margin-top: 0.35rem;
  }
  .health-status-dot.healthy {
    background: var(--success);
  }
  .health-status-dot.unhealthy {
    background: var(--danger);
    animation: pulseRed 1.5s ease-in-out infinite;
  }
  @keyframes pulseRed {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.4; }
  }
  .health-info {
    flex: 1;
    min-width: 0;
  }
  .health-top {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
  }
  .health-bottom {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    margin-top: 0.1rem;
  }
  .health-error {
    color: var(--danger);
    margin-top: 0.15rem;
  }

  /* Referrers */
  .ref-list {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .ref-item {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
  }
  .ref-info {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
  }
  .ref-link {
    color: var(--fg);
    text-decoration: none;
  }
  .ref-link:hover {
    color: var(--accent);
    text-decoration: underline;
  }
  .ref-bar-bg {
    height: 4px;
    background: var(--bg-hover);
    border-radius: 999px;
    overflow: hidden;
  }
  .ref-bar-fill {
    height: 100%;
    background: var(--accent);
    border-radius: 999px;
    transition: width 0.3s ease;
  }

  /* Countries */
  .country-list {
    display: flex;
    flex-direction: column;
  }
  .country-item {
    display: flex;
    justify-content: space-between;
    padding: 0.35rem 0;
    border-bottom: 1px solid var(--border);
  }
  .country-item:last-child {
    border-bottom: none;
  }

  @media (max-width: 600px) {
    .stats-row {
      grid-template-columns: repeat(2, 1fr);
    }
    .two-col {
      grid-template-columns: 1fr;
    }
  }
</style>
