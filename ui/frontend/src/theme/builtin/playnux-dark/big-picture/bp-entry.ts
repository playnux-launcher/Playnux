import { bridge } from "../host";
import { createBigPicture, type BigPictureController } from "./big-picture";
import type { Game, GameQuery } from "../../../../../bindings/github.com/playnux/core/game/models";
import { playQuasar } from "../../../../library/quasar-transition";

let controller: BigPictureController | null = null;
let previousAppScale: string | null = null;

function native(game: any): Game {
  return {
    ...game,
    plugin_id: game.pluginId ?? game.plugin_id ?? game.source ?? "",
    trailer_url: game.trailerUrl ?? game.trailer_url ?? "",
    cover_image: game.cover ?? game.cover_image ?? "",
    background_image: game.background ?? game.background_image ?? "",
    logo_image: game.logo ?? game.logo_image ?? "",
    is_installed: Boolean(game.installed ?? game.is_installed),
    last_activity: game.lastActivity ?? game.last_activity ?? null,
    play_count: game.playCount ?? game.play_count ?? 0,
    capabilities: game.capabilities ?? {},
  } as Game;
}

let stoppingFromHost = false;
let entering = false;

/** Play the native Dark intro before asking the host to switch surfaces. */
export async function enterBigPicture(): Promise<void> {
  if (entering) return;
  entering = true;
  try {
    if (!bridge().state()?.reducedEffects) {
      const host = document.getElementById("big-picture-transition-host") ?? (() => {
        const node = document.createElement("div");
        node.id = "big-picture-transition-host";
        document.body.append(node);
        return node;
      })();
      const transition = playQuasar(host);
      await transition.peak;
      bridge().action("enterBigPicture");
      await transition.done;
      transition.dispose();
    } else {
      bridge().action("enterBigPicture");
    }
  } finally {
    entering = false;
  }
}

export async function startBigPicture(root: HTMLElement): Promise<void> {
  if (root.id !== "big-picture") throw new Error("Big Picture root must be #big-picture");
  if (previousAppScale === null) {
    previousAppScale = document.documentElement.style.getPropertyValue("--ui-app-scale");
    document.documentElement.style.setProperty("--ui-app-scale", "1");
  }
  if (!controller) {
    controller = createBigPicture({
      root,
      trailersEnabled: () => bridge().preferences.get("big_picture_trailers", true),
      onLaunch: (game) => bridge().action("launch", game.id),
      onProperties: (game) => bridge().action("properties", game.id),
      onInstall: (game) => bridge().action("install", game.id),
      onUninstall: (game) => bridge().action("uninstall", game.id),
      canInstall: (game) => Boolean((game as any).capabilities?.install),
      canUninstall: (game) => Boolean((game as any).capabilities?.uninstall),
      onSettings: () => bridge().action("settings"),
      onNotifications: () => bridge().action("notifications"),
      onExit: () => { if (!stoppingFromHost) bridge().action("exitBigPicture"); },
      loadGames: async (query: GameQuery) => {
        const page = await bridge().getGames(query as any);
        return (page.items ?? []).map(native);
      },
      onError: (error) => console.error("Big Picture", error),
    });
  }
  stoppingFromHost = false;
  await controller.open([]);
}

export function stopBigPicture(): void {
  stoppingFromHost = true;
  controller?.close();
  if (previousAppScale !== null) {
    if (previousAppScale) document.documentElement.style.setProperty("--ui-app-scale", previousAppScale);
    else document.documentElement.style.removeProperty("--ui-app-scale");
    previousAppScale = null;
  }
}

