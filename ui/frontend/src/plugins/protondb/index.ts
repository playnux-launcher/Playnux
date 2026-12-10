import { t } from "../../i18n";
import { Browser } from "@wailsio/runtime";
import type { Game } from "../../../bindings/github.com/playnux/core/models/models.js";

import type { Intelligence } from "./types.js";
import type { GameCompatibility } from "../../../bindings/github.com/playnux/core/app/models.js";

export type ProtonIntelligence = Intelligence;

/** Extracts the ProtonDB report from the block delivered by the Core. */
export function protonFromCompatibility(payload: GameCompatibility | null | undefined): ProtonIntelligence | null {
  for (const block of payload?.blocks ?? []) {
    if (block.plugin_id !== "protondb") continue;
    for (const field of block.fields ?? []) {
      if (field.key === "protondb") return field.value as ProtonIntelligence;
    }
  }
  return null;
}

/** ProtonDB reports only exist for numeric Steam AppIDs. */
export function hasProtonReports(game: Game): boolean {
  return game.plugin_id === "steam" && /^[1-9]\d*$/.test(game.game_id);
}

export async function openProtonReports(game: Game): Promise<void> {
  if (hasProtonReports(game)) {
    await Browser.OpenURL(`https://www.protondb.com/app/${game.game_id}`);
  }
}

const TIER_LABELS: Record<string, string> = {
  platinum: "Platinum",
  gold: "Gold",
  silver: "Silver",
  bronze: "Bronze",
  borked: "Borked",
  pending: t("Pending"),
  native: t("Native Linux"),
};

function normalized(value: string): string {
  return value.toLowerCase()
    .replace(/-(?:x86_64(?:_v\d+)?|arm64|aarch64)\b/g, "")
    .replace(/\s*\([^)]*\)\s*$/, "")
    .replace(/[^a-z0-9.]/g, "");
}

export function runtimeLabel(value: string): string {
  if (value.startsWith("Native Linux")) return t("Native Linux");
  switch (value) {
    case "Windows · Steam selects Proton at launch": return t("Windows · Steam selects Proton at launch");
    case "Steam · launch mode undetected": return t("Steam · launch mode undetected");
    case "Proton · version undetected": return t("Proton · version undetected");
    case "System Wine": return t("System Wine");
    default: return value;
  }
}

export function runnerMatches(recommended: string, name: string): boolean {
  return Boolean(recommended && name && normalized(recommended) === normalized(name));
}

export function recommendationText(intel?: ProtonIntelligence | null, runtime = ""): string {
  const native = /^Native Linux/i.test(runtime);
  const prefix = native ? t("Launches natively on Linux.")
    : intel?.native_available || intel?.tier === "native" ? t("A native Linux edition is available.") : "";
  if (intel?.recommended && (intel.positive_reports ?? 0) >= 8) {
    const label = prefix ? t("Alternative for the Windows edition") : t("Build reported working");
    const evidence = intel.positive_reports
      ? t("{0} Gold or Platinum reports for this build in the past year.", intel.positive_reports) : "";
    return [prefix, `${label}: ${intel.recommended}.`, evidence].filter(Boolean).join(" ");
  }
  if (!intel?.available) return prefix || t("Reports unavailable.");
  const builds = [...new Set((intel.recent ?? []).map((report) => report.proton_version).filter(Boolean))].slice(0, 3);
  return [
    prefix,
    t("There is not enough recent evidence to recommend an exact build."),
    builds.length ? t("Versions mentioned in reports: {0}.", builds.join(", ")) : "",
  ].filter(Boolean).join(" ");
}

export const officialProtonDownloads = new Map([
  ["Proton 11.0", "4628710"],
  ["Proton 10.0", "3658110"],
  ["Proton 9.0", "2805730"],
  ["Proton 8.0", "2348590"],
  ["Proton 7.0", "1887720"],
  ["Proton Experimental", "1493710"],
  ["Proton Hotfix", "2180100"],
]);

export function protonDownload(version: string): { label: string; url: string } {
  const ge = /^ge-proton[ -]?(\d+-\d+)$/i.exec(version);
  if (ge) return {
    label: t("Open GE-Proton release…"),
    url: `https://github.com/GloriousEggroll/proton-ge-custom/releases/tag/GE-Proton${ge[1]}`,
  };
  const family = /^proton[ -]+(\d+\.\d+)/i.exec(version);
  const appID = officialProtonDownloads.get(family ? `Proton ${family[1]}` : version);
  return appID
    ? { label: t("Download Proton branch on Steam…"), url: `steam://install/${appID}` }
    : { label: t("Get ProtonUp-Qt…"), url: "https://flathub.org/apps/net.davidotek.pupgui2" };
}

export function renderProtonCard(
  intel: ProtonIntelligence | null | undefined,
  runtime = "",
): HTMLElement | null {
  if (!intel && !runtime) return null;
  const container = document.createElement("div");
  container.className = "proton-chip-badge";
  container.tabIndex = 0;

  const badge = document.createElement("span");
  const native = /^Native Linux/i.test(runtime);
  const nativeAvailable = intel?.native_available || intel?.tier === "native";
  badge.className = `proton-version-tag ${native ? "tag-native" : "tag-normal"}`;
  const label = document.createElement("span");
  label.className = "proton-label";
  label.textContent = runtime ? t("Runtime") : "ProtonDB";
  const value = document.createElement("strong");
  value.textContent = native ? t("Native Linux") : runtimeLabel(runtime) ||
    (nativeAvailable ? t("Native Linux available") : intel?.available ? TIER_LABELS[intel.tier] ?? intel.tier : t("No reports"));
  badge.append(label, value);
  const tooltip = document.createElement("div");
  tooltip.className = "compat-tooltip";
  const title = document.createElement("strong");
  title.textContent = intel?.available ? `ProtonDB · ${TIER_LABELS[intel.tier] ?? intel.tier}` : t("Compatibility");
  const description = document.createElement("p");
  description.textContent = intel ? recommendationText(intel, runtime) : runtimeLabel(runtime);
  tooltip.append(title, description);
  container.append(badge, tooltip);
  return container;
}
