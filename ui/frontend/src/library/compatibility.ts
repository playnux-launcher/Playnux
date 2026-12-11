import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../bindings/github.com/playnux/core/models/models.js";
import type { CompatibilityField, GameCompatibility } from "../../bindings/github.com/playnux/core/app/models.js";
import { t } from "../i18n";
import { renderAntiCheatBanner, type AntiCheatInfo } from "../plugins/anticheat";
import { renderProtonCard, type ProtonIntelligence } from "../plugins/protondb";

const cache = new Map<string, { payload: GameCompatibility; expires: number }>();
const compatibilityViewTTL = 60_000;
const pending = new Map<string, Promise<GameCompatibility>>();
const fallbacks = new WeakMap<HTMLElement, HTMLElement>();

function emptyPayload(): GameCompatibility {
  return { blocks: [] };
}

export async function fetchCompatibility(game: Game): Promise<GameCompatibility> {
  const cached = cache.get(game.id);
  if (cached && cached.expires > Date.now()) return cached.payload;
  const running = pending.get(game.id);
  if (running) return running;

  const request = Host.GetGameCompatibility(game.id)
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

function renderField(blockID: string, field: CompatibilityField, runtime: string): HTMLElement | null {
  if (blockID === "protondb" && field.key === "protondb") {
    const intelligence = field.value as ProtonIntelligence;
    if (!intelligence?.app_id && !intelligence?.available && !runtime) return null;
    return renderProtonCard(intelligence, runtime);
  }
  if (blockID === "anticheat" && field.key === "anticheat") {
    return renderAntiCheatBanner(field.value as AntiCheatInfo);
  }
  return renderGenericField(field);
}

function renderGenericField(field: CompatibilityField): HTMLElement | null {
  const formatted = formatValue(field.value, field.type);
  if (!formatted) return null;
  const wrapper = document.createElement("div");
  wrapper.className = "plugin-field";
  const label = document.createElement("strong");
  label.textContent = field.label;
  const value = document.createElement("span");
  value.textContent = formatted;
  wrapper.append(label, value);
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

/** Loads and renders compatibility data contributed by the registered plugins. */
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
    fetchCompatibility(game).catch(() => emptyPayload()),
    game.is_installed ? Host.GetGameRuntime(game.id).catch(() => null) : null,
  ]).then(([payload, runtime]) => {
    if (container.dataset.gameId !== game.id) return;
    const reserved = themeSlots();
    const runtimeLabel = runtime?.running || runtime?.configured || "";
    const entries = (payload.blocks ?? []).flatMap((block) =>
      (block.fields ?? []).map((field) => ({ block, field })),
    );
    entries.sort((a, b) => (a.field.priority ?? 0) - (b.field.priority ?? 0));

    const bySlot = new Map<HTMLElement, HTMLElement[]>();
    const appended: HTMLElement[] = [];
    const described = new Set<string>();
    const dates = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
    let protonRendered = false;
    for (const { block, field } of entries) {
      const node = renderField(block.plugin_id, field, runtimeLabel);
      if (!node) continue;
      if (block.stale && block.checked_at && !described.has(block.plugin_id)) {
        const checked = new Date(block.checked_at);
        if (Number.isFinite(checked.getTime())) {
          const age = document.createElement("small");
          age.className = "compatibility-cache-note";
          age.textContent = t("{0}: saved report from {1}", block.name, dates.format(checked));
          node.append(age);
        }
        described.add(block.plugin_id);
      }
      protonRendered = protonRendered || (block.plugin_id === "protondb" && field.key === "protondb");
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
