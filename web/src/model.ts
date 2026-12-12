export type View = 'Day' | 'Month' | 'Year' | 'Custom';
export type Theme = 'dark' | 'light';
export type MapLayerId = 'osm' | 'topo' | 'satellite';

export type MapLayerOption = {
  id: MapLayerId;
  label: string;
  shortLabel: string;
  url: string;
  attribution: string;
  maxZoom: number;
  subdomains?: string;
  isDark?: boolean;
};

export const mapLayers: MapLayerOption[] = [
  {
    id: 'osm',
    label: 'OpenStreetMap',
    shortLabel: 'Standard',
    url: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
    attribution: '© <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>',
    maxZoom: 19,
  },
  {
    id: 'topo',
    label: 'OpenTopoMap',
    shortLabel: 'Topo',
    url: 'https://{s}.tile.opentopomap.org/{z}/{x}/{y}.png',
    attribution: '© <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> · <a href="https://opentopomap.org">OpenTopoMap</a>',
    maxZoom: 17,
    subdomains: 'abc',
  },
  {
    id: 'satellite',
    label: 'Satellite',
    shortLabel: 'Satellite',
    url: 'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}',
    attribution: 'Tiles © Esri — Source: Esri, Maxar, Earthstar Geographics',
    maxZoom: 19,
    isDark: true,
  },
];

export function mapRouteColors(layer: MapLayerId, theme: Theme) {
  const darkMap = mapLayers.find((option) => option.id === layer)?.isDark || (layer === 'osm' && theme === 'dark');
  return {
    route: darkMap ? '#ff853e' : '#bd4d12',
    gap: darkMap ? '#f5cfac' : '#805336',
  };
}

export const importPreviewColor = '#d900a7';

export type Range = { from: number; to: number };
export type Point = {
  id: number;
  time: number;
  lat: number;
  lon: number;
  stream: string;
  revision: number;
  corrected: boolean;
  estimated: boolean;
  breakBefore: boolean;
};
export type TrackingDevice = { id: number; name: string; color: string };
export type RouteStream = { stream: string; count: number; distance: number; latest: Point };
export type Route = {
  points: Point[];
  latest: Point | null;
  count: number;
  distance: number;
  devices: Record<string, TrackingDevice>;
  streams: RouteStream[];
};
export type Photo = { id: string; time: number; lat: number; lon: number; estimated: boolean };
export type Key = { id: number; name: string; lastUsed: number | null; revoked: number | null };
export type Immich = { available: boolean; connected: boolean; url: string };
export type PreviewPoint = { lat: number; lon: number; breakBefore?: boolean };
export type ImportSummary = {
  valid: number; invalid: number; duplicates: number; added: number; from: number | null; to: number | null;
  preview?: PreviewPoint[];
};
export type Share = {
  id: number;
  token: string;
  url: string;
  title: string;
  from: number;
  to: number;
  stream: string | null;
  device: TrackingDevice | null;
  pin: string;
  createdAt: number;
  expiresAt: number | null;
};
export type SharedRoute = { title: string; from: number; to: number; expiresAt: number | null; route: Route };
export type Waypoint = { lat: number; lon: number; time: number };
export type Edge = { left: Point; right: Point };
export type RecentUpload = {
  id: number;
  deviceName: string;
  lat: number;
  lon: number;
  recordedAt: number;
  receivedAt: number;
  duplicate: boolean;
};
export type SessionInfo = {
  user: { name: string } | null;
  expiresAt: number | null;
  refreshable: boolean;
  signInAvailable: boolean;
};
export type ImportProgressState = {
  stage: 'uploading' | 'parsing' | 'checking' | 'saving';
  percent: number;
  bytesRead: number;
  totalBytes: number;
  processed: number;
  total: number;
  valid: number;
  invalid: number;
  added: number;
  duplicates: number;
};

export const emptyRoute: Route = { points: [], latest: null, count: 0, distance: 0, devices: {}, streams: [] };

const THEME_KEY = 'gps-tracker-theme';
const LAYER_KEY = 'gps-tracker-map-layer';

export function getInitialTheme(): Theme {
  try {
    const saved = localStorage.getItem(THEME_KEY);
    if (saved === 'dark' || saved === 'light') return saved;
  } catch { /* ignore storage errors */ }
  return 'dark';
}

