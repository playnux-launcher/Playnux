import * as Host from "../../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../../bindings/github.com/playnux/core/game/models.js";
import { t } from "../../i18n";
import { byId } from "../../components/ui";
import { sourceLabel } from "../../shared/format";
import type { PropertiesTab } from "./dirty-state";

export interface LaunchOptions {
  getGame: () => Game | null;
  error: (error: unknown) => string;
  markClean: (tab: PropertiesTab) => void;
  dialog: HTMLDialogElement;
}

export interface LaunchController { render(): void }

/** The user can adjust the final argv while Compatibility keeps its environment and working directory. */
export function createLaunchController(options: LaunchOptions): LaunchController {
  const provider = byId<HTMLElement>("launch-provider");
  const command = byId<HTMLTextAreaElement>("launch-command");
  const save = byId<HTMLButtonElement>("launch-save");
  const reset = byId<HTMLButtonElement>("launch-reset");
  const status = byId<HTMLElement>("launch-status");
  let generation = 0;

  save.addEventListener("click", async () => {
    const game = options.getGame();
    if (!game) return;
    save.disabled = true;
    status.textContent = "";
    try {
      await Host.AddGameLaunch(game.id, { command: command.value });
      options.markClean("launch");
      status.textContent = t("Launch command saved.");
      await loadPlan(game, () => true, options.error);
    } catch (error) {
      status.textContent = options.error(error);
    } finally {
      save.disabled = false;
    }
  });

  reset.addEventListener("click", async () => {
    const game = options.getGame();
    if (!game) return;
    reset.disabled = true;
    try {
      await Host.AddGameLaunch(game.id, { command: "" });
      options.markClean("launch");
      await loadPlan(game, () => true, options.error);
      status.textContent = t("Default launch command restored.");
    } catch (error) {
      status.textContent = options.error(error);
    } finally {
      reset.disabled = false;
    }
  });

  function render(): void {
    const game = options.getGame();
    if (!game) return;
    const request = ++generation;
    const current = () => generation === request && options.getGame() === game && options.dialog.open;
    provider.textContent = sourceLabel(game);
    command.value = "";
    command.placeholder = t("Loading launch command…");
    status.textContent = "";
    options.markClean("launch");
    void loadPlan(game, current, options.error);
  }

  return { render };
}

async function loadPlan(game: Game, isCurrent: () => boolean = () => true, formatError: (error: unknown) => string): Promise<void> {
  const command = byId<HTMLTextAreaElement>("launch-command");
  const status = byId<HTMLElement>("launch-status");
  try {
    const launch = await Host.GetGameLaunch(game.id);
    if (!isCurrent()) return;
    const plan = launch.effective;
    command.value = plan?.command ? formatCommand([plan.command, ...(plan.arguments ?? [])]) : "";
    command.placeholder = "gamescope -f -- steam steam://rungameid/678960";
  } catch (error) {
    if (isCurrent()) { command.value = ""; status.textContent = formatError(error); }
  }
}

function formatCommand(argv: string[]): string {
  return argv.map((part) => {
    if (part && !/[\s\\"']/.test(part)) return part;
    return `"${part.replaceAll("\\", "\\\\").replaceAll('"', '\\"')}"`;
  }).join(" ");
}
