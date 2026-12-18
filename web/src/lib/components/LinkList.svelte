<script lang="ts">
  import type { Link } from "../api";
  import { notify } from "../toasts.svelte";

  let {
    links,
    linkBaseUrl = "",
    onpick,
    ondelete,
  }: {
    links: Link[];
    linkBaseUrl?: string;
    onpick: (slug: string) => void;
    ondelete: (slug: string) => void;
  } = $props();

  let filter = $state("");
  let confirming = $state<string | null>(null);
  let copiedSlug = $state<string | null>(null);
  let copyMenuSlug = $state<string | null>(null);
  let qrSlug = $state<string | null>(null);
  let selected = $state<Set<string>>(new Set());
  let sortCol = $state<"slug" | "hits" | "createdAt">("createdAt");
  let sortAsc = $state(false);
  let bulkConfirm = $state(false);

  function shortUrl(slug: string): string {
    const base = linkBaseUrl || window.location.origin;
    return `${base}/${slug}`;
  }

  function relativeTime(iso: string): string {
    if (!iso) return "";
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
    return new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric" });
  }

  function truncate(s: string, max: number): string {
    return s.length > max ? s.slice(0, max) + "…" : s;
  }

  function formatHits(n: number): string {
    if (n >= 1_000_000) return (n / 1_000_000).toFixed(1) + "M";
    if (n >= 1_000) return (n / 1_000).toFixed(1) + "k";
    return String(n);
  }

  const filtered = $derived.by(() => {
    let list = filter
      ? links.filter(
          (l) =>
            l.slug.toLowerCase().includes(filter.toLowerCase()) ||
            l.target.toLowerCase().includes(filter.toLowerCase()),
        )
      : [...links];

    list.sort((a, b) => {
      let cmp = 0;
      if (sortCol === "slug") cmp = a.slug.localeCompare(b.slug);
      else if (sortCol === "hits") cmp = a.hits - b.hits;
      else cmp = new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime();
      return sortAsc ? cmp : -cmp;
    });

    return list;
  });

  const allSelected = $derived(
    filtered.length > 0 && filtered.every((l) => selected.has(l.slug)),
  );

  function toggleSort(col: "slug" | "hits" | "createdAt") {
    if (sortCol === col) {
      sortAsc = !sortAsc;
    } else {
      sortCol = col;
      sortAsc = col === "slug";
    }
  }

  function sortArrow(col: string): string {
    if (sortCol !== col) return "";
    return sortAsc ? " ↑" : " ↓";
  }

  function toggleAll() {
    if (allSelected) {
      selected = new Set();
    } else {
      selected = new Set(filtered.map((l) => l.slug));
    }
  }

  function toggleOne(slug: string) {
    const next = new Set(selected);
    if (next.has(slug)) next.delete(slug);
    else next.add(slug);
    selected = next;
  }

  async function copyAs(slug: string, format: "url" | "markdown" | "html") {
    const url = shortUrl(slug);
    let text: string;
    if (format === "markdown") text = `[/${slug}](${url})`;
    else if (format === "html") text = `<a href="${url}">/${slug}</a>`;
    else text = url;
    try {
      await navigator.clipboard.writeText(text);
      copiedSlug = slug;
      setTimeout(() => { if (copiedSlug === slug) copiedSlug = null; }, 1500);
    } catch {
      notify("Could not copy", "error");
    }
    copyMenuSlug = null;
  }

  async function deleteSelected() {
    for (const slug of selected) {
      ondelete(slug);
    }
    selected = new Set();
    bulkConfirm = false;
  }

  function handleClickOutside() {
    copyMenuSlug = null;
    qrSlug = null;
  }

  // Max hits for the bar width
  const maxHits = $derived(Math.max(1, ...links.map((l) => l.hits)));
</script>

<svelte:window onclick={handleClickOutside} />

