<script lang="ts">
  import { type AuthState, type Meta, fetchMeta, fetchAuth } from "../lib/api";
  import SignIn from "../lib/components/SignIn.svelte";

  let { auth, onchange }: { auth: AuthState; onchange: () => void } = $props();

  let meta = $state<Meta | null>(null);
  let pingMs = $state<number | null>(null);
  let pingStatus = $state<"idle" | "testing" | "ok" | "fail">("idle");
  let serverReachable = $state<boolean | null>(null);

  $effect(() => {
    fetchMeta()
      .then((m) => { meta = m; serverReachable = true; })
      .catch(() => { serverReachable = false; });
  });

  async function testConnection() {
    pingStatus = "testing";
    const start = performance.now();
    try {
      await fetchAuth();
      pingMs = Math.round(performance.now() - start);
      pingStatus = "ok";
      serverReachable = true;
    } catch {
      pingMs = null;
      pingStatus = "fail";
      serverReachable = false;
    }
  }

  function isTailnet(): boolean {
    return location.hostname.includes("ts.net") || location.port === "8091";
  }
</script>

<div class="stack">
  <!-- Server Health -->
  <div class="card stack">
    <div class="spread">
      <h2>Server</h2>
      {#if serverReachable === true}
        <span class="chip chip-ok"><span class="dot"></span> Connected</span>
      {:else if serverReachable === false}
        <span class="chip chip-bad"><span class="dot-red"></span> Unreachable</span>
      {:else}
        <span class="chip"><span class="dot-gray"></span> Checking…</span>
      {/if}
    </div>

    <table class="info-table">
      <tbody>
        <tr>
          <td class="label">Endpoint</td>
          <td>
            <span class="mono small">{location.origin}</span>
            {#if isTailnet()}
              <span class="chip chip-tailnet" style="margin-left:0.4rem">🛡 Tailnet</span>
            {:else}
              <span class="chip" style="margin-left:0.4rem">🌐 Public</span>
            {/if}
          </td>
        </tr>
        {#if meta}
          <tr>
            <td class="label">Version</td>
            <td class="mono">{meta.version}</td>
          </tr>
          <tr>
            <td class="label">Link URL</td>
            <td class="mono small">{meta.linkUrl}</td>
          </tr>
          <tr>
            <td class="label">Total Links</td>
            <td>{meta.links}</td>
          </tr>
        {/if}
        {#if pingMs !== null}
          <tr>
            <td class="label">Latency</td>
            <td>
              <span class="mono" class:fast={pingMs < 100} class:slow={pingMs > 500}>{pingMs}ms</span>
            </td>
          </tr>
        {/if}
      </tbody>
    </table>

    <div class="row">
      <button class="btn" onclick={testConnection} disabled={pingStatus === "testing"}>
        {pingStatus === "testing" ? "Testing…" : "Test connection"}
      </button>
      {#if pingStatus === "ok"}
        <span class="small" style="color:var(--success)">✓ Server is healthy</span>
      {:else if pingStatus === "fail"}
        <span class="small" style="color:var(--danger)">✗ Connection failed</span>
      {/if}
    </div>
  </div>

  <!-- Authentication -->
  <SignIn {auth} {onchange} />

  <!-- Keyboard Shortcuts -->
  <div class="card stack">
    <h2>Keyboard shortcuts</h2>
    <div class="shortcuts">
      <div class="shortcut-row">
        <kbd>1</kbd><span class="muted">Dashboard</span>
      </div>
      <div class="shortcut-row">
        <kbd>2</kbd><span class="muted">Links</span>
      </div>
      <div class="shortcut-row">
        <kbd>3</kbd><span class="muted">Files</span>
      </div>
      <div class="shortcut-row">
        <kbd>4</kbd><span class="muted">Analytics</span>
      </div>
      <div class="shortcut-row">
        <kbd>5</kbd><span class="muted">Activity</span>
      </div>
      <div class="shortcut-row">
        <kbd>6</kbd><span class="muted">Settings</span>
      </div>
      <div class="shortcut-row">
        <kbd>/</kbd><span class="muted">Focus search</span>
      </div>
      <div class="shortcut-row">
        <kbd>n</kbd><span class="muted">New link</span>
      </div>
    </div>
  </div>

  <!-- About -->
  <div class="card stack">
    <h2>About</h2>
    <p class="small muted" style="margin:0">
      spola is a self-hosted link shortener and file sharer.
      Built with Go, Svelte, SQLite, and Bunny CDN.
    </p>
    {#if meta}
      <table class="info-table">
        <tbody>
          <tr><td class="label">Version</td><td class="mono">{meta.version}</td></tr>
          <tr><td class="label">Auth</td><td>{auth.authenticated ? `${auth.user} via ${auth.method}` : "Not signed in"}</td></tr>
          <tr><td class="label">Passkeys</td><td>{auth.passkeys} registered</td></tr>
        </tbody>
      </table>
    {/if}
  </div>
</div>

<style>
  .info-table {
    width: 100%;
  }
  .info-table td {
    border-bottom: 1px solid var(--border);
    padding: 0.4rem 0.5rem;
    font-size: 0.88rem;
  }
  .info-table tr:last-child td {
    border-bottom: none;
  }
  .label {
    width: 110px;
    color: var(--fg-muted);
    font-size: 0.82rem;
    font-weight: 500;
  }
  .chip-ok {
    color: var(--success);
  }
  .chip-bad {
    color: var(--danger);
  }
  .chip-tailnet {
    color: var(--success);
    font-size: 0.72rem;
  }
  .dot-red {
    display: inline-block;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--danger);
  }
  .dot-gray {
    display: inline-block;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  .fast {
    color: var(--success);
  }
  .slow {
    color: var(--danger);
  }
  .shortcuts {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 0.4rem 1.5rem;
  }
  .shortcut-row {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    font-size: 0.85rem;
  }
  kbd {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 1.6rem;
    height: 1.5rem;
    padding: 0 0.4rem;
    font-family: var(--mono);
    font-size: 0.75rem;
    color: var(--fg);
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 4px;
    box-shadow: 0 1px 0 var(--border);
  }
</style>
