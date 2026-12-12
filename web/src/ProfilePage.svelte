<script lang="ts">
  import Icon from './Icon.svelte';
  import { onMount } from 'svelte';
  import DeviceForm from './DeviceForm.svelte';
  import DateTimeField from './DateTimeField.svelte';
  import { api, calendarRange, downloadGPX, formatCoords, formatDate, formatPIN, heading, json, message, parseDateRange, when, whenShort } from './model';
  import type { Immich, Key, Range, RecentUpload, Share, TrackingDevice } from './model';

  let {
    user,
    immich,
    selectedRange,
    recentUploads,
    recentLoading,
    onClose,
    onImmich,
    onOpenImport,
    onDeviceChanged,
    onRefreshRecent,
    onJumpToUpload,
    onLogout,
  }: {
    user: { name: string };
    immich: Immich | null;
    selectedRange: Range;
    recentUploads: RecentUpload[];
    recentLoading: boolean;
    onClose: () => void;
    onImmich: (value: Immich) => void;
    onOpenImport: () => void;
    onDeviceChanged: () => void;
    onRefreshRecent: () => void;
    onJumpToUpload: (item: RecentUpload) => void;
    onLogout: () => void;
  } = $props();

  const KEY_MASK = '********************';

  let keys = $state<Key[]>([]);
  let devices = $state<TrackingDevice[]>([]);
  let devicesLoading = $state(true);
  let editingDevice = $state<number | null>(null);
  let name = $state('');
  let secret = $state<{ key: string; url: string } | null>(null);
  let photoKey = $state('');
  let editingPhotoKey = $state(false);
  let working = $state(false);
  let error = $state('');
  let notice = $state('');
  let confirmRevoke = $state<number | null>(null);
  let shares = $state<Share[]>([]);
  let sharesLoading = $state(true);
  let confirmUnshare = $state<number | null>(null);
  let exportFromDate = $state('');
  let exportToDate = $state('');
  let exportFromTime = $state('');
  let exportToTime = $state('');
  let exporting = $state(false);
  const body = '{"lat": %LAT, "lon": %LON, "time": "%TIME"}';

  const showingSavedMask = $derived(!!immich?.connected && !editingPhotoKey && photoKey === '');

  function setExportDates(range: Range) {
    exportFromDate = formatDate(range.from);
    exportToDate = formatDate(Math.max(range.from, range.to - 1));
    exportFromTime = '';
    exportToTime = '';
  }

  function applyPreset(preset: 'view' | 'today' | 'week' | 'month' | 'year') {
    const now = new Date();
    if (preset === 'view') {
      setExportDates(selectedRange);
    } else if (preset === 'today') {
      setExportDates(calendarRange('Day', now));
    } else if (preset === 'week') {
      const today = calendarRange('Day', now);
      const start = new Date(today.from);
      start.setDate(start.getDate() - 6);
      setExportDates({ from: +start, to: today.to });
    } else if (preset === 'month') {
      setExportDates(calendarRange('Month', now));
    } else {
      setExportDates(calendarRange('Year', now));
    }
  }

  async function handleExport(event: SubmitEvent) {
    event.preventDefault();
    const range = parseDateRange(exportFromDate, exportFromTime, exportToDate, exportToTime);
    if (!range) {
      error = 'Enter valid export dates and times with the end on or after the start.';
      return;
    }
    exporting = true;
    error = '';
    notice = '';
    try {
      const filename = await downloadGPX(range);
      notice = 'Exported ' + filename + '.';
    } catch (err) {
      error = message(err);
    } finally {
      exporting = false;
    }
  }

  onMount(() => {
    setExportDates(selectedRange);
    void loadKeys();
    void loadDevices();
    void loadShares();
    onRefreshRecent();
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  async function loadKeys() {
    try {
      keys = await api<Key[]>('/api/keys');
    } catch (err) {
      error = message(err);
    }
  }

  async function loadDevices() {
    devicesLoading = true;
    try {
      devices = await api<TrackingDevice[]>('/api/devices');
    } catch (err) {
      error = message(err);
    } finally {
      devicesLoading = false;
    }
  }

  async function loadShares() {
    sharesLoading = true;
    try {
      shares = await api<Share[]>('/api/shares');
    } catch (err) {
      error = message(err);
    } finally {
      sharesLoading = false;
    }
  }

  async function action(task: () => Promise<void>) {
    working = true;
    error = '';
    notice = '';
    try {
      await task();
    } catch (err) {
      error = message(err);
    } finally {
      working = false;
    }
  }

  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value);
      notice = 'Copied to clipboard.';
    } catch {
      notice = 'Select the text to copy it.';
    }
  }
