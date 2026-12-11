/**
 * Theme preferences.
 *
 * The host owns persistence: it stores one JSON object per theme and publishes
 * it in every `state` message. The store below caches that object, keeps a
 * session copy so a reload inside the same frame is instant, and notifies
 * subscribers when a value changes.
 *
 * Plugins and themes share the sandbox: no same-origin storage is available, so
 * the session copy is best-effort and the host value always wins on connect.
 */

export type PreferenceValues = Record<string, unknown>;

export interface PreferencesStore {
  /** all returns a copy of the current values. */
  all(): PreferenceValues;
  get<T>(key: string, fallback: T): T;
  /** set updates one value, notifies subscribers, and asks the host to save. */
  set(key: string, value: unknown): void;
  /** replace applies the host snapshot without echoing it back. */
  replace(values: PreferenceValues | null | undefined): void;
  subscribe(listener: () => void): () => void;
}

const SESSION_KEY = "playnux:theme-preferences";

function readSession(): PreferenceValues {
  try {
    const raw = sessionStorage.getItem(SESSION_KEY);
    const parsed = raw ? JSON.parse(raw) : null;
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : {};
  } catch {
    return {};
  }
}

function writeSession(values: PreferenceValues): void {
  try {
    sessionStorage.setItem(SESSION_KEY, JSON.stringify(values));
  } catch {
    // A sandbox without storage keeps the values in memory for the session.
  }
}

/** jsonSafe keeps only values that survive the bridge: strings, numbers,
 *  booleans, null, and arrays/objects of those. */
function jsonSafe(value: unknown, depth = 0): unknown {
  if (value === null || typeof value === "string" || typeof value === "boolean") return value;
  if (typeof value === "number") return Number.isFinite(value) ? value : undefined;
  if (depth >= 4) return undefined;
  if (Array.isArray(value)) {
    return value.slice(0, 64).map((item) => jsonSafe(item, depth + 1)).filter((item) => item !== undefined);
  }
  if (typeof value === "object") {
    const output: Record<string, unknown> = {};
    for (const [key, item] of Object.entries(value as Record<string, unknown>).slice(0, 64)) {
      const safe = jsonSafe(item, depth + 1);
      if (safe !== undefined) output[key] = safe;
    }
    return output;
  }
  return undefined;
}

export function createPreferences(save: (values: PreferenceValues) => void): PreferencesStore {
  let values: PreferenceValues = readSession();
  let listeners: Array<() => void> = [];
  let flush: number | undefined;

  function notify(): void {
    for (const listener of listeners.slice()) listener();
  }

  function persist(): void {
    writeSession(values);
    // A single message per interaction keeps the host writes cheap.
    if (flush !== undefined) return;
    flush = window.setTimeout(() => {
      flush = undefined;
      save({ ...values });
    }, 120);
  }

  return {
    all() {
      return { ...values };
    },
    get<T>(key: string, fallback: T): T {
      return Object.hasOwn(values, key) ? (values[key] as T) : fallback;
    },
    set(key: string, value: unknown) {
      const safe = jsonSafe(value);
      const next = safe === undefined ? undefined : safe;
      if (Object.is(values[key], next)) return;
      if (next === undefined) delete values[key];
      else values[key] = next;
      persist();
      notify();
    },
    replace(incoming) {
      const clean: PreferenceValues = {};
      if (incoming && typeof incoming === "object" && !Array.isArray(incoming)) {
        for (const [key, value] of Object.entries(incoming)) {
          const safe = jsonSafe(value);
          if (safe !== undefined) clean[key] = safe;
        }
      }
      values = clean;
      writeSession(values);
      notify();
    },
    subscribe(listener: () => void) {
      listeners.push(listener);
      return () => {
        listeners = listeners.filter((item) => item !== listener);
      };
    },
  };
}
