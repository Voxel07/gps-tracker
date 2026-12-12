<script lang="ts">
  import Icon from './Icon.svelte';
  import { onMount, untrack } from 'svelte';
  import L from 'leaflet';
  import { importPreviewColor, mapLayers, when } from './model';
  import type { Edge, MapLayerId, Photo, Point, PreviewPoint, Route, Waypoint } from './model';
  import type { Snippet } from 'svelte';

  type Props = {
    route: Route;
    photos: Photo[];
    fitKey: string;
    mapLayer: MapLayerId;
    routeColors: { route: string; gap: string };
    preview: PreviewPoint[] | null;
    focusPoint: { lat: number; lon: number; seq: number } | null;
    editing: boolean;
    adding: boolean;
    selectedPoint: Point | null;
    pendingEdits: Record<number, Waypoint>;
    edge: Edge | null;
    waypoints: Waypoint[];
    onSelect: (point: Point) => void;
    onMove: (point: Point, lat: number, lon: number) => void;
    onEdge: (edge: Edge) => void;
    onPlace: (lat: number, lon: number) => void;
    onMoveWaypoint: (index: number, lat: number, lon: number) => void;
    onPhotoOpen: (photo: Photo) => void;
    onChangeLayer: (id: MapLayerId) => void;
    /** Overlays such as notifications, kept inside the map so they also show in full screen. */
    children?: Snippet;
  };

  let {
    route,
    photos,
    fitKey,
    mapLayer,
    routeColors,
    preview,
    focusPoint,
    editing,
    adding,
    selectedPoint,
    pendingEdits,
    edge,
    waypoints,
    onSelect,
    onMove,
    onEdge,
    onPlace,
    onMoveWaypoint,
    onPhotoOpen,
    onChangeLayer,
    children,
  }: Props = $props();

  let node: HTMLDivElement;
  let map = $state.raw<L.Map>();
  let tileLayer: L.TileLayer | null = null;
  let routeLayer: L.LayerGroup;
  let arrowLayer: L.LayerGroup;
  // Solid track runs, kept so the direction arrows can be redrawn after zooming.
  let arrowRuns: { points: L.LatLngTuple[]; color: string }[] = [];
  let previewLayer: L.LayerGroup;
  let beforePreview: { center: L.LatLng; zoom: number; fitKey: string } | null = null;
  let photoLayer: L.LayerGroup;
  let editBaseLayer: L.LayerGroup;
  let editActiveLayer: L.LayerGroup;
  let fitted = '';
  let lastFocusSeq = 0;
  let layerMenuOpen = $state(false);
  let liveDrag = $state<{ id: number; lat: number; lon: number } | null>(null);
  let wrapper: HTMLDivElement;
  let fullscreen = $state(false);

  // Uses the browser's Fullscreen API where available (hides the browser UI) and
  // falls back to a fixed full-viewport layout, e.g. on iPhone Safari.
  async function setFullscreen(next: boolean) {
    if (next === fullscreen) return;
    fullscreen = next;
    layerMenuOpen = false;
    try {
      if (next && wrapper.requestFullscreen && !document.fullscreenElement) {
        await wrapper.requestFullscreen({ navigationUI: 'hide' });
      } else if (!next && document.fullscreenElement) {
        await document.exitFullscreen();
      }
    } catch {
      // The CSS fallback still covers the viewport.
    }
  }

  const activeLayerOption = $derived(mapLayers.find((l) => l.id === mapLayer) ?? mapLayers[0]);
  const legendDevices = $derived([...new Map(Object.values(route.devices ?? {}).map((device) => [device.id, device])).values()]
    .sort((a, b) => a.name.localeCompare(b.name)));
  const shownDeviceIds = $derived(new Set(route.streams.map(({ stream }) => route.devices[stream]?.id)));

  function dot(kind: string, size: number, color?: string) {
    if (!color) return L.divIcon({ className: 'map-dot ' + kind, iconSize: [size, size] });
    const fill = document.createElement('span');
    fill.className = 'map-dot-fill';
    fill.style.backgroundColor = color;
    return L.divIcon({ className: 'map-dot device-colored ' + kind, iconSize: [size, size], html: fill });
  }
  const loc = (point: { lat: number; lon: number }): L.LatLngTuple => [point.lat, point.lon];
  const normalizeLon = (lon: number) => ((lon + 180) % 360 + 360) % 360 - 180;

  function resolvedCoords(point: Point): { lat: number; lon: number } {
    if (liveDrag && liveDrag.id === point.id) {
      return { lat: liveDrag.lat, lon: liveDrag.lon };
    }
    const pending = pendingEdits[point.id];
    if (pending) {
      return { lat: pending.lat, lon: pending.lon };
    }
    return { lat: point.lat, lon: point.lon };
  }

  onMount(() => {
    const instance = L.map(node, { zoomControl: false, preferCanvas: true, scrollWheelZoom: true }).setView([50.4, 10.3], 5);
    L.control.zoom({ position: 'topright' }).addTo(instance);
    L.control.scale({ position: 'bottomleft', imperial: false }).addTo(instance);
    // Tracks and their arrows sit below the edit markers in the overlay pane.
    for (const [name, zIndex] of [['route-lines', '390'], ['route-arrows', '395']]) {
      const pane = instance.createPane(name);
      pane.style.zIndex = zIndex;
      pane.style.pointerEvents = 'none';
    }
    routeLayer = L.layerGroup().addTo(instance);
    arrowLayer = L.layerGroup().addTo(instance);
    const previewPane = instance.createPane('import-preview');
    previewPane.style.zIndex = '450';
    previewPane.style.pointerEvents = 'none';
    previewLayer = L.layerGroup().addTo(instance);
    photoLayer = L.layerGroup().addTo(instance);
    editBaseLayer = L.layerGroup().addTo(instance);
    editActiveLayer = L.layerGroup().addTo(instance);
    instance.on('click', (event: L.LeafletMouseEvent) => {
      if (layerMenuOpen) layerMenuOpen = false;
      if (editing && adding && edge) onPlace(event.latlng.lat, normalizeLon(event.latlng.lng));
    });
    instance.on('zoomend moveend', drawArrows);
    const resize = new ResizeObserver(() => instance.invalidateSize({ pan: false }));
    resize.observe(node);
    const onFullscreenChange = () => {
      if (!document.fullscreenElement && fullscreen) fullscreen = false;
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && fullscreen && !document.fullscreenElement) void setFullscreen(false);
    };
    document.addEventListener('fullscreenchange', onFullscreenChange);
    document.addEventListener('keydown', onKey);
    map = instance;
    return () => {
      document.removeEventListener('fullscreenchange', onFullscreenChange);
      document.removeEventListener('keydown', onKey);
      if (document.fullscreenElement === wrapper) void document.exitFullscreen().catch(() => {});
      resize.disconnect();
      instance.remove();
    };
  });

  $effect(() => {
    if (!map) return;
    const config = activeLayerOption;
    if (tileLayer) {
      map.removeLayer(tileLayer);
    }
    tileLayer = L.tileLayer(config.url, {
      maxZoom: config.maxZoom,
      attribution: config.attribution,
      subdomains: config.subdomains ?? 'abc',
    }).addTo(map);
    tileLayer.bringToBack();
  });

  $effect(() => {
    if (!map || !focusPoint || focusPoint.seq === lastFocusSeq) return;
    lastFocusSeq = focusPoint.seq;
    map.setView([focusPoint.lat, focusPoint.lon], Math.max(map.getZoom(), 15), { animate: true });
  });

  const arrowSpacing = 90;
  const arrowSize = 4;
  const maxArrows = 800;

  // Draws small chevrons along each solid run, pointing in the direction of
  // travel. They are spaced in screen pixels from the start of each run, so
  // they stay put while panning and overlapping tracks stay distinguishable.
  function drawArrows() {
    if (!map) return;
    arrowLayer.clearLayers();
    const size = map.getSize();
    const origin = map.containerPointToLayerPoint([0, 0]);
    const view = L.bounds(origin.subtract([40, 40]), origin.add(size).add([40, 40]));
    let total = 0;
    for (const run of arrowRuns) {
      const chevrons: L.LatLngTuple[][] = [];
      const pixels = run.points.map((point) => map!.latLngToLayerPoint(point));
      let next = arrowSpacing / 2;
      let walked = 0;
      for (let i = 1; i < pixels.length && total < maxArrows; i++) {
        const from = pixels[i - 1];
        const to = pixels[i];
        const length = from.distanceTo(to);
        if (length === 0) continue;
        const dx = (to.x - from.x) / length;
        const dy = (to.y - from.y) / length;
        while (next <= walked + length && total < maxArrows) {
          const along = next - walked;
          const tip = L.point(from.x + dx * along, from.y + dy * along);
          next += arrowSpacing;
          if (!view.contains(tip)) continue;
          const back = L.point(tip.x - dx * arrowSize * 1.3, tip.y - dy * arrowSize * 1.3);
          const left = L.point(back.x - dy * arrowSize, back.y + dx * arrowSize);
          const right = L.point(back.x + dy * arrowSize, back.y - dx * arrowSize);
          chevrons.push([left, tip, right].map((point) => {
            const latLng = map!.layerPointToLatLng(point);
            return [latLng.lat, latLng.lng] as L.LatLngTuple;
          }));
          total++;
        }
        walked += length;
      }
      if (chevrons.length) {
        const options = { pane: 'route-arrows', interactive: false, lineCap: 'round' as const, lineJoin: 'round' as const, fill: false };
        // A track-colored outline with a white core reads on every base map.
        L.polyline(chevrons, { ...options, color: run.color, weight: 5, opacity: 1 }).addTo(arrowLayer);
        L.polyline(chevrons, { ...options, color: '#fff', weight: 1.8, opacity: 0.95 }).addTo(arrowLayer);
      }
    }
  }

  function line(points: L.LatLngTuple[], color: string, dashed = false) {
    if (points.length < 2) return;
    L.polyline(points, {
      pane: 'route-lines',
      color,
      weight: dashed ? 3 : 4,
      opacity: dashed ? 0.78 : 0.94,
      dashArray: dashed ? '6 9' : undefined,
      interactive: false,
    }).addTo(routeLayer);
  }

  $effect(() => {
    if (!map) return;
    routeLayer.clearLayers();
    arrowRuns = [];
    const points = route.points;
    const devices = route.devices ?? {};
    const { route: routeColor, gap: gapColor } = routeColors;
    let run: L.LatLngTuple[] = [];
    function drawRun(stream: string) {
      const device = devices[stream];
      line(run, device?.color ?? routeColor);
      if (run.length > 1) arrowRuns.push({ points: run, color: device?.color ?? routeColor });
      if (run.length === 1) {
        L.circleMarker(run[0], { pane: 'route-lines', radius: 4, color: '#fff', weight: 1.5, fillColor: device?.color ?? routeColor, fillOpacity: 1, interactive: false })
          .addTo(routeLayer);
      }
    }
    for (let i = 0; i < points.length; i++) {
      const point = points[i];
      const previous = points[i - 1];
      const pointPos = resolvedCoords(point);
      const prevPos = previous ? resolvedCoords(previous) : null;
      if (previous && prevPos && (previous.stream !== point.stream || point.breakBefore || Math.abs(pointPos.lon - prevPos.lon) > 180)) {
        drawRun(previous.stream);
        run = [];
        if (point.breakBefore && previous.stream === point.stream && Math.abs(pointPos.lon - prevPos.lon) <= 180) {
          line([loc(prevPos), loc(pointPos)], devices[point.stream]?.color ?? gapColor, true);
        }
      }
      run.push(loc(pointPos));
    }
    if (points.length) drawRun(points[points.length - 1].stream);
    if (route.latest && !editing) {
      const device = devices[route.latest.stream];
      const label = document.createElement('span');
      label.textContent = (route.latest.estimated ? 'Estimated point · ' : 'Latest point · ') + when(route.latest.time)
        + (device ? ' · ' + device.name : '');
      L.marker(loc(route.latest), { icon: dot('latest', 20, device?.color), title: label.textContent, zIndexOffset: 300 })
        .bindPopup(label).addTo(routeLayer);
    }
    drawArrows();
    if (!preview && (points.length > 0 || route.latest) && fitted !== fitKey) {
      fitted = fitKey;
      const bounds = L.latLngBounds(points.map(loc));
      if (route.latest) bounds.extend(loc(route.latest));
      map.fitBounds(bounds, { padding: [46, 46], maxZoom: 15, animate: false });
    }
  });

  $effect(() => {
    if (!map) return;
    previewLayer.clearLayers();
    const range = untrack(() => fitKey);
    if (!preview?.length) {
      if (beforePreview?.fitKey === range) map.setView(beforePreview.center, beforePreview.zoom, { animate: false });
      beforePreview = null;
      return;
    }
    beforePreview ??= { center: map.getCenter(), zoom: map.getZoom(), fitKey: range };
    const segments: L.LatLngTuple[][] = [];
    let segment: L.LatLngTuple[] = [];
    for (const [index, point] of preview.entries()) {
      if (index === 0 || point.breakBefore || Math.abs(point.lon - preview[index - 1].lon) > 180) {
        segment = [];
        segments.push(segment);
      }
      segment.push(loc(point));
    }
    const options = { pane: 'import-preview', interactive: false, dashArray: '9 5' };
    const lines = segments.filter((points) => points.length > 1);
    if (lines.length) {
      L.polyline(lines, { ...options, color: '#fff', weight: 7 }).addTo(previewLayer);
      L.polyline(lines, { ...options, color: importPreviewColor, weight: 4 }).addTo(previewLayer);
    }
    for (const points of segments) {
      if (points.length === 1) {
        L.circleMarker(points[0], {
          pane: options.pane, interactive: false, radius: 5,
          color: '#fff', weight: 2, fillColor: importPreviewColor, fillOpacity: 1,
        }).addTo(previewLayer);
      }
    }
    map.invalidateSize({ pan: false });
    map.fitBounds(L.latLngBounds(preview.map(loc)), { padding: [30, 30], maxZoom: 15, animate: false });
  });

  $effect(() => {
    if (!map) return;
    photoLayer.clearLayers();
    if (editing) return;
    for (const photo of photos) {
      const marker = L.marker(loc(photo), {
        icon: dot(photo.estimated ? 'photo estimated' : 'photo', 26),
        title: 'Photo · ' + when(photo.time),
        zIndexOffset: 200,
      }).addTo(photoLayer);
      const body = document.createElement('div');
      body.className = 'photo-popup';
      const caption = document.createElement('p');
      caption.textContent = when(photo.time) + (photo.estimated ? ' · Approximate' : '');
      marker.bindPopup(body, { minWidth: 185 });
      marker.on('popupopen', () => {
        if (body.childElementCount) return;
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'photo-popup-btn';
        button.title = 'Open larger preview';
        const image = document.createElement('img');
        image.alt = 'Immich photo preview';
        image.src = '/api/photos/' + encodeURIComponent(photo.id) + '/thumbnail';
        image.addEventListener('load', () => marker.getPopup()?.update(), { once: true });
        image.addEventListener('error', () => { image.replaceWith('Thumbnail unavailable'); }, { once: true });
        const hint = document.createElement('span');
        hint.className = 'photo-popup-hint';
        hint.textContent = 'Tap to enlarge';
        button.append(image, hint);
        button.addEventListener('click', () => {
          // The lightbox lives outside the map, so leave fullscreen to show it.
          void setFullscreen(false);
          onPhotoOpen(photo);
        });
        body.append(button, caption);
      });
    }
  });

  $effect(() => {
    if (!map) return;
    editBaseLayer.clearLayers();
    if (!editing) return;
    const pickingEdge = adding && edge === null;
    for (let i = 0; i < route.points.length; i++) {
      const point = route.points[i];
      const next = route.points[i + 1];
      const prev = route.points[i - 1];
      const pos = pendingEdits[point.id] ?? point;
      const isSelected = !adding && selectedPoint?.id === point.id;
      const isPending = point.id in pendingEdits;
      const isAnchor = edge && (point.id === edge.left.id || point.id === edge.right.id);

      if (!isSelected) {
        const marker = L.circleMarker(loc(pos), {
          radius: isAnchor ? 8 : isPending ? 7 : 6,
          color: isAnchor || isPending ? '#10151b' : '#ffffff',
          weight: isAnchor || isPending ? 3 : 2,
          fillColor: isAnchor || isPending ? '#ffc895' : (point.estimated ? '#ffc895' : '#f37832'),
          fillOpacity: 1,
          bubblingMouseEvents: false,
        }).addTo(editBaseLayer);
        marker.bindTooltip((isPending ? 'Unsaved edit · ' : point.estimated ? 'Estimated point · ' : '') + when(pos.time), { direction: 'top', offset: [0, -6] });
        marker.on('click', () => {
          if (adding) {
            if (pickingEdge) {
              if (next && next.stream === point.stream && point.time < next.time) {
                onEdge({ left: point, right: next });
              } else if (prev && prev.stream === point.stream && prev.time < point.time) {
                onEdge({ left: prev, right: point });
              }
            }
          } else {
            onSelect(point);
          }
        });
      }

      // Allow clicking ANY consecutive segment (solid OR dashed gap) in the same stream when picking where to insert points
      if (pickingEdge && next && next.stream === point.stream && point.time < next.time) {
        const nextPos = pendingEdits[next.id] ?? next;
        if (Math.abs(nextPos.lon - pos.lon) <= 180) {
          const hitLine = L.polyline([loc(pos), loc(nextPos)], {
            weight: 18,
            opacity: 0,
            bubblingMouseEvents: false,
            className: 'edge-hit-target',
          });
          hitLine.bindTooltip('Tap to insert points between these fixes', { sticky: true });
          hitLine.on('click', () => onEdge({ left: point, right: next }));
          hitLine.addTo(editBaseLayer);
        }
      }
    }
  });

  $effect(() => {
    if (!map) return;
    editActiveLayer.clearLayers();
    if (!editing) {
      liveDrag = null;
      return;
    }
    let previewLine: L.Polyline | null = null;
    const waypointCoords = waypoints.map(loc);
    const leftPos = edge ? (pendingEdits[edge.left.id] ?? edge.left) : null;
    const rightPos = edge ? (pendingEdits[edge.right.id] ?? edge.right) : null;
    if (edge && leftPos && rightPos) {
      previewLine = L.polyline([loc(leftPos), ...waypointCoords, loc(rightPos)], {
        color: routeColors.gap,
        weight: 4,
        dashArray: '6 6',
        interactive: false,
      }).addTo(editActiveLayer);
    }
    if (!adding && selectedPoint) {
      const point = selectedPoint;
      const activePos = pendingEdits[point.id] ?? point;
      const marker = L.marker(loc(activePos), {
        icon: dot('selected', 22),
        draggable: true,
        title: (point.estimated ? 'Estimated point · ' : '') + when(activePos.time),
        zIndexOffset: 500,
        autoPan: true,
      }).addTo(editActiveLayer);
      marker.on('drag', () => {
        const position = marker.getLatLng();
        liveDrag = { id: point.id, lat: position.lat, lon: normalizeLon(position.lng) };
      });
      marker.on('dragend', () => {
        const position = marker.getLatLng();
        const lat = position.lat;
        const lon = normalizeLon(position.lng);
        liveDrag = null;
        onMove(point, lat, lon);
      });
    }
    waypoints.forEach((waypoint, index) => {
      const marker = L.marker(loc(waypoint), {
        icon: dot('waypoint', 20),
        draggable: true,
        title: 'New point ' + (index + 1) + ' (drag to move)',
        zIndexOffset: 450,
      }).addTo(editActiveLayer);
      marker.on('drag', () => {
        if (previewLine && leftPos && rightPos) {
          const pos = marker.getLatLng();
          waypointCoords[index] = [pos.lat, normalizeLon(pos.lng)];
          previewLine.setLatLngs([loc(leftPos), ...waypointCoords, loc(rightPos)]);
        }
      });
      marker.on('dragend', () => {
        const position = marker.getLatLng();
        onMoveWaypoint(index, position.lat, normalizeLon(position.lng));
      });
    });
  });