export function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme;
  const colorScheme = document.querySelector('meta[name="color-scheme"]');
  if (colorScheme) colorScheme.setAttribute('content', theme);
  const themeColor = document.querySelector('meta[name="theme-color"]');
  if (themeColor) themeColor.setAttribute('content', theme === 'dark' ? '#010409' : '#f4f6f8');
  try {
    localStorage.setItem(THEME_KEY, theme);
  } catch { /* ignore */ }
}

export function getInitialMapLayer(): MapLayerId {
  try {
    const saved = localStorage.getItem(LAYER_KEY) as MapLayerId | null;
    if (saved && mapLayers.some((layer) => layer.id === saved)) return saved;
  } catch { /* ignore */ }
  return 'osm';
}

export function saveMapLayer(id: MapLayerId) {
  try {
    localStorage.setItem(LAYER_KEY, id);
  } catch { /* ignore */ }
}

export function formatDistance(meters: number): string {
  if (!Number.isFinite(meters) || meters <= 0) return '0 m';
  if (meters < 1000) return Math.round(meters) + ' m';
  const km = meters / 1000;
  return (km >= 100 ? Math.round(km).toLocaleString() : km.toFixed(1)) + ' km';
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return Math.round(bytes) + ' B';
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
  return (bytes / (1024 * 1024)).toFixed(2) + ' MB';
}

export function formatCoords(lat: number, lon: number): string {
  return lat.toFixed(5) + ', ' + lon.toFixed(5);
}

export function calendarRange(view: Exclude<View, 'Custom'>, date: Date): Range {
  const year = date.getFullYear();
  const month = date.getMonth();
  const day = date.getDate();
  if (view === 'Year') return { from: +new Date(year, 0, 1), to: +new Date(year + 1, 0, 1) };
  if (view === 'Month') return { from: +new Date(year, month, 1), to: +new Date(year, month + 1, 1) };
  return { from: +new Date(year, month, day), to: +new Date(year, month, day + 1) };
}

export function adjacent(view: Exclude<View, 'Custom'>, date: Date, step: number): Date {
  const start = new Date(calendarRange(view, date).from);
  if (view === 'Year') start.setFullYear(start.getFullYear() + step);
  else if (view === 'Month') start.setMonth(start.getMonth() + step);
  else start.setDate(start.getDate() + step);
  return start;
}

export function heading(view: View, range: Range): string {
  if (view === 'Year') return String(new Date(range.from).getFullYear());
  const from = formatDate(range.from);
  const to = formatDate(range.to - 1);
  return from === to ? from : from + ' – ' + to;
}

const pad = (value: number) => String(value).padStart(2, '0');

export function localDay(value: number) {
  const date = new Date(value);
  return [String(date.getFullYear()).padStart(4, '0'), pad(date.getMonth() + 1), pad(date.getDate())].join('-');
}

export function localDateTime(value: number) {
  return localDay(value) + 'T' + formatTime(value, true);
}

export function formatDate(value: number) {
  const date = new Date(value);
  return [pad(date.getDate()), pad(date.getMonth() + 1), String(date.getFullYear()).padStart(4, '0')].join('.');
}

export function formatTime(value: number, seconds = false) {
  const date = new Date(value);
  const time = pad(date.getHours()) + ':' + pad(date.getMinutes());
  return seconds ? time + ':' + pad(date.getSeconds()) : time;
}

export const datePattern = '[0-9]{2}\\.[0-9]{2}\\.[0-9]{4}';
export const timePattern = '(?:[01][0-9]|2[0-3]):[0-5][0-9]';
export const timeWithSecondsPattern = timePattern + '(?::[0-5][0-9])?';
const dateCheck = new RegExp('^' + datePattern + '$');
const timeCheck = new RegExp('^' + timeWithSecondsPattern + '$');

export function parseLocalDateTime(date: string, time: string) {
  if (!dateCheck.test(date) || !timeCheck.test(time)) return NaN;
  const isoDate = date.split('.').reverse().join('-');
  const value = +new Date(isoDate + 'T' + time);
  return Number.isFinite(value) && formatDate(value) === date && formatTime(value, time.length > 5) === time ? value : NaN;
}

export function parseDateRange(fromDate: string, fromTime: string, toDate: string, toTime: string): Range | null {
  const from = parseLocalDateTime(fromDate, fromTime || '00:00');
  const end = parseLocalDateTime(toDate, toTime || '00:00');
  if (!Number.isFinite(from) || !Number.isFinite(end)) return null;
  const to = toTime ? end + 60000 : calendarRange('Day', new Date(end)).to;
  return from < to ? { from, to } : null;
}

