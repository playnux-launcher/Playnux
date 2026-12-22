import { CHANNEL, VERSION, THEME_FRAME_PREFIX } from "./runtime/contract";
import type { Game, GamePage } from "../../bindings/github.com/playnux/core/game/models";
import type {
  ThemeGameData,
  ThemeGameDataUpdate,
  ThemeGameFilters,
  ThemeGameLaunch,
  ThemeGameLaunchUpdate,
  ThemeGameAction,
  ThemeGameQuery,
} from "./runtime/bridge";
import * as host from "../../bindings/github.com/playnux/ui/host/host";
import { language as interfaceLanguage, t } from "../i18n";
import { plainText } from "../shared/format";
import { remoteImage } from "../shared/artwork-images";
import { messageOf } from "../shared/feedback";
import { gameFromData } from "../shared/game-data";

type Surface = "library" | "big-picture";
type Operation = "" | "launching" | "installing" | "uninstalling";

export interface ThemeCapabilities {
  launch: boolean;
  install: boolean;
  uninstall: boolean;
  launchReason: string;
}

interface ThemeActions {
  capabilities: (game: Game) => ThemeCapabilities;
  operation: (gameId: string) => Operation;
  busy: () => boolean;
  reducedEffects: () => boolean;
  notificationCount: () => number;
  downloadProgress: () => { active: boolean; label: string; item: string; total: number; finished: number; failures: number; error?: string };
  launch: (game: Game) => Promise<void>;
  install: (game: Game) => Promise<void>;
  uninstall: (game: Game) => Promise<void>;
  favorite: (game: Game, favorite: boolean) => Promise<void>;
  properties: (game: Game) => void;
  gameMenu: (game: Game, x: number, y: number) => void;
  closeGameMenu: () => void;
  gameData: (gameId: string) => Promise<ThemeGameData>;
  addGameData: (gameId: string, update: ThemeGameDataUpdate) => Promise<ThemeGameData>;
  gameLaunch: (gameId: string) => Promise<ThemeGameLaunch>;
  addGameLaunch: (gameId: string, update: ThemeGameLaunchUpdate) => Promise<ThemeGameLaunch>;
  run: (actionID: string, args: unknown) => Promise<unknown>;
  gamesQuery: (query: ThemeGameQuery) => Promise<GamePage>;
  gameActions: (gameID: string) => Promise<ThemeGameAction[]>;
  appMenuActions: () => Promise<{ pluginId: string; screenId: string; label: string }[]>;
  openAppPluginPage: (pluginID: string, screenID: string) => Promise<void>;
  openPluginPage: (pluginID: string, screenID: string, gameID: string) => Promise<void>;
  addGame: () => void;
  settings: () => void;
  syncAll: () => void;
  metadata: () => void;
  plugins: () => void;
  updates: () => void;
  store: () => void;
  installed: () => void;
  notifications: () => void;
  closeNotifications: () => void;
  bigPicture: (open: boolean) => void;
  themeFailed: (themeID: string, surface: Surface, detail: string) => void;
  themeRuntimeError: (themeID: string, surface: Surface, detail: string) => void;
}

function publicList(value: string[] | null | undefined): string[] {
  return Array.isArray(value) ? value.filter((item) => typeof item === "string") : [];
}

/** themeIDFromEntry reads the package id out of `/theme-view/<id>/entry.html`. */
function themeIDFromEntry(entry: string): string {
  if (!entry.startsWith(THEME_FRAME_PREFIX)) return "";
  return /^([\w-]+)\//.exec(entry.slice(THEME_FRAME_PREFIX.length))?.[1] ?? "";
}

function safeTrailerSources(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  return [...new Set(value.slice(0, 8).flatMap((candidate) => {
    if (typeof candidate !== "string") return [];
    try {
      const url = new URL(candidate);
      if (!["http:", "https:"].includes(url.protocol) || !/\.(mp4|webm|ogv|m3u8)$/i.test(url.pathname)) return [];
      if (url.protocol === "http:" && url.hostname !== "127.0.0.1") return [];
      if (url.username || url.password) return [];
      return [url.href];
    } catch {
      return [];
    }
  }))];
}

