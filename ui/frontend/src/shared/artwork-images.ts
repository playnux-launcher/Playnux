export type ArtworkRole = "icon" | "cover" | "cover-hd" | "banner" | "banner-hd" | "big-banner" | "logo" | "logo-hd" | "carousel" | "carousel-hd";

type ArtworkRequest = { id: string; source: string; thumbnail: string; onFailure?: () => void };
const artworkRequests = new WeakMap<HTMLImageElement, ArtworkRequest>();
const observedImages = new WeakSet<HTMLImageElement>();
let artworkRequestId = 0;

/**
 * Keeps only artwork the webview can load: HTTPS, data, blob, or the host's own
 * `/artwork/` route. Anything else becomes an empty string, so a screen can test
 * it before building an <img>.
 */
export function remoteImage(value: string | null | undefined): string {
  const source = (value || "").trim();
  return /^(https?:|data:|blob:|\/artwork\/)/i.test(source) ? source : "";
}

export function artworkThumbnailURL(raw: string | null | undefined, role: ArtworkRole): string {
  const source = (raw || "").trim();
  if (!source || !/^(https:\/\/|\/artwork\/)/i.test(source)) return source;
  const highDensity = window.devicePixelRatio > 1.25;
  const resolvedRole = highDensity && (role === "cover" || role === "banner" || role === "logo" || role === "carousel")
    ? `${role}-hd` : role;
  return `/artwork/thumb/${resolvedRole}?src=${encodeURIComponent(source)}`;
}

/** Shared image loader used by Playnux Dark and the public theme runtime. */
export function loadArtworkImage(
  image: HTMLImageElement,
  raw: string | null | undefined,
  role: ArtworkRole,
  onFailure?: () => void,
): void {
  const source = (raw || "").trim();
  if (!observedImages.has(image)) {
    observedImages.add(image);
    image.addEventListener("error", (event) => {
      const request = artworkRequests.get(image);
      if (!request || image.dataset.pnArtworkRequest !== request.id) return;
      const absolute = (url: string) => {
        try { return new URL(url, document.baseURI).href; }
        catch { return url; }
      };
      const failedURL = absolute(image.currentSrc || image.src);
      const thumbnailURL = absolute(request.thumbnail);
      const originalURL = absolute(request.source);
      if (failedURL === thumbnailURL && thumbnailURL !== originalURL) {
        event.stopImmediatePropagation();
        image.src = request.source;
        return;
      }
      if (failedURL !== originalURL) return; // Ignore an error from an older request.
      request.onFailure?.();
    }, true);
  }
  if (!source) {
    artworkRequests.delete(image);
    image.removeAttribute("src");
    return;
  }
  const thumbnail = artworkThumbnailURL(source, role);
  const id = String(++artworkRequestId);
  image.dataset.pnArtworkRequest = id;
  artworkRequests.set(image, { id, source, thumbnail, onFailure });
  image.src = thumbnail;
}

export function setArtworkImage(image: HTMLImageElement, raw: string | null | undefined, role: ArtworkRole): void {
  loadArtworkImage(image, raw, role);
}

export function sampleBackdrop(image: HTMLImageElement, container: HTMLElement): void {
  delete container.dataset.backdrop;
  if (!image.naturalWidth || !image.naturalHeight) return;
  try {
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 8;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    ctx.drawImage(image,
      image.naturalWidth * .12, image.naturalHeight * .2,
      image.naturalWidth * .5, image.naturalHeight * .6, 0, 0, 8, 8);
    const { data } = ctx.getImageData(0, 0, 8, 8);
    let brightness = 0;
    for (let index = 0; index < data.length; index += 4) {
      brightness += data[index] * .2126 + data[index + 1] * .7152 + data[index + 2] * .0722;
    }
    container.dataset.backdrop = brightness / 64 >= 158 ? "light" : "dark";
  } catch {
    // Images from uncacheable external hosts still get an opaque badge.
  }
}
