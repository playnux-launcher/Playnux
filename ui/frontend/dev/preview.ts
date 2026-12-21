import { DEFAULT_UI_SETTINGS, type UISettingsLike } from "../src/theme/appearance";

const params = new URLSearchParams(location.search);
const steamPreview = ["steam", "steam-like", "steam-theme"].includes(params.get("theme") ?? "");
const playnuxDarkCandidate = params.get("theme") === "theme-playnite-dark";
const empty = params.has("empty");
const savedLanguage = localStorage.getItem("playnux:language") || "en";
// The SDK's theme templates are served straight from the checkout, so a query
// parameter picks one without installing it.
const exampleThemes = [
  { id: "theme-example", name: "Example Theme", folder: "example-theme", surface: "both" },
  { id: "minimal-theme", name: "Minimal Theme", folder: "minimal-theme", surface: "app" },
  { id: "minimal-big-picture", name: "Minimal Big Picture", folder: "minimal-big-picture", surface: "big-picture" },
] as const;
const exampleByID = (id: string | null) => exampleThemes.find((theme) => theme.id === id);
// `?theme=` picks a library theme; `?big-picture=` picks the Big Picture one.
const requested = exampleByID(params.get("theme"));
const libraryExample = requested && requested.surface !== "big-picture" ? requested.id : "";
const bigPictureExample = exampleByID(params.get("big-picture"))?.id
  ?? (requested?.surface === "big-picture" ? requested.id : "");
let settings: UISettingsLike = {
  ...DEFAULT_UI_SETTINGS,
  language: savedLanguage,
  theme: libraryExample || (steamPreview ? "theme-steam-theme" : DEFAULT_UI_SETTINGS.theme),
  big_picture_theme: bigPictureExample || DEFAULT_UI_SETTINGS.big_picture_theme,
  font_scale: Number(params.get("scale")) || DEFAULT_UI_SETTINGS.font_scale,
};
let librarySettings = { unify: true, priority: ["steam", "gog", "linux"] };
let metadataPolicy = { automatic: true, sources: ["store"], mode: "missing" };
let onboardingCompleted = true;
const themePreferences: Record<string, Record<string, any>> = {};

function currentPreferences(themeID = ""): Record<string, any> {
  return {
    general: { language: settings.language },
    appearance: {
      theme: settings.theme,
      big_picture_theme: settings.big_picture_theme,
      view_mode: settings.view_mode,
      font_scale: settings.font_scale,
      gpu_acceleration: settings.gpu_acceleration,
      transitions: settings.transitions,
      background_trailer: settings.background_trailer,
      big_picture_trailer: settings.big_picture_trailer,
    },
    library: { unify: librarySettings.unify, priority: librarySettings.priority },
    metadata: metadataPolicy,
    onboarding: { completed: onboardingCompleted },
    ...(themeID ? { theme: { id: themeID, values: themePreferences[themeID] ?? {} } } : {}),
  };
}

function artwork(hue: number, cover: boolean): string {
  const canvas = document.createElement("canvas");
  canvas.width = cover ? 240 : 720;
  canvas.height = cover ? 360 : 405;
  const context = canvas.getContext("2d");
  if (!context) return "";
  const { width, height } = canvas;
  const gradient = context.createLinearGradient(0, 0, width, height);
  gradient.addColorStop(0, `hsl(${hue}, 55%, 44%)`);
  gradient.addColorStop(1, `hsl(${hue + 45}, 42%, 10%)`);
  context.fillStyle = gradient;
  context.fillRect(0, 0, width, height);
  context.fillStyle = `hsl(${hue + 28}, 75%, 76%)`;
  context.beginPath();
  context.arc(width * .67, height * .3, height * .12, 0, Math.PI * 2);
  context.fill();
  for (let layer = 0; layer < 3; layer++) {
    context.fillStyle = `hsl(${hue + layer * 7}, 42%, ${27 - layer * 6}%)`;
    context.beginPath();
    context.moveTo(0, height);
    for (let point = 0; point <= 8; point++) {
      const y = .56 + layer * .1 + Math.sin(point * 2.5 + hue + layer) * .12;
      context.lineTo(point * width / 8, y * height);
    }
    context.lineTo(width, height);
    context.fill();
  }
  return canvas.toDataURL();
}

