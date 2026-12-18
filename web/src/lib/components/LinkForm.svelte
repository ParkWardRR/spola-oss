<script lang="ts">
  import { type Link, createLink, updateLink, fetchMeta } from "../api";
  import { attempt } from "../toasts.svelte";
  import { notify } from "../toasts.svelte";
  import HealthChecks from "./HealthChecks.svelte";

  let {
    mode,
    link,
    onsave,
  }: {
    mode: "create" | "edit";
    link?: Link;
    onsave: (l: Link) => void;
  } = $props();

  let target = $state(link?.target ?? "");
  let slug = $state(link?.slug ?? "");
  let slugStyle = $state<"words" | "short" | "nano">("words");
  let status = $state(link?.status ?? 302);
  let expiresAt = $state(link?.expiresAt ?? "");
  let expiryPreset = $state("none");
  let busy = $state(false);
  let error = $state("");
  let createdLink = $state<Link | null>(null);
  let copied = $state(false);
  let linkBaseUrl = $state("");

  function applyExpiryPreset(preset: string) {
    expiryPreset = preset;
    if (preset === "none") {
      expiresAt = "";
      return;
    }
    const now = new Date();
    const offsets: Record<string, number> = {
      "1h": 60 * 60 * 1000,
      "24h": 24 * 60 * 60 * 1000,
      "7d": 7 * 24 * 60 * 60 * 1000,
      "30d": 30 * 24 * 60 * 60 * 1000,
    };
    if (offsets[preset]) {
      const exp = new Date(now.getTime() + offsets[preset]);
      expiresAt = exp.toISOString().slice(0, 16);
    }
  }

  $effect(() => {
    fetchMeta().then((m) => { linkBaseUrl = m.linkUrl || ""; }).catch(() => {});
  });

  function shortUrl(l: Link): string {
    const base = linkBaseUrl || window.location.origin;
    return `${base}/${l.slug}`;
  }

  async function copyToClipboard(l: Link) {
    const url = shortUrl(l);
    try {
      await navigator.clipboard.writeText(url);
      copied = true;
      setTimeout(() => (copied = false), 2000);
    } catch {
      notify("Could not copy to clipboard", "error");
    }
  }

  async function submit() {
    error = "";
    if (!target.trim()) {
      error = "Target URL is required";
      return;
    }
    try {
      new URL(target);
    } catch {
      error = "Enter a valid URL (include https://)";
      return;
    }
    busy = true;
    if (mode === "create") {
      await attempt(
        async () => {
          const l = await createLink({
            target: target.trim(),
            slug: slug.trim() || undefined,
            status,
            expiresAt: expiresAt || undefined,
            slugStyle: slug.trim() ? undefined : slugStyle,
          });
          createdLink = l;
          await copyToClipboard(l);
          onsave(l);
        },
        "Link created — URL copied",
      );
      busy = false;
    } else if (link) {
      await attempt(
        async () => {
          const l = await updateLink(link!.slug, {
            target: target.trim(),
            status,
            expiresAt: expiresAt || undefined,
          });
          onsave(l);
        },
        "Link updated",
      );
      busy = false;
    }
  }
</script>

