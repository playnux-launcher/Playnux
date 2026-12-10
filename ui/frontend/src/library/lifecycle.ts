/**
 * Launch, install, and uninstall the selected game.
 *
 * These are the only library commands that write anything. They share one lock
 * so two commands never overlap, they publish the operation to an open theme,
 * and they refresh whatever panel is showing the game. Everything else in the
 * library only reads the results.
 */

import * as HostService from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../bindings/github.com/playnux/core/models/models.js";
import { t } from "../i18n";
import { canLaunch, launchBlockReason } from "../shared/format";
import { messageOf, showToast } from "../shared/feedback";
import { pluginSupports, state } from "../app/state";
import { runtime } from "../app/runtime";
import { refreshBackgroundTrailers, renderDetails, setDrawerPlayButton, closeDrawer } from "./screen";

/**
 * Shows Uninstall only for an installed game whose source declared the command,
 * and disables it while another command runs.
 */
export function setUninstallButton(control: HTMLButtonElement, game: Game | null): void {
  control.hidden = !game || !game.is_installed || !pluginSupports(game, "uninstall");
  control.disabled = state.launching || state.installing;
  control.textContent = game && state.uninstallingGameID === game.id ? t("Uninstalling…") : t("Uninstall");
}

export async function installGame(game: Game): Promise<void> {
  if (state.installing || state.launching || game.is_installed) return;
  if (!pluginSupports(game, "install")) {
    showToast(t("Install {0} through its client or add an executable", game.name), true);
    return;
  }
  state.installing = true;
  state.installingGameID = game.id;
  runtime.publishTheme();
  if (state.detailsGame?.id === game.id) renderDetails();
  if (state.selectedGame?.id === game.id) setDrawerPlayButton(game);
  try {
    await HostService.InstallGame(game.id);
    showToast(t("Installer for {0} finished. Sync the store to refresh the library.", game.name));
  } catch (error) {
    const message = messageOf(error);
    runtime.recordGameError(game.name, t("Install"), message);
    showToast(message, true);
  } finally {
    state.installing = false;
    state.installingGameID = "";
    runtime.publishTheme();
    if (state.detailsGame?.id === game.id) renderDetails();
    if (state.selectedGame?.id === game.id) setDrawerPlayButton(state.selectedGame);
  }
}

export async function uninstallGame(game: Game): Promise<void> {
  if (state.installing || state.launching || state.uninstallingGameID) return;
  if (!game.is_installed || !pluginSupports(game, "uninstall")) {
    showToast(t("This game cannot be uninstalled from Playnux."), true);
    return;
  }
  if (!window.confirm(t("Uninstall {0}? This runs the store's uninstall command.", game.name))) {
    return;
  }
  state.uninstallingGameID = game.id;
  runtime.publishTheme();
  if (state.detailsGame?.id === game.id) renderDetails();
  if (state.selectedGame?.id === game.id) setDrawerPlayButton(game);
  try {
    await HostService.UninstallGame(game.id);
    showToast(t("{0} uninstall command finished. Sync the store to refresh the library.", game.name));
  } catch (error) {
    const message = messageOf(error);
    runtime.recordGameError(game.name, t("Uninstall"), message);
    showToast(message, true);
  } finally {
    state.uninstallingGameID = "";
    runtime.publishTheme();
    if (state.detailsGame?.id === game.id) renderDetails();
    if (state.selectedGame?.id === game.id) setDrawerPlayButton(state.selectedGame);
  }
}

/** `origin` decides which panel closes once the game is handed to the Core. */
export async function launchGame(game: Game, origin: "details" | "drawer" | "big" = "details"): Promise<void> {
  if (state.launching) {
    return;
  }
  if (!canLaunch(game)) {
    const message = launchBlockReason(game);
    runtime.recordGameError(game.name, t("Launch"), message);
    showToast(message, true);
    return;
  }

  state.launching = true;
  state.launchingGameID = game.id;
  runtime.publishTheme();
  refreshBackgroundTrailers();
  if (state.detailsGame?.id === game.id) {
    renderDetails();
  }
  if (state.selectedGame?.id === game.id) {
    setDrawerPlayButton(game);
  }
  try {
    await HostService.LaunchGame(game.id);
    showToast(t("Launching {0}… Deep Sleep begins once the game opens.", game.name));
    if (origin === "drawer") {
      closeDrawer();
    }
    if (origin === "big") {
      runtime.closeBigPicture();
    }
  } catch (error) {
    const message = messageOf(error);
    runtime.recordGameError(game.name, t("Launch"), message);
    showToast(message, true);
  } finally {
    state.launching = false;
    state.launchingGameID = "";
    runtime.publishTheme();
    refreshBackgroundTrailers();
    if (state.detailsGame?.id === game.id) {
      renderDetails();
    }
    if (state.selectedGame?.id === game.id) {
      setDrawerPlayButton(state.selectedGame);
    }
  }
}