export const when = (value: number) => formatDate(value) + ' ' + formatTime(value);
export const whenShort = (value: number) => formatDate(value) + ' ' + formatTime(value, true);
export const message = (error: unknown) => error instanceof Error ? error.message : 'Something went wrong.';
export const formatPIN = (pin: string) => pin.slice(0, 4) + ' ' + pin.slice(4);
export const rangeQuery = (range: Range) => 'from=' + range.from + '&to=' + range.to;

type RefreshResult = { user: { name: string }; expiresAt: number } | null;
let refreshInFlight: Promise<RefreshResult> | null = null;
let sessionListener: ((data: RefreshResult) => void) | null = null;

export function onSessionUpdate(listener: (data: RefreshResult) => void) {
  sessionListener = listener;
}

let redirecting = false;

/** Sends the browser to Authentik and returns here after sign-in. */
export function redirectToSignIn() {
  if (redirecting) return;
  redirecting = true;
  location.assign('/auth/login?next=' + encodeURIComponent(location.pathname + location.search));
}

export async function refreshSession(): Promise<RefreshResult> {
  if (refreshInFlight) return refreshInFlight;
  refreshInFlight = (async () => {
    try {
      const response = await fetch('/auth/refresh', { method: 'POST' });
      if (!response.ok) {
        sessionListener?.(null);
        return null;
      }
      const data = await response.json() as { user: { name: string }; expiresAt: number };
      sessionListener?.(data);
      return data;
    } catch {
      return null;
    } finally {
      refreshInFlight = null;
    }
  })();
  return refreshInFlight;
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const exec = () => fetch(path, options);
  let response = await exec();
  if (response.status === 401 && !path.startsWith('/auth/') && path !== '/api/session') {
    const refreshed = await refreshSession();
    if (refreshed) {
      response = await exec();
    }
  }
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(data.error ?? 'Request failed (' + response.status + ').');
  }
  return (response.status === 204 || response.status === 201 && response.headers.get('Content-Type') === null ? undefined : await response.json()) as T;
}

export function json(method: string, payload: unknown): RequestInit {
  return { method, body: JSON.stringify(payload), headers: { 'Content-Type': 'application/json' } };
}

export async function downloadGPX(range: Range): Promise<string> {
  const path = '/api/export?' + rangeQuery(range);
  let response = await fetch(path);
  if (response.status === 401) {
    const refreshed = await refreshSession();
    if (refreshed) {
      response = await fetch(path);
    }
  }
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(data.error ?? 'Export failed (' + response.status + ').');
  }
  let blob: Blob;
  try {
    blob = await response.blob();
  } catch {
    throw new Error('The export was interrupted before it finished. Try again.');
  }
  const disposition = response.headers.get('Content-Disposition') ?? '';
  const match = /filename="([^"]+)"/.exec(disposition);
  const startDay = localDay(range.from);
  const endDay = localDay(range.to - 1);
  const fallback = startDay === endDay ? `gps-tracker-${startDay}.gpx` : `gps-tracker-${startDay}_to_${endDay}.gpx`;
  const filename = match?.[1] || fallback;
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  return filename;
}

