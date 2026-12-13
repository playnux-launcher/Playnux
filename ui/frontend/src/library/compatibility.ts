import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import { t } from "../i18n";
import { renderAntiCheatBanner, type AntiCheatInfo } from "../plugins/anticheat";
import { renderProtonCard, type ProtonIntelligence } from "../plugins/protondb";

interface DataDefinition {
  key: string;
  label: string;
  type: string;
  entity?: string;
  slot?: string;
  priority?: number;
}

interface PluginGameData {
  name?: string;
  definition?: DataDefinition[];
  fields?: Record<string, unknown>;
  checkedAt?: string;
  expiresAt?: string;
}

interface GameData {
  game: Record<string, unknown>;
  plugins: Record<string, PluginGameData>;
}

const cache = new Map<string, { payload: GameData; expires: number }>();
const compatibilityViewTTL = 60_000;
const pending = new Map<string, Promise<GameData>>();
const fallbacks = new WeakMap<HTMLElement, HTMLElement>();

function emptyPayload(): GameData {
  return { game: {}, plugins: {} };
}

export async function fetchGameData(game: Game): Promise<GameData> {
  const cached = cache.get(game.id);
  if (cached && cached.expires > Date.now()) return cached.payload;
  const running = pending.get(game.id);
  if (running) return running;

  const request = Host.GetGameData(game.id)
    .then((payload) => {
      const value = payload ?? emptyPayload();
      cache.set(game.id, { payload: value, expires: Date.now() + compatibilityViewTTL });
      return value;
    })
    .finally(() => pending.delete(game.id));
  pending.set(game.id, request);
  return request;
}

/** Slots the current theme reserves. Themes without a declaration use the fallback. */
function themeSlots(): Set<string> {
  const declared = document.documentElement.dataset.pluginSlots ?? "";
  return new Set(declared.split(/\s+/).filter(Boolean));
}

function fallbackContainer(anchor: HTMLElement): HTMLElement {
  let node = fallbacks.get(anchor);
  if (!node) {
    node = document.createElement("div");
    node.className = "plugin-slot-fallback";
    anchor.after(node);
    fallbacks.set(anchor, node);
  }
  return node;
}

function slotContainer(container: HTMLElement, slot: string, reserved: Set<string>): HTMLElement | null {
  if (!slot || !reserved.has(slot)) return null;
  if (container.dataset.pluginSlot === slot) return container;
  // Other slots are looked up in the same details panel, so the drawer and
  // the main screen do not share the same container.
  const scope = container.closest("article, aside") ?? document;
  return scope.querySelector<HTMLElement>(`[data-plugin-slot="${slot}"]`);
}

function renderField(pluginID: string, field: DataDefinition, value: unknown, runtime: string): HTMLElement | null {
  if (pluginID === "protondb" && field.key === "protondb") {
    const intelligence = value as ProtonIntelligence;
    if (!intelligence?.app_id && !intelligence?.available && !runtime) return null;
    return renderProtonCard(intelligence, runtime);
  }
  if (pluginID === "anticheat" && field.key === "anticheat") {
    return renderAntiCheatBanner(value as AntiCheatInfo);
  }
  return renderGenericField(field, value);
}

function renderGenericField(field: DataDefinition, value: unknown): HTMLElement | null {
  const formatted = formatValue(value, field.type);
  if (!formatted) return null;
  const wrapper = document.createElement("div");
  wrapper.className = "plugin-field";
  const label = document.createElement("strong");
  label.textContent = field.label;
  const valueNode = document.createElement("span");
  valueNode.textContent = formatted;
  wrapper.append(label, valueNode);
  return wrapper;
}

function formatValue(value: unknown, type: string | undefined): string {
  if (value === null || value === undefined) return "";
  switch (type) {
    case "boolean":
      return value ? t("Yes") : t("No");
    case "list":
      return Array.isArray(value) ? value.join(", ") : "";
    case "json":
      return "";
    default:
      break;
  }
  if (Array.isArray(value)) return value.join(", ");
  if (typeof value === "object") return "";
  return String(value);
}

/** Loads and renders game data declared by plugins in the Core response. */
export function renderCompatibility(container: HTMLElement, game: Game | null, description?: HTMLElement | null): void {
  const id = game?.id ?? "";
  const fallback = description ? fallbackContainer(description) : null;
  if (container.dataset.gameId !== id) {
    container.dataset.gameId = id;
    container.replaceChildren();
    container.hidden = true;
    fallback?.replaceChildren();
    if (fallback) fallback.hidden = true;
  }
  if (!game) return;

  void Promise.all([
    fetchGameData(game).catch(() => emptyPayload()),
    game.is_installed ? Host.GetGameRuntime(game.id).catch(() => null) : null,
  ]).then(([payload, runtime]) => {
    if (container.dataset.gameId !== game.id) return;
    const reserved = themeSlots();
    const runtimeLabel = runtime?.running || runtime?.configured || "";
    const entries = Object.entries(payload.plugins ?? {}).flatMap(([pluginID, data]) =>
      (data.definition ?? [])
        .filter((field) => !field.entity || field.entity === "game")
        .filter((field) => data.fields && Object.hasOwn(data.fields, field.key))
        .map((field) => ({
          pluginID,
          pluginName: data.name || pluginID,
          field,
          value: data.fields?.[field.key],
          checkedAt: data.checkedAt,
          stale: Boolean(data.expiresAt && Date.parse(data.expiresAt) <= Date.now()),
        })),
    );
    entries.sort((a, b) => (a.field.priority ?? 0) - (b.field.priority ?? 0));

    const bySlot = new Map<HTMLElement, HTMLElement[]>();
    const appended: HTMLElement[] = [];
    const described = new Set<string>();
    const dates = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
    let protonRendered = false;
    for (const { pluginID, pluginName, field, value, checkedAt, stale } of entries) {
      const node = renderField(pluginID, field, value, runtimeLabel);
      if (!node) continue;
      if (stale && checkedAt && !described.has(pluginID)) {
        const checked = new Date(checkedAt);
        if (Number.isFinite(checked.getTime())) {
          const age = document.createElement("small");
          age.className = "compatibility-cache-note";
          age.textContent = t("{0}: saved report from {1}", pluginName, dates.format(checked));
          node.append(age);
        }
        described.add(pluginID);
      }
      protonRendered = protonRendered || (pluginID === "protondb" && field.key === "protondb");
      const slot = slotContainer(container, field.slot ?? "", reserved);
      if (!slot) {
        appended.push(node);
        continue;
      }
      const nodes = bySlot.get(slot) ?? [];
      nodes.push(node);
      bySlot.set(slot, nodes);
    }
    // Installed games without ProtonDB reports keep showing the detected
    // runtime, as they did before the plugins.
    if (runtimeLabel && !protonRendered && reserved.has("compatibility")) {
      const runtimeCard = renderProtonCard(null, runtimeLabel);
      if (runtimeCard) {
        const nodes = bySlot.get(container) ?? [];
        nodes.push(runtimeCard);
        bySlot.set(container, nodes);
      }
    }

    for (const [slot, nodes] of bySlot) {
      slot.replaceChildren(...nodes);
      slot.hidden = !nodes.length;
    }
    container.hidden = !bySlot.has(container);
    if (fallback) {
      fallback.replaceChildren(...appended);
      fallback.hidden = !appended.length;
    }
  });
}