<div class="card stack">
  <h2>{mode === "create" ? "Create a link" : `Edit /${link?.slug}`}</h2>

  {#if createdLink}
    <div class="created">
      <span class="short-url mono">{shortUrl(createdLink)}</span>
      <span class="small muted">&rarr; {createdLink.target}</span>
      <button class="btn small" onclick={() => copyToClipboard(createdLink!)}>
        {copied ? "Copied" : "Copy URL"}
      </button>
    </div>
    <HealthChecks slug={createdLink.slug} />
  {/if}

  <form onsubmit={(e) => { e.preventDefault(); submit(); }}>
    <div class="field">
      <label for="lf-target">Target URL</label>
      <input
        id="lf-target"
        type="url"
        placeholder="https://example.com/long-page"
        bind:value={target}
        required
        style="width:100%"
      />
    </div>

    {#if mode === "create"}
      <div class="field">
        <label for="lf-slug">Custom slug <span class="small muted">(optional)</span></label>
        <input
          id="lf-slug"
          type="text"
          placeholder="auto-generated if empty"
          bind:value={slug}
          pattern="[a-zA-Z0-9_-]+"
          style="width:100%"
        />
      </div>
      {#if !slug.trim()}
        <div class="field">
          <label>Slug style</label>
          <div class="slug-style-row">
            <button type="button" class="slug-style-btn" class:active={slugStyle === "words"} onclick={() => slugStyle = "words"}>
              <span class="slug-style-label">Words</span>
              <span class="slug-style-example">amber-cove-whisper</span>
            </button>
            <button type="button" class="slug-style-btn" class:active={slugStyle === "short"} onclick={() => slugStyle = "short"}>
              <span class="slug-style-label">Short</span>
              <span class="slug-style-example">a7Bx3Q</span>
            </button>
            <button type="button" class="slug-style-btn" class:active={slugStyle === "nano"} onclick={() => slugStyle = "nano"}>
              <span class="slug-style-label">Nano</span>
              <span class="slug-style-example">V1StGXR8</span>
            </button>
          </div>
        </div>
      {/if}
    {/if}

    <div class="row">
      <div class="field">
        <label for="lf-status">Redirect</label>
        <select id="lf-status" bind:value={status}>
          <option value={302}>302 Temporary</option>
          <option value={301}>301 Permanent</option>
        </select>
      </div>
      <div class="field">
        <label>Expires</label>
        <div class="expiry-row">
          <button type="button" class="expiry-btn" class:active={expiryPreset === "none"} onclick={() => applyExpiryPreset("none")}>Never</button>
          <button type="button" class="expiry-btn" class:active={expiryPreset === "1h"} onclick={() => applyExpiryPreset("1h")}>1h</button>
          <button type="button" class="expiry-btn" class:active={expiryPreset === "24h"} onclick={() => applyExpiryPreset("24h")}>24h</button>
          <button type="button" class="expiry-btn" class:active={expiryPreset === "7d"} onclick={() => applyExpiryPreset("7d")}>7d</button>
          <button type="button" class="expiry-btn" class:active={expiryPreset === "30d"} onclick={() => applyExpiryPreset("30d")}>30d</button>
          <button type="button" class="expiry-btn" class:active={expiryPreset === "custom"} onclick={() => { expiryPreset = "custom"; }}>Custom</button>
        </div>
        {#if expiryPreset === "custom" || (expiresAt && expiryPreset !== "none")}
          <input id="lf-expires" type="datetime-local" bind:value={expiresAt} style="margin-top:0.3rem" />
        {/if}
      </div>
    </div>

    {#if error}
      <p class="small" style="color:var(--danger);margin:0">{error}</p>
    {/if}

    <div class="row" style="margin-top:0.5rem">
      <button class="btn primary" type="submit" disabled={busy}>
        {mode === "create" ? "Create" : "Save"}
      </button>
    </div>
  </form>
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    margin-bottom: 0.6rem;
  }
  .field label {
    font-size: 0.82rem;
    font-weight: 500;
  }
  .created {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
    padding: 0.5rem 0.75rem;
    background: var(--bg-hover);
    border-radius: var(--radius-sm);
  }
  .short-url {
    color: var(--accent);
    font-weight: 500;
    word-break: break-all;
  }
  .slug-style-row {
    display: flex;
    gap: 0.4rem;
  }
  .slug-style-btn {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.15rem;
    padding: 0.5rem 0.3rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg);
    cursor: pointer;
    transition: border-color 0.15s, background 0.15s;
    color: var(--fg);
    font-family: var(--font);
  }
  .slug-style-btn:hover {
    border-color: var(--accent);
  }
  .slug-style-btn.active {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 10%, transparent);
  }
  .slug-style-label {
    font-size: 0.82rem;
    font-weight: 600;
  }
  .slug-style-example {
    font-size: 0.72rem;
    font-family: var(--mono);
    color: var(--fg-muted);
  }
  .expiry-row {
    display: flex;
    gap: 0.3rem;
    flex-wrap: wrap;
  }
  .expiry-btn {
    padding: 0.3rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg);
    cursor: pointer;
    font-size: 0.78rem;
    font-family: var(--font);
    color: var(--fg);
    transition: border-color 0.15s, background 0.15s;
  }
  .expiry-btn:hover {
    border-color: var(--accent);
  }
  .expiry-btn.active {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 10%, transparent);
    color: var(--accent);
    font-weight: 600;
  }
</style>
