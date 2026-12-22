/**
 * Host bridge for theme frontends.
 *
 * This is the runtime half of the public contract documented in
 * Playnux-SDK/docs/THEMES.md: it validates every inbound message, exposes the
 * library snapshot, and wraps the outbound envelopes (ready, action, request,
 * preferences) so a theme never repeats the channel constants.
 *
 * The v3 runtime exposes aggregated game data and wraps the raw theme bridge.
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
  /** App preference or OS accessibility preference asks themes to reduce visual effects. */
  reducedEffects: boolean;
  /** Number of System-owned game notifications currently retained. */
  notificationCount?: number;
  /** Read-only progress snapshot for System-owned background downloads. */
  downloadProgress?: ThemeDownloadProgress;
  /** Optional cache maintained by the runtime; the host no longer sends a full library snapshot. */
  games?: ThemeGame[];
  language?: string;
  themeId?: string;
  preferences?: PreferenceValues;
}

/** Informational snapshot of the System download queue; themes do not own it. */
export interface ThemeDownloadProgress {
  active: boolean;
  label: string;
  item: string;
  total: number;
  finished: number;
  failures: number;
  error?: string;
}

export interface ThemeTrailerSources {
  sources: string[];
  youtubeUrl: string;
}

export interface ThemePluginGameData {
  name?: string;
  fields?: Record<string, unknown>;
  definition?: Array<{
    key: string;
    label: string;
    type: string;
    entity?: string;
    slot?: string;
    priority?: number;
  }>;
  checkedAt?: string;
  expiresAt?: string;
}

export interface ThemeGameData {
  game: Record<string, unknown>;
  plugins: Record<string, ThemePluginGameData>;
}

export interface ThemePluginGameDataUpdate {
  fields?: Record<string, unknown>;
  expiresAt?: string | null;
}

export interface ThemeGameDataUpdate {
  fields?: Record<string, unknown>;
  expiresAt?: string | null;
  game?: Record<string, unknown>;
  plugins?: Record<string, ThemePluginGameDataUpdate>;
}

export interface ThemeGameLaunch {
  command: string;
  game: Record<string, unknown>;
}

export interface ThemeGameLaunchUpdate {
  command?: string;
  game?: Record<string, unknown>;
}

export interface ThemeGameFilters {
  installed?: boolean | null;
  favorite?: boolean | null;
  recent?: boolean | null;
  source?: string[] | null;
  all?: ThemeGameFilters[] | null;
  any?: ThemeGameFilters[] | null;
  not?: ThemeGameFilters | null;
}

export interface ThemeGameSort {
  field: string;
  order?: string;
}

export interface ThemeGameQuery {
  search?: string;
  fields?: string[] | null;
  filters?: ThemeGameFilters | null;
  sort?: ThemeGameSort | null;
  limit?: number;
  offset?: number;
}

export interface ThemeGameCounts {
  all: number;
  installed: number;
  favorites: number;
  recent: number;
}

export interface ThemeGamePage {
  items: ThemeGame[];
  total: number;
  limit: number;
  offset: number;
  counts: ThemeGameCounts;
  sources: string[];
}

/** Small, safe projection of a game-context action or System page. Exactly one
 *  of actionId and screenId is present. */
export interface ThemeGameAction {
  id: string;
  label: string;
  pluginId: string;
  actionId?: string;
  screenId?: string;
  location: "game";
}

export interface ActionResult {
  action: string;
  gameId: string;
  ok: boolean;
  error?: string;
}

