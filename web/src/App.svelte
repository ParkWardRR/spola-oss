<script lang="ts">
  import {
    type AuthState,
    type Link,
    type FileRecord,
    type Meta,
    fetchAuth,
    fetchLinks,
    fetchFiles,
    fetchMeta,
    createLink,
  } from "./lib/api";
  import { attempt, notify } from "./lib/toasts.svelte";
  import Toasts from "./lib/components/Toasts.svelte";
  import SignIn from "./lib/components/SignIn.svelte";
  import DashboardPage from "./pages/Dashboard.svelte";
  import LinksPage from "./pages/Links.svelte";
  import FilesPage from "./pages/Files.svelte";
  import ActivityPage from "./pages/Activity.svelte";
  import AnalyticsPage from "./pages/Analytics.svelte";
  import SettingsPage from "./pages/Settings.svelte";

  const PAGES = [
    { id: "dashboard", label: "Dashboard", icon: "◫" },
    { id: "links", label: "Links", icon: "🔗" },
    { id: "files", label: "Files", icon: "📁" },
    { id: "analytics", label: "Analytics", icon: "⚡" },
    { id: "activity", label: "Activity", icon: "☰" },
    { id: "settings", label: "Settings", icon: "⚙" },
  ] as const;
  type PageID = (typeof PAGES)[number]["id"];

  let page = $state<PageID>("dashboard");
  let auth = $state<AuthState | null>(null);
  let links = $state<Link[]>([]);
  let files = $state<FileRecord[]>([]);
  let meta = $state<Meta | null>(null);
  let loadError = $state("");
  let showQuickCreate = $state(false);
  let quickURL = $state("");
  let quickBusy = $state(false);
  let searchQuery = $state("");
  let showSearch = $state(false);
  let searchInput: HTMLInputElement | undefined = $state();

  function readHash() {
    const raw = window.location.hash.replace(/^#\/?/, "");
    page = (PAGES.find((x) => x.id === raw)?.id ?? "dashboard") as PageID;
  }

  function go(p: PageID) {
    window.location.hash = `#/${p}`;
  }

  async function loadAuth() {
    try {
      auth = await fetchAuth();
      loadError = "";
    } catch (err) {
      loadError = err instanceof Error ? err.message : String(err);
    }
  }

  async function loadData() {
    if (!auth?.authenticated) return;
    try {
      const [l, f, m] = await Promise.all([
        fetchLinks(),
        fetchFiles(),
        fetchMeta(),
      ]);
      links = l;
      files = f;
      meta = m;
    } catch {
      /* will retry on next tick */
    }
  }

  async function refresh() {
    await loadAuth();
    await loadData();
  }

  async function handleQuickCreate() {
    if (!quickURL.trim()) return;
    quickBusy = true;
    try {
      const created = await createLink({ target: quickURL.trim() });
      const base = meta?.linkUrl || window.location.origin;
      const shortUrl = `${base}/${created.slug}`;
      try {
        await navigator.clipboard.writeText(shortUrl);
        notify(`Copied ${shortUrl}`, "success");
      } catch {
        notify("Link created: " + shortUrl, "success");
      }
      quickURL = "";
      showQuickCreate = false;
      await loadData();
    } catch (err) {
      notify(err instanceof Error ? err.message : String(err), "error");
    }
    quickBusy = false;
  }

  function handleKeydown(e: KeyboardEvent) {
    const mod = e.metaKey || e.ctrlKey;
    if (mod && e.key === "k") {
      e.preventDefault();
      showQuickCreate = !showQuickCreate;
      return;
    }
    if (mod && e.key === "/") {
      e.preventDefault();
      showSearch = true;
      requestAnimationFrame(() => searchInput?.focus());
      return;
    }
    if (mod && e.key >= "1" && e.key <= "6") {
      e.preventDefault();
      go(PAGES[parseInt(e.key) - 1].id);
      return;
    }
    if (e.key === "Escape") {
      if (showQuickCreate) showQuickCreate = false;
      if (showSearch) {
        showSearch = false;
        searchQuery = "";
      }
    }
  }

  let totalHits = $derived(links.reduce((s, l) => s + l.hits, 0));
  let totalStorage = $derived(files.reduce((s, f) => s + f.size, 0));
  let isTailnet = $derived(auth?.viaTailnet ?? false);

  $effect(() => {
    readHash();
    window.addEventListener("hashchange", readHash);
    window.addEventListener("keydown", handleKeydown);
    loadAuth().then(loadData);
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") refresh();
    }, 10_000);
    return () => {
      window.removeEventListener("hashchange", readHash);
      window.removeEventListener("keydown", handleKeydown);
      clearInterval(timer);
    };
  });
