<script lang="ts">
  import Icon from './Icon.svelte';
  import { onMount } from 'svelte';
  import brandMark from './tracker.svg';
  import RouteMap from './RouteMap.svelte';
  import {
    applyTheme,
    emptyRoute,
    formatDistance,
    formatTime,
    getInitialMapLayer,
    getInitialTheme,
    heading,
    mapRouteColors,
    saveMapLayer,
    when,
  } from './model';
  import type { MapLayerId, Route, SharedRoute, Theme } from './model';

  const token = location.pathname.split('/').filter(Boolean).at(-1) ?? '';
  const refreshInterval = 60_000;

  let theme = $state<Theme>(getInitialTheme());
  let mapLayer = $state<MapLayerId>(getInitialMapLayer());
  const routeColors = $derived(mapRouteColors(mapLayer, theme));

  const pinKey = 'gps-tracker-share-pin:' + token;

  let shared = $state<SharedRoute | null>(null);
  let error = $state('');
  let loading = $state(true);
  let pin = $state(readPIN());
  let needsPin = $state(false);
  let pinInput = $state('');
  let pinError = $state('');
  let unlocking = $state(false);
  let live = $state(false);
  let selectedStream = $state<string | null>(null);

  const route = $derived(shared?.route ?? emptyRoute);
  const shownStream = $derived(route.streams.find((item) => item.stream === selectedStream));
  const mapRoute = $derived.by((): Route => {
    if (!shownStream) return route;
    const { stream } = shownStream;
    return {
      ...shownStream,
      points: route.points.filter((point) => point.stream === stream),
      devices: route.devices,
      streams: [shownStream],
    };
  });

  function routeName(stream: string, index: number) {
    return route.devices[stream]?.name ?? 'Route ' + (index + 1);
  }

  // The PIN is kept for this tab only, so a reload does not ask again.
  function readPIN() {
    try {
      return sessionStorage.getItem(pinKey) ?? '';
    } catch {
      return '';
    }
  }

  function storePIN(value: string) {
    try {
      if (value) sessionStorage.setItem(pinKey, value);
      else sessionStorage.removeItem(pinKey);
    } catch { /* ignore storage errors */ }
  }

  async function load() {
    if (!pin) {
      needsPin = true;
      loading = false;
      return;
    }
    try {
      const response = await fetch('/api/public/shares/' + encodeURIComponent(token), {
        cache: 'no-store',
        headers: { 'X-Share-PIN': pin },
      });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) {
        if (data.pinRequired) {
          // A wrong, changed or locked PIN hides the route again.
          shared = null;
          needsPin = true;
          pinError = data.error ?? 'Enter the 8-digit PIN.';
          pin = '';
          storePIN('');
        } else if (response.status === 404) {
          // A revoked or expired link stops showing the route, even after it loaded.
          shared = null;
          needsPin = false;
          error = data.error ?? 'This shared route is unavailable.';
        } else {
          error = data.error ?? 'This shared route could not be loaded.';
        }
        return;
      }
      shared = data as SharedRoute;
      needsPin = false;
      pinError = '';
      pinInput = '';
      storePIN(pin);
      live = shared.to > Date.now();
      error = '';
      document.title = shared.title + ' · GPS Tracker';
    } catch {
      if (!shared) error = 'This shared route could not be loaded. Check your connection and try again.';
    } finally {
      loading = false;
    }
  }

  async function unlock(event: SubmitEvent) {
    event.preventDefault();
    const digits = pinInput.replace(/\D/g, '');
    if (digits.length !== 8) {
      pinError = 'Enter all 8 digits of the PIN.';
      return;
    }
    pin = digits;
    error = '';
    unlocking = true;
    await load();
    unlocking = false;
  }

  function toggleTheme() {
    theme = theme === 'dark' ? 'light' : 'dark';
    applyTheme(theme);
  }

  onMount(() => {
    applyTheme(theme);
    void load();
    // Ranges that include the present keep updating while the page is visible.
    const timer = window.setInterval(() => {
      if (live && shared && document.visibilityState === 'visible') void load();
    }, refreshInterval);
    return () => window.clearInterval(timer);
  });
</script>