export interface ConnectOptions {
  /** Set when the theme renders its own Library settings and notification controls. */
  ownsLibraryControls?: boolean;
  /** Optional. Set it only if the theme provides its own Settings/Exit actions
   *  in Big Picture; the host then hides its fixed dock. */
  ownsBigPictureControls?: boolean;
  onState?(state: ThemeState): void;
  /** Called with only the games changed by a host update. */
  onGamesUpdated?(games: ThemeGame[]): void;
  /** Called when the visible library changed and should be queried again. */
  onLibraryChanged?(): void;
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
  addGameData(gameId: string, update: ThemeGameDataUpdate): Promise<ThemeGameData>;
  getGameLaunch(gameId: string): Promise<ThemeGameLaunch>;
  addGameLaunch(gameId: string, update: ThemeGameLaunchUpdate): Promise<ThemeGameLaunch>;
  /** run calls a manifest-declared plugin action using "<pluginID>.<action>". */
  run(actionID: string, args?: unknown): Promise<unknown>;
  /** getGames runs the Core library query inside the visible library scope. */
  getGames(options?: ThemeGameQuery): Promise<ThemeGamePage>;
  /** Lists only game-context menu entries; never returns plugin manifests/settings. */
  getGameActions(gameId: string): Promise<ThemeGameAction[]>;
  /** Lists app-menu entries declared by installed plugins (for example "Emulator settings"). */
  getAppMenuActions(): Promise<{ pluginId: string; screenId: string; label: string }[]>;
  /** Opens a game-scoped plugin page through the native System UI. */
  openPluginPage(pluginId: string, screenId: string, gameId: string): Promise<void>;
  getTrailerSources(gameId: string, highQuality?: boolean): Promise<ThemeTrailerSources>;
  /** optimizedArtwork returns a cache-backed URL for a local image path. */
  optimizedArtwork(path: string, pixels: number, fitType?: "width" | "height"): Promise<string>;
  /** getPreferences returns the theme's stored preference values. */
  getPreferences(): PreferenceValues;
  /** addPreferences merges values into the theme's stored preferences. */
  addPreferences(values: Record<string, unknown>): void;
  state(): ThemeState | null;
  language(): Language;
  preferences: PreferencesStore;
}

function post(payload: Record<string, unknown>): void {
  window.parent.postMessage({ channel: CHANNEL, version: VERSION, ...payload }, "*");
}

function gameOf(state: ThemeState, id: string): ThemeGame | undefined {
  return (state.games ?? []).find((game) => game.id === id);
}