</script>

<div class="map-wrapper" class:fullscreen data-layer={mapLayer} bind:this={wrapper}>
  <div class="leaflet-host" class:placing={editing && adding && edge !== null} bind:this={node} aria-label="GPS route map"></div>

  {#if preview?.length || legendDevices.length}
    <ul class="map-legend" aria-label="Track colors">
      {#if preview?.length}
        <li><span class="device-swatch" style:background={importPreviewColor} aria-hidden="true"></span>Import preview</li>
      {/if}
      {#each legendDevices as device (device.id)}
        <li class:inactive={!shownDeviceIds.has(device.id)}>
          <span class="device-swatch" style:background={device.color} aria-hidden="true"></span>{device.name}
        </li>
      {/each}
    </ul>
  {/if}

  {@render children?.()}

  <button
    type="button"
    class="map-fullscreen"
    aria-pressed={fullscreen}
    aria-label={fullscreen ? 'Exit full screen map' : 'Show map full screen'}
    title={fullscreen ? 'Exit full screen (Esc)' : 'Full screen'}
    onclick={() => void setFullscreen(!fullscreen)}
  >
    <Icon name={fullscreen ? 'shrink' : 'expand'} />
  </button>

  <div class="map-layer-control">
    <button
      type="button"
      class="layer-trigger"
      aria-expanded={layerMenuOpen}
      aria-label="Choose map layer"
      onclick={() => layerMenuOpen = !layerMenuOpen}
    >
      <Icon name="layers" /> {activeLayerOption.shortLabel} <Icon name={layerMenuOpen ? 'up' : 'down'} size={13} />
    </button>
    {#if layerMenuOpen}
      <div class="layer-popover" role="menu" aria-label="Base map layers">
        {#each mapLayers as option (option.id)}
          <button
            type="button"
            role="menuitemradio"
            aria-checked={mapLayer === option.id}
            class:active={mapLayer === option.id}
            onclick={() => { onChangeLayer(option.id); layerMenuOpen = false; }}
          >
            {option.label}
            {#if mapLayer === option.id}<Icon name="check" size={15} />{/if}
          </button>
        {/each}
      </div>
    {/if}
  </div>
</div>
