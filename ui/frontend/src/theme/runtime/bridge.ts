/**
 * Host bridge for theme frontends.
 *
 * This is the runtime half of the public contract documented in
 * Playnux-SDK/docs/THEMES.md: it validates every inbound message, exposes the
 * library snapshot, and wraps the outbound envelopes (ready, action, request,
 * preferences) so a theme never repeats the channel constants.
 *
 * The v2 runtime exposes aggregated game data and wraps the raw theme bridge.
 */
import { createPreferences, type PreferenceValues, type PreferencesStore } from "./preferences";
import { language as currentLanguage, setLanguage, type Language } from "./i18n";

import { CHANNEL, VERSION } from "./contract";
export { CHANNEL, VERSION } from "./contract";

export interface ThemeCapabilities {
  launch: boolean;
  install: boolean;
  uninstall: boolean;
  launchReason: string;
}

export interface ThemeGame {
  id: string;
  name: string;
  pluginId: string;
  trailerUrl: string;
  source: string;
  installed: boolean;
  favorite: boolean;
  hidden: boolean;
  custom: boolean;
  cover: string;
  background: string;
  logo: string;
  icon: string;
  description: string;
  genres: string[];
  developers: string[];
  publishers: string[];
  tags: string[];
  categories: string[];
  features: string[];
  platforms: string[];
  playtime: number;
  playCount: number;
  lastActivity: string | null;
  releaseDate: string | null;
  releaseYear: number;
  userScore: number | null;
  criticScore: number | null;
  communityScore: number | null;
  installSize: number;
  operation: "" | "launching" | "installing" | "uninstalling";
  capabilities: ThemeCapabilities;
}

export interface ThemeState {
  surface: "library" | "big-picture";
  textScale: number;
  busy: boolean;
  games: ThemeGame[];
  language?: string;
  themeId?: string;
  preferences?: PreferenceValues;
}

export interface ThemeTrailerSources {
  sources: string[];
  youtubeUrl: string;
}

export interface ThemePluginGameData {
  name?: string;
  fields?: Record<string, unknown>;
  definition?: Array<Record<string, unknown>>;
  checkedAt?: string;
  expiresAt?: string;
}

export interface ThemeGameData {
  game: Record<string, unknown>;
  plugins: Record<string, ThemePluginGameData>;
}

export interface ActionResult {
  action: string;
  gameId: string;
  ok: boolean;
  error?: string;
}

export interface ConnectOptions {
  /** Optional. Set it only if the theme provides its own Settings/Exit actions
   *  in Big Picture; the host then hides its fixed dock. */
  ownsBigPictureControls?: boolean;
  onState?(state: ThemeState): void;
  onActionResult?(result: ActionResult): void;
  onPreferences?(values: PreferenceValues): void;
  /** Runs once the host answered the first state, before `onState`. */
  onOpen?(): void;
}

export interface Connection {
  /** ready tells the host the frame painted its first frame. */
  ready(): void;
  /** action sends a host action; gameId is optional for shell actions. */
  action(name: string, gameId?: string, extra?: Record<string, unknown>): void;
  getGameData(gameId: string): Promise<ThemeGameData>;
  getTrailerSources(gameId: string, highQuality?: boolean): Promise<ThemeTrailerSources>;
  state(): ThemeState | null;
  language(): Language;
  preferences: PreferencesStore;
}

function post(payload: Record<string, unknown>): void {
  window.parent.postMessage({ channel: CHANNEL, version: VERSION, ...payload }, "*");
}

function gameOf(state: ThemeState, id: string): ThemeGame | undefined {
  return state.games.find((game) => game.id === id);
}

