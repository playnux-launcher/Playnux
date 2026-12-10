import type { Game } from "../../bindings/github.com/playnux/core/models/models";
import type { GameCompatibility } from "../../bindings/github.com/playnux/core/app/models";
import { t } from "../i18n";
import { plainText } from "../shared/format";
import { remoteImage } from "../shared/artwork-images";
import { messageOf } from "../shared/feedback";

type Surface = "library" | "big-picture";
type Operation = "" | "launching" | "installing" | "uninstalling";

export interface ThemeCapabilities {
  launch: boolean;
  install: boolean;
  uninstall: boolean;
  launchReason: string;
}

interface ThemeActions {
  games: () => Game[];
  capabilities: (game: Game) => ThemeCapabilities;
  operation: (gameId: string) => Operation;
  busy: () => boolean;
  launch: (game: Game) => Promise<void>;
  install: (game: Game) => Promise<void>;
  uninstall: (game: Game) => Promise<void>;
  favorite: (game: Game, favorite: boolean) => Promise<void>;
  properties: (game: Game) => void;
  plugins: (gameId: string) => Promise<GameCompatibility>;
  addGame: () => void;
  settings: () => void;
  store: () => void;
  installed: () => void;
  notifications: () => void;
  closeNotifications: () => void;
  bigPicture: (open: boolean) => void;
}

function publicList(value: string[] | null | undefined): string[] {
  return Array.isArray(value) ? value.filter((item) => typeof item === "string") : [];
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
  let themeOwnsBigPictureControls = false;
  let latestPluginRequest = 0;
  // The host covers the window while Big Picture opens. It waits for this
  // promise so the cover is removed only after the theme painted its first
  // frame, not merely after the iframe element was created.
  let readyWaiters: Array<() => void> = [];

  function settleReady(): void {
    const waiters = readyWaiters;
    readyWaiters = [];
    for (const resolve of waiters) resolve();
  }

  function post(data: Record<string, unknown>): void {
    frame?.contentWindow?.postMessage({ channel: "playnux:theme", version: 1, ...data }, "*");
  }

  function themeGame(game: Game) {
    const capabilities = actions.capabilities(game);
    return {
      id: game.id,
      name: game.name,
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
      games: actions.games().map(themeGame),
    });
  }

  function answerPlugins(gameId: string, requestId: string, data: Record<string, unknown>): void {
    post({ type: "plugins", gameId, requestId, ...data });
  }

  function requestPlugins(gameId: string, requestId: string): void {
    const game = actions.games().find(({ id }) => id === gameId);
    if (!game) {
      answerPlugins(gameId, requestId, { status: "error", error: t("This game is no longer in the library.") });
      return;
    }
    // Only the newest request is delivered. The theme also compares gameId and
    // requestId, so a slow response cannot overwrite a newer selection.
    const sequence = ++latestPluginRequest;
    void actions.plugins(gameId)
      .then((payload) => {
        if (sequence !== latestPluginRequest) return;
        const blocks = payload?.blocks ?? [];
        answerPlugins(gameId, requestId, { status: blocks.length ? "ready" : "empty", blocks });
      })
      .catch((error) => {
        if (sequence !== latestPluginRequest) return;
        answerPlugins(gameId, requestId, { status: "error", error: messageOf(error, t("Could not load plugin data.")) });
      });
  }

  window.addEventListener("message", (event) => {
    if (!entry || event.source !== frame?.contentWindow || event.origin !== "null") return;
    const message = event.data;
    if (message?.channel !== "playnux:theme" || message.version !== 1) return;
    if (message.type === "ready") {
      ready = true;
      // A theme may provide its own accessible Big Picture menu. Keep the
      // System fallback for themes that do not declare this capability.
      themeOwnsBigPictureControls = message.ownsBigPictureControls === true;
      dock.hidden = surface === "big-picture" && themeOwnsBigPictureControls;
      publish();
      settleReady();
      return;
    }
    if (!ready) return;

    if (message.type === "request") {
      if (message.request !== "gamePlugins") return;
      const gameId = typeof message.gameId === "string" ? message.gameId.slice(0, 200) : "";
      const requestId = typeof message.requestId === "string" ? message.requestId.slice(0, 100) : "";
      if (!gameId || !requestId) return;
      requestPlugins(gameId, requestId);
      return;
    }

    if (message.type !== "action") return;
    switch (message.action) {
      case "addGame": actions.addGame(); break;
      case "settings": actions.settings(); break;
      case "store": actions.store(); break;
      case "installed": actions.installed(); break;
      case "notifications": actions.notifications(); break;
      case "closeNotifications": actions.closeNotifications(); break;
      case "enterBigPicture": actions.bigPicture(true); break;
      case "exitBigPicture": actions.bigPicture(false); break;
      case "launch":
      case "install":
      case "uninstall":
      case "favorite":
      case "properties": {
        if (typeof message.gameId !== "string") return;
        const game = actions.games().find(({ id }) => id === message.gameId);
        if (!game) return;
        if (message.action === "launch") void actions.launch(game);
        else if (message.action === "install") void actions.install(game);
        else if (message.action === "uninstall") void actions.uninstall(game);
        else if (message.action === "favorite") {
          void actions.favorite(game, message.favorite === true)
            .then(() => post({ type: "actionResult", action: "favorite", gameId: game.id, ok: true }))
            .catch((error) => post({ type: "actionResult", action: "favorite", gameId: game.id, ok: false, error: messageOf(error) }));
        }
        else actions.properties(game);
        break;
      }
    }
  });

  return {
    show(url: string | undefined, nextSurface: Surface): void {
      surface = nextSurface;
      back.hidden = surface !== "big-picture";
      const preview = import.meta.env.MODE === "dev-view" && url?.startsWith("/__playnux-preview/frontend/");
      const next = url && (url.startsWith("/theme-view/") || preview) ? url : "";
      if (next !== entry) {
        ready = false;
        themeOwnsBigPictureControls = false;
        dock.hidden = false;
        latestPluginRequest++;
        settleReady();
        entry = next;
        frame?.remove();
        frame = null;
        if (entry) {
          frame = document.createElement("iframe");
          frame.title = t("Library theme");
          frame.setAttribute("sandbox", "allow-scripts");
          frame.src = entry;
          root.prepend(frame);
        }
      }
      dock.hidden = surface === "big-picture" && themeOwnsBigPictureControls;
      root.hidden = !entry;
      publish();
    },
    publish,
    whenReady(): Promise<void> {
      if (!entry || ready) return Promise.resolve();
      return new Promise((resolve) => {
        // A broken package must not hold the black cover forever.
        readyWaiters.push(resolve);
        window.setTimeout(resolve, 1500);
      });
    },
  };
}
