<script lang="ts">
  import Icon from './Icon.svelte';
  import { untrack } from 'svelte';
  import { api, formatPIN, heading, json, message, when } from './model';
  import type { Range, Share } from './model';

  let {
    range,
    stream,
    routeLabel,
    defaultTitle,
    onClose,
  }: {
    range: Range;
    stream: string | null;
    routeLabel: string;
    defaultTitle: string;
    onClose: () => void;
  } = $props();

  const day = 24 * 60 * 60 * 1000;
  const expiryOptions = [
    { days: 1, label: '1 day' },
    { days: 7, label: '7 days' },
    { days: 30, label: '30 days' },
    { days: 0, label: 'Never' },
  ];

  let title = $state(untrack(() => defaultTitle));
  let expiryDays = $state(7);
  let working = $state(false);
  let error = $state('');
  let notice = $state('');
  let created = $state<Share | null>(null);
  const live = $derived(range.to > Date.now());
  const canNativeShare = typeof navigator.share === 'function';

  async function create(event: SubmitEvent) {
    event.preventDefault();
    working = true;
    error = '';
    notice = '';
    try {
      created = await api<Share>('/api/shares', json('POST', {
        title,
        from: range.from,
        to: range.to,
        stream,
        expiresAt: expiryDays > 0 ? Date.now() + expiryDays * day : null,
      }));
    } catch (err) {
      error = message(err);
    } finally {
      working = false;
    }
  }

  async function copy(value: string, what: string) {
    try {
      await navigator.clipboard.writeText(value);
      notice = what + ' copied to clipboard.';
    } catch {
      notice = 'Select the ' + what.toLowerCase() + ' to copy it.';
    }
  }

  async function nativeShare(item: Share) {
    try {
      await navigator.share({ title: item.title, url: item.url });
    } catch (err) {
      if (!(err instanceof DOMException && err.name === 'AbortError')) notice = 'Sharing failed. Copy the link instead.';
    }
  }
</script>

<section class="panel share-panel" aria-labelledby="share-heading">
  <div class="section-heading">
    <h2 id="share-heading"><Icon name="share" />Share route</h2>
    <button type="button" class="mini-remove" aria-label="Close share options" onclick={onClose}><Icon name="close" /></button>
  </div>
  <p class="muted">{routeLabel} · {heading('Custom', range)}</p>

  {#if created}
    <div class="setup">
      <strong>Public link created</strong>
      <div class="copy-line">
        <span>Link</span>
        <code>{created.url}</code>
        <button type="button" onclick={() => copy(created!.url, 'Link')}>Copy</button>
      </div>
      <div class="copy-line">
        <span>PIN</span>
        <code class="share-pin">{formatPIN(created.pin)}</code>
        <button type="button" onclick={() => copy(created!.pin, 'PIN')}>Copy</button>
      </div>
      <small class="muted">Viewers need this PIN to open the link. Send it separately, for example in a different app.</small>
      <div class="edit-actions">
        {#if canNativeShare}
          <button type="button" onclick={() => nativeShare(created!)}><Icon name="share" size={14} />Share…</button>
        {/if}
        <a class="button-link" href={created.url} target="_blank" rel="noopener noreferrer">Open <Icon name="external" size={14} /></a>
      </div>
      <small class="muted">
        {created.expiresAt ? 'Expires ' + when(created.expiresAt) + '.' : 'Never expires.'}
        The PIN and revoke option are under Profile → Shared links.
      </small>
    </div>
  {:else}
    <form class="share-form" onsubmit={create}>
      <label>
        Title
        <input bind:value={title} required maxlength="120" disabled={working}>
      </label>
      <label>
        Link expires after
        <select bind:value={expiryDays} disabled={working}>
          {#each expiryOptions as option (option.days)}
            <option value={option.days}>{option.label}</option>
          {/each}
        </select>
      </label>
      <p class="muted">
        People with the link and its 8-digit PIN can see this route on a map without signing in. Photos stay private.
        {#if live}Points recorded later in this period also appear on the shared map.{/if}
      </p>
      <button class="primary" disabled={working || !title.trim()}>{working ? 'Creating link…' : 'Create public link'}</button>
    </form>
  {/if}

  {#if error}<p class="feedback error" role="alert">{error}</p>{/if}
  {#if notice}<p class="feedback" role="status">{notice}</p>{/if}
</section>
