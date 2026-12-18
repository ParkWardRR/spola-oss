<script lang="ts">
  import {
    type AuthState,
    type PasskeyInfo,
    deletePasskey,
    fetchPasskeys,
    logout,
    passkeysAvailable,
    registerPasskey,
    signInWithPasskey,
  } from "../api";
  import { attempt, notify } from "../toasts.svelte";

  let { auth, onchange }: { auth: AuthState; onchange: () => void } = $props();

  let busy = $state(false);
  let setupCode = $state("");
  let keyName = $state("");
  let passkeys = $state<PasskeyInfo[]>([]);

  function fmtDate(s: string): string {
    if (!s || s.startsWith("0001")) return "";
    return new Date(s).toLocaleDateString(undefined, {
      year: "numeric",
      month: "short",
      day: "numeric",
    });
  }

  $effect(() => {
    if (!auth.authenticated) {
      passkeys = [];
      return;
    }
    fetchPasskeys()
      .then((p) => (passkeys = p))
      .catch(() => {});
  });

  async function run(fn: () => Promise<unknown>, ok: string) {
    busy = true;
    const done = await attempt(fn, ok);
    busy = false;
    if (done) onchange();
  }
</script>

<div class="card stack">
  <div class="spread">
    <h2>Authentication</h2>
    {#if auth.authenticated}
      <span class="chip"><span class="dot"></span>
        Signed in as {auth.user}{auth.method === "tailnet" ? " over the tailnet" : ""}
      </span>
    {/if}
  </div>

  <p class="small secondary">
    Changes need proof of identity: a passkey on this site, or a connection over
    the tailnet from an approved account.
  </p>

  {#if auth.authenticated}
    {#if auth.method === "passkey"}
      <div>
        <h3>Passkeys on this account</h3>
        <ul class="keys">
          {#each passkeys as k (k.id)}
            <li>
              <span>{k.name}</span>
              <span class="small muted">
                added {fmtDate(k.created)}{k.lastUsed && !k.lastUsed.startsWith("0001")
                  ? ` · last used ${fmtDate(k.lastUsed)}`
                  : ""}
              </span>
              <button
                class="btn small"
                disabled={busy}
                onclick={() => run(() => deletePasskey(k.id), "Passkey removed")}
              >Remove</button>
            </li>
          {/each}
        </ul>
      </div>
    {/if}

    <div class="row">
      <input type="text" placeholder="Name for a new passkey (optional)" bind:value={keyName} />
      <button
        class="btn"
        disabled={busy || !passkeysAvailable()}
        onclick={() => run(() => registerPasskey(keyName), "Passkey added")}
      >Add a passkey</button>
      <button class="btn" disabled={busy} onclick={() => run(() => logout(), "Signed out")}>
        Sign out
      </button>
    </div>
  {:else if !passkeysAvailable()}
    <p class="banner small">
      This browser will not offer passkeys on a plain connection. Open this site over
      HTTPS to use one, or make changes over the
      tailnet{auth.tailnetUrl ? ` at ${auth.tailnetUrl}` : ""}.
    </p>
  {:else if auth.setupRequired}
    <div class="stack">
      <p class="banner small">
        No passkey has been set up yet. Read the one-time code on the server with
        <span class="mono">sudo cat /var/lib/spola/setup-code</span>, then use it
        once to register the first passkey.
      </p>
      <div class="row">
        <input type="text" placeholder="One-time setup code" bind:value={setupCode} />
        <input type="text" placeholder="Name for this passkey" bind:value={keyName} />
        <button
          class="btn primary"
          disabled={busy || !setupCode.trim()}
          onclick={() => {
            if (!setupCode.trim()) {
              notify("Enter the setup code first", "error");
              return;
            }
            run(() => registerPasskey(keyName, setupCode), "Passkey registered");
          }}
        >Register the first passkey</button>
      </div>
    </div>
  {:else}
    <div class="row">
      <button class="btn primary" disabled={busy} onclick={() => run(() => signInWithPasskey(), "Signed in")}>
        Sign in with a passkey
      </button>
      {#if auth.tailnetUrl}
        <span class="small muted">or open {auth.tailnetUrl} over the tailnet</span>
      {/if}
    </div>
  {/if}
</div>

<style>
  .keys {
    list-style: none;
    margin: 0.3rem 0 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }
  .keys li {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-wrap: wrap;
  }
</style>
