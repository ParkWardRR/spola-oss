<script lang="ts">
  import { type AuthState, type AuditEntry, fetchAudit } from "../lib/api";

  let { auth }: { auth: AuthState | null } = $props();

  let entries = $state<AuditEntry[]>([]);
  let filter = $state<"all" | "links" | "files" | "auth">("all");

  const FILTERS = [
    { id: "all" as const, label: "All" },
    { id: "links" as const, label: "Links" },
    { id: "files" as const, label: "Files" },
    { id: "auth" as const, label: "Auth" },
  ];

  function matchesFilter(entry: AuditEntry): boolean {
    if (filter === "all") return true;
    if (filter === "links") return entry.action.startsWith("link.");
    if (filter === "files") return entry.action.startsWith("upload.") || entry.action.startsWith("file.");
    if (filter === "auth") return entry.action.startsWith("passkey.") || entry.action.startsWith("auth.");
    return true;
  }

  const filtered = $derived(entries.filter(matchesFilter));

  interface ActionMeta {
    icon: string;
    color: string;
    bg: string;
    verb: string;
    noun: string;
  }

  function actionMeta(action: string): ActionMeta {
    switch (action) {
      case "link.create":
        return { icon: "+", color: "var(--success)", bg: "var(--success-subtle)", verb: "Created", noun: "link" };
      case "link.update":
        return { icon: "✎", color: "var(--accent)", bg: "var(--accent-subtle)", verb: "Updated", noun: "link" };
      case "link.delete":
        return { icon: "✕", color: "var(--danger)", bg: "var(--danger-subtle)", verb: "Deleted", noun: "link" };
      case "upload.create":
        return { icon: "↑", color: "var(--accent)", bg: "var(--accent-subtle)", verb: "Started upload", noun: "" };
      case "upload.complete":
        return { icon: "✓", color: "var(--success)", bg: "var(--success-subtle)", verb: "Uploaded", noun: "file" };
      case "file.revoke":
        return { icon: "⊘", color: "var(--warning)", bg: "var(--warning-subtle)", verb: "Revoked", noun: "file" };
      case "file.delete":
        return { icon: "✕", color: "var(--danger)", bg: "var(--danger-subtle)", verb: "Deleted", noun: "file" };
      default:
        return { icon: "•", color: "var(--fg-muted)", bg: "var(--bg-hover)", verb: action, noun: "" };
    }
  }

  function describe(entry: AuditEntry): string {
    const m = actionMeta(entry.action);
    const detail = parseDetail(entry.detail);

    if (entry.action === "link.create" || entry.action === "link.update" || entry.action === "link.delete") {
      return `${m.verb} link /${entry.subject ?? "?"}`;
    }
    if (entry.action === "upload.create") {
      const name = detail?.name ?? entry.subject ?? "file";
      return `Started upload ${name}`;
    }
    if (entry.action === "upload.complete") {
      const name = detail?.name ?? entry.subject ?? "file";
      return `Uploaded ${name}`;
    }
    if (entry.action === "file.revoke") {
      return `Revoked file ${entry.subject ?? ""}`;
    }
    if (entry.action === "file.delete") {
      const slug = detail?.slug ?? entry.subject ?? "";
      return `Deleted file ${slug}`;
    }
    return `${m.verb} ${entry.subject ?? ""}`;
  }

  function contextLine(entry: AuditEntry): string | null {
    const detail = parseDetail(entry.detail);
    if (!detail) return null;
    if (detail.target) return detail.target;
    if (detail.slug && !entry.action.startsWith("link.")) return `/${detail.slug}`;
    if (detail.size) return formatSize(parseInt(detail.size));
    return null;
  }

  function parseDetail(raw?: string): Record<string, string> | null {
    if (!raw) return null;
    try {
      return JSON.parse(raw);
    } catch {
      return null;
    }
  }

  function formatSize(bytes: number): string {
    if (isNaN(bytes) || bytes === 0) return "";
    const k = 1024;
    const sizes = ["B", "KB", "MB", "GB"];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return `${parseFloat((bytes / Math.pow(k, i)).toFixed(1))} ${sizes[i]}`;
  }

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

  async function load() {
    try {
      entries = await fetchAudit(200);
    } catch { /* will retry */ }
  }

  $effect(() => {
    load();
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") load();
    }, 10_000);
    return () => clearInterval(timer);
  });
