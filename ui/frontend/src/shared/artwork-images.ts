export type ArtworkRole = "icon" | "cover" | "cover-hd" | "banner" | "banner-hd" | "big-banner" | "logo" | "logo-hd" | "carousel" | "carousel-hd";

type ArtworkFit = "width" | "height";
type ArtworkRequest = { id: string; source: string; thumbnail: string; role: ArtworkRole; pixels: number; onFailure?: () => void };
const artworkRequests = new WeakMap<HTMLImageElement, ArtworkRequest>();
const observedImages = new WeakSet<HTMLImageElement>();
let artworkRequestId = 0;
let dimensionObserver: ResizeObserver | null = null;

/**
 * Keeps only artwork the webview can load: HTTPS, data, blob, or the host's own
 * `/artwork/` route. Anything else becomes an empty string, so a screen can test
 * it before building an <img>.
 */
export function remoteImage(value: string | null | undefined): string {
  const source = (value || "").trim();
  return /^(https?:|data:|blob:|\/artwork\/)/i.test(source) ? source : "";
}

export function artworkThumbnailURL(raw: string | null | undefined, role: ArtworkRole, element?: Element): string {
  const source = (raw || "").trim();
  if (!source || !/^(https:\/\/|\/artwork\/)/i.test(source)) return source;
  const fit = artworkRoleFit[role];
  const bounds = element?.getBoundingClientRect();
  const pixels = artworkPixels(role, bounds, window.devicePixelRatio || 1);
  if (!pixels) return source;
  return optimizedArtworkURL(source, fit, pixels);
}

function artworkPixels(role: ArtworkRole, bounds: DOMRect | undefined, ratio: number): number {
  if (!bounds) return 0;
  const dimension = artworkRoleFit[role] === "width" ? bounds.width : bounds.height;
  return Number.isFinite(dimension) && dimension > 0
    ? Math.min(8192, Math.max(1, Math.round(dimension * Math.max(1, ratio))))
    : 0;
}

const artworkRoleFit: Record<ArtworkRole, ArtworkFit> = {
  icon: "width",
  cover: "height",
  "cover-hd": "height",
  banner: "width",
  "banner-hd": "width",
  // A full-screen backdrop uses object-fit: cover. Fit its height so wide
  // hero art is not downscaled to the viewport width and then enlarged again
  // to fill the viewport height.
  "big-banner": "height",
  logo: "width",
  "logo-hd": "width",
  carousel: "height",
  "carousel-hd": "height",
};

/** Builds the Core's cache-backed image URL for a known display dimension. */
export function optimizedArtworkURL(raw: string, fit: "width" | "height", pixels: number): string {
  const bounded = Math.max(1, Math.min(8192, Math.round(pixels)));
  return `/artwork/optimized/${fit}/${bounded}?src=${encodeURIComponent(raw)}`;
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
    delete image.dataset.pnArtworkRequest;
    delete image.dataset.coverSrc;
    artworkRequests.delete(image);
    dimensionObserver?.unobserve(image);
    image.removeAttribute("src");
    return;
  }
  const thumbnail = artworkThumbnailURL(source, role, image);
  const id = String(++artworkRequestId);
  image.dataset.pnArtworkRequest = id;
  const initialPixels = artworkPixels(role, image.getBoundingClientRect(), window.devicePixelRatio || 1);
  artworkRequests.set(image, { id, source, thumbnail, role, pixels: initialPixels, onFailure });
  const waitForSize = initialPixels === 0 && /^(https:\/\/|\/artwork\/)/i.test(source);
  if (document.documentElement.hasAttribute("data-deep-sleep")) {
    image.dataset.coverSrc = thumbnail;
    image.removeAttribute("src");
  } else if (waitForSize) image.removeAttribute("src");
  else image.src = thumbnail;
  dimensionObserver ??= new ResizeObserver((entries) => {
    for (const entry of entries) {
      if (!(entry.target instanceof HTMLImageElement)) continue;
      const target = entry.target;
      const request = artworkRequests.get(target);
      if (!request || target.dataset.pnArtworkRequest !== request.id || document.documentElement.hasAttribute("data-deep-sleep")) continue;
      if (!target.isConnected) {
        dimensionObserver?.unobserve(target);
        continue;
      }
      const bounds = target.getBoundingClientRect();
      const pixels = artworkPixels(request.role, bounds, window.devicePixelRatio || 1);
      if (!pixels || pixels === request.pixels) continue;
      request.pixels = pixels;
      const optimized = optimizedArtworkURL(request.source, artworkRoleFit[request.role], pixels);
      if (optimized === request.thumbnail) continue;
      request.thumbnail = optimized;
      target.src = optimized;
    }
  });
  if (/^(https:\/\/|\/artwork\/)/i.test(source)) dimensionObserver.observe(image);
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

/** Keep artwork attached only while its card is near the visible viewport. */
const artworkWindows = new Map<string, IntersectionObserver>();
const artworkVisibility = new WeakMap<Element, (visible: boolean) => void>();
const artworkWindowObserver = new WeakMap<Element, IntersectionObserver>();

export function observeArtworkWindow(target: Element, margin: string, update: (visible: boolean) => void, root: Element | null = null): void {
  artworkVisibility.set(target, update);
  if (typeof IntersectionObserver !== "function") {
    update(true);
    return;
  }
  const key = (root?.id || "viewport") + ":" + margin;
  let observer = artworkWindows.get(key);
  if (!observer) {
    observer = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (entry.target.isConnected && artworkWindowObserver.get(entry.target) === observer) artworkVisibility.get(entry.target)?.(entry.isIntersecting);
        else observer?.unobserve(entry.target);
      }
    }, { root, rootMargin: margin });
    artworkWindows.set(key, observer);
  }
  artworkWindowObserver.set(target, observer);
  observer.observe(target);
}

export function unobserveArtworkWindow(target: Element): void {
  artworkWindowObserver.get(target)?.unobserve(target);
  artworkWindowObserver.delete(target);
  artworkVisibility.delete(target);
}
