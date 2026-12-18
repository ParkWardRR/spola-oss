<script lang="ts">
  import type { FileRecord } from "../api";
  import { fetchMeta } from "../api";
  import { notify } from "../toasts.svelte";

  let {
    files,
    filter = "",
    onrevoke,
    ondelete,
  }: {
    files: FileRecord[];
    filter?: string;
    onrevoke: (id: string) => void;
    ondelete: (id: string) => void;
  } = $props();

  let linkUrl = $state("");
  let sortKey = $state<"name" | "size" | "createdAt">("createdAt");
  let sortAsc = $state(false);
  let selected = $state(new Set<string>());
  let confirmDeleteId = $state<string | null>(null);
  let confirmBulk = $state(false);

  async function loadMeta() {
    try {
      const m = await fetchMeta();
      linkUrl = m.linkUrl || "";
    } catch { /* ignore */ }
  }
  $effect(() => { loadMeta(); });

  function relativeTime(iso: string): string {
    const diff = Date.now() - new Date(iso).getTime();
    if (diff < 0) return "just now";
    const sec = Math.floor(diff / 1000);
    if (sec < 60) return `${sec}s ago`;
    const min = Math.floor(sec / 60);
    if (min < 60) return `${min}m ago`;
    const hr = Math.floor(min / 60);
    if (hr < 24) return `${hr}h ago`;
    const days = Math.floor(hr / 24);
    if (days < 30) return `${days}d ago`;
    return new Date(iso).toLocaleDateString(undefined, { month: "short", day: "numeric" });
  }

  function formatSize(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  }

  function fileTypeIcon(ct: string): string {
    if (ct.startsWith("image/")) return "🖼";
    if (ct.startsWith("video/")) return "🎬";
    if (ct.startsWith("audio/")) return "🎵";
    if (ct === "application/pdf") return "📄";
    if (ct.includes("zip") || ct.includes("tar") || ct.includes("gzip") || ct.includes("compress")) return "📦";
    if (ct.includes("text") || ct.includes("json") || ct.includes("xml") || ct.includes("csv")) return "📝";
    return "📎";
  }

  let sorted = $derived.by(() => {
    let list = files;
    if (filter) {
      const q = filter.toLowerCase();
      list = list.filter(f => f.name.toLowerCase().includes(q) || f.slug.toLowerCase().includes(q));
    }
    return [...list].sort((a, b) => {
      let cmp = 0;
      if (sortKey === "name") cmp = a.name.localeCompare(b.name);
      else if (sortKey === "size") cmp = a.size - b.size;
      else cmp = new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime();
      return sortAsc ? cmp : -cmp;
    });
  });

  function toggleSort(key: typeof sortKey) {
    if (sortKey === key) sortAsc = !sortAsc;
    else { sortKey = key; sortAsc = key === "name"; }
  }

  function sortArrow(key: typeof sortKey): string {
    if (sortKey !== key) return "";
    return sortAsc ? " ↑" : " ↓";
  }

  async function copyLink(slug: string) {
    if (!linkUrl) return;
    try {
      await navigator.clipboard.writeText(`${linkUrl}/${slug}`);
      notify("Copied to clipboard", "success");
    } catch { /* clipboard may not be available */ }
  }

  function toggleSelect(id: string) {
    const s = new Set(selected);
    if (s.has(id)) s.delete(id); else s.add(id);
    selected = s;
  }

  function toggleAll() {
    if (selected.size === sorted.length) selected = new Set();
    else selected = new Set(sorted.map(f => f.id));
  }

  async function bulkDelete() {
    for (const id of selected) {
      ondelete(id);
    }
    selected = new Set();
    confirmBulk = false;
  }

  async function bulkRevoke() {
    for (const id of selected) {
      const f = files.find(x => x.id === id);
      if (f && !f.revoked) onrevoke(id);
    }
    selected = new Set();
  }
</script>

