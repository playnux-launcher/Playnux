import { DEFAULT_UI_SETTINGS, type UISettingsLike } from "../src/theme/appearance";

const params = new URLSearchParams(location.search);
const empty = params.has("empty");
const savedLanguage = localStorage.getItem("playnux:language") || "en";
let settings: UISettingsLike = {
  ...DEFAULT_UI_SETTINGS,
  language: savedLanguage,
  font_scale: Number(params.get("scale")) || DEFAULT_UI_SETTINGS.font_scale,
};
let librarySettings = { unify: true, priority: ["steam", "gog", "linux"] };
let metadataPolicy = { automatic: true, sources: ["store"], mode: "missing" };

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

async function loadLibrary() {
  if (empty) return [];
  try {
    const response = await fetch("/__playnux-preview/library.json");
    if (response.ok) return await response.json() as Awaited<ReturnType<typeof demoLibrary>>;
  } catch {
    // The local sample is optional for other installs of the project.
  }
  return demoLibrary();
}

const library = loadLibrary();
const stores = sources.map((name) => ({
  id: name.toLowerCase(), name, connected: name !== "GOG", authenticated: name === "Steam",
  supports_import: true,
}));

const entries = [
  ["steam", "Steam", "store", "Import your Steam library and discover games already installed on this computer."],
  ["gog", "GOG", "store", "Bring your DRM-free library into Playnux."],
  ["epic", "Epic Games", "store", "Browse and import games from your Epic library."],
  ["emulation", "Emulation", "store", "Organize ROM folders and launch games with your emulator profiles."],
  ["igdb", "IGDB", "metadata", "Fill in game descriptions, genres, release dates, and credits."],
  ["steamgriddb", "SteamGridDB", "metadata", "Find alternative covers, backgrounds, logos, and icons."],
  ["protondb", "ProtonDB", "metadata", "See community compatibility reports for Linux and Steam Deck."],
  ["session-notes", "Session Notes", "misc", "Keep small notes alongside the games in your library."],
  ["steam-theme", "Steam Theme", "theme", "A cool blue palette for the library and menus."],
  ["playnite-light", "Playnite Light", "theme", "A light palette with neutral surfaces."],
  ["big-picture-cinema", "Big Picture Cinema", "theme", "Larger cover art for browsing from the couch."],
];
const catalog = entries.map(([id, name, category, description]) => ({
  id, name, category, description, version: "1.0.0", author: "Playnux Team",
  installed: ["steam", "igdb", "big-picture-cinema"].includes(id),
  update_available: false,
}));
const themes = [
  { id: "theme-playnite-dark", name: "Playnite Dark", surface: "both", builtin: true },
  ...catalog.filter((item) => item.category === "theme" && item.installed).map((item) => ({
    id: `theme-${item.id}`, name: item.name, builtin: false,
    surface: item.id === "big-picture-cinema" ? "big-picture" : "both",
    stylesheet: `/__playnux-preview/theme/${item.id}.css`,
  })),
];

function changePlugin(id: string, installed: boolean): void {
  const item = catalog.find((plugin) => plugin.id === id);
  if (!item) return;
  item.installed = installed;
  item.update_available = false;
  const index = themes.findIndex((theme) => theme.id === `theme-${id}`);
  if (index >= 0) themes.splice(index, 1);
  if (installed && item.category === "theme") {
    themes.push({
      id: `theme-${id}`, name: item.name, builtin: false,
      surface: id === "big-picture-cinema" ? "big-picture" : "both",
      stylesheet: `/__playnux-preview/theme/${id}.css`,
    });
  }
}

export async function call(method: string, ...args: unknown[]): Promise<unknown> {
  switch (method) {
    case "GetUISettings": return settings;
    case "SaveUISettings": settings = { ...settings, ...args[0] as UISettingsLike }; return settings;
    case "CheckForUpdates": return { available: false, current: "Preview" };
    case "GetThemes": return [...themes];
    case "GetOnboardingStatus": return true;
    case "GetPluginCatalog": return { items: catalog.map((item) => ({ ...item })) };
    case "GetPlugins": return [];
    case "GetStores": return stores;
    case "GetGames": return (await library).filter((game) => {
      switch (args[0]) {
        case "installed": return game.is_installed;
        case "favorites": return game.favorite;
        case "recent": return game.play_count > 0;
        default: return true;
      }
    });
    case "SearchGames": return (await library).filter((game) => game.name.toLowerCase().includes(String(args[0]).toLowerCase()));
    case "GetGame": return (await library).find((game) => game.id === args[0]) ?? null;
    case "GetGameCompatibility":
    case "GetGameRuntime":
    case "GetLaunchOptions": return {};
    case "GetLibrarySettings": return librarySettings;
    case "SaveLibrarySettings": librarySettings = args[0] as typeof librarySettings; return;
    case "GetMetadataSettings": return { policy: metadataPolicy, sources: [] };
    case "SaveMetadataPolicy":
      metadataPolicy = { automatic: Boolean(args[0]), sources: args[1] as string[], mode: String(args[2]) };
      return;
    case "DownloadGameMetadata": return (await library).find((game) => game.id === args[0]) ?? null;
    case "GetTrailerSources":
    case "GetCompatibilityRunners":
    case "LocalApps":
    case "GetLocalFolders":
    case "GetRomFolders":
    case "GetEmulators":
    case "GetEmulationFolderProfiles": return [];
    case "InstallPlugin": changePlugin(String(args[0]), true); return;
    case "RemovePlugin": changePlugin(String(args[0]), false); return;
    case "SetInterfaceLanguage":
    case "SetLanguage":
    case "CompleteOnboarding": return;
    default: throw new Error("This action is unavailable in the browser preview.");
  }
}