// Steam's public library artwork. The game records and ownership are fixtures.
const titles = [
  [1145360, "Hades", 2020], [367520, "Hollow Knight", 2017], [504230, "Celeste", 2018],
  [588650, "Dead Cells", 2018], [268910, "Cuphead", 2017], [105600, "Terraria", 2011],
  [413150, "Stardew Valley", 2016], [620, "Portal 2", 2011], [252950, "Rocket League", 2015],
  [238960, "Path of Exile", 2013], [420530, "OneShot", 2016], [646570, "Slay the Spire", 2019],
] as const;

function loadArtwork(source: string, fallback: string): Promise<string> {
  return new Promise((resolve) => {
    const image = new Image();
    const timer = window.setTimeout(() => resolve(fallback), 2200);
    image.onload = () => {
      window.clearTimeout(timer);
      resolve(source);
    };
    image.onerror = () => {
      window.clearTimeout(timer);
      resolve(fallback);
    };
    image.src = source;
  });
}

const sources = ["Steam", "GOG", "Linux"];
function demoLibrary() {
  return Promise.all(titles.map(async ([appID, name, releaseYear], index) => {
    const source = sources[index % sources.length];
    const cdn = `https://cdn.cloudflare.steamstatic.com/steam/apps/${appID}`;
    const [cover, background] = await Promise.all([
      loadArtwork(`${cdn}/library_600x900.jpg`, artwork(index * 37, true)),
      loadArtwork(`${cdn}/library_hero.jpg`, artwork(index * 37, false)),
    ]);
    return {
      id: `preview-${index}`, game_id: String(appID), name, source,
      sorting_name: name, plugin_id: source.toLowerCase(),
      is_installed: index % 4 !== 1, favorite: index % 4 === 0,
      playtime: index * 7200, play_count: index, release_year: releaseYear,
      cover_image: cover, background_image: background,
      description: "Sample metadata for the Playnux interface preview.",
      genres: ["Adventure", index % 2 ? "Puzzle" : "Action"], developers: ["Preview Studio"],
      platforms: ["PC"], features: ["Single-player"], tags: ["Exploration"], variants: [],
    };
  }));
}

function fillPreviewMetadata(games: Awaited<ReturnType<typeof demoLibrary>>) {
  return games.map((game, index) => ({
    last_activity: new Date(Date.now() - (index + 1) * 86400000).toISOString(),
    ...game,
    playtime: game.playtime || (index + 2) * 4080,
    install_size: (index + 3) * 1073741824,
    description: game.description && !game.description.startsWith("Sample metadata")
      ? game.description
      : "Explore a world of hidden routes, optional challenges, and discoveries. Pick up where you left off or start a new run to try a different approach. Sample description for the Playnux preview.",
    developers: game.developers?.length ? game.developers : ["Demo Studio"],
    publishers: ["Demo Publishing"],
  }));
}

async function loadLibrary() {
  if (empty) return [];
  try {
    const response = await fetch("/__playnux-preview/library.json");
    if (response.ok) {
      const prepared = await response.json() as Awaited<ReturnType<typeof demoLibrary>>;
      return [...fillPreviewMetadata(prepared), ...extraGames()];
    }
  } catch {
    // The local sample is optional for other installs of the project.
  }
  return [...fillPreviewMetadata(await demoLibrary()), ...extraGames()];
}

const library = loadLibrary();
const stores = sources.map((name) => ({
  id: name.toLowerCase(), name, connected: name !== "GOG", authenticated: name === "Steam",
  supports_import: true,
}));

