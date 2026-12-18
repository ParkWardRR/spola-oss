<script lang="ts">
  import { type AuthState, type Link, deleteLink, fetchLinks, fetchMeta } from "../lib/api";
  import { attempt } from "../lib/toasts.svelte";
  import LinkForm from "../lib/components/LinkForm.svelte";
  import LinkList from "../lib/components/LinkList.svelte";

  let { auth }: { auth: AuthState | null } = $props();

  let links = $state<Link[]>([]);
  let linkBaseUrl = $state("");
  let showForm = $state(false);
  let editSlug = $state<string | null>(null);
  let refreshTimer = $state<ReturnType<typeof setInterval> | null>(null);

  async function load() {
    try {
      links = await fetchLinks();
    } catch {
      /* will show empty */
    }
    try {
      const m = await fetchMeta();
      linkBaseUrl = m.linkUrl || "";
    } catch {}
  }

  $effect(() => {
    load();
    refreshTimer = setInterval(load, 10_000);
    return () => {
      if (refreshTimer) clearInterval(refreshTimer);
    };
  });

  function handleSave(_l: Link) {
    editSlug = null;
    load();
  }

  async function handleDelete(slug: string) {
    await attempt(() => deleteLink(slug), "Link deleted");
    load();
  }

  function handlePick(slug: string) {
    editSlug = slug;
    showForm = false;
  }

  const editingLink = $derived(editSlug ? links.find((l) => l.slug === editSlug) : undefined);
  const totalHits = $derived(links.reduce((sum, l) => sum + l.hits, 0));
</script>

<div class="stack">
  <div class="spread">
    <div class="row" style="gap:0.75rem">
      <h2 style="margin:0">Links</h2>
      {#if links.length > 0}
        <span class="chip">{links.length} links</span>
        <span class="chip">{totalHits.toLocaleString()} hits</span>
      {/if}
    </div>
    {#if auth?.authenticated}
      <button class="btn primary" onclick={() => { showForm = !showForm; editSlug = null; }}>
        {showForm ? "Cancel" : "Create link"}
      </button>
    {/if}
  </div>

  {#if showForm && auth?.authenticated}
    <LinkForm mode="create" onsave={handleSave} />
  {/if}

  {#if editSlug && editingLink && auth?.authenticated}
    <LinkForm mode="edit" link={editingLink} onsave={handleSave} />
  {/if}

  <LinkList {links} {linkBaseUrl} onpick={handlePick} ondelete={handleDelete} />
</div>
