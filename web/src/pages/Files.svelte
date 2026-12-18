<script lang="ts">
  import { type AuthState, type FileRecord, fetchFiles, revokeFile, deleteFile } from "../lib/api";
  import { attempt } from "../lib/toasts.svelte";
  import FileUpload from "../lib/components/FileUpload.svelte";
  import FileList from "../lib/components/FileList.svelte";

  let { auth }: { auth: AuthState | null } = $props();

  let files = $state<FileRecord[]>([]);
  let showUpload = $state(false);
  let filter = $state("");
  let refreshTimer = $state<ReturnType<typeof setInterval> | null>(null);

  function formatTotalSize(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
    return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
  }

  let totalSize = $derived(files.reduce((sum, f) => sum + f.size, 0));
  let liveCount = $derived(files.filter(f => !f.revoked).length);

  async function load() {
    try {
      files = await fetchFiles();
    } catch { /* will show empty */ }
  }

  $effect(() => {
    load();
    refreshTimer = setInterval(load, 10000);
    return () => { if (refreshTimer) clearInterval(refreshTimer); };
  });

  function handleUploaded() {
    load();
  }

  async function handleRevoke(id: string) {
    await attempt(() => revokeFile(id), "File revoked");
    load();
  }

  async function handleDelete(id: string) {
    await attempt(() => deleteFile(id), "File deleted");
    load();
  }
</script>

<div class="stack">
  <div class="spread">
    <div>
      <h2>
        Files
        {#if files.length > 0}
          <span class="count-badge">{files.length}</span>
        {/if}
      </h2>
      {#if files.length > 0}
        <p class="small muted" style="margin:0">{liveCount} live · {formatTotalSize(totalSize)} total</p>
      {/if}
    </div>
    <div class="row">
      {#if files.length > 0}
        <input
          type="search"
          placeholder="Search files…"
          bind:value={filter}
          class="search-input"
        />
      {/if}
      {#if auth?.authenticated}
        <button class="btn primary" onclick={() => { showUpload = !showUpload; }}>
          {showUpload ? "Close" : "⬆ Upload"}
        </button>
      {/if}
    </div>
  </div>

  {#if showUpload && auth?.authenticated}
    <FileUpload onuploaded={handleUploaded} />
  {/if}

  <FileList {files} {filter} onrevoke={handleRevoke} ondelete={handleDelete} />
</div>

<style>
  .count-badge {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 1.4rem;
    height: 1.4rem;
    padding: 0 0.4rem;
    font-size: 0.72rem;
    font-weight: 600;
    background: var(--accent);
    color: #fff;
    border-radius: 999px;
    vertical-align: middle;
    margin-left: 0.3rem;
  }
  .search-input {
    min-width: 180px;
  }
</style>