export async function uploadImportWithProgress(
  file: File,
  format: 'gpx' | 'csv',
  options: { preview: boolean; deviceId: number | null; signal: AbortSignal },
  onProgress: (state: ImportProgressState) => void,
  retried = false,
): Promise<ImportSummary> {
  const { preview, deviceId, signal } = options;
  signal.throwIfAborted();
  const query = new URLSearchParams({ format, preview: preview ? '1' : '0', stream: '1' });
  if (deviceId !== null) query.set('deviceId', String(deviceId));
  const result = await new Promise<{ status: number; summary?: ImportSummary; error?: string }>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    let offset = 0;
    let buffer = '';
    let finalSummary: ImportSummary | undefined;
    let streamError: string | undefined;

    const latest: ImportProgressState = {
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

    const emit = () => onProgress({ ...latest });

    const consumeLines = (chunk: string, flush = false) => {
      buffer += chunk;
      const lines = buffer.split('\n');
      buffer = flush ? '' : (lines.pop() ?? '');
      for (const raw of lines) {
        const line = raw.trim();
        if (!line) continue;
        try {
          const event = JSON.parse(line) as {
            type?: string;
            stage?: 'parsing' | 'checking' | 'saving';
            percent?: number;
            bytesRead?: number;
            totalBytes?: number;
            processed?: number;
            total?: number;
            valid?: number;
            invalid?: number;
            added?: number;
            duplicates?: number;
            summary?: ImportSummary;
            error?: string;
          };
          if (event.type === 'progress') {
            if (event.stage) latest.stage = event.stage;
            if (typeof event.percent === 'number') latest.percent = event.percent;
            if (typeof event.bytesRead === 'number') latest.bytesRead = event.bytesRead;
            if (typeof event.totalBytes === 'number' && event.totalBytes > 0) latest.totalBytes = event.totalBytes;
            if (typeof event.processed === 'number') latest.processed = event.processed;
            if (typeof event.total === 'number') latest.total = event.total;
            if (typeof event.valid === 'number') latest.valid = event.valid;
            if (typeof event.invalid === 'number') latest.invalid = event.invalid;
            if (typeof event.added === 'number') latest.added = event.added;
            if (typeof event.duplicates === 'number') latest.duplicates = event.duplicates;
            emit();
          } else if (event.type === 'done' && event.summary) {
            finalSummary = event.summary;
            latest.percent = 100;
            latest.valid = event.summary.valid;
            latest.invalid = event.summary.invalid;
            latest.added = event.summary.added;
            latest.duplicates = event.summary.duplicates;
            emit();
          } else if (event.type === 'error' && event.error) {
            streamError = event.error;
          }
        } catch {
          // Ignore partial/non-JSON lines until complete
        }
      }
    };

    xhr.upload.addEventListener('progress', (event) => {
      if (latest.stage !== 'uploading') return;
      latest.bytesRead = event.loaded;
      latest.totalBytes = event.lengthComputable ? event.total : file.size;
      latest.percent = latest.totalBytes > 0 ? Math.min(100, Math.round((event.loaded / latest.totalBytes) * 100)) : 0;
      emit();
    });

    xhr.upload.addEventListener('load', () => {
      if (latest.stage === 'uploading') {
        latest.stage = 'parsing';
        latest.percent = 0;
        latest.bytesRead = file.size;
        latest.totalBytes = file.size;
        emit();
      }
    });

    xhr.addEventListener('progress', () => {
      const text = xhr.responseText;
      if (text.length > offset) {
        consumeLines(text.slice(offset), false);
        offset = text.length;
      }
    });

    xhr.addEventListener('load', () => {
      const text = xhr.responseText;
      if (text.length > offset) {
        consumeLines(text.slice(offset), true);
        offset = text.length;
      } else if (buffer.trim()) {
        consumeLines('', true);
      }
      if (xhr.status === 401) {
        resolve({ status: 401 });
        return;
      }
      if (xhr.status < 200 || xhr.status >= 300) {
        try {
          const parsed = JSON.parse(text) as { error?: string };
          resolve({ status: xhr.status, error: parsed.error ?? 'Request failed (' + xhr.status + ').' });
        } catch {
          resolve({ status: xhr.status, error: 'Request failed (' + xhr.status + ').' });
        }
        return;
      }
      if (streamError) {
        resolve({ status: 400, error: streamError });
        return;
      }
      if (finalSummary) {
        resolve({ status: 200, summary: finalSummary });
        return;
      }
      resolve({ status: 500, error: 'Import finished without returning a summary.' });
    });

    xhr.addEventListener('error', () => reject(new TypeError('Network error while uploading file.')));
    xhr.addEventListener('abort', () => reject(new Error('Upload cancelled.')));

    emit();
    const abort = () => xhr.abort();
    signal.addEventListener('abort', abort, { once: true });
    xhr.addEventListener('loadend', () => signal.removeEventListener('abort', abort));
    xhr.open('POST', '/api/import?' + query);
    xhr.send(file);
  });

  if (result.status === 401 && !retried) {
    const refreshed = await refreshSession();
    if (refreshed) {
      return uploadImportWithProgress(file, format, options, onProgress, true);
    }
    throw new Error('Sign in to continue');
  }
  if (result.error || !result.summary) {
    throw new Error(result.error ?? 'Import failed.');
  }
  return result.summary;
}
