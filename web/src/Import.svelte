<script lang="ts">
  import { onMount } from 'svelte';
  import DeviceForm from './DeviceForm.svelte';
  import Icon from './Icon.svelte';
  import { api, formatBytes, message, uploadImportWithProgress, when } from './model';
  import type { ImportProgressState, ImportSummary, PreviewPoint, TrackingDevice } from './model';

  let { onImported, onPreview, onDeviceChanged, onClose }: {
    onImported: (summary: ImportSummary) => void;
    onPreview: (points: PreviewPoint[] | null) => void;
    onDeviceChanged: () => void;
    onClose: () => void;
  } = $props();

  let file = $state<File>();
  let summary = $state<ImportSummary>();
  let busy = $state(false);
  let activeMode = $state<'test' | 'import' | null>(null);
  let progress = $state<ImportProgressState | null>(null);
  let error = $state('');
  let devices = $state<TrackingDevice[]>([]);
  let deviceId = $state<number | null>(null);
  const selectedDevice = $derived(devices.find((device) => device.id === deviceId));
  let deviceForm = $state<'create' | 'edit' | null>(null);
  let devicesLoading = $state(true);
  let devicesError = $state('');
  const controller = new AbortController();

  onMount(() => {
    void loadDevices();
    return () => controller.abort();
  });

  async function loadDevices() {
    devicesLoading = true;
    devicesError = '';
    try {
      devices = await api<TrackingDevice[]>('/api/devices', { signal: controller.signal });
    } catch (err) {
      if (!controller.signal.aborted) devicesError = message(err);
    } finally {
      devicesLoading = false;
    }
  }

  function stageLabel(mode: 'test' | 'import' | null, state: ImportProgressState | null): string {
    if (!state) return mode === 'import' ? 'Preparing import…' : 'Preparing preview…';
    switch (state.stage) {
      case 'uploading':
        return 'Uploading file to server';
      case 'parsing':
        return 'Parsing & validating track points';
      case 'checking':
        return 'Testing against existing points';
      case 'saving':
        return 'Saving points to database';
    }
  }

  function overallPercent(state: ImportProgressState | null): number {
    if (!state) return 0;
    const pct = Math.max(0, Math.min(100, state.percent));
    switch (state.stage) {
      case 'uploading':
        return Math.round(pct * 0.3);
      case 'parsing':
        return 30 + Math.round(pct * 0.35);
      case 'checking':
      case 'saving':
        return 65 + Math.round(pct * 0.35);
    }
  }

  function stepStatus(step: 1 | 2 | 3, state: ImportProgressState | null): 'done' | 'active' | 'pending' {
    if (!state) return step === 1 ? 'active' : 'pending';
    const current = state.stage === 'uploading' ? 1 : state.stage === 'parsing' ? 2 : 3;
    if (step < current) return 'done';
    if (step === current) return state.percent >= 100 && step === 3 ? 'done' : 'active';
    return 'pending';
  }

  async function run(preview: boolean) {
    if (!file || busy || deviceForm || (!preview && (!summary || summary.added === 0))) return;
    const format = file.name.split('.').at(-1)?.toLowerCase();
    if (format !== 'gpx' && format !== 'csv') {
      error = 'Choose a GPX or GPSLogger CSV file.';
      return;
    }
    busy = true;
    activeMode = preview ? 'test' : 'import';
    error = '';
    if (preview) {
      summary = undefined;
      onPreview(null);
    }
    progress = {
      stage: 'uploading',
      percent: 0,
      bytesRead: 0,
      totalBytes: file.size,
      processed: 0,
      total: 0,
      valid: 0,
      invalid: 0,
      added: 0,
      duplicates: 0,
    };
    try {
      const result = await uploadImportWithProgress(file, format, { preview, deviceId, signal: controller.signal }, (next) => {
        progress = next;
      });
      if (controller.signal.aborted) return;
      summary = result;
      if (preview) {
        onPreview(result.preview?.length ? result.preview : null);
      } else {
        onImported(result);
      }
    } catch (err) {
      if (!controller.signal.aborted) {
        error = message(err);
        progress = null;
      }
    } finally {
      busy = false;
    }
  }
</script>