<div class="app">
  <header class="topbar">
    <span class="brand">
      <img src={brandMark} alt="" width="34" height="34">
      <span>GPS <b>Tracker</b></span>
    </span>
    <div class="top-actions">
      <button type="button" class="top-button icon-pill" onclick={toggleTheme} aria-label="Toggle theme" title="Toggle dark/light theme">
        <Icon name={theme === 'dark' ? 'sun' : 'moon'} />
        <span class="hide-mobile">{theme === 'dark' ? 'Light' : 'Dark'}</span>
      </button>
    </div>
  </header>

  <main class="workspace">
    <aside class="sidebar" aria-label="Shared route">
      {#if loading}
        <p class="muted" role="status">Loading shared route…</p>
      {:else if needsPin}
        <h1>Shared route</h1>
        <p class="muted share-period">Enter the 8-digit PIN you received with this link to view the route.</p>
        <form class="panel pin-form" onsubmit={unlock}>
          <label>
            PIN
            <input
              bind:value={pinInput}
              inputmode="numeric"
              autocomplete="one-time-code"
              maxlength="9"
              placeholder="0000 0000"
              aria-describedby={pinError ? 'pin-error' : undefined}
              disabled={unlocking}
              required
            >
          </label>
          {#if pinError}<p id="pin-error" class="feedback error" role="alert">{pinError}</p>{/if}
          {#if error}<p class="feedback error" role="alert">{error}</p>{/if}
          <button class="primary" disabled={unlocking}>{unlocking ? 'Checking…' : 'View route'}</button>
        </form>
      {:else if !shared}
        <h1>Link unavailable</h1>
        <p class="feedback error" role="alert">{error}</p>
      {:else}
        <div class="share-title">
          <h1>{shared.title}</h1>
          {#if live}<span class="status-pill">Live</span>{/if}
        </div>
        <p class="muted share-period">{heading('Custom', shared)}</p>
        {#if error}<p class="feedback error" role="alert">{error}</p>{/if}

        <section class="panel">
          <div class="section-heading">
            <h2><Icon name="route" />Route summary</h2>
          </div>
          <div class="summary-body">
            {#if route.streams.length === 0}
              <p class="muted">No points recorded in this period{live ? ' yet' : ''}.</p>
            {:else}
              {#if route.streams.length > 1}
                <button type="button" class="plain" aria-pressed={!shownStream} onclick={() => selectedStream = null}>Show all routes</button>
              {/if}
              <div class="route-summaries">
                {#each route.streams as summary, index (summary.stream)}
                  {@const device = route.devices[summary.stream]}
                  {@const name = routeName(summary.stream, index)}
                  {@const isolated = shownStream?.stream === summary.stream}
                  <article class="route-summary" aria-label={name}>
                    {#if route.streams.length > 1}
                      <div class="section-heading">
                        <h3><span class="device-swatch" style:background={device?.color ?? routeColors.route} aria-hidden="true"></span>{name}</h3>
                        <button
                          type="button"
                          aria-label={'Show only ' + name + ' on the map'}
                          aria-pressed={isolated}
                          onclick={() => selectedStream = isolated ? null : summary.stream}
                        >Show only</button>
                      </div>
                    {/if}
                    <div class="stats">
                      <div><strong>{summary.count.toLocaleString()}</strong><small>Points</small></div>
                      <div><strong>{formatDistance(summary.distance)}</strong><small>Distance</small></div>
                      <div><strong title={when(summary.latest.time)}>{formatTime(summary.latest.time)}</strong><small>Latest</small></div>
                    </div>
                  </article>
                {/each}
              </div>
            {/if}
          </div>
        </section>

        <p class="muted share-note">
          {#if live}New points appear automatically.{/if}
          Times use your local time zone.
          {#if shared.expiresAt}This link expires {when(shared.expiresAt)}.{/if}
        </p>
      {/if}
    </aside>

    <section class="map-area" aria-label="Map">
      <RouteMap
        route={mapRoute}
        photos={[]}
        fitKey={'share:' + (loading ? '' : 'ready') + ':' + (shownStream?.stream ?? '')}
        {mapLayer}
        {routeColors}
        preview={null}
        focusPoint={null}
        editing={false}
        adding={false}
        edge={null}
        pendingEdits={{}}
        selectedPoint={null}
        waypoints={[]}
        onSelect={() => {}}
        onMove={() => {}}
        onEdge={() => {}}
        onPlace={() => {}}
        onMoveWaypoint={() => {}}
        onPhotoOpen={() => {}}
        onChangeLayer={(next) => {
          mapLayer = next;
          saveMapLayer(next);
        }}
      />
    </section>
  </main>
</div>
