<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { api, json, message } from './model';
  import type { TrackingDevice } from './model';

  let { device, onSaved, onCancel }: {
    device: TrackingDevice | null;
    onSaved: (device: TrackingDevice) => void;
    onCancel: () => void;
  } = $props();

  let name = $state(untrack(() => device?.name ?? ''));
  let color = $state(untrack(() => device?.color ?? ''));
  let saving = $state(false);
  let error = $state('');
  const controller = new AbortController();
  onDestroy(() => controller.abort());

  async function save(event: SubmitEvent) {
    event.preventDefault();
    if (saving) return;
    saving = true;
    error = '';
    try {
      const path = device ? '/api/devices/' + device.id : '/api/devices';
      const saved = await api<TrackingDevice>(path, {
        ...json(device ? 'PATCH' : 'POST', { name, color }),
        signal: controller.signal,
      });
      if (!controller.signal.aborted) onSaved(saved);
    } catch (err) {
      if (!controller.signal.aborted) error = message(err);
    } finally {
      saving = false;
    }
  }
</script>

<form class="device-form setup" onsubmit={save}>
  {#if error}<p class="feedback error" role="alert">{error}</p>{/if}
  <label>
    Device name
    <input required maxlength="100" placeholder="e.g. Smart Watch" bind:value={name} disabled={saving}>
  </label>
  {#if device}
    <label class="device-color-field">
      Track color
      <input type="color" bind:value={color} disabled={saving}>
    </label>
  {/if}
  <div class="inline-form">
    <button type="submit" class="primary" disabled={saving}>{device ? 'Save device' : 'Add device'}</button>
    <button type="button" disabled={saving} onclick={onCancel}>Cancel</button>
  </div>
</form>
