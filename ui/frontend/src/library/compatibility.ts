import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Game } from "../../bindings/github.com/playnux/core/game/models.js";
import { t } from "../i18n";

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
  plugins: Record<string, PluginGameData | undefined>;
}

const cache = new Map<string, { payload: GameData; expires: number }>();
const compatibilityViewTTL = 60_000;
const pending = new Map<string, Promise<GameData>>();
const fallbacks = new WeakMap<HTMLElement, HTMLElement>();

function emptyPayload(): GameData {
  return { game: {}, plugins: {} };
}

function definedFields(fields: Record<string, unknown> | null | undefined): Record<string, unknown> {
  return Object.fromEntries(Object.entries(fields ?? {}).filter(([, value]) => value != null));
}

export async function fetchGameData(game: Game): Promise<GameData> {
  const cached = cache.get(game.id);
  if (cached && cached.expires > Date.now()) return cached.payload;
  const running = pending.get(game.id);
  if (running) return running;

  const request = (async (): Promise<GameData> => {
    try {
      const payload = await Host.GetGameData(game.id);
      const plugins = Object.fromEntries(Object.entries(payload?.plugins ?? {})
        .filter((entry): entry is [string, NonNullable<typeof entry[1]>] => entry[1] != null)
        .map(([id, plugin]) => [id, {
          name: plugin.name,
          definition: plugin.definition ?? undefined,
          fields: definedFields(plugin.fields),
          checkedAt: plugin.checkedAt ?? undefined,
          expiresAt: plugin.expiresAt ?? undefined,
        }]));
      const value: GameData = {
        game: payload?.game ?? {},
        plugins,
      };
      cache.set(game.id, { payload: value, expires: Date.now() + compatibilityViewTTL });
      return value;
    } finally {
      pending.delete(game.id);
    }
  })();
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
      return formatObject(value);
    default:
      break;
  }
  if (Array.isArray(value)) return value.join(", ");
  if (typeof value === "object") return formatObject(value);
  return String(value);
}

function formatObject(value: unknown): string {
  if (!value || typeof value !== "object" || Array.isArray(value)) return "";
  const object = value as Record<string, unknown>;
  if (object.available === false || object.found === false) return "";
  if (typeof object.summary === "string") return object.summary.trim();
  // Structured compatibility reports from older packages have no summary.
  if (typeof object.tier === "string") {
    return [object.tier.charAt(0).toUpperCase() + object.tier.slice(1),
      typeof object.recommended === "string" ? object.recommended : ""].filter(Boolean).join(" · ");
  }
  if (typeof object.status === "string") return object.status;
  const parts: string[] = [];
  for (const [key, entry] of Object.entries(object)) {
    if (parts.length >= 4) break;
    if (entry == null || typeof entry === "object") continue;
    if (typeof entry === "string" && (!entry.trim() || /^https?:\/\//i.test(entry))) continue;
    if (typeof entry === "boolean" && !entry) continue;
    parts.push(`${key}: ${typeof entry === "boolean" ? t("Yes") : String(entry)}`);
  }
  return parts.join(" · ");
}

export function formatPluginValue(value: unknown, type: string | undefined): string {
  return formatValue(value, type);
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

  void fetchGameData(game).catch(() => emptyPayload()).then((payload) => {
    if (container.dataset.gameId !== game.id) return;
    const reserved = themeSlots();
    const entries = Object.entries(payload.plugins ?? {}).flatMap(([pluginID, data]) => {
      if (!data) return [];
      return (data.definition ?? [])
        .filter((field) => !field.entity || field.entity === "game")
        .filter((field) => data.fields && Object.hasOwn(data.fields, field.key))
        .map((field) => ({
          pluginID,
          pluginName: data.name || pluginID,
          field,
          value: data.fields?.[field.key],
          checkedAt: data.checkedAt,
          stale: Boolean(data.expiresAt && Date.parse(data.expiresAt) <= Date.now()),
        }));
    });
    entries.sort((a, b) => (a.field.priority ?? 0) - (b.field.priority ?? 0));

    const bySlot = new Map<HTMLElement, HTMLElement[]>();
    const appended: HTMLElement[] = [];
    const described = new Set<string>();
    const dates = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
    for (const { pluginID, pluginName, field, value, checkedAt, stale } of entries) {
      const node = renderGenericField(field, value);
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
      const slot = slotContainer(container, field.slot ?? "", reserved);
      if (!slot) {
        appended.push(node);
        continue;
      }
      const nodes = bySlot.get(slot) ?? [];
      nodes.push(node);
      bySlot.set(slot, nodes);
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