<div class="import-block">
  <div class="card-head import-heading">
    <h1>Import GPS data</h1>
    <button
      type="button"
      class="square"
      aria-label="Close import"
      disabled={busy && activeMode === 'import'}
      onclick={onClose}
    ><Icon name="close" /></button>
  </div>
  {#if error}<p class="feedback error" role="alert">{error}</p>{/if}

  <div class="import-device">
    <label>
      Tracking device
      <select bind:value={deviceId} disabled={busy || devicesLoading || deviceForm !== null}>
        <option value={null}>Unassigned</option>
        {#each devices as device (device.id)}
          <option value={device.id}>{device.name}</option>
        {/each}
      </select>
    </label>
    {#if devicesError}
      <p class="feedback error" role="alert">{devicesError}</p>
      <button type="button" onclick={loadDevices}>Reload devices</button>
    {:else if !deviceForm}
      <div class="inline-form">
        <button type="button" disabled={busy || devicesLoading} onclick={() => deviceForm = 'create'}>New device</button>
        {#if selectedDevice}
          <button type="button" disabled={busy} onclick={() => deviceForm = 'edit'}>
            <span class="device-swatch" style:background={selectedDevice.color} aria-hidden="true"></span>
            Edit device
          </button>
        {/if}
      </div>
    {/if}
    {#if deviceForm}
      <DeviceForm
        device={deviceForm === 'edit' ? selectedDevice ?? null : null}
        onCancel={() => deviceForm = null}
        onSaved={(saved) => {
          devices = [...devices.filter((device) => device.id !== saved.id), saved]
            .sort((a, b) => a.name.localeCompare(b.name));
          deviceId = saved.id;
          deviceForm = null;
          onDeviceChanged();
        }}
      />
    {/if}
  </div>

  <form onsubmit={(event) => { event.preventDefault(); void run(!summary); }}>
    <label class="file-field">
      <strong>Track file</strong>
      <small>GPX or GPSLogger CSV · Up to 100 MiB and 500,000 points</small>
      <input
        type="file"
        accept=".gpx,.csv"
        required
        disabled={busy}
        onchange={(event) => {
          file = event.currentTarget.files?.[0];
          summary = undefined;
          progress = null;
          activeMode = null;
          error = '';
          onPreview(null);
        }}
      >
      {#if file}
        <span class="file-meta">{file.name} · {formatBytes(file.size)}</span>
      {/if}
    </label>

    {#if progress && busy}
      <div class="progress-card" role="status" aria-live="polite">
        <div class="progress-header">
          <div>
            <strong>{activeMode === 'import' ? 'Importing track' : 'Previewing track file'}</strong>
            <small>{stageLabel(activeMode, progress)}</small>
          </div>
          <span class="progress-pct">{overallPercent(progress)}%</span>
        </div>

        <div class="progress-track" aria-hidden="true">
          <div class="progress-fill" style:width={overallPercent(progress) + '%'}></div>
        </div>

        <ol class="progress-steps">
          <li class={stepStatus(1, progress)}>
            <span class="step-dot" aria-hidden="true"></span>
            <span>Upload</span>
          </li>
          <li class={stepStatus(2, progress)}>
            <span class="step-dot" aria-hidden="true"></span>
            <span>Parse</span>
          </li>
          <li class={stepStatus(3, progress)}>
            <span class="step-dot" aria-hidden="true"></span>
            <span>{activeMode === 'import' ? 'Save' : 'Validate'}</span>
          </li>
        </ol>

        <div class="progress-metrics">
          {#if progress.stage === 'uploading'}
            <span>Uploaded {formatBytes(progress.bytesRead)} / {formatBytes(progress.totalBytes)}</span>
          {:else if progress.stage === 'parsing'}
            <span>Parsed {progress.valid.toLocaleString()} valid · {progress.invalid.toLocaleString()} invalid</span>
          {:else}
            <span>
              {progress.processed.toLocaleString()} / {Math.max(progress.total, progress.valid).toLocaleString()} points
              · {progress.added.toLocaleString()} {activeMode === 'import' ? 'added' : 'new'}
              · {progress.duplicates.toLocaleString()} duplicates
            </span>
          {/if}
        </div>
      </div>
    {/if}

    {#if summary && !busy}
      <dl class="import-stats">
        <div><dt>Ready to add</dt><dd>{summary.added.toLocaleString()}</dd></div>
        <div><dt>Duplicates</dt><dd>{summary.duplicates.toLocaleString()}</dd></div>
        <div><dt>Invalid</dt><dd>{summary.invalid.toLocaleString()}</dd></div>
      </dl>
      {#if summary.from !== null && summary.to !== null}
        <p class="muted import-span">Recorded time span · {when(summary.from)} – {when(summary.to)}</p>
      {/if}
    {/if}

    <div class="edit-actions">
      <button
        type="submit"
        class="primary"
        disabled={busy || !file || deviceForm !== null || summary?.added === 0}
      >
        {busy
          ? (activeMode === 'import' ? 'Importing…' : 'Previewing…')
          : (summary ? 'Import ' + summary.added.toLocaleString() + ' points' : 'Preview on map')}
      </button>
    </div>
  </form>
</div>