// The preview mirrors the manifests the Core reports for loaded stores. The
// Linux source intentionally has no install/uninstall capability.
const plugins = [
  { id: "steam", name: "Steam", kind: "store", capabilities: ["library", "launch", "install", "uninstall"] },
  { id: "gog", name: "GOG", kind: "store", capabilities: ["library", "launch", "install", "uninstall"] },
  { id: "epic", name: "Epic Games", kind: "store", capabilities: ["library", "launch", "install", "uninstall"] },
  {
    id: "emulation", name: "Emulation", kind: "store", capabilities: ["library", "launch"],
    actions: [
      { id: "emulation.state", type: "emulation_state" },
      { id: "emulation.add-folder", type: "emulation_add_folder" },
      { id: "emulation.remove-folder", type: "emulation_remove_folder" },
      { id: "emulation.save-emulator", type: "emulation_save_emulator" },
      { id: "emulation.remove-emulator", type: "emulation_remove_emulator" },
    ],
  },
  { id: "linux", name: "Linux", kind: "store", capabilities: ["library", "launch"], actions: [{ id: "linux.list-candidates", type: "list_candidates" }] },
  { id: "xbox", name: "Xbox", kind: "store", capabilities: ["library", "launch"] },
];

// Three clearly named fixtures make the capability states easy to check without
// changing the games prepared in .playnux-preview/library.json.
function extraGames() {
  const base = {
    sorting_name: "", favorite: false, hidden: false, is_custom_game: false,
    playtime: 0, play_count: 0, release_year: 0, developers: [], publishers: [],
    platforms: ["PC"], features: [], tags: [], categories: [], variants: [],
  };
  return [
    {
      ...base, id: "preview-install", game_id: "preview-install", name: "Preview Installable",
      source: "GOG", plugin_id: "gog", is_installed: false, sorting_name: "Preview Installable",
      description: "A mock GOG game. Install is available and never runs a real command in the preview.",
      cover_image: artwork(310, true), background_image: artwork(310, false),
      logo_image: "", icon: "", genres: ["Adventure"], developers: ["Preview Studio"],
    },
    {
      ...base, id: "preview-remove", game_id: "preview-remove", name: "Preview Uninstallable",
      source: "Steam", plugin_id: "steam", is_installed: true, sorting_name: "Preview Uninstallable",
      description: "A mock installed Steam game. Uninstall asks the host for confirmation first.",
      cover_image: artwork(118, true), background_image: artwork(118, false),
      logo_image: "", icon: "", genres: ["RPG"], developers: ["Preview Studio"],
    },
    {
      ...base, id: "preview-unavailable", game_id: "preview-unavailable", name: "Preview Unavailable",
      source: "Xbox", plugin_id: "xbox", is_installed: false, sorting_name: "Preview Unavailable",
      description: "A mock Xbox library entry. It cannot launch natively or be installed by Playnux.",
      cover_image: artwork(28, true), background_image: artwork(28, false),
      logo_image: "", icon: "", genres: ["Sports"], developers: ["Preview Studio"],
    },
  ];
}

const wait = (ms: number) => new Promise((resolve) => window.setTimeout(resolve, ms));

function gameDataPayload(index: number) {
  const checkedAt = new Date(Date.now() - 8 * 24 * 60 * 60 * 1000).toISOString();
  const expiresAt = new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString();
  if (index === 0) {
    return {
      game: {},
      plugins: {
        protondb: {
          name: "ProtonDB", checkedAt, expiresAt,
          definition: [{ key: "protondb", entity: "game", label: "ProtonDB", type: "json", slot: "compatibility", priority: 20 }],
          fields: { protondb: {
            app_id: "1145360", tier: "platinum", confidence: "strong", total: 142,
            recommended: "Proton 9.0-4", basis: "Based on the latest Platinum reports.",
            url: "https://www.protondb.com/app/1145360", recent: ["platinum", "platinum", "gold"],
          } },
        },
        anticheat: {
          name: "Anti-Cheat", checkedAt,
          definition: [{ key: "anticheat", entity: "game", label: "Anti-Cheat", type: "json", slot: "compatibility", priority: 10 }],
          fields: { anticheat: { found: true, status: "Supported", risk: "safe", warning: false, anticheats: ["Easy Anti-Cheat"], notes: ["Enabled for all modes."] } },
        },
        "session-notes": {
          name: "Session Notes",
          definition: [{ key: "note", entity: "game", label: "Session note", type: "text" }],
          fields: { note: "Finished the first run. Try the alternate ending next." },
        },
      },
    };
  }
  if (index === 1) {
    return {
      game: {},
      plugins: {
        "misc-example": {
          name: "Compatibility / Utility Example",
          definition: [
            { key: "demo_status", entity: "game", label: "Demo status", type: "text", slot: "compatibility", priority: 10 },
            { key: "demo_details", entity: "game", label: "Demo details", type: "json", slot: "compatibility", priority: 20 },
          ],
          fields: {
            demo_status: "Active (read-only demo)",
            demo_details: {
              game: "Hollow Knight", game_id: "367520", source: "steam", plugin_version: "1.1.0",
              read_only: true, checks: ["no-network", "no-filesystem"],
            },
          },
        },
      },
    };
  }
  if (index === 4) {
    return {
      game: {},
      plugins: {
        protondb: {
          name: "ProtonDB", checkedAt, expiresAt,
          definition: [{ key: "protondb", entity: "game", label: "ProtonDB", type: "json", slot: "compatibility", priority: 20 }],
          fields: { protondb: { tier: "silver", recommended: "Proton Experimental", basis: "Older reports are mixed.", url: "https://www.protondb.com/app/588650" } },
        },
      },
    };
  }
  return { game: {}, plugins: {} };
}