{#if links.length === 0}
  <div class="empty-state">
    <svg width="64" height="64" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" style="opacity:0.3;margin-bottom:1rem">
      <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
      <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
    </svg>
    <p style="font-size:1.1rem;font-weight:500;margin:0 0 0.25rem">No links yet</p>
    <p class="small muted" style="margin:0">Create your first short link to get started.</p>
  </div>
{:else}
  <div class="list-header">
    <input
      type="search"
      placeholder="Filter links…"
      bind:value={filter}
      class="filter-input"
    />
    {#if selected.size > 0}
      <div class="bulk-bar">
        <span class="small">{selected.size} selected</span>
        {#if bulkConfirm}
          <button class="btn small danger" onclick={deleteSelected}>Confirm delete</button>
          <button class="btn small" onclick={() => (bulkConfirm = false)}>Cancel</button>
        {:else}
          <button class="btn small danger" onclick={() => (bulkConfirm = true)}>Delete selected</button>
        {/if}
        <button class="btn small" onclick={() => { selected = new Set(); }}>Clear</button>
      </div>
    {/if}
  </div>

  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th class="th-check">
            <input type="checkbox" checked={allSelected} onchange={toggleAll} />
          </th>
          <th class="sortable" onclick={() => toggleSort("slug")}>
            Slug{sortArrow("slug")}
          </th>
          <th>Target</th>
          <th class="hide-mobile">Code</th>
          <th class="hide-mobile sortable" onclick={() => toggleSort("createdAt")}>
            Created{sortArrow("createdAt")}
          </th>
          <th class="sortable" onclick={() => toggleSort("hits")}>
            Hits{sortArrow("hits")}
          </th>
          <th></th>
        </tr>
      </thead>
      <tbody>
        {#each filtered as l (l.slug)}
          <tr class:row-selected={selected.has(l.slug)}>
            <td class="td-check">
              <input
                type="checkbox"
                checked={selected.has(l.slug)}
                onchange={() => toggleOne(l.slug)}
              />
            </td>
            <td>
              <div class="slug-cell">
                <button class="link-btn mono" onclick={() => onpick(l.slug)}>
                  /{l.slug}
                </button>
                <div class="copy-wrap">
                  <button
                    class="icon-btn"
                    title="Copy link"
                    onclick={(e) => {
                      e.stopPropagation();
                      if (copyMenuSlug === l.slug) copyMenuSlug = null;
                      else copyMenuSlug = l.slug;
                    }}
                  >
                    {#if copiedSlug === l.slug}
                      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="var(--success)" stroke-width="2.5"><polyline points="20 6 9 17 4 12"/></svg>
                    {:else}
                      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
                    {/if}
                  </button>
                  {#if copyMenuSlug === l.slug}
                    <div class="copy-menu" onclick={(e) => e.stopPropagation()}>
                      <button onclick={() => copyAs(l.slug, "url")}>Copy URL</button>
                      <button onclick={() => copyAs(l.slug, "markdown")}>Copy Markdown</button>
                      <button onclick={() => copyAs(l.slug, "html")}>Copy HTML</button>
                    </div>
                  {/if}
                </div>
                <button
                  class="icon-btn"
                  title="QR code"
                  onclick={(e) => {
                    e.stopPropagation();
                    qrSlug = qrSlug === l.slug ? null : l.slug;
                  }}
                >
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/><rect x="14" y="14" width="3" height="3"/><line x1="21" y1="14" x2="21" y2="14.01"/><line x1="21" y1="21" x2="21" y2="21.01"/><line x1="17" y1="21" x2="17" y2="21.01"/></svg>
                </button>
              </div>
              <div class="short-url-row">
                <button class="short-url-inline mono" onclick={(e) => { e.stopPropagation(); copyAs(l.slug, "url"); }} title="Click to copy">
                  {shortUrl(l.slug)}
                </button>
              </div>
              {#if qrSlug === l.slug}
                <div class="qr-popup" onclick={(e) => e.stopPropagation()}>
                  <div class="qr-frame">
                    <img
                      src="data:image/svg+xml,{encodeURIComponent(`<svg xmlns='http://www.w3.org/2000/svg' width='200' height='200'><rect width='200' height='200' fill='white'/><text x='100' y='90' text-anchor='middle' font-family='monospace' font-size='11' fill='%23333'>QR Code</text><text x='100' y='115' text-anchor='middle' font-family='monospace' font-size='9' fill='%23666'>${l.slug}</text></svg>`)}"
                      alt="QR for /{l.slug}"
                      width="160"
                      height="160"
                    />
                    <p class="mono small" style="margin:0.5rem 0 0;word-break:break-all;text-align:center">{shortUrl(l.slug)}</p>
                  </div>
                  <button class="btn small" onclick={() => { navigator.clipboard.writeText(shortUrl(l.slug)); copiedSlug = l.slug; setTimeout(() => copiedSlug = null, 1500); }}>
                    Copy URL
                  </button>
                </div>
              {/if}
            </td>
            <td class="small target-cell" title={l.target}>
              <a href={l.target} target="_blank" rel="noopener" class="target-link">{truncate(l.target, 50)}</a>
            </td>
            <td class="hide-mobile">
              <span class="chip" class:chip-301={l.status === 301} class:chip-302={l.status === 302}>
                {l.status}
              </span>
            </td>
            <td class="hide-mobile small muted" title={new Date(l.createdAt).toLocaleString()}>
              {relativeTime(l.createdAt)}
              {#if l.expiresAt}
                <div class="expiry-badge" class:expired={new Date(l.expiresAt) < new Date()} title={`Expires ${new Date(l.expiresAt).toLocaleString()}`}>
                  {new Date(l.expiresAt) < new Date() ? "Expired" : `Exp ${relativeTime(l.expiresAt).replace(" ago", "")}`}
                </div>
              {/if}
            </td>
            <td>
              <div class="hits-cell">
                <span class="hits-num">{formatHits(l.hits)}</span>
                <div class="hits-bar">
                  <div class="hits-fill" style="width:{Math.max(2, (l.hits / maxHits) * 100)}%"></div>
                </div>
              </div>
            </td>
            <td>
              {#if confirming === l.slug}
                <span class="row" style="gap:0.25rem;flex-wrap:nowrap">
                  <button class="btn small danger" onclick={() => { ondelete(l.slug); confirming = null; selected.delete(l.slug); selected = new Set(selected); }}>
                    Confirm
                  </button>
                  <button class="btn small" onclick={() => (confirming = null)}>Cancel</button>
                </span>
              {:else}
                <button class="btn small" onclick={() => (confirming = l.slug)}>Delete</button>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if filter && filtered.length === 0}
    <p class="small muted" style="text-align:center;margin-top:1rem">
      No links match "{filter}"
    </p>
  {/if}
{/if}

<style>
  .list-header {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin-bottom: 0.75rem;
    flex-wrap: wrap;
  }
  .filter-input {
    width: 100%;
    max-width: 280px;
  }
  .bulk-bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.3rem 0.6rem;
    background: var(--bg-hover);
    border-radius: var(--radius-sm);
  }
  .table-wrap {
    overflow-x: auto;
  }
  .th-check, .td-check {
    width: 32px;
    text-align: center;
  }
  .sortable {
    cursor: pointer;
    user-select: none;
  }
  .sortable:hover {
    color: var(--accent);
  }
  .row-selected td {
    background: color-mix(in srgb, var(--accent) 8%, transparent);
  }
  .slug-cell {
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }
  .link-btn {
    background: none;
    border: none;
    color: var(--accent);
    cursor: pointer;
    padding: 0;
    font-family: var(--mono);
    font-size: 0.88em;
    text-align: left;
  }
  .link-btn:hover {
    text-decoration: underline;
  }
  .icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    background: none;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    cursor: pointer;
    color: var(--fg-muted);
    padding: 0;
    flex-shrink: 0;
  }
  .icon-btn:hover {
    background: var(--bg-hover);
    border-color: var(--border);
    color: var(--fg);
  }
  .copy-wrap {
    position: relative;
  }
  .copy-menu {
    position: absolute;
    top: 100%;
    left: 0;
    z-index: 10;
    background: var(--bg-card);
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    box-shadow: 0 4px 12px rgba(0,0,0,0.12);
    min-width: 140px;
    padding: 0.25rem 0;
  }
  .copy-menu button {
    display: block;
    width: 100%;
    text-align: left;
    padding: 0.35rem 0.75rem;
    font-size: 0.82rem;
    font-family: var(--font);
    background: none;
    border: none;
    color: var(--fg);
    cursor: pointer;
  }
  .copy-menu button:hover {
    background: var(--bg-hover);
  }
  .short-url-row {
    margin-top: 0.2rem;
  }
  .short-url-inline {
    background: none;
    border: none;
    padding: 0;
    font-family: var(--mono);
    font-size: 0.75rem;
    color: var(--fg-muted);
    cursor: pointer;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    display: block;
    max-width: 100%;
  }
  .short-url-inline:hover {
    color: var(--accent);
    text-decoration: underline;
  }
  .target-link {
    color: var(--fg-muted);
    text-decoration: none;
  }
  .target-link:hover {
    color: var(--accent);
    text-decoration: underline;
  }
  .target-cell {
    max-width: 300px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .chip {
    font-size: 0.72rem;
    font-weight: 600;
    padding: 0.1rem 0.45rem;
    border-radius: 999px;
    font-family: var(--mono);
  }
  .chip-302 {
    background: color-mix(in srgb, var(--accent) 15%, transparent);
    color: var(--accent);
  }
  .chip-301 {
    background: color-mix(in srgb, var(--success) 15%, transparent);
    color: var(--success);
  }

  .hits-cell {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 70px;
  }
  .hits-num {
    font-size: 0.82rem;
    font-family: var(--mono);
    min-width: 28px;
    text-align: right;
  }
  .hits-bar {
    flex: 1;
    height: 4px;
    background: var(--bg-hover);
    border-radius: 2px;
    overflow: hidden;
    min-width: 30px;
  }
  .hits-fill {
    height: 100%;
    background: var(--accent);
    border-radius: 2px;
    transition: width 0.3s ease;
  }

  .qr-popup {
    margin-top: 0.5rem;
    padding: 1rem;
    background: var(--bg-card);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 4px 16px rgba(0,0,0,0.1);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.5rem;
    max-width: 220px;
  }
  .qr-frame {
    padding: 0.5rem;
    background: white;
    border-radius: var(--radius-sm);
  }

  .expiry-badge {
    display: inline-block;
    font-size: 0.68rem;
    font-weight: 600;
    padding: 0.05rem 0.35rem;
    border-radius: 999px;
    background: color-mix(in srgb, var(--warning, #f59e0b) 15%, transparent);
    color: var(--warning, #f59e0b);
    margin-top: 0.15rem;
  }
  .expiry-badge.expired {
    background: color-mix(in srgb, var(--danger) 15%, transparent);
    color: var(--danger);
  }
  .hide-mobile { /* visible by default */ }

  @media (max-width: 600px) {
    .hide-mobile { display: none; }
    .link-btn { padding: 0.3rem 0; }
    .filter-input { max-width: 100%; }
    .slug-cell { flex-wrap: wrap; }
    .hits-bar { display: none; }
  }
</style>