</script>

<div
  class="profile-backdrop"
  role="dialog"
  aria-modal="true"
  aria-labelledby="profile-title"
  tabindex="-1"
  onclick={(e) => { if (e.target === e.currentTarget) onClose(); }}
  onkeydown={(e) => { if (e.key === 'Escape') onClose(); }}
>
  <div class="profile-page">
    <header class="profile-header">
      <div class="profile-identity">
        <span class="profile-avatar" aria-hidden="true">{user.name.slice(0, 1).toUpperCase()}</span>
        <div>
          <h2 id="profile-title">{user.name}</h2>
          <p class="muted">Settings, device keys, imports, exports & recent uploads</p>
        </div>
      </div>
      <div class="profile-header-actions">
        <button
          type="button"
          class="danger"
          disabled={working}
          onclick={() => action(async () => {
            await api('/auth/logout', { method: 'POST' });
            onLogout();
          })}
        >Sign out</button>
        <button type="button" class="square" onclick={onClose} aria-label="Close profile"><Icon name="close" /></button>
      </div>
    </header>

    {#if error}<p class="feedback error" role="alert">{error}</p>{/if}
    {#if notice}<p class="feedback" role="status">{notice}</p>{/if}

    <div class="profile-grid">
      <section class="profile-card">
        <div class="card-head">
          <div>
            <h3><Icon name="upload" />Import GPS data</h3>
            <p class="muted">Preview GPX tracks and GPSLogger CSV exports on the map.</p>
          </div>
        </div>
        <div><button type="button" class="primary" onclick={onOpenImport}>Open import</button></div>
      </section>

      <section class="profile-card">
        <div class="card-head">
          <div>
            <h3><Icon name="download" />Export GPX data</h3>
            <p class="muted">Download full-resolution GPX tracks for any date period.</p>
          </div>
        </div>
        <div class="layer-pills" aria-label="Export date presets">
          <button type="button" onclick={() => applyPreset('view')}>Current view</button>
          <button type="button" onclick={() => applyPreset('today')}>Today</button>
          <button type="button" onclick={() => applyPreset('week')}>Last 7 days</button>
          <button type="button" onclick={() => applyPreset('month')}>This month</button>
          <button type="button" onclick={() => applyPreset('year')}>This year</button>
        </div>
        <form class="range-form" onsubmit={handleExport}>
          <div>
            <DateTimeField label="Start date" kind="date" required bind:value={exportFromDate} disabled={exporting} />
            <DateTimeField label="Start time" kind="time" bind:value={exportFromTime} disabled={exporting} />
          </div>
          <div>
            <DateTimeField label="End date" kind="date" required bind:value={exportToDate} disabled={exporting} />
            <DateTimeField label="End time" kind="time" bind:value={exportToTime} disabled={exporting} />
          </div>
          <button type="submit" class="primary" disabled={exporting || !exportFromDate || !exportToDate}>
            {exporting ? 'Exporting GPX…' : 'Export GPX'}
          </button>
        </form>
      </section>

      <section class="profile-card">
        <div class="card-head">
          <div>
            <h3><Icon name="device" />GPSLogger devices</h3>
            <p class="muted">Generate an upload key for each phone you want to track.</p>
          </div>
        </div>

        <form
          class="inline-form"
          onsubmit={(event) => {
            event.preventDefault();
            void action(async () => {
              secret = await api('/api/keys', json('POST', { name }));
              name = '';
              await Promise.all([loadKeys(), loadDevices()]);
            });
          }}
        >
          <input aria-label="Device name" bind:value={name} required maxlength="60" placeholder="Device name (e.g. Pixel 9)">
          <button class="primary" disabled={working}>Generate key</button>
        </form>

        {#if secret}
          <div class="setup">
            <strong>Set up GPSLogger</strong>
            <p class="muted">In Custom URL settings, enable logging and select POST. Copy these details now — the key is only shown once.</p>
            <div class="copy-line"><span>URL</span><code>{secret.url}</code><button type="button" onclick={() => copy(secret!.url)}>Copy</button></div>
            <div class="copy-line"><span>Headers</span><code>Authorization: Bearer {secret.key}<br>Content-Type: application/json</code><button type="button" onclick={() => copy('Authorization: Bearer ' + secret!.key + '\nContent-Type: application/json')}>Copy</button></div>
            <div class="copy-line"><span>Body</span><code>{body}</code><button type="button" onclick={() => copy(body)}>Copy</button></div>
          </div>
        {/if}

        <div class="key-list">
          {#if keys.length === 0}
            <p class="muted">No device keys created yet.</p>
          {/if}
          {#each keys as key (key.id)}
            <div class="setting-row">
              <div>
                <div class="key-title">
                  <strong>{key.name}</strong>
                  {#if !key.revoked}<code class="key-mask" aria-label="API key active">************</code>{/if}
                </div>
                <small>{key.revoked ? 'Revoked' : key.lastUsed ? 'Last upload ' + when(key.lastUsed * 1000) : 'Waiting for first upload'}</small>
              </div>
              {#if !key.revoked}
                {#if confirmRevoke === key.id}
                  <div class="inline-form">
                    <button type="button" onclick={() => confirmRevoke = null}>Cancel</button>
                    <button
                      type="button"
                      class="danger"
                      disabled={working}
                      onclick={() => action(async () => {
                        await api('/api/keys/' + key.id, { method: 'DELETE' });
                        confirmRevoke = null;
                        secret = null;
                        await loadKeys();
                      })}
                    >Confirm revoke</button>
                  </div>
                {:else}
                  <button type="button" onclick={() => confirmRevoke = key.id}>Revoke</button>
                {/if}
              {/if}
            </div>
          {/each}
        </div>
      </section>

      <section class="profile-card">
        <div class="card-head">
          <div>
            <h3><Icon name="device" />Tracking devices</h3>
            <p class="muted">Set the names and map colors for live uploads and imported tracks.</p>
          </div>
        </div>
        {#if devicesLoading}
          <p class="muted" role="status">Loading devices…</p>
        {:else if devices.length === 0}
          <p class="muted">Add a device from Import or generate a GPSLogger key.</p>
        {/if}
        {#each devices as device (device.id)}
          <div class="setting-row">
            <div class="key-title">
              <span class="device-swatch" style:background={device.color} aria-hidden="true"></span>
              <strong>{device.name}</strong>
            </div>
            {#if editingDevice !== device.id}
              <button type="button" disabled={editingDevice !== null} onclick={() => editingDevice = device.id}>Edit device</button>
            {/if}
          </div>
          {#if editingDevice === device.id}
            <DeviceForm
              {device}
              onCancel={() => editingDevice = null}
              onSaved={(saved) => {
                devices = devices.map((entry) => entry.id === saved.id ? saved : entry)
                  .sort((a, b) => a.name.localeCompare(b.name));
                editingDevice = null;
                onDeviceChanged();
                void loadKeys();
              }}
            />
          {/if}
        {/each}
      </section>

      <section class="profile-card">
        <div class="card-head">
          <div>
            <h3><Icon name="photo" />Immich photos</h3>
            {#if !immich?.available}
              <p class="muted">Your server operator can enable this integration with <code>IMMICH_URL</code>.</p>
            {:else}
              <p class="muted">
                {immich.connected ? 'Connected to' : 'Connect to'} <code>{immich.url}</code> with an API key that has <code>asset.read</code> and <code>asset.view</code> permissions.
              </p>
            {/if}
          </div>
          {#if immich?.connected}
            <span class="badge-connected">Connected</span>
          {/if}
        </div>

        {#if immich?.available}
          <form
            class="inline-form"
            onsubmit={(event) => {
              event.preventDefault();
              if (!photoKey.trim()) return;
              void action(async () => {
                await api('/api/immich', json('PUT', { key: photoKey }));
                photoKey = '';
                editingPhotoKey = false;
                onImmich(await api<Immich>('/api/immich'));
                notice = 'Immich API key saved.';
              });
            }}
          >
            <input
              type={showingSavedMask ? 'text' : 'password'}
              autocomplete="off"
              aria-label="Immich API key"
              placeholder="Enter Immich API key"
              value={showingSavedMask ? KEY_MASK : photoKey}
              onfocus={() => {
                if (showingSavedMask) {
                  editingPhotoKey = true;
                  photoKey = '';
                }
              }}
              oninput={(event) => {
                editingPhotoKey = true;
                photoKey = event.currentTarget.value;
              }}
              onblur={() => {
                if (immich?.connected && photoKey === '') {
                  editingPhotoKey = false;
                }
              }}
              required
            >
            <button class="primary" disabled={working || !photoKey.trim()}>
              {immich.connected ? 'Replace key' : 'Test & connect'}
            </button>
          </form>
          {#if immich.connected}
            <div class="card-sub-actions">
              <small class="muted">Saved key is masked. Focus the field to enter a replacement.</small>
              <button
                type="button"
                class="plain danger"
                disabled={working}
                onclick={() => action(async () => {
                  await api('/api/immich', { method: 'DELETE' });
                  photoKey = '';
                  editingPhotoKey = false;
                  onImmich(await api<Immich>('/api/immich'));
                  notice = 'Immich disconnected.';
                })}
              >Disconnect Immich</button>
            </div>
          {/if}
        {/if}
      </section>

      <section class="profile-card">
        <div class="card-head">
          <div>
            <h3><Icon name="share" />Shared links</h3>
            <p class="muted">People with a link and its PIN can view that route without signing in. Create links with Share in the route summary.</p>
          </div>
        </div>
        {#if sharesLoading}
          <p class="muted" role="status">Loading shared links…</p>
        {:else if shares.length === 0}
          <p class="muted">No shared links yet.</p>
        {/if}
        <div class="key-list">
          {#each shares as item (item.id)}
            {@const expired = item.expiresAt !== null && item.expiresAt <= Date.now()}
            <div class="setting-row">
              <div>
                <div class="key-title">
                  {#if item.device}<span class="device-swatch" style:background={item.device.color} aria-hidden="true"></span>{/if}
                  <strong>{item.title}</strong>
                  {#if expired}<span class="status-pill dup">Expired</span>{/if}
                </div>
                <small>{heading('Custom', item)} · {item.device?.name ?? (item.stream ? 'One route' : 'All routes')}</small>
                <small>{item.expiresAt ? (expired ? 'Expired ' : 'Expires ') + when(item.expiresAt) : 'Never expires'}{expired ? '' : ' · PIN '}{#if !expired}<code class="share-pin">{formatPIN(item.pin)}</code>{/if}</small>
              </div>
              <div class="inline-form">
                {#if confirmUnshare === item.id}
                  <button type="button" onclick={() => confirmUnshare = null}>Cancel</button>
                  <button
                    type="button"
                    class="danger"
                    disabled={working}
                    onclick={() => action(async () => {
                      await api('/api/shares/' + item.id, { method: 'DELETE' });
                      confirmUnshare = null;
                      notice = expired ? 'Shared link removed.' : 'Shared link revoked. It no longer works.';
                      await loadShares();
                    })}
                  >{expired ? 'Confirm remove' : 'Confirm revoke'}</button>
                {:else}
                  {#if !expired}
                    <button type="button" onclick={() => copy(item.url)}>Copy link</button>
                    <button type="button" onclick={() => copy(item.pin)}>Copy PIN</button>
                  {/if}
                  <button type="button" onclick={() => confirmUnshare = item.id}>{expired ? 'Remove' : 'Revoke'}</button>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      </section>

      <section class="profile-card profile-card-wide">
        <div class="card-head">
          <div>
            <h3><Icon name="history" />Last 10 points sent to app</h3>
            <p class="muted">Most recent fixes received from your GPSLogger devices.</p>
          </div>
          <button type="button" disabled={recentLoading} onclick={onRefreshRecent}>
            {recentLoading ? 'Refreshing…' : 'Refresh'}
          </button>
        </div>

        {#if recentUploads.length === 0}
          <p class="muted">No device uploads recorded yet.</p>
        {:else}
          <div class="recent-list">
            {#each recentUploads as item (item.id)}
              <div class="recent-row">
                <div class="recent-info">
                  <div class="recent-top">
                    <strong>{item.deviceName}</strong>
                    <span class:dup={item.duplicate} class="status-pill">{item.duplicate ? 'Duplicate' : 'Saved'}</span>
                  </div>
                  <small class="mono">{formatCoords(item.lat, item.lon)}</small>
                  <small class="muted">Recorded {whenShort(item.recordedAt)} · Received {whenShort(item.receivedAt)}</small>
                </div>
                <button type="button" onclick={() => { onJumpToUpload(item); onClose(); }}>Map</button>
              </div>
            {/each}
          </div>
        {/if}
      </section>
    </div>
    <footer><small class="muted">GPS Tracker {import.meta.env.VITE_APP_VERSION}</small></footer>
  </div>
</div>