function normalizedDownloadProgress(value: unknown): ThemeDownloadProgress | undefined {
  if (!value || typeof value !== "object" || Array.isArray(value)) return undefined;
  const progress = value as Record<string, unknown>;
  const count = (raw: unknown) => Math.max(0, Math.floor(Number(raw) || 0));
  return {
    active: progress.active === true,
    label: typeof progress.label === "string" ? progress.label.slice(0, 200) : "",
    item: typeof progress.item === "string" ? progress.item.slice(0, 200) : "",
    total: count(progress.total),
    finished: count(progress.finished),
    failures: count(progress.failures),
    ...(typeof progress.error === "string" && progress.error ? { error: progress.error.slice(0, 400) } : {}),
  };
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
  let gameDataWriteSequence = 0;
  const pendingGameLaunchRequests = new Map<string, {
    gameId: string;
    resolve: (data: ThemeGameLaunch) => void;
    reject: (error: Error) => void;
    timer: number;
  }>();
  let gameLaunchRequestSequence = 0;
  const pendingRunRequests = new Map<string, {
    resolve: (value: unknown) => void;
    reject: (error: Error) => void;
    timer: number;
  }>();
  let runRequestSequence = 0;
  const pendingTrailerRequests = new Map<string, {
    gameId: string;
    resolve: (result: ThemeTrailerSources) => void;
    timer: number;
  }>();

  let gamesRequestSequence = 0;
  const pendingGamesRequests = new Map<string, {
    resolve: (result: ThemeGamePage) => void;
    reject: (error: Error) => void;
    timer: number;
  }>();
  const pendingGameActionRequests = new Map<string, {
    resolve: (actions: ThemeGameAction[]) => void;
    reject: (error: Error) => void;
    timer: number;
  }>();
  let openPageRequestSequence = 0;
  const pendingOpenPageRequests = new Map<string, {
    resolve: () => void;
    reject: (error: Error) => void;
    timer: number;
  }>();
  const pendingAppMenuActionRequests = new Map<string, {
    resolve: (value: { pluginId: string; screenId: string; label: string }[]) => void;
    reject: (error: Error) => void;
    timer: number;
  }>();
  let optimizedRequestSequence = 0;
  const pendingOptimizedRequests = new Map<string, {
    resolve: (url: string) => void;
    reject: (error: Error) => void;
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
      const reducedEffects = next.reducedEffects === true
        || (typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
      state = {
        surface: next.surface === "big-picture" ? "big-picture" : "library",
        textScale: Number(next.textScale) || 1,
        busy: Boolean(next.busy),
        reducedEffects,
        notificationCount: Math.max(0, Number(next.notificationCount) || 0),
        downloadProgress: normalizedDownloadProgress(next.downloadProgress),
        language: typeof next.language === "string" ? next.language : "",
        themeId: typeof next.themeId === "string" ? next.themeId : "",
        preferences: next.preferences,
      };
      if (state.language) setLanguage(state.language);
      applyTextScale(state.textScale);
      document.documentElement.toggleAttribute("data-reduced-effects", state.reducedEffects);
      preferences.replace(state.preferences);
      options.onPreferences?.(preferences.all());
      if (!opened) {
        opened = true;
        options.onOpen?.();
      }
      options.onState?.(state);
      return;
    }

    if (data.type === "gamesUpdated") {
      const games = Array.isArray(data.games) ? data.games as ThemeGame[] : [];
      if (games.length) options.onGamesUpdated?.(games);
      return;
    }

    if (data.type === "libraryChanged") {
      options.onLibraryChanged?.();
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

    if (data.type === "runResult") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingRunRequests.get(requestId);
      if (!pending) return;
      window.clearTimeout(pending.timer);
      pendingRunRequests.delete(requestId);
      if (typeof data.error === "string" && data.error) {
        pending.reject(new Error(data.error));
      } else {
        pending.resolve(data.result);
      }
      return;
    }

    if (data.type === "gameLaunchResult") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingGameLaunchRequests.get(requestId);
      if (!pending || pending.gameId !== String(data.gameId ?? "")) return;
      window.clearTimeout(pending.timer);
      pendingGameLaunchRequests.delete(requestId);
      if (typeof data.error === "string" && data.error) {
        pending.reject(new Error(data.error));
      } else {
        const payload = data.data && typeof data.data === "object" ? data.data : {};
        pending.resolve({
          command: typeof payload.command === "string" ? payload.command : "",
          game: payload.game && typeof payload.game === "object" ? payload.game : {},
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

    if (data.type === "gamesResult") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingGamesRequests.get(requestId);
      if (!pending) return;
      window.clearTimeout(pending.timer);
      pendingGamesRequests.delete(requestId);
      if (typeof data.error === "string" && data.error) {
        pending.reject(new Error(data.error));
      } else {
        const payload = data.result && typeof data.result === "object" ? data.result : {};
        const counts = payload.counts && typeof payload.counts === "object" ? payload.counts : {};
        pending.resolve({
          items: Array.isArray(payload.items)
            ? payload.items.filter((item: unknown) => item !== null && typeof item === "object")
            : [],
          total: Number(payload.total) || 0,
          limit: Number(payload.limit) || 0,
          offset: Number(payload.offset) || 0,
          counts: {
            all: Number(counts.all) || 0,
            installed: Number(counts.installed) || 0,
            favorites: Number(counts.favorites) || 0,
            recent: Number(counts.recent) || 0,
          },
          sources: Array.isArray(payload.sources)
            ? payload.sources.filter((source: unknown): source is string => typeof source === "string")
            : [],
        });
      }
      return;
    }

    if (data.type === "gameActionsResult") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingGameActionRequests.get(requestId);
      if (!pending) return;
      window.clearTimeout(pending.timer);
      pendingGameActionRequests.delete(requestId);
      if (typeof data.error === "string" && data.error) pending.reject(new Error(data.error));
      else pending.resolve(Array.isArray(data.actions) ? data.actions.filter((item: unknown): item is ThemeGameAction => {
        if (!item || typeof item !== "object") return false;
        const action = item as Partial<ThemeGameAction>;
        return typeof action.id === "string" && typeof action.pluginId === "string"
          && typeof action.label === "string" && action.location === "game"
          && ((typeof action.actionId === "string" && action.actionId.length > 0 && !action.screenId)
            || (typeof action.screenId === "string" && action.screenId.length > 0 && !action.actionId));
      }) : []);
      return;
    }

    if (data.type === "openPluginPageResult") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingOpenPageRequests.get(requestId);
      if (!pending) return;
      window.clearTimeout(pending.timer);
      pendingOpenPageRequests.delete(requestId);
      if (typeof data.error === "string" && data.error) pending.reject(new Error(data.error));
      else pending.resolve();
      return;
    }

    if (data.type === "appMenuActionsResult") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingAppMenuActionRequests.get(requestId);
      if (!pending) return;
      window.clearTimeout(pending.timer);
      pendingAppMenuActionRequests.delete(requestId);
      const items = Array.isArray(data.actions) ? data.actions.map((item: Record<string, unknown>) => ({
        pluginId: String(item.pluginId ?? ""),
        screenId: String(item.screenId ?? ""),
        label: String(item.label ?? ""),
      })) : [];
      if (typeof data.error === "string" && data.error) pending.reject(new Error(data.error));
      else pending.resolve(items);
      return;
    }

    if (data.type === "optimizedArtworkResult") {
      const requestId = String(data.requestId ?? "");
      const pending = pendingOptimizedRequests.get(requestId);
      if (!pending) return;
      window.clearTimeout(pending.timer);
      pendingOptimizedRequests.delete(requestId);
      if (typeof data.error === "string" && data.error) {
        pending.reject(new Error(data.error));
      } else {
        pending.resolve(typeof data.url === "string" ? data.url : "");
      }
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

  let gameMenuOpen = false;
  const closeGameMenu = (): void => {
    if (!gameMenuOpen) return;
    gameMenuOpen = false;
    post({ type: "action", action: "closeGameMenu" });
  };
  const onContextMenu = (event: MouseEvent): void => {
    const target = event.target instanceof Element ? event.target.closest<HTMLElement>("[data-game-id]") : null;
    const gameId = target?.dataset.gameId;
    if (!gameId) return;
    event.preventDefault();
    closeGameMenu();
    gameMenuOpen = true;
    connection.action("gameMenu", gameId, { x: event.clientX, y: event.clientY });
  };
  const connection: Connection = {
    ready() {
      if (ready) return;
      ready = true;
      post({
        type: "ready",
        ownsLibraryControls: options.ownsLibraryControls === true,
        ownsBigPictureControls: options.ownsBigPictureControls === true,
        preferences: preferences.all(),
        language: currentLanguage(),
      });
    },
    action(name, gameId, extra) {
      // The host rejects concurrent operations; the theme still avoids the
      // round trip while the library is busy.
      if (state?.busy && name !== "favorite" && name !== "gameMenu" && name !== "closeGameMenu") return;
      post({ type: "action", action: name, ...(gameId ? { gameId } : {}), ...extra });
    },
    getGameData(gameId) {
      if (!gameId) {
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
    addGameData(gameId, update) {
      if (!gameId) {
        return Promise.reject(new Error("Game is not available in the current library."));
      }
      const requestId = `game-data-write-${++gameDataWriteSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingGameDataRequests.delete(requestId);
          reject(new Error("Timed out while saving game data."));
        }, 12_000);
        pendingGameDataRequests.set(requestId, { gameId, resolve, reject, timer });
        post({ type: "request", request: "addGameData", gameId, requestId, update });
      });
    },
    getGameLaunch(gameId) {
      if (!gameId) {
        return Promise.reject(new Error("Game is not available in the current library."));
      }
      const requestId = `game-launch-${++gameLaunchRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingGameLaunchRequests.delete(requestId);
          reject(new Error("Timed out while loading launch configuration."));
        }, 12_000);
        pendingGameLaunchRequests.set(requestId, { gameId, resolve, reject, timer });
        post({ type: "request", request: "gameLaunch", gameId, requestId });
      });
    },
    addGameLaunch(gameId, update) {
      if (!gameId) {
        return Promise.reject(new Error("Game is not available in the current library."));
      }
      const requestId = `game-launch-write-${++gameLaunchRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingGameLaunchRequests.delete(requestId);
          reject(new Error("Timed out while saving launch configuration."));
        }, 12_000);
        pendingGameLaunchRequests.set(requestId, { gameId, resolve, reject, timer });
        post({ type: "request", request: "addGameLaunch", gameId, requestId, update });
      });
    },
    run(actionID, args = {}) {
      if (!actionID || !actionID.includes(".")) {
        return Promise.reject(new Error("Action ID must use <pluginID>.<action>."));
      }
      const requestId = `run-${++runRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingRunRequests.delete(requestId);
          reject(new Error("Timed out while running the plugin action."));
        }, 30_000);
        pendingRunRequests.set(requestId, { resolve, reject, timer });
        post({ type: "run", actionID, args, requestId });
      });
    },
    getGames(options = {}) {
      const requestId = `games-${++gamesRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingGamesRequests.delete(requestId);
          reject(new Error("Timed out while loading the library."));
        }, 12_000);
        pendingGamesRequests.set(requestId, { resolve, reject, timer });
        post({ type: "request", request: "games", query: options, requestId });
      });
    },
    getGameActions(gameId) {
      if (!gameId) return Promise.resolve([]);
      const requestId = `game-actions-${++gamesRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingGameActionRequests.delete(requestId);
          reject(new Error("Timed out while loading game actions."));
        }, 8_000);
        pendingGameActionRequests.set(requestId, { resolve, reject, timer });
        post({ type: "request", request: "gameActions", gameId, requestId });
      });
    },
    getAppMenuActions() {
      const requestId = `app-menu-actions-${++gamesRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingAppMenuActionRequests.delete(requestId);
          reject(new Error("Timed out while loading app menu actions."));
        }, 8_000);
        pendingAppMenuActionRequests.set(requestId, { resolve, reject, timer });
        post({ type: "request", request: "appMenuActions", requestId });
      });
    },
    openPluginPage(pluginId, screenId, gameId) {
      if (!pluginId || !screenId || !gameId) return Promise.reject(new Error("Plugin page requires plugin, screen, and game IDs."));
      const requestId = `plugin-page-${++openPageRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingOpenPageRequests.delete(requestId);
          reject(new Error("Timed out while opening the plugin page."));
        }, 12_000);
        pendingOpenPageRequests.set(requestId, { resolve, reject, timer });
        post({ type: "request", request: "openPluginPage", pluginId, screenId, gameId, requestId });
      });
    },
    getTrailerSources(gameId, highQuality = false) {
      const empty: ThemeTrailerSources = { sources: [], youtubeUrl: "" };
      if (!gameId) return Promise.resolve(empty);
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
    optimizedArtwork(path, pixels, fitType = "width") {
      if (!path || !Number.isInteger(pixels) || pixels < 1 || pixels > 8192 || (fitType !== "width" && fitType !== "height")) {
        return Promise.reject(new Error("Invalid optimized artwork request."));
      }
      const requestId = `optimized-${++optimizedRequestSequence}`;
      return new Promise((resolve, reject) => {
        const timer = window.setTimeout(() => {
          pendingOptimizedRequests.delete(requestId);
          reject(new Error("Timed out while preparing optimized artwork."));
        }, 8_000);
        pendingOptimizedRequests.set(requestId, { resolve, reject, timer });
        post({ type: "request", request: "optimizedArtwork", path, pixels, fitType, requestId });
      });
    },
    getPreferences() {
      return preferences.all();
    },
    addPreferences(values) {
      if (!values || typeof values !== "object" || Array.isArray(values)) return;
      for (const [key, value] of Object.entries(values)) preferences.set(key, value);
    },
    state() {
      return state;
    },
    language() {
      return currentLanguage();
    },
    preferences,
  };
  document.addEventListener("contextmenu", onContextMenu, { capture: true });
  document.addEventListener("pointerdown", closeGameMenu, { capture: true });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") closeGameMenu();
  }, { capture: true });
  return connection;
}

/** selectedGame returns the game behind an id, or null. */
export function selectedGame(state: ThemeState | null, id: string): ThemeGame | null {
  return state ? gameOf(state, id) ?? null : null;
}