const entries = [
  ["steam", "Steam", "store", "Import your Steam library and discover games already installed on this computer."],
  ["gog", "GOG", "store", "Bring your DRM-free library into Playnux."],
  ["epic", "Epic Games", "store", "Browse and import games from your Epic library."],
  ["emulation", "Emulation", "store", "Organize ROM folders and launch games with your emulator profiles."],
  ["igdb", "IGDB", "metadata", "Fill in game descriptions, genres, release dates, and credits."],
  ["steamgriddb", "SteamGridDB", "metadata", "Find alternative covers, backgrounds, logos, and icons."],
  ["protondb", "ProtonDB", "metadata", "See community compatibility reports for Linux and Steam Deck."],
  ["session-notes", "Session Notes", "misc", "Keep small notes alongside the games in your library."],
  ["steam-theme", "Steam-like", "theme", "A recreation of the Steam client for the library and Big Picture."],
];
const catalog = entries.map(([id, name, category, description]) => ({
  id, name, category, description,
  version: id === "steam" ? "1.2.0" : id === "steam-theme" ? "2.2.2" : "1.0.0",
  author: id === "session-notes" ? "Community" : "Playnux Team",
  installed: ["steam", "igdb", "protondb", "steam-theme"].includes(id),
  installed_version: id === "steam" ? "1.1.0" : "",
  updated: "2026-12-04",
  update_available: id === "steam",
}));
const themes = [
  {
    id: "theme-playnite-dark", name: "Playnux Dark", surface: "both", builtin: true,
    ...(playnuxDarkCandidate ? { entry: `/theme-view/theme-playnite-dark/entry.html?preview-candidate=1${params.get("big-picture") === "theme-playnite-dark" ? "&surface=big-picture" : ""}` } : {}),
  },
  ...exampleThemes.map((theme) => ({
    id: theme.id, name: theme.name, surface: theme.surface, builtin: false,
    entry: `/__playnux-preview/frontend/${theme.folder}/index.html`,
  })),
  ...catalog.filter((item) => item.category === "theme" && item.installed).map((item) => ({
    id: `theme-${item.id}`, name: item.name, builtin: false, surface: "both",
    stylesheet: `/__playnux-preview/theme/${item.id}.css`,
    ...(item.id === "steam-theme" ? { entry: `/theme-view/steam-theme/index.html?v=${item.version}` } : {}),
  })),
];

function changePlugin(id: string, installed: boolean): void {
  const item = catalog.find((plugin) => plugin.id === id);
  if (!item) return;
  item.installed = installed;
  item.update_available = false;
  item.installed_version = installed ? item.version : "";
  const index = themes.findIndex((theme) => theme.id === `theme-${id}`);
  if (index >= 0) themes.splice(index, 1);
  if (installed && item.category === "theme") {
    themes.push({
      id: `theme-${id}`, name: item.name, builtin: false, surface: "both",
      stylesheet: `/__playnux-preview/theme/${id}.css`,
      ...(id === "steam-theme" ? { entry: `/theme-view/steam-theme/index.html?v=${item.version}` } : {}),
    });
  }
}

