<script lang="ts">
  import { type HealthCheck, verifyLink } from "../api";

  let { slug }: { slug: string } = $props();

  let checks = $state<HealthCheck[]>([]);
  let running = $state(true);
  let error = $state("");

  const NAMES = [
    "Storage object written",
    "Edge script responds",
    "Redirect target correct",
    "CDN cache populated",
  ];

  async function run() {
    running = true;
    error = "";
    checks = NAMES.map((name) => ({
      name,
      status: "skip" as const,
      detail: "Waiting...",
      elapsed: 0,
    }));

    try {
      const result = await verifyLink(slug);
      checks = result;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
    running = false;
  }

  $effect(() => {
    slug;
    run();
  });

  const allPassed = $derived(
    !running && !error && checks.length > 0 && checks.every((c) => c.status === "pass"),
  );
  const totalMs = $derived(checks.reduce((s, c) => s + c.elapsed, 0));
</script>

<div class="hc-panel">
  <div class="hc-header">
    <span class="hc-title">
      {#if running}
        Verifying link...
      {:else if allPassed}
        All checks passed
      {:else if error}
        Verification failed
      {:else}
        Verification complete
      {/if}
    </span>
    {#if !running}
      <button class="btn small" onclick={run}>Re-run</button>
    {/if}
  </div>

  {#if error}
    <p class="small" style="color:var(--danger);margin:0.25rem 0 0">{error}</p>
  {/if}

  <ul class="hc-list">
    {#each checks as c, i (c.name)}
      <li class="hc-item">
        <span class="hc-icon" class:pass={c.status === "pass"} class:fail={c.status === "fail"} class:waiting={c.status === "skip" && running}>
          {#if c.status === "pass"}
            &#10003;
          {:else if c.status === "fail"}
            &#10007;
          {:else if running && c.detail === "Waiting..."}
            <span class="spinner"></span>
          {:else}
            &#8212;
          {/if}
        </span>
        <span class="hc-body">
          <span class="hc-name">{c.name}</span>
          <span class="hc-detail small muted">
            {#if c.status !== "skip" || !running}
              {c.detail}
              {#if c.elapsed > 0}
                <span class="hc-ms">{c.elapsed}ms</span>
              {/if}
            {/if}
          </span>
        </span>
      </li>
    {/each}
  </ul>

  {#if !running && totalMs > 0}
    <p class="small muted" style="margin:0.25rem 0 0;text-align:right">
      Total: {totalMs}ms
    </p>
  {/if}
</div>

<style>
  .hc-panel {
    background: var(--bg-hover);
    border-radius: var(--radius-sm);
    padding: 0.75rem 1rem;
    margin-top: 0.5rem;
  }
  .hc-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.5rem;
  }
  .hc-title {
    font-weight: 600;
    font-size: 0.85rem;
  }
  .hc-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }
  .hc-item {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
  }
  .hc-icon {
    width: 1.2rem;
    text-align: center;
    font-weight: 700;
    font-size: 0.85rem;
    flex-shrink: 0;
    margin-top: 0.1rem;
  }
  .hc-icon.pass { color: var(--success); }
  .hc-icon.fail { color: var(--danger); }
  .hc-body {
    display: flex;
    flex-direction: column;
  }
  .hc-name {
    font-size: 0.85rem;
    font-weight: 500;
  }
  .hc-detail {
    font-size: 0.78rem;
    word-break: break-word;
  }
  .hc-ms {
    opacity: 0.6;
    margin-left: 0.3rem;
  }
  .spinner {
    display: inline-block;
    width: 12px;
    height: 12px;
    border: 2px solid var(--border);
    border-top-color: var(--accent);
    border-radius: 50%;
    animation: spin 0.6s linear infinite;
  }
  @keyframes spin {
    to { transform: rotate(360deg); }
  }
</style>
