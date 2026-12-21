/** Resolve the selected theme frontend entry without relying on a host renderer. */
function validBuiltinEntry(entry, id) {
  if (typeof entry !== "string" || !entry.startsWith("/") || entry.startsWith("//")) return false;
  const prefix = `/theme-view/${id}/`;
  if (!entry.startsWith(prefix)) return false;
  const resource = entry.slice(prefix.length).split(/[?#]/, 1)[0];
  return resource.length > 0 && !resource.split("/").includes("..");
}

/**
 * Resolve the active theme and describe whether an iframe entry is available.
 * Built-in HTML themes require a valid package route because the host no
 * longer owns a duplicate visual renderer.
 *
 * @param {Array<{id: string, entry?: string, stylesheet?: string, builtin?: boolean}>} themes
 * @param {string} libraryTheme
 * @param {string} bigPictureTheme
 * @param {boolean} bigPicture
 */
export function resolveSelectedTheme(themes, libraryTheme, bigPictureTheme, bigPicture) {
  const id = bigPicture ? bigPictureTheme || libraryTheme : libraryTheme;
  if (!id) return { id: "", status: "none", entry: undefined };
  const selected = themes.find((theme) => theme.id === id);
  if (!selected) return { id, status: "missing-theme", entry: undefined };
  if (selected.builtin) {
    if (!validBuiltinEntry(selected.entry, id)) {
      return { id, status: "invalid-entry", entry: undefined };
    }
    return { id, status: "entry", entry: selected.entry };
  }
  if (typeof selected.entry === "string" && selected.entry.length > 0) {
    return { id, status: "entry", entry: selected.entry };
  }
  return { id, status: selected.stylesheet ? "stylesheet-only" : "invalid-entry", entry: undefined };
}

/** @returns {string | undefined} */
export function selectedThemeEntry(themes, libraryTheme, bigPictureTheme, bigPicture) {
  return resolveSelectedTheme(themes, libraryTheme, bigPictureTheme, bigPicture).entry;
}