export async function call(method: string, ...args: unknown[]): Promise<unknown> {
  switch (method) {
    case "GetPreferences": {
      const id = String(args[0] ?? "");
      return currentPreferences(id);
    }
    case "AddPreferences": {
      const patch = (args[0] ?? {}) as Record<string, any>;
      if (patch.general?.language !== undefined) settings = { ...settings, language: patch.general.language };
      if (patch.appearance) {
        const next: Partial<UISettingsLike> = {};
        for (const key of ["theme", "big_picture_theme", "view_mode", "font_scale", "gpu_acceleration", "transitions", "background_trailer", "big_picture_trailer"] as const) {
          if (patch.appearance[key] !== undefined) (next as Record<string, unknown>)[key] = patch.appearance[key];
        }
        settings = { ...settings, ...next };
      }
      if (patch.library) {
        librarySettings = {
          unify: patch.library.unify ?? librarySettings.unify,
          priority: patch.library.priority ?? librarySettings.priority,
        };
      }
      if (patch.metadata) {
        metadataPolicy = {
          automatic: patch.metadata.automatic ?? metadataPolicy.automatic,
          sources: patch.metadata.sources ?? metadataPolicy.sources,
          mode: patch.metadata.mode ?? metadataPolicy.mode,
        };
      }
      if (patch.onboarding?.completed !== undefined) onboardingCompleted = patch.onboarding.completed;
      if (patch.theme) {
        const id = String(patch.theme.id);
        const values = { ...(themePreferences[id] ?? {}) };
        for (const [key, value] of Object.entries((patch.theme.values ?? {}) as Record<string, unknown>)) {
          if (value === null) delete values[key];
          else values[key] = value;
        }
        themePreferences[id] = values;
      }
      return currentPreferences(patch.theme ? String(patch.theme.id) : "");
    }
    case "CheckForUpdates": return { available: false, current: "Preview" };
    case "GetPluginCatalog": return { items: catalog.map((item) => ({ ...item })) };
    case "GetPlugins": {
      const kind = typeof args[0] === "string" ? args[0] : "";
      const storeInfos = stores.map((store) => ({
        id: store.id, name: store.name, connected: store.connected, local: false,
        supports_installed_import: true, clients: [], api_key_saved: false,
      }));
      const pluginInfos = plugins.filter((plugin) => !kind || plugin.kind === kind).map((plugin) => ({
        ...plugin, apiVersion: 3, version: "1.0.0",
        capabilities: [...plugin.capabilities], installed: true, loaded: true, enabled: true, configured: true,
        ...(plugin.kind === "store" ? { store: storeInfos.find((store) => store.id === plugin.id) ?? null } : {}),
      }));
      if (kind && kind !== "theme") return pluginInfos;
      const themeInfos = themes.map((theme) => ({
        apiVersion: 3, id: theme.id, name: theme.name, version: theme.version ?? "",
        description: theme.description ?? "", kind: "theme", installed: !theme.builtin, loaded: !theme.builtin,
        enabled: true, configured: true, builtin: theme.builtin, theme,
      }));
      return [...pluginInfos, ...themeInfos];
    }
    case "GetNotifications": return [];
    case "GetPluginStatus": return { id: String(args[0] ?? ""), installed: true, loaded: true, enabled: true, configured: true };
    case "SetPluginEnabled": return;
    case "AddPluginSettings": return;
    case "GetGames": {
      const query = (args[0] ?? {}) as { search?: string; filters?: Record<string, any>; fields?: string[]; limit?: number; offset?: number };
      const filters = query.filters ?? {};
      const all = await library;
      const entries = all.map((game) => game as Record<string, any>);
      const hiddenView = filters.hidden === true;
      const normal = entries.filter((game) => !game.hidden);
      const counts = {
        all: normal.length,
        installed: normal.filter((game) => game.is_installed).length,
        favorites: normal.filter((game) => game.favorite).length,
        recent: normal.filter((game) => (game.play_count ?? 0) > 0).length,
      };
      const sources = [...new Set(normal.map((game) => String(game.plugin_id ?? "")))].filter(Boolean).sort();
      const matched = entries.filter((game) => {
        if (Boolean(game.hidden) !== hiddenView) return false;
        if (query.search && !String(game.name ?? "").toLowerCase().includes(query.search.toLowerCase())) return false;
        if (filters.installed !== undefined && game.is_installed !== filters.installed) return false;
        if (filters.favorite !== undefined && game.favorite !== filters.favorite) return false;
        if (filters.recent !== undefined && ((game.play_count ?? 0) > 0) !== filters.recent) return false;
        if (Array.isArray(filters.source) && filters.source.length && !filters.source.includes(game.plugin_id)) return false;
        return true;
      });
      const offset = Math.max(0, query.offset ?? 0);
      const limit = Math.max(0, query.limit ?? 0);
      const slice = limit > 0 ? matched.slice(offset, offset + limit) : matched.slice(offset);
      const fields = query.fields?.length ? new Set(query.fields) : null;
      const aliases: Record<string, string> = { cover: "cover_image", background: "background_image", logo: "logo_image", installed: "is_installed" };
      const items = slice.map((game) => {
        if (!fields) return { ...game };
        const projected: Record<string, unknown> = { id: game.id };
        for (const [key, value] of Object.entries(game)) {
          if (fields.has(key) || [...fields].some((field) => aliases[field] === key)) projected[key] = value;
        }
        return projected;
      });
      return { items, total: matched.length, limit, offset, counts, sources };
    }
    case "AddGameData": {
      const game = (await library).find((entry) => entry.id === args[0]);
      if (!game) throw new Error("Game not found in the preview library.");
      const update = (args[1] ?? {}) as { game?: Record<string, unknown> };
      const target = game as Record<string, unknown>;
      for (const [key, value] of Object.entries(update.game ?? {})) {
        if (value === null) delete target[key];
        else target[key] = value;
      }
      if (typeof update.game?.name === "string") target.sorting_name = update.game.name;
      if (typeof update.game?.release_date === "string") target.release_year = Number(update.game.release_date.slice(0, 4)) || 0;
      if (update.game?.release_date === null) target.release_year = 0;
      return { game: { ...target }, plugins: {} };
    }
    case "GetGameData": {
      const id = String(args[0]);
      const game = (await library).find((entry) => entry.id === id);
      if (!game) throw new Error("Game not found in the preview library.");
      const index = (await library).indexOf(game);
      // The delayed response lets the theme demonstrate stale-response handling.
      await wait(index === 4 ? 1400 : 280);
      if (index === 2) throw new Error("The game-data request failed in the preview.");
      return { ...gameDataPayload(index), game: { ...game } };
    }
    case "LaunchGame": {
      const game = (await library).find((entry) => entry.id === args[0]);
      if (!game) throw new Error("Game not found in the preview library.");
      if (!game.is_installed) throw new Error("This game is not installed.");
      await wait(260);
      return;
    }
    case "InstallGame": {
      const game = (await library).find((entry) => entry.id === args[0]);
      if (!game) throw new Error("Game not found in the preview library.");
      await wait(900);
      game.is_installed = true;
      return;
    }
    case "UninstallGame": {
      const game = (await library).find((entry) => entry.id === args[0]);
      if (!game) throw new Error("Game not found in the preview library.");
      await wait(900);
      game.is_installed = false;
      return;
    }
    case "SyncGameMetadata": return (await library).find((game) => game.id === args[0]) ?? null;
    case "DownloadArtwork": return "/artwork/manual-preview.png";
    case "GetMetadataStatus": return { configured: true, sources: ["igdb"] };
    case "GetTrailerSources": return [];
    case "Run": {
      const action = String(args[0] ?? "");
      if (action.endsWith("list-candidates")) return [];
      if (action.endsWith("state")) return { catalog: [], folders: [], folder_profiles: {} };
      return null;
    }
    case "InstallPlugin": {
      const request = (args[0] ?? {}) as { origin?: string; id?: string; path?: string };
      await wait(1400);
      changePlugin(String(request.id ?? request.path ?? ""), true);
      return;
    }
    case "RemovePlugin":
      await wait(700);
      changePlugin(String(args[0]), false);
      return;
    case "SetInterfaceLanguage": return;
    default: throw new Error("This action is unavailable in the browser preview.");
  }
}
