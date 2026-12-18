<script lang="ts">
  import { createUpload, uploadToS3, completeUpload, fetchMeta } from "../api";
  import { attempt } from "../toasts.svelte";

  let { onuploaded }: { onuploaded: () => void } = $props();

  interface QueueItem {
    file: File;
    progress: number;
    status: "pending" | "uploading" | "done" | "error";
    error?: string;
    slug?: string;
    abortController?: AbortController;
  }

  let dragging = $state(false);
  let queue = $state<QueueItem[]>([]);
  let linkUrl = $state("");

  let uploading = $derived(queue.some(q => q.status === "uploading"));

  async function loadMeta() {
    try {
      const m = await fetchMeta();
      linkUrl = m.linkUrl || "";
    } catch { /* ignore */ }
  }
  $effect(() => { loadMeta(); });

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
    if (ct.includes("zip") || ct.includes("tar") || ct.includes("gzip")) return "📦";
    return "📎";
  }

  async function addFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    const items: QueueItem[] = [];
    for (let i = 0; i < files.length; i++) {
      items.push({ file: files[i], progress: 0, status: "pending" });
    }
    queue = [...queue, ...items];
    for (const item of items) {
      await processItem(item);
    }
  }

  async function processItem(item: QueueItem) {
    item.status = "uploading";
    queue = [...queue];

    try {
      const ticket = await createUpload({
        name: item.file.name,
        size: item.file.size,
        contentType: item.file.type || "application/octet-stream",
      });

      await uploadToS3(
        ticket.putUrl,
        item.file,
        item.file.type || "application/octet-stream",
        (pct) => {
          item.progress = pct;
          queue = [...queue];
        }
      );

      await completeUpload(ticket.upload.id);

      item.status = "done";
      item.slug = ticket.slug;
      item.progress = 100;
      queue = [...queue];

      if (linkUrl && ticket.slug) {
        try {
          await navigator.clipboard.writeText(`${linkUrl}/${ticket.slug}`);
        } catch { /* clipboard may not be available */ }
      }

      onuploaded();
    } catch (e) {
      item.status = "error";
      item.error = e instanceof Error ? e.message : "Upload failed";
      queue = [...queue];
    }
  }

  function removeItem(index: number) {
    queue = queue.filter((_, i) => i !== index);
  }

  function clearDone() {
    queue = queue.filter(q => q.status !== "done");
  }

  function ondragover(e: DragEvent) {
    e.preventDefault();
    dragging = true;
  }
  function ondragleave() {
    dragging = false;
  }
  function ondrop(e: DragEvent) {
    e.preventDefault();
    dragging = false;
    addFiles(e.dataTransfer?.files ?? null);
  }
  function onchange(e: Event) {
    const input = e.target as HTMLInputElement;
    addFiles(input.files);
    input.value = "";
  }
</script>

<div
  class="dropzone"
  class:active={dragging}
  role="button"
  tabindex="0"
  ondragover={ondragover}
  ondragleave={ondragleave}
  ondrop={ondrop}
  onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') document.getElementById('file-input')?.click(); }}
>
  <div class="drop-content">
    <span class="drop-icon">📤</span>
    <p>Drop files here or <label class="file-label">browse<input id="file-input" type="file" multiple onchange={onchange} /></label></p>
    <p class="small muted">Up to 1 GB per file</p>
  </div>
</div>

{#if queue.length > 0}
  <div class="queue">
    <div class="spread">
      <span class="small muted">{queue.length} file{queue.length !== 1 ? 's' : ''}</span>
      {#if queue.some(q => q.status === "done")}
        <button class="btn small" onclick={clearDone}>Clear completed</button>
      {/if}
    </div>

    {#each queue as item, i (i)}
      <div class="queue-item" class:done={item.status === "done"} class:error={item.status === "error"}>
        <div class="queue-info">
          <span class="file-icon">{fileTypeIcon(item.file.type)}</span>
          <div class="queue-details">
            <span class="queue-name">{item.file.name}</span>
            <span class="small muted">{formatSize(item.file.size)}</span>
          </div>
          <div class="queue-status">
            {#if item.status === "pending"}
              <span class="small muted">Waiting…</span>
            {:else if item.status === "uploading"}
              <span class="small mono">{item.progress.toFixed(0)}%</span>
            {:else if item.status === "done"}
              <span class="small" style="color:var(--success)">✓ Done</span>
            {:else if item.status === "error"}
              <span class="small" style="color:var(--danger)">✗ {item.error}</span>
            {/if}
          </div>
          {#if item.status !== "uploading"}
            <button class="remove-btn" onclick={() => removeItem(i)} title="Remove">×</button>
          {/if}
        </div>
        {#if item.status === "uploading"}
          <div class="progress-bar">
            <div class="progress-fill" style="width:{item.progress}%"></div>
          </div>
        {/if}
        {#if item.status === "done" && item.slug && linkUrl}
          <div class="queue-link small mono muted">{linkUrl}/{item.slug}</div>
        {/if}
      </div>
    {/each}
  </div>
{/if}

<style>
  .dropzone {
    border: 2px dashed var(--border);
    border-radius: var(--radius);
    padding: 2rem 1rem;
    text-align: center;
    cursor: pointer;
    transition: border-color 0.2s, background 0.2s;
  }
  .dropzone.active {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 8%, transparent);
  }
  .drop-content p {
    margin: 0.3rem 0;
  }
  .drop-icon {
    font-size: 2rem;
    display: block;
    margin-bottom: 0.5rem;
  }
  .file-label {
    color: var(--accent);
    cursor: pointer;
    text-decoration: underline;
  }
  .file-label input {
    display: none;
  }
  .queue {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    margin-top: 0.75rem;
  }
  .queue-item {
    padding: 0.6rem 0.75rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-card);
  }
  .queue-item.done {
    border-color: color-mix(in srgb, var(--success) 30%, var(--border));
  }
  .queue-item.error {
    border-color: color-mix(in srgb, var(--danger) 30%, var(--border));
  }
  .queue-info {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .file-icon {
    font-size: 1.2rem;
    flex-shrink: 0;
  }
  .queue-details {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .queue-name {
    font-size: 0.88rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .queue-status {
    flex-shrink: 0;
  }
  .remove-btn {
    background: none;
    border: none;
    font-size: 1.1rem;
    color: var(--fg-muted);
    cursor: pointer;
    padding: 0 0.3rem;
    line-height: 1;
  }
  .remove-btn:hover {
    color: var(--danger);
  }
  .progress-bar {
    width: 100%;
    height: 4px;
    background: var(--border);
    border-radius: 2px;
    overflow: hidden;
    margin-top: 0.4rem;
  }
  .progress-fill {
    height: 100%;
    background: var(--accent);
    border-radius: 2px;
    transition: width 0.15s ease;
  }
  .queue-link {
    margin-top: 0.3rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
