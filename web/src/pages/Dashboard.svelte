<script lang="ts">
  import {
    type AuthState,
    type Link,
    type FileRecord,
    type Meta,
    type SystemStats,
    type AuditEntry,
    type TopLink,
    fetchLinks,
    fetchFiles,
    fetchMeta,
    fetchStats,
    fetchAudit,
    fetchTopLinks,
    createLink,
  } from "../lib/api";
  import { attempt } from "../lib/toasts.svelte";
  import { connectSSE } from "../lib/sse";

  let {
    auth,
    onnavigate,
  }: {
    auth: AuthState | null;
    onnavigate: (page: string) => void;
  } = $props();

  let links = $state<Link[]>([]);
  let files = $state<FileRecord[]>([]);
  let meta = $state<Meta | null>(null);
  let stats = $state<SystemStats | null>(null);
  let audit = $state<AuditEntry[]>([]);
  let topLinks = $state<TopLink[]>([]);
  let quickUrl = $state("");
  let creating = $state(false);
  let connected = $state(true);
  let sseConnected = $state(false);
  let liveHitBump = $state(0);
  let lastRefresh = $state<Date | null>(null);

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

  function formatBytes(bytes: number): string {
    if (bytes === 0) return "0 B";
    const k = 1024;
    const sizes = ["B", "KB", "MB", "GB", "TB"];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return `${parseFloat((bytes / Math.pow(k, i)).toFixed(1))} ${sizes[i]}`;
  }

  function formatUptime(secs: number): string {
    const d = Math.floor(secs / 86400);
    const h = Math.floor((secs % 86400) / 3600);
    const m = Math.floor((secs % 3600) / 60);
    if (d > 0) return `${d}d ${h}h ${m}m`;
    if (h > 0) return `${h}h ${m}m`;
    return `${m}m`;
  }

  function truncate(s: string, len = 40): string {
    try {
      const u = new URL(s);
      const display = u.hostname + u.pathname;
      return display.length > len ? display.slice(0, len) + "…" : display;
    } catch {
      return s.length > len ? s.slice(0, len) + "…" : s;
    }
  }

  const actionIcons: Record<string, string> = {
    "link.create": "+",
    "link.update": "✎",
    "link.delete": "✕",
    "upload.create": "↑",
    "upload.complete": "✓",
    "file.revoke": "⊘",
    "file.delete": "✕",
  };

  const actionColors: Record<string, string> = {
    "link.create": "var(--success)",
    "link.update": "var(--accent)",
    "link.delete": "var(--danger)",
    "upload.create": "var(--accent)",
    "upload.complete": "var(--success)",
    "file.revoke": "var(--warning)",
    "file.delete": "var(--danger)",
  };

  function actionLabel(action: string): string {
    const labels: Record<string, string> = {
      "link.create": "Created link",
      "link.update": "Updated link",
      "link.delete": "Deleted link",
      "upload.create": "Started upload",
      "upload.complete": "Upload complete",
      "file.revoke": "Revoked file",
      "file.delete": "Deleted file",
    };
    return labels[action] ?? action;
  }

  function parseDetail(detail?: string): Record<string, string> | null {
    if (!detail) return null;
    try {
      return JSON.parse(detail);
    } catch {
      return null;
    }
  }

  async function load() {
    try {
      const [l, f, m, s, a, t] = await Promise.all([
        fetchLinks(),
        fetchFiles(),
        fetchMeta(),
        fetchStats(),
        fetchAudit(8),
        fetchTopLinks(5),
      ]);
      links = l;
      files = f;
      meta = m;
      stats = s;
      audit = a;
      topLinks = t;
      connected = true;
      lastRefresh = new Date();
    } catch {
      connected = false;
    }
  }

  $effect(() => {
    load();
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") load();
    }, 10_000);

    const disconnect = connectSSE(
      (evt) => {
        if (evt.type === "click") {
          liveHitBump++;
          load();
        }
      },
      (conn) => { sseConnected = conn; },
    );

    return () => {
      clearInterval(timer);
      disconnect();
    };
  });

  const totalHits = $derived(links.reduce((s, l) => s + l.hits, 0));
  const storageUsed = $derived(files.reduce((s, f) => s + f.size, 0));
  const liveFiles = $derived(files.filter((f) => !f.revoked));
  const maxTopHits = $derived(topLinks.length > 0 ? topLinks[0].hits : 1);

  const linkBaseUrl = $derived(meta?.linkUrl || window.location.origin);

  function shortUrl(slug: string): string {
    return `${linkBaseUrl}/${slug}`;
  }

  let copiedSlug = $state<string | null>(null);

  async function copyShortUrl(slug: string) {
    try {
      await navigator.clipboard.writeText(shortUrl(slug));
      copiedSlug = slug;
      setTimeout(() => { if (copiedSlug === slug) copiedSlug = null; }, 1500);
    } catch {}
  }

  const recentLinks = $derived(
    [...links].sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()).slice(0, 5),
  );
  const recentFiles = $derived(
    [...files].sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime()).slice(0, 3),
  );

  async function quickCreate() {
    if (!quickUrl.trim()) return;
    creating = true;
    const link = await attempt(() => createLink({ target: quickUrl.trim() }), "Link created");
    if (link && meta) {
      const short = `${meta.linkUrl}/${link.slug}`;
      await navigator.clipboard?.writeText(short);
    }
    quickUrl = "";
    creating = false;
    load();
  }