</script>

{#if auth?.authenticated}
  <main class="app">
    <header class="app-header">
      <div class="app-header-left">
        <a class="app-logo" href="#/" onclick={() => go("dashboard")}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
            <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
          </svg>
          <h1>spola</h1>
        </a>
        <div class="connection-badge">
          <span class="status-dot" class:online={isTailnet} class:warning={!isTailnet}></span>
          {isTailnet ? "Tailnet" : "Public"}
        </div>
      </div>
      <div class="app-header-right">
        {#if showSearch}
          <div class="search-bar">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
            <input
              bind:this={searchInput}
              bind:value={searchQuery}
              placeholder="Search links & files…"
              onblur={() => { if (!searchQuery) showSearch = false; }}
            />
          </div>
        {:else}
          <button class="btn ghost small" onclick={() => { showSearch = true; requestAnimationFrame(() => searchInput?.focus()); }}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/></svg>
            <span class="kbd">⌘/</span>
          </button>
        {/if}
        <button class="btn primary small" onclick={() => (showQuickCreate = true)}>
          + New <span class="kbd" style="color:rgba(255,255,255,0.6);border-color:rgba(255,255,255,0.2);background:rgba(255,255,255,0.1)">⌘K</span>
        </button>
        <span class="user-badge">{auth.user}</span>
      </div>
    </header>

    {#if loadError}
      <p class="banner bad">Could not reach the server: {loadError}</p>
    {/if}

    <nav>
      {#each PAGES as p, i (p.id)}
        <button aria-current={page === p.id ? "page" : undefined} onclick={() => go(p.id)}>
          <span class="tab-icon">{p.icon}</span>
          {p.label}
          {#if p.id === "links" && links.length > 0}
            <span class="tab-count">{links.length}</span>
          {:else if p.id === "files" && files.length > 0}
            <span class="tab-count">{files.length}</span>
          {/if}
        </button>
      {/each}
    </nav>

    <div class="page-enter" style="display:contents">
      {#if page === "dashboard"}
        <DashboardPage {auth}
          onnavigate={(p) => go(p as PageID)}
        />
      {:else if page === "links"}
        <LinksPage {auth} />
      {:else if page === "files"}
        <FilesPage {auth} />
      {:else if page === "analytics"}
        <AnalyticsPage {auth} />
      {:else if page === "activity"}
        <ActivityPage {auth} />
      {:else if page === "settings" && auth}
        <SettingsPage {auth}
          onchange={refresh}
        />
      {/if}
    </div>

    <button class="fab" onclick={() => (showQuickCreate = true)} aria-label="Create link">+</button>
  </main>
{:else}
  <main class="app" style="display:flex;align-items:center;justify-content:center;min-height:80vh">
    {#if loadError}
      <div style="text-align:center">
        <p class="banner bad" style="margin-bottom:1rem">{loadError}</p>
        <button class="btn primary" onclick={loadAuth}>Retry</button>
      </div>
    {:else if auth}
      <SignIn {auth} onchange={refresh} />
    {:else}
      <div style="text-align:center">
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="var(--accent)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" style="margin-bottom:1rem">
          <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
          <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
        </svg>
        <h1 style="margin-bottom:0.5rem">spola</h1>
        <p class="muted">Connecting…</p>
      </div>
    {/if}
  </main>
{/if}

{#if showQuickCreate}
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="modal-backdrop" onclick={() => (showQuickCreate = false)}>
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="modal" onclick={(e) => e.stopPropagation()}>
      <div class="modal-header">
        <h2>Quick Create</h2>
        <button class="btn icon-btn" onclick={() => (showQuickCreate = false)}>✕</button>
      </div>
      <form onsubmit={(e) => { e.preventDefault(); handleQuickCreate(); }} style="display:flex;gap:0.5rem">
        <input
          bind:value={quickURL}
          placeholder="Paste a URL to shorten…"
          type="url"
          required
          autofocus
          style="flex:1"
        />
        <button class="btn primary" type="submit" disabled={quickBusy || !quickURL.trim()}>
          {quickBusy ? "…" : "Shorten"}
        </button>
      </form>
      <p class="small muted" style="margin-top:0.5rem">
        Auto-generates a slug and copies the short URL to your clipboard.
      </p>
    </div>
  </div>
{/if}

<Toasts />