export function connect(options: ConnectOptions = {}): Connection {
  let state: ThemeState | null = null;
  let opened = false;
  let ready = false;
  let gameDataRequestSequence = 0;
  let trailerRequestSequence = 0;
  const pendingGameDataRequests = new Map<string, {
    gameId: string;
    resolve: (data: ThemeGameData) => void;
    reject: (error: Error) => void;
    timer: number;
  }>();
  const pendingTrailerRequests = new Map<string, {
    gameId: string;
    resolve: (result: ThemeTrailerSources) => void;
    timer: number;
  }>();

  const preferences = createPreferences((values) => {
    post({ type: "preferences", values });
  });

  function applyTextScale(scale: number): void {
    document.documentElement.style.setProperty("--theme-scale", String(scale));
    document.documentElement.style.setProperty("--pn-text-scale", String(scale));
  }

  window.addEventListener("message", ({ source, data }) => {
    if (source !== window.parent) return;
    if (data?.channel !== CHANNEL || data.version !== VERSION) return;
    if (!data || typeof data.type !== "string") return;

    if (data.type === "state") {
      const next = data as ThemeState;
      state = {
        surface: next.surface === "big-picture" ? "big-picture" : "library",
        textScale: Number(next.textScale) || 1,
        busy: Boolean(next.busy),
        games: Array.isArray(next.games) ? next.games : [],
        language: typeof next.language === "string" ? next.language : "",
        themeId: typeof next.themeId === "string" ? next.themeId : "",
        preferences: next.preferences,
      };
      if (state.language) setLanguage(state.language);
      applyTextScale(state.textScale);
      preferences.replace(state.preferences);
      options.onPreferences?.(preferences.all());
      if (!opened) {
        opened = true;
        options.onOpen?.();
      }
      options.onState?.(state);
      return;
    }

    if (data.type === "gameDataResult") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingGameDataRequests.get(requestId);
      if (!pending || pending.gameId !== String(data.gameId ?? "")) return;
      window.clearTimeout(pending.timer);
      pendingGameDataRequests.delete(requestId);
      if (typeof data.error === "string" && data.error) {
        pending.reject(new Error(data.error));
      } else {
        const payload = data.data && typeof data.data === "object" ? data.data : {};
        pending.resolve({
          game: payload.game && typeof payload.game === "object" ? payload.game : {},
          plugins: payload.plugins && typeof payload.plugins === "object" ? payload.plugins : {},
        });
      }
      return;
    }

    if (data.type === "trailerSources") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingTrailerRequests.get(requestId);
      if (!pending || pending.gameId !== String(data.gameId ?? "")) return;
      window.clearTimeout(pending.timer);
      pendingTrailerRequests.delete(requestId);
      pending.resolve({
        sources: Array.isArray(data.sources)
          ? data.sources.filter((source: unknown): source is string => typeof source === "string")
          : [],
        youtubeUrl: typeof data.youtubeUrl === "string" ? data.youtubeUrl : "",
      });
      return;
    }

    if (data.type === "actionResult") {
      options.onActionResult?.({
        action: String(data.action ?? ""),
        gameId: String(data.gameId ?? ""),
        ok: data.ok === true,
        error: typeof data.error === "string" ? data.error : undefined,
      });
    }
  });

  return {
    ready() {
      if (ready) return;
      ready = true;
      post({
        type: "ready",
        ownsBigPictureControls: options.ownsBigPictureControls === true,
        preferences: preferences.all(),
        language: currentLanguage(),
      });
    },
    action(name, gameId, extra) {
      // The host rejects concurrent operations; the theme still avoids the
      // round trip while the library is busy.
      if (state?.busy && name !== "favorite") return;
      post({ type: "action", action: name, ...(gameId ? { gameId } : {}), ...extra });
    },
    getGameData(gameId) {
      if (!gameId || !state?.games.some((game) => game.id === gameId)) {
        return Promise.reject(new Error("Game is not available in the current library."));
      }
      const requestId = `game-data-${++gameDataRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingGameDataRequests.delete(requestId);
          reject(new Error("Timed out while loading game data."));
        }, 12_000);
        pendingGameDataRequests.set(requestId, { gameId, resolve, reject, timer });
        post({ type: "request", request: "gameData", gameId, requestId });
      });
    },
    getTrailerSources(gameId, highQuality = false) {
      const empty: ThemeTrailerSources = { sources: [], youtubeUrl: "" };
      if (!gameId || !state?.games.some((game) => game.id === gameId)) return Promise.resolve(empty);
      const requestId = `trailer-${++trailerRequestSequence}`;
      return new Promise((resolve) => {
        const timer = window.setTimeout(() => {
          pendingTrailerRequests.delete(requestId);
          resolve(empty);
        }, 12_000);
        pendingTrailerRequests.set(requestId, { gameId, resolve, timer });
        post({ type: "request", request: "trailerSources", gameId, requestId, highQuality });
      });
    },
    state() {
      return state;
    },
    language() {
      return currentLanguage();
    },
    preferences,
  };
}

/** selectedGame returns the game behind an id, or null. */
export function selectedGame(state: ThemeState | null, id: string): ThemeGame | null {
  return state ? gameOf(state, id) ?? null : null;
}