function youtubeVideoID(raw: string): string {
  try {
    const url = new URL(raw);
    const hostName = url.hostname.replace(/^www\./, "");
    let id = "";
    if (hostName === "youtu.be") id = url.pathname.split("/")[1] ?? "";
    if (["youtube.com", "m.youtube.com", "youtube-nocookie.com"].includes(hostName)) {
      id = url.pathname === "/watch" ? url.searchParams.get("v") ?? ""
        : /^\/(?:embed|shorts|v)\/([^/?#]+)/.exec(url.pathname)?.[1] ?? "";
    }
    return /^[a-zA-Z0-9_-]{11}$/.test(id) ? id : "";
  } catch {
    return "";
  }
}

function safeLocalYouTubePlayer(raw: string, expectedID: string): string {
  try {
    const url = new URL(raw);
    return url.protocol === "http:" && url.hostname === "127.0.0.1"
      && url.pathname === "/trailer" && url.searchParams.get("v") === expectedID
      && /^[a-zA-Z0-9_-]{11}$/.test(expectedID) && !url.username && !url.password && !url.hash
      ? url.href
      : "";
  } catch {
    return "";
  }
}

function parseThemeFilters(raw: unknown): ThemeGameFilters | undefined {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return undefined;
  const source = raw as Record<string, unknown>;
  const filters: ThemeGameFilters = {};
  if (typeof source.installed === "boolean") filters.installed = source.installed;
  if (typeof source.favorite === "boolean") filters.favorite = source.favorite;
  if (typeof source.recent === "boolean") filters.recent = source.recent;
  if (Array.isArray(source.source)) {
    filters.source = source.source.filter((id): id is string => typeof id === "string");
  }
  if (Array.isArray(source.all)) {
    filters.all = source.all.map(parseThemeFilters).filter((item): item is ThemeGameFilters => Boolean(item));
  }
  if (Array.isArray(source.any)) {
    filters.any = source.any.map(parseThemeFilters).filter((item): item is ThemeGameFilters => Boolean(item));
  }
  if (source.not !== undefined) {
    const not = parseThemeFilters(source.not);
    if (not) filters.not = not;
  }
  return filters;
}

function gameFromRecord(item: Record<string, unknown>): Game {
  const record = item as Record<string, any>;
  const list = (value: unknown): string[] => Array.isArray(value) ? value.filter((entry): entry is string => typeof entry === "string") : [];
  const numberOrNull = (value: unknown): number | null => typeof value === "number" && Number.isFinite(value) ? value : null;
  return {
    id: String(record.id ?? ""),
    name: String(record.name ?? ""),
    sorting_name: String(record.sorting_name ?? ""),
    plugin_id: String(record.plugin_id ?? ""),
    source: String(record.source ?? ""),
    trailer_url: String(record.trailer_url ?? ""),
    is_installed: Boolean(record.is_installed),
    favorite: Boolean(record.favorite),
    hidden: false,
    is_custom_game: Boolean(record.is_custom_game),
    cover_image: String(record.cover_image ?? ""),
    background_image: String(record.background_image ?? ""),
    logo_image: String(record.logo_image ?? ""),
    icon: String(record.icon ?? ""),
    description: String(record.description ?? ""),
    genres: list(record.genres),
    developers: list(record.developers),
    publishers: list(record.publishers),
    tags: list(record.tags),
    categories: list(record.categories),
    features: list(record.features),
    platforms: list(record.platforms),
    playtime: Number(record.playtime) || 0,
    play_count: Number(record.play_count) || 0,
    last_activity: typeof record.last_activity === "string" ? record.last_activity : null,
    release_date: typeof record.release_date === "string" ? record.release_date : null,
    release_year: Number(record.release_year) || 0,
    user_score: numberOrNull(record.user_score),
    critic_score: numberOrNull(record.critic_score),
    community_score: numberOrNull(record.community_score),
    install_size: Number(record.install_size) || 0,
  } as unknown as Game;
}

async function visibleGameData(themeActions: ThemeActions, gameId: string): Promise<ThemeGameData | null> {
  try {
    const data = await themeActions.gameData(gameId);
    if (!data?.game || data.game.hidden === true || String(data.game.id ?? "") !== gameId) return null;
    return data;
  } catch {
    return null;
  }
}

async function resolveGame(themeActions: ThemeActions, gameId: string): Promise<Game | null> {
  const data = await visibleGameData(themeActions, gameId);
  if (!data) return null;
  return gameFromData(data as unknown as Parameters<typeof gameFromData>[0]);
}

/** sanitizePreferences keeps only the scalars (and short scalar arrays) a
 *  theme may store. */
function sanitizePreferences(values: unknown): Record<string, unknown> {
  if (!values || typeof values !== "object" || Array.isArray(values)) return {};
  const output: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(values as Record<string, unknown>).slice(0, 64)) {
    if (typeof value === "string") output[key] = value.slice(0, 2048);
    else if (typeof value === "number" && Number.isFinite(value)) output[key] = value;
    else if (typeof value === "boolean") output[key] = value;
    else if (Array.isArray(value)) {
      const items = value.slice(0, 32).filter((item) =>
        typeof item === "string" || (typeof item === "number" && Number.isFinite(item)) || typeof item === "boolean");
      output[key] = items;
    }
  }
  return output;
}

export function createThemeFrontend(root: HTMLElement, actions: ThemeActions) {
  let frame: HTMLIFrameElement | null = null;
  const dock = document.createElement("div");
  dock.className = "theme-system-controls";
  const settings = document.createElement("button");
  settings.type = "button";
  settings.className = "ghost-button";
  settings.textContent = t("Settings");
  settings.addEventListener("click", actions.settings);
  const back = document.createElement("button");
  back.type = "button";
  back.className = "ghost-button";
  back.textContent = t("Exit Big Picture");
  back.addEventListener("click", () => actions.bigPicture(false));
  dock.append(back, settings);
  root.append(dock);

  let entry = "";
  let surface: Surface = "library";
  let ready = false;
  let failedEntry = "";
  let lastRuntimeError = "";
  let themeOwnsBigPictureControls = false;
  let themeOwnsLibraryControls = false;
  // Theme preferences are one small JSON object per package. The theme owns the
  // shape; the Core only stores it, so a theme update keeps its choices.
  let themeId = "";
  let themePreferences: Record<string, unknown> = {};
  // The host covers the window while Big Picture opens. It waits for this
  // promise so the cover is removed only after the theme painted its first
  // frame, not merely after the iframe element was created.
  let readyWaiters: Array<() => void> = [];

  function settleReady(): void {
    const waiters = readyWaiters;
    readyWaiters = [];
    for (const resolve of waiters) resolve();
  }

  function failTheme(reason = "The theme did not send its ready signal within 5 seconds."): void {
    if (!entry || ready || failedEntry === entry) return;
    failedEntry = entry;
    const broken = themeId;
    root.hidden = true;
    dock.hidden = false;
    frame?.remove();
    frame = null;
    settleReady();
    actions.themeFailed(broken, surface, `${reason}\nTheme entry: ${entry}`);
  }

  function post(data: Record<string, unknown>): void {
    frame?.contentWindow?.postMessage({ channel: CHANNEL, version: VERSION, ...data }, "*");
  }

  function themeGame(game: Game) {
    const capabilities = actions.capabilities(game);
    return {
      id: game.id,
      name: game.name,
      pluginId: game.plugin_id,
      trailerUrl: game.trailer_url || "",
      source: game.source,
      installed: game.is_installed,
      favorite: game.favorite,
      hidden: game.hidden,
      custom: game.is_custom_game,
      cover: remoteImage(game.cover_image),
      background: remoteImage(game.background_image),
      logo: remoteImage(game.logo_image),
      icon: remoteImage(game.icon),
      description: plainText(game.description || ""),
      genres: publicList(game.genres),
      developers: publicList(game.developers),
      publishers: publicList(game.publishers),
      tags: publicList(game.tags),
      categories: publicList(game.categories),
      features: publicList(game.features),
      platforms: publicList(game.platforms),
      playtime: game.playtime,
      playCount: game.play_count,
      lastActivity: game.last_activity,
      releaseDate: game.release_date,
      releaseYear: game.release_year,
      userScore: game.user_score,
      criticScore: game.critic_score,
      communityScore: game.community_score,
      installSize: game.install_size,
      capabilities,
      operation: actions.operation(game.id),
    };
  }

  function publish(): void {
    if (!ready || !entry) return;
    post({
      type: "state",
      surface,
      textScale: (parseFloat(document.documentElement.style.getPropertyValue("--ui-text-scale")) || 1)
        * (surface === "library" ? 1.2 : 1),
      busy: actions.busy(),
      reducedEffects: actions.reducedEffects(),
      notificationCount: actions.notificationCount(),
      downloadProgress: actions.downloadProgress(),
      language: interfaceLanguage,
      themeId,
      preferences: themePreferences,
    });
  }

  function loadThemePreferences(id: string): void {
    if (!id) return;
    void host.GetPreferences(id)
      .then((preferences) => {
        if (themeId !== id) return;
        themePreferences = sanitizePreferences(preferences?.theme?.values);
        publish();
      })
      .catch(() => {
        // A theme without stored values starts with its own defaults.
      });
  }

  function saveThemePreferences(id: string, values: unknown): void {
    const clean = sanitizePreferences(values);
    const patch: Record<string, unknown> = {};
    for (const key of Object.keys(themePreferences)) {
      if (!(key in clean)) patch[key] = null;
    }
    for (const [key, value] of Object.entries(clean)) {
      if (JSON.stringify(themePreferences[key]) !== JSON.stringify(value)) patch[key] = value;
    }
    themePreferences = clean;
    if (!Object.keys(patch).length) return;
    void host.AddPreferences({ theme: { id, values: patch } }).catch(() => {
      // The theme keeps its in-memory choice for this session.
    });
  }

  function requestGameData(gameId: string, requestId: string): void {
    void visibleGameData(actions, gameId)
      .then((data) => {
        if (!data) throw new Error(t("Game is unavailable."));
        post({ type: "gameDataResult", gameId, requestId, data });
      })
      .catch((error) => post({ type: "gameDataResult", gameId, requestId, error: messageOf(error, t("Could not load game data.")) }));
  }

  function requestAddGameData(gameId: string, requestId: string, update: unknown): void {
    if (!update || typeof update !== "object" || Array.isArray(update)) {
      post({ type: "gameDataResult", gameId, requestId, error: t("Invalid game data update.") });
      return;
    }
    void visibleGameData(actions, gameId)
      .then((current) => {
        if (!current) throw new Error(t("Game is unavailable."));
        return actions.addGameData(gameId, update as ThemeGameDataUpdate);
      })
      .then((data) => post({ type: "gameDataResult", gameId, requestId, data }))
      .catch((error) => post({ type: "gameDataResult", gameId, requestId, error: messageOf(error, t("Could not save game data.")) }));
  }

  function requestGameLaunch(gameId: string, requestId: string, write: boolean, update: unknown): void {
    if (write && (!update || typeof update !== "object" || Array.isArray(update))) {
      post({ type: "gameLaunchResult", gameId, requestId, error: t("Invalid launch configuration update.") });
      return;
    }
    const task = visibleGameData(actions, gameId).then((current) => {
      if (!current) throw new Error(t("Game is unavailable."));
      return write
        ? actions.addGameLaunch(gameId, update as ThemeGameLaunchUpdate)
        : actions.gameLaunch(gameId);
    });
    void task
      .then((data) => post({ type: "gameLaunchResult", gameId, requestId, data }))
      .catch((error) => post({
        type: "gameLaunchResult",
        gameId,
        requestId,
        error: messageOf(error, write ? t("Could not save launch configuration.") : t("Could not load launch configuration.")),
      }));
  }

  function requestOptimizedArtwork(requestId: string, path: unknown, pixels: unknown, fitType: unknown): void {
    if (typeof path !== "string" || !path || typeof pixels !== "number" || !Number.isInteger(pixels) || pixels < 1 || pixels > 8192 || (fitType !== "width" && fitType !== "height")) {
      post({ type: "optimizedArtworkResult", requestId, error: t("Invalid optimized artwork request.") });
      return;
    }
    void host.OptimizedArtwork(path, Number(pixels), fitType)
      .then((url) => post({ type: "optimizedArtworkResult", requestId, url }))
      .catch((error) => post({ type: "optimizedArtworkResult", requestId, error: messageOf(error, t("Could not prepare optimized artwork.")) }));
  }

  function requestTrailerSources(gameId: string, requestId: string, highQuality: boolean): void {
    void resolveGame(actions, gameId).then((game) => {
      if (!game) {
        post({ type: "trailerSources", gameId, requestId, sources: [], youtubeUrl: "" });
        return;
      }
      const youtubeID = youtubeVideoID(game.trailer_url || "");
      const sources = host.GetTrailerSources(game.id, highQuality).catch(() => []);
      const youtubeURL = youtubeID
        ? host.GetYouTubeBackgroundURL(youtubeID).catch(() => "")
        : Promise.resolve("");
      void Promise.all([sources, youtubeURL]).then(([providerSources, playerURL]) => {
        post({
          type: "trailerSources",
          gameId,
          requestId,
          sources: safeTrailerSources(providerSources),
          youtubeUrl: youtubeID ? safeLocalYouTubePlayer(playerURL, youtubeID) : "",
        });
      });
    });
  }

  function requestGames(requestId: string, raw: unknown): void {
    const source = raw && typeof raw === "object" && !Array.isArray(raw)
      ? raw as Record<string, unknown>
      : {};
    const query: ThemeGameQuery = {};
    if (typeof source.search === "string") query.search = source.search;
    if (Array.isArray(source.fields)) {
      query.fields = source.fields.filter((field): field is string => typeof field === "string");
    }
    const filters = parseThemeFilters(source.filters);
    if (filters) query.filters = filters;
    if (source.sort && typeof source.sort === "object" && !Array.isArray(source.sort)) {
      const rawSort = source.sort as Record<string, unknown>;
      if (typeof rawSort.field === "string") {
        query.sort = { field: rawSort.field };
        if (typeof rawSort.order === "string") query.sort.order = rawSort.order;
      }
    }
    if (typeof source.limit === "number") query.limit = source.limit;
    if (typeof source.offset === "number") query.offset = source.offset;
    void actions.gamesQuery(query)
      .then((page) => post({
        type: "gamesResult",
        requestId,
        result: {
          items: (page?.items ?? []).filter((item): item is Record<string, unknown> => Boolean(item) && typeof item === "object")
            .map((item) => themeGame(gameFromRecord(item))),
          total: page?.total ?? 0,
          limit: page?.limit ?? 0,
          offset: page?.offset ?? 0,
          counts: page?.counts ?? { all: 0, installed: 0, favorites: 0, recent: 0 },
          sources: page?.sources ?? [],
        },
      }))
      .catch((error) => post({
        type: "gamesResult",
        requestId,
        error: messageOf(error, t("Could not load the library.")),
      }));
  }

  window.addEventListener("message", (event) => {
    if (!entry || event.source !== frame?.contentWindow || event.origin !== "null") return;
    const message = event.data;
    if (message?.channel !== CHANNEL || message.version !== VERSION) return;
    if (message.type === "runtimeError") {
      const detail = typeof message.error === "string" ? message.error.slice(0, 3000) : "Unknown theme runtime error";
      if (!ready) failTheme(`Theme JavaScript error:\n${detail}`);
      else if (detail !== lastRuntimeError) {
        lastRuntimeError = detail;
        actions.themeRuntimeError(themeId, surface, detail);
      }
      return;
    }
    if (message.type === "ready") {
      ready = true;
      // A theme may provide its own accessible Big Picture menu. Keep the
      // System fallback for themes that do not declare this capability.
      themeOwnsBigPictureControls = message.ownsBigPictureControls === true;
      themeOwnsLibraryControls = message.ownsLibraryControls === true;
      dock.hidden = surface === "big-picture" ? themeOwnsBigPictureControls : themeOwnsLibraryControls;
      publish();
      settleReady();
      return;
    }
    if (!ready) return;

    if (message.type === "run") {
      const actionID = typeof message.actionID === "string" ? message.actionID.slice(0, 200) : "";
      const requestId = typeof message.requestId === "string" ? message.requestId.slice(0, 100) : "";
      const args = message.args ?? {};
      if (!actionID.includes(".") || !requestId || !args || typeof args !== "object" || Array.isArray(args)) {
        if (requestId) post({ type: "runResult", requestId, error: t("Invalid plugin action.") });
        return;
      }
      void actions.run(actionID, args)
        .then((result) => post({ type: "runResult", requestId, result }))
        .catch((error) => post({ type: "runResult", requestId, error: messageOf(error, t("Could not run plugin action.")) }));
      return;
    }

    if (message.type === "preferences") {
      if (!themeId) return;
      saveThemePreferences(themeId, message.values);
      return;
    }

    if (message.type === "request") {
      const requestId = typeof message.requestId === "string" ? message.requestId.slice(0, 100) : "";
      if (!requestId) return;
      if (message.request === "games") {
        requestGames(requestId, message.query);
        return;
      }
      if (message.request === "gameActions") {
        const gameId = typeof message.gameId === "string" ? message.gameId.slice(0, 200) : "";
        if (!gameId) return;
        void actions.gameActions(gameId).then((items) => post({
          type: "gameActionsResult", requestId,
          actions: items.slice(0, 64).map((item) => ({
            id: String(item.id ?? ""), label: String(item.label ?? ""),
            pluginId: String(item.pluginId ?? ""), location: "game",
            ...(typeof item.actionId === "string" ? { actionId: item.actionId } : {}),
            ...(typeof item.screenId === "string" ? { screenId: item.screenId } : {}),
          })),
        })).catch((error) => post({ type: "gameActionsResult", requestId, actions: [], error: messageOf(error) }));
        return;
      }
      if (message.request === "appMenuActions") {
        void actions.appMenuActions().then((items) => post({
          type: "appMenuActionsResult", requestId,
          actions: items.slice(0, 64),
        })).catch((error) => post({ type: "appMenuActionsResult", requestId, actions: [], error: messageOf(error) }));
        return;
      }
      if (message.request === "openPluginPage") {
        const pluginId = typeof message.pluginId === "string" ? message.pluginId.slice(0, 120) : "";
        const screenId = typeof message.screenId === "string" ? message.screenId.slice(0, 120) : "";
        const gameId = typeof message.gameId === "string" ? message.gameId.slice(0, 200) : "";
        if (!pluginId || !screenId || !gameId) {
          post({ type: "openPluginPageResult", requestId, error: t("Invalid plugin page request.") });
          return;
        }
        void actions.openPluginPage(pluginId, screenId, gameId)
          .then(() => post({ type: "openPluginPageResult", requestId }))
          .catch((error) => post({ type: "openPluginPageResult", requestId, error: messageOf(error) }));
        return;
      }
      if (message.request === "optimizedArtwork") {
        requestOptimizedArtwork(requestId, message.path, message.pixels, message.fitType);
        return;
      }
      const gameId = typeof message.gameId === "string" ? message.gameId.slice(0, 200) : "";
      if (!gameId) return;
      if (message.request === "gameData" && message.version === VERSION) requestGameData(gameId, requestId);
      else if (message.request === "addGameData" && message.version === VERSION) requestAddGameData(gameId, requestId, message.update);
      else if (message.request === "gameLaunch" && message.version === VERSION) requestGameLaunch(gameId, requestId, false, undefined);
      else if (message.request === "addGameLaunch" && message.version === VERSION) requestGameLaunch(gameId, requestId, true, message.update);
      else if (message.request === "trailerSources") requestTrailerSources(gameId, requestId, message.highQuality === true);
      return;
    }

    if (message.type !== "action") return;
    switch (message.action) {
      case "addGame": actions.addGame(); break;
      case "settings": actions.settings(); break;
      case "syncAll": actions.syncAll(); break;
      case "metadata": actions.metadata(); break;
      case "plugins": actions.plugins(); break;
      case "updates": actions.updates(); break;
      case "store": actions.store(); break;
      case "installed": actions.installed(); break;
      case "notifications": actions.notifications(); break;
      case "closeNotifications": actions.closeNotifications(); break;
      case "enterBigPicture": actions.bigPicture(true); break;
      case "exitBigPicture": actions.bigPicture(false); break;
      case "pluginPage": {
        const pluginID = typeof message.pluginId === "string" ? message.pluginId : "";
        const screenID = typeof message.screenId === "string" ? message.screenId : "";
        if (pluginID && screenID) void actions.openAppPluginPage(pluginID, screenID).catch(() => {});
        break;
      }
      case "closeGameMenu":
        actions.closeGameMenu();
        break;
      case "gameMenu": {
        if (typeof message.gameId !== "string") return;
        const x = typeof message.x === "number" && Number.isFinite(message.x) ? message.x : 0;
        const y = typeof message.y === "number" && Number.isFinite(message.y) ? message.y : 0;
        const gameID = message.gameId;
        void resolveGame(actions, gameID).then((game) => {
          if (game) actions.gameMenu(game, x, y);
        });
        break;
      }
      case "launch":
      case "install":
      case "uninstall":
      case "favorite":
      case "properties": {
        if (typeof message.gameId !== "string") return;
        const action = message.action;
        const gameId = message.gameId;
        const favorite = message.favorite === true;
        void resolveGame(actions, gameId).then((game) => {
          if (!game) return;
          if (action === "launch") void actions.launch(game);
          else if (action === "install") void actions.install(game);
          else if (action === "uninstall") void actions.uninstall(game);
          else if (action === "favorite") {
            void actions.favorite(game, favorite)
              .then(() => post({ type: "actionResult", action: "favorite", gameId: game.id, ok: true }))
              .catch((error) => post({ type: "actionResult", action: "favorite", gameId: game.id, ok: false, error: messageOf(error) }));
          }
          else actions.properties(game);
        });
        break;
      }
    }
  });

  return {
    show(url: string | undefined, nextSurface: Surface): void {
      surface = nextSurface;
      back.hidden = surface !== "big-picture";
      const preview = import.meta.env.MODE === "dev-view" && url?.startsWith("/__playnux-preview/frontend/");
      const next = url && (url.startsWith(THEME_FRAME_PREFIX) || preview) ? url : "";
      if (next !== entry) {
        ready = false;
        themeOwnsBigPictureControls = false;
        themeOwnsLibraryControls = false;
        dock.hidden = false;
        settleReady();
        entry = next;
        lastRuntimeError = "";
        themeId = themeIDFromEntry(entry);
        themePreferences = {};
        frame?.remove();
        frame = null;
        loadThemePreferences(themeId);
        if (entry) {
          frame = document.createElement("iframe");
          frame.title = t("Library theme");
          frame.setAttribute("sandbox", "allow-scripts");
          frame.src = entry;
          frame.addEventListener("error", () => failTheme("The theme entry or one of its required assets failed to load."), { once: true });
          root.prepend(frame);
          const expectedEntry = entry;
          window.setTimeout(() => {
            if (entry === expectedEntry && !ready) failTheme("The theme iframe did not become ready within 5 seconds. Check its entry HTML, runtime script, and startup JavaScript errors.");
          }, 5000);
        }
      }
      dock.hidden = surface === "big-picture" ? themeOwnsBigPictureControls : themeOwnsLibraryControls;
      root.hidden = !entry;
      publish();
    },
    publish,
    updateGames(games: Game[]): void {
      if (!ready || !entry || !games.length) return;
      post({ type: "gamesUpdated", games: games.map(themeGame) });
    },
    libraryChanged(): void {
      if (!ready || !entry) return;
      post({ type: "libraryChanged" });
    },
    whenReady(): Promise<void> {
      if (!entry || ready) return Promise.resolve();
      return new Promise((resolve) => {
        // A broken package must not hold the black cover forever.
        readyWaiters.push(resolve);
        window.setTimeout(() => {
          if (!ready) failTheme("Timed out waiting for the theme's ready signal.");
          resolve();
        }, 5000);
      });
    },
  };
}