</script>

<div class="dashboard">
  <!-- Stats -->
  <div class="stats-grid">
    <div class="stat-card card">
      <div class="stat-value">{links.length}</div>
      <div class="stat-label">Links</div>
    </div>
    <div class="stat-card card">
      <div class="stat-value">{totalHits.toLocaleString()}</div>
      <div class="stat-label">Total Hits</div>
    </div>
    <div class="stat-card card">
      <div class="stat-value">{liveFiles.length}</div>
      <div class="stat-label">Files</div>
    </div>
    <div class="stat-card card">
      <div class="stat-value">{formatBytes(storageUsed)}</div>
      <div class="stat-label">Storage</div>
    </div>
  </div>

  <!-- Quick Create -->
  {#if auth?.authenticated}
    <div class="card quick-create">
      <form class="quick-form" onsubmit={(e) => { e.preventDefault(); quickCreate(); }}>
        <input
          type="url"
          placeholder="Paste a URL to shorten…"
          bind:value={quickUrl}
          required
          disabled={creating}
        />
        <button class="btn primary" type="submit" disabled={creating || !quickUrl.trim()}>
          {creating ? "…" : "Shorten"}
        </button>
      </form>
    </div>
  {/if}

  <div class="two-col">
    <!-- Left column -->
    <div class="left-col">
      <!-- Activity Feed -->
      <div class="card">
        <div class="spread" style="margin-bottom:0.75rem">
          <h3>Activity</h3>
          <button class="btn small" onclick={() => onnavigate("activity")}>View all →</button>
        </div>
        {#if audit.length === 0}
          <p class="muted small">No activity yet</p>
        {:else}
          <div class="activity-feed">
            {#each audit as entry (entry.id)}
              {@const detail = parseDetail(entry.detail)}
              <div class="activity-item">
                <div class="activity-icon" style="color:{actionColors[entry.action] ?? 'var(--fg-muted)'}">
                  {actionIcons[entry.action] ?? "·"}
                </div>
                <div class="activity-body">
                  <div class="activity-row">
                    <span class="activity-action">{actionLabel(entry.action)}</span>
                    {#if entry.subject}
                      <span class="mono small" style="color:var(--accent)">/{entry.subject}</span>
                    {/if}
                  </div>
                  <div class="activity-meta">
                    <span class="muted small">{entry.who}</span>
                    <span class="muted small">·</span>
                    <span class="muted small">{relativeTime(entry.at)}</span>
                    {#if detail?.target}
                      <span class="muted small">→ {truncate(detail.target, 30)}</span>
                    {:else if detail?.name}
                      <span class="muted small">· {detail.name}</span>
                    {/if}
                  </div>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <!-- Recent Links -->
      <div class="card">
        <div class="spread" style="margin-bottom:0.75rem">
          <h3>Recent Links</h3>
          <button class="btn small" onclick={() => onnavigate("links")}>View all →</button>
        </div>
        {#if recentLinks.length === 0}
          <p class="muted small">No links yet</p>
        {:else}
          <div class="recent-list">
            {#each recentLinks as link (link.slug)}
              <div class="recent-item">
                <div class="recent-main">
                  <button class="short-url-btn mono" onclick={() => copyShortUrl(link.slug)} title="Click to copy">
                    {shortUrl(link.slug)}
                    {#if copiedSlug === link.slug}
                      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="var(--success)" stroke-width="2.5" style="flex-shrink:0"><polyline points="20 6 9 17 4 12"/></svg>
                    {:else}
                      <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" style="flex-shrink:0;opacity:0.4"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
                    {/if}
                  </button>
                  <span class="muted small recent-target">→ {truncate(link.target)}</span>
                </div>
                <div class="recent-meta">
                  <span class="chip">{link.hits} hits</span>
                  <span class="muted small">{relativeTime(link.createdAt)}</span>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>

      <!-- Recent Files -->
      <div class="card">
        <div class="spread" style="margin-bottom:0.75rem">
          <h3>Recent Files</h3>
          <button class="btn small" onclick={() => onnavigate("files")}>View all →</button>
        </div>
        {#if recentFiles.length === 0}
          <p class="muted small">No files yet</p>
        {:else}
          <div class="recent-list">
            {#each recentFiles as file (file.id)}
              <div class="recent-item">
                <div class="recent-main">
                  <span class="file-name">{file.name}</span>
                  <span class="muted small">{formatBytes(file.size)}</span>
                </div>
                <div class="recent-meta">
                  {#if file.revoked}
                    <span class="chip revoked">Revoked</span>
                  {:else}
                    <span class="chip live">Live</span>
                  {/if}
                  <span class="muted small">{relativeTime(file.createdAt)}</span>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>

    <!-- Right column -->
    <div class="right-col">
      <!-- System Health -->
      <div class="card">
        <div class="spread" style="margin-bottom:0.5rem">
          <h3>System</h3>
          <div style="display:flex;gap:0.4rem;align-items:center">
            {#if sseConnected}
              <span class="chip chip-live"><span class="live-dot-sm"></span>Live</span>
            {/if}
            <span class="chip" class:chip-ok={connected} class:chip-bad={!connected}>
              <span class="dot" class:disconnected={!connected}></span>
              {connected ? "Healthy" : "Down"}
            </span>
          </div>
        </div>
        {#if stats}
          <div class="health-grid">
            <div class="health-item">
              <span class="health-value">{formatUptime(stats.uptime)}</span>
              <span class="health-label">Uptime</span>
            </div>
            <div class="health-item">
              <span class="health-value">{formatBytes(stats.memAlloc)}</span>
              <span class="health-label">Memory</span>
            </div>
            <div class="health-item">
              <span class="health-value">{stats.goroutines}</span>
              <span class="health-label">Goroutines</span>
            </div>
            <div class="health-item">
              <span class="health-value">{formatBytes(stats.dbSizeBytes)}</span>
              <span class="health-label">DB Size</span>
            </div>
          </div>

          <div class="health-details">
            <div class="health-row">
              <span class="muted small">Version</span>
              <span class="mono small">{stats.version}</span>
            </div>
            <div class="health-row">
              <span class="muted small">Runtime</span>
              <span class="mono small">{stats.goVersion} {stats.goOS}/{stats.goArch}</span>
            </div>
            <div class="health-row">
              <span class="muted small">Host</span>
              <span class="mono small">{stats.hostname}</span>
            </div>
            <div class="health-row">
              <span class="muted small">Services</span>
              <span class="service-flags">
                <span class="service-flag" class:active={stats.bunny} title="Bunny CDN">B</span>
                <span class="service-flag" class:active={stats.s3} title="S3 uploads">S3</span>
                <span class="service-flag" class:active={stats.tailnet} title="Tailnet">TS</span>
              </span>
            </div>
            <div class="health-row">
              <span class="muted small">CPU Cores</span>
              <span class="mono small">{stats.numCPU ?? "—"}</span>
            </div>
            <div class="health-row">
              <span class="muted small">SSE Clients</span>
              <span class="mono small">{stats.sseClients ?? 0}</span>
            </div>
            <div class="health-row">
              <span class="muted small">GC Pauses</span>
              <span class="mono small">{stats.gcPauses != null ? stats.gcPauses.toFixed(1) + "ms" : "—"}</span>
            </div>
          </div>

          {#if auth}
            <div class="health-row" style="margin-top:0.25rem">
              <span class="muted small">Auth</span>
              <span class="small">
                {#if auth.authenticated}
                  {auth.user}
                  {#if auth.viaTailnet}
                    <span class="chip chip-tailnet">tailnet</span>
                  {/if}
                {:else}
                  Not signed in
                {/if}
              </span>
            </div>
          {/if}
          {#if lastRefresh}
            <div class="health-row">
              <span class="muted small">Last sync</span>
              <span class="muted small">{relativeTime(lastRefresh.toISOString())}</span>
            </div>
          {/if}
        {:else}
          <p class="muted small">Loading…</p>
        {/if}
      </div>

      <!-- Top Links -->
      <div class="card">
        <h3 style="margin-bottom:0.5rem">Top Links</h3>
        {#if topLinks.length === 0}
          <p class="muted small">No links with hits yet</p>
        {:else}
          <div class="top-links">
            {#each topLinks as tl, i (tl.slug)}
              <div class="top-link-item">
                <div class="top-link-rank">{i + 1}</div>
                <div class="top-link-info">
                  <div class="top-link-header">
                    <span class="mono small" style="color:var(--accent)">{shortUrl(tl.slug)}</span>
                    <span class="muted small">{tl.hits.toLocaleString()}</span>
                  </div>
                  <div class="top-link-bar-bg">
                    <div
                      class="top-link-bar-fill"
                      style="width:{maxTopHits > 0 ? Math.max(2, (tl.hits / maxTopHits) * 100) : 0}%"
                    ></div>
                  </div>
                  <div class="muted small top-link-target">{truncate(tl.target, 30)}</div>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  </div>
</div>

<style>
  .dashboard {
    display: flex;
    flex-direction: column;
    gap: 1rem;
  }

  .stats-grid {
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

  .quick-create {
    padding: 0.75rem 1rem;
  }

  .quick-form {
    display: flex;
    gap: 0.5rem;
  }

  .quick-form input {
    flex: 1;
    font-size: 0.9rem;
  }

  .two-col {
    display: grid;
    grid-template-columns: 1.4fr 1fr;
    gap: 0.75rem;
    align-items: start;
  }

  .left-col,
  .right-col {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  /* ---- Activity Feed ---- */

  .activity-feed {
    display: flex;
    flex-direction: column;
  }

  .activity-item {
    display: flex;
    gap: 0.6rem;
    padding: 0.45rem 0;
    border-bottom: 1px solid var(--border);
  }

  .activity-item:last-child {
    border-bottom: none;
  }

  .activity-icon {
    width: 1.5rem;
    height: 1.5rem;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 0.85rem;
    font-weight: 700;
    background: var(--bg-hover);
    border-radius: 50%;
    flex-shrink: 0;
    margin-top: 0.1rem;
  }

  .activity-body {
    min-width: 0;
    flex: 1;
  }

  .activity-row {
    display: flex;
    align-items: baseline;
    gap: 0.4rem;
    flex-wrap: wrap;
  }

  .activity-action {
    font-size: 0.84rem;
    font-weight: 500;
  }

  .activity-meta {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    flex-wrap: wrap;
  }

  /* ---- Recent Lists ---- */

  .recent-list {
    display: flex;
    flex-direction: column;
    gap: 0;
  }

  .recent-item {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.5rem 0;
    border-bottom: 1px solid var(--border);
    gap: 0.5rem;
  }

  .recent-item:last-child {
    border-bottom: none;
  }

  .recent-main {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    min-width: 0;
  }

  .recent-target {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .recent-meta {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 0.2rem;
    flex-shrink: 0;
  }

  .short-url-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    background: none;
    border: none;
    padding: 0;
    font-family: var(--mono);
    font-size: 0.85rem;
    color: var(--accent);
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .short-url-btn:hover {
    text-decoration: underline;
  }

  .file-name {
    font-size: 0.88rem;
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .chip.live {
    color: var(--success);
    background: rgba(22, 163, 74, 0.1);
  }

  .chip.revoked {
    color: var(--danger);
    background: rgba(239, 68, 68, 0.1);
  }

  .chip-ok {
    color: var(--success);
  }

  .chip-bad {
    color: var(--danger);
  }

  .chip-tailnet {
    color: var(--accent);
    background: rgba(59, 130, 246, 0.1);
    font-size: 0.72rem;
    padding: 0.1rem 0.4rem;
    margin-left: 0.3rem;
  }

  .dot.disconnected {
    background: var(--danger);
  }

  .chip-live {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    color: var(--success);
    background: color-mix(in srgb, var(--success) 10%, transparent);
    font-size: 0.68rem;
    font-weight: 600;
    padding: 0.1rem 0.45rem;
    border-radius: 999px;
  }
  .live-dot-sm {
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--success);
    animation: pulseLive 2s ease-in-out infinite;
  }
  @keyframes pulseLive {
    0%, 100% { opacity: 1; }
    50% { opacity: 0.4; }
  }

  /* ---- System Health ---- */

  .health-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
  }

  .health-item {
    display: flex;
    flex-direction: column;
    padding: 0.5rem;
    background: var(--bg-hover);
    border-radius: var(--radius-sm);
  }

  .health-value {
    font-size: 1rem;
    font-weight: 700;
    letter-spacing: -0.01em;
    line-height: 1.3;
  }

  .health-label {
    font-size: 0.7rem;
    color: var(--fg-muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .health-details {
    display: flex;
    flex-direction: column;
    gap: 0;
  }

  .health-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.3rem 0;
    border-bottom: 1px solid var(--border);
  }

  .health-row:last-child {
    border-bottom: none;
  }

  .service-flags {
    display: flex;
    gap: 0.3rem;
  }

  .service-flag {
    font-size: 0.65rem;
    font-weight: 600;
    font-family: var(--mono);
    padding: 0.1rem 0.35rem;
    border-radius: 3px;
    background: var(--bg-hover);
    color: var(--fg-muted);
  }

  .service-flag.active {
    background: var(--success-subtle);
    color: var(--success);
  }

  /* ---- Top Links ---- */

  .top-links {
    display: flex;
    flex-direction: column;
    gap: 0;
  }

  .top-link-item {
    display: flex;
    gap: 0.5rem;
    align-items: flex-start;
    padding: 0.45rem 0;
    border-bottom: 1px solid var(--border);
  }

  .top-link-item:last-child {
    border-bottom: none;
  }

  .top-link-rank {
    width: 1.3rem;
    height: 1.3rem;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 0.72rem;
    font-weight: 700;
    color: var(--fg-muted);
    background: var(--bg-hover);
    border-radius: 50%;
    flex-shrink: 0;
    margin-top: 0.15rem;
  }

  .top-link-info {
    flex: 1;
    min-width: 0;
  }

  .top-link-header {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
  }

  .top-link-bar-bg {
    height: 4px;
    background: var(--bg-hover);
    border-radius: 999px;
    margin: 0.25rem 0 0.15rem;
    overflow: hidden;
  }

  .top-link-bar-fill {
    height: 100%;
    background: var(--accent);
    border-radius: 999px;
    transition: width 0.4s ease;
  }

  .top-link-target {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.78rem;
  }

  @media (max-width: 600px) {
    .stats-grid {
      grid-template-columns: repeat(2, 1fr);
    }
    .two-col {
      grid-template-columns: 1fr;
    }
    .quick-form {
      flex-direction: column;
    }
    .health-grid {
      grid-template-columns: 1fr 1fr;
    }
  }
</style>