</script>

<div class="stack">
  <div class="spread">
    <div class="row" style="gap:0.75rem">
      <h2 style="margin:0">Activity</h2>
      {#if entries.length > 0}
        <span class="chip">{entries.length} events</span>
      {/if}
    </div>
  </div>

  <div class="filter-bar">
    {#each FILTERS as f (f.id)}
      <button
        class="filter-btn"
        class:active={filter === f.id}
        onclick={() => { filter = f.id; }}
      >
        {f.label}
        {#if f.id !== "all"}
          <span class="filter-count">
            {entries.filter((e) => {
              if (f.id === "links") return e.action.startsWith("link.");
              if (f.id === "files") return e.action.startsWith("upload.") || e.action.startsWith("file.");
              if (f.id === "auth") return e.action.startsWith("passkey.") || e.action.startsWith("auth.");
              return false;
            }).length}
          </span>
        {/if}
      </button>
    {/each}
  </div>

  {#if filtered.length === 0}
    <div class="empty-state">
      <div class="empty-icon">📋</div>
      <h3>No activity yet</h3>
      <p>Actions like creating links and uploading files will appear here.</p>
    </div>
  {:else}
    <div class="activity-list">
      {#each filtered as entry (entry.id)}
        {@const m = actionMeta(entry.action)}
        <div class="activity-item">
          <div class="activity-icon" style="color:{m.color};background:{m.bg}">
            {m.icon}
          </div>
          <div class="activity-body">
            <div class="activity-desc">
              {describe(entry)}
            </div>
            {#if contextLine(entry)}
              <div class="activity-context mono small muted">
                {contextLine(entry)}
              </div>
            {/if}
          </div>
          <div class="activity-meta">
            <span class="activity-who muted small">{entry.who}</span>
            <span class="activity-time muted small">{relativeTime(entry.at)}</span>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .filter-bar {
    display: flex;
    gap: 0.35rem;
    flex-wrap: wrap;
  }

  .filter-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.3rem 0.7rem;
    font-family: var(--font);
    font-size: 0.78rem;
    font-weight: 500;
    color: var(--fg-muted);
    background: var(--bg-card);
    border: 1px solid var(--border);
    border-radius: 999px;
    cursor: pointer;
    transition: all 0.15s ease;
  }

  .filter-btn:hover {
    color: var(--fg);
    background: var(--bg-hover);
  }

  .filter-btn.active {
    color: var(--accent);
    border-color: var(--accent);
    background: var(--accent-subtle);
  }

  .filter-count {
    font-size: 0.68rem;
    font-weight: 600;
    background: var(--bg-hover);
    border-radius: 999px;
    padding: 0 0.35rem;
    min-width: 1rem;
    text-align: center;
    line-height: 1.5;
  }

  .filter-btn.active .filter-count {
    background: rgba(59, 130, 246, 0.15);
  }

  .activity-list {
    display: flex;
    flex-direction: column;
    background: var(--bg-card);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    overflow: hidden;
  }

  .activity-item {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    padding: 0.7rem 1rem;
    border-bottom: 1px solid var(--border);
    transition: background 0.1s ease;
  }

  .activity-item:last-child {
    border-bottom: none;
  }

  .activity-item:hover {
    background: var(--bg-hover);
  }

  .activity-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 1.75rem;
    height: 1.75rem;
    border-radius: 50%;
    font-size: 0.82rem;
    font-weight: 700;
    flex-shrink: 0;
    margin-top: 0.1rem;
  }

  .activity-body {
    flex: 1;
    min-width: 0;
  }

  .activity-desc {
    font-size: 0.85rem;
    font-weight: 500;
    line-height: 1.4;
  }

  .activity-context {
    margin-top: 0.15rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .activity-meta {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 0.1rem;
    flex-shrink: 0;
    white-space: nowrap;
  }

  .activity-who {
    font-weight: 500;
  }

  @media (max-width: 640px) {
    .activity-item {
      padding: 0.6rem 0.75rem;
      gap: 0.5rem;
    }

    .activity-meta {
      display: none;
    }

    .activity-desc::after {
      content: attr(data-time);
      margin-left: 0.4rem;
      color: var(--fg-muted);
      font-size: 0.75rem;
      font-weight: 400;
    }
  }
</style>