{#if sorted.length === 0}
  <div class="empty-state">
    <div class="empty-icon">📁</div>
    <p>{filter ? "No files match your search" : "No files yet"}</p>
    <p class="small muted">{filter ? "Try a different search term" : "Upload a file to share it with a short link"}</p>
  </div>
{:else}
  {#if selected.size > 0}
    <div class="bulk-bar">
      <span class="small">{selected.size} selected</span>
      <button class="btn small" onclick={bulkRevoke}>Revoke selected</button>
      <button class="btn small danger" onclick={() => { confirmBulk = true; }}>Delete selected</button>
      <button class="btn small" onclick={() => { selected = new Set(); }}>Clear</button>
    </div>
  {/if}

  <table>
    <thead>
      <tr>
        <th class="check-col">
          <input type="checkbox" checked={selected.size === sorted.length && sorted.length > 0} onchange={toggleAll} />
        </th>
        <th class="sortable" onclick={() => toggleSort("name")}>Name{sortArrow("name")}</th>
        <th class="hide-mobile sortable" onclick={() => toggleSort("size")}>Size{sortArrow("size")}</th>
        <th class="hide-mobile">Slug</th>
        <th class="hide-mobile sortable" onclick={() => toggleSort("createdAt")}>Created{sortArrow("createdAt")}</th>
        <th>Status</th>
        <th></th>
      </tr>
    </thead>
    <tbody>
      {#each sorted as f (f.id)}
        <tr class:selected={selected.has(f.id)}>
          <td class="check-col">
            <input type="checkbox" checked={selected.has(f.id)} onchange={() => toggleSelect(f.id)} />
          </td>
          <td class="file-name">
            <span class="file-icon">{fileTypeIcon(f.contentType)}</span>
            {f.name}
          </td>
          <td class="hide-mobile mono small">{formatSize(f.size)}</td>
          <td class="hide-mobile">
            {#if linkUrl && !f.revoked}
              <button class="copy-btn" onclick={() => copyLink(f.slug)} title="Copy short URL">
                <span class="mono small">{f.slug}</span>
                <span class="copy-icon">📋</span>
              </button>
            {:else}
              <span class="mono small muted">{f.slug}</span>
            {/if}
          </td>
          <td class="hide-mobile small muted" title={new Date(f.createdAt).toLocaleString()}>{relativeTime(f.createdAt)}</td>
          <td>
            {#if f.revoked}
              <span class="chip chip-revoked"><span class="dot-red"></span> Revoked</span>
            {:else}
              <span class="chip chip-live"><span class="dot"></span> Live</span>
            {/if}
          </td>
          <td class="actions">
            {#if !f.revoked}
              <button class="btn small" onclick={() => onrevoke(f.id)}>Revoke</button>
            {/if}
            {#if confirmDeleteId === f.id}
              <button class="btn small danger" onclick={() => { ondelete(f.id); confirmDeleteId = null; }}>Confirm</button>
              <button class="btn small" onclick={() => { confirmDeleteId = null; }}>Cancel</button>
            {:else}
              <button class="btn small danger" onclick={() => { confirmDeleteId = f.id; }}>Delete</button>
            {/if}
          </td>
        </tr>
      {/each}
    </tbody>
  </table>
{/if}

{#if confirmBulk}
  <div class="modal-backdrop" onclick={() => { confirmBulk = false; }}>
    <div class="modal" onclick={(e) => e.stopPropagation()}>
      <h3>Delete {selected.size} files?</h3>
      <p class="small muted">This will permanently delete the selected files from storage. This cannot be undone.</p>
      <div class="row" style="margin-top:0.75rem">
        <button class="btn danger" onclick={bulkDelete}>Delete all</button>
        <button class="btn" onclick={() => { confirmBulk = false; }}>Cancel</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .file-name {
    max-width: 240px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .file-icon {
    margin-right: 0.35rem;
  }
  .actions {
    white-space: nowrap;
    text-align: right;
  }
  .actions button + button {
    margin-left: 0.3rem;
  }
  .sortable {
    cursor: pointer;
    user-select: none;
  }
  .sortable:hover {
    color: var(--accent);
  }
  .check-col {
    width: 2rem;
    text-align: center;
  }
  .check-col input {
    cursor: pointer;
  }
  .copy-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    background: none;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    padding: 0.1rem 0.4rem;
    cursor: pointer;
    color: var(--fg);
    font-family: inherit;
    transition: border-color 0.15s, background 0.15s;
  }
  .copy-btn:hover {
    border-color: var(--border);
    background: var(--bg-hover);
  }
  .copy-icon {
    font-size: 0.75rem;
    opacity: 0;
    transition: opacity 0.15s;
  }
  .copy-btn:hover .copy-icon {
    opacity: 1;
  }
  .chip-live {
    color: var(--success);
  }
  .chip-revoked {
    color: var(--danger);
  }
  .dot-red {
    display: inline-block;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--danger);
  }
  tr.selected td {
    background: color-mix(in srgb, var(--accent) 8%, transparent);
  }
  .bulk-bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.5rem 0.75rem;
    background: var(--bg-hover);
    border-radius: var(--radius-sm);
    margin-bottom: 0.5rem;
  }
  .empty-icon {
    font-size: 3rem;
    margin-bottom: 0.5rem;
  }
  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.4);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 100;
  }
  .modal {
    background: var(--bg-card);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 1.25rem 1.5rem;
    max-width: 400px;
    box-shadow: 0 8px 30px rgba(0, 0, 0, 0.15);
  }
</style>
