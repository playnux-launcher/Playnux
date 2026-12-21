export type ArtworkRole = "icon" | "cover" | "cover-hd" | "banner" | "banner-hd" | "big-banner" | "logo" | "logo-hd" | "carousel" | "carousel-hd";

type ArtworkFit = "width" | "height";
type ArtworkRequest = { id: string; source: string; thumbnail: string; role: ArtworkRole; fit: ArtworkFit; pixels: number; onFailure?: () => void };
const artworkRequests = new WeakMap<HTMLImageElement, ArtworkRequest>();
const artworkTimers = new WeakMap<HTMLImageElement, ReturnType<typeof setTimeout>>();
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

function pixelsForFit(fit: ArtworkFit, bounds: DOMRect | undefined, ratio: number): number {
  if (!bounds) return 0;
  const dimension = fit === "width" ? bounds.width : bounds.height;
  return Number.isFinite(dimension) && dimension > 0
    ? Math.min(8192, Math.max(1, Math.round(dimension * Math.max(1, ratio))))
    : 0;
}

function artworkPixels(role: ArtworkRole, bounds: DOMRect | undefined, ratio: number): number {
  const pixels = pixelsForFit(artworkRoleFit[role], bounds, ratio);
  // The *-hd roles are for artwork displayed prominently in a large selected
  // card or hero. Ask the Core cache for extra pixels so interpolation does
  // not soften the image on high-density screens or during a size transition.
  return role.endsWith("-hd") ? Math.min(8192, Math.round(pixels * 1.5)) : pixels;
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
  const pendingTimer = artworkTimers.get(image);
  if (pendingTimer !== undefined) {
    clearTimeout(pendingTimer);
    artworkTimers.delete(image);
  }
  if (!source) {
    delete image.dataset.pnArtworkRequest;
    delete image.dataset.coverSrc;
    artworkRequests.delete(image);
    dimensionObserver?.unobserve(image);
    image.removeAttribute("src");
    return;
  }
  const optimizable = /^(https:\/\/|\/artwork\/)/i.test(source);
  const ratio = window.devicePixelRatio || 1;
  const bounds = image.getBoundingClientRect();
  const roleFit = artworkRoleFit[role];
  const initialPixels = pixelsForFit(roleFit, bounds, ratio);
  let fit = roleFit;
  let pixels = initialPixels;
  let thumbnail = artworkThumbnailURL(source, role, image);
  // Auto-width logos can have a known rendered height while width is zero.
  // Keep the height-fitted request: once the image resolves its intrinsic
  // width, switching to a width-fitted URL would replace the image again for
  // the same rendered size and cause visible shrinking/growing flicker.
  if (!initialPixels && roleFit === "width" && optimizable) {
    const heightPixels = pixelsForFit("height", bounds, ratio);
    if (heightPixels) {
      fit = "height";
      pixels = heightPixels;
      thumbnail = optimizedArtworkURL(source, "height", heightPixels);
    }
  }
  const id = String(++artworkRequestId);
  image.dataset.pnArtworkRequest = id;
  artworkRequests.set(image, { id, source, thumbnail, role, fit, pixels, onFailure });
  if (document.documentElement.hasAttribute("data-deep-sleep")) {
    image.dataset.coverSrc = thumbnail;
    image.removeAttribute("src");
  } else image.src = thumbnail;
  if (dimensionObserver === null) dimensionObserver = new ResizeObserver((entries) => {
    for (const entry of entries) {
      if (!(entry.target instanceof HTMLImageElement)) continue;
      scheduleArtworkSize(entry.target);
    }
  });
  if (optimizable) dimensionObserver.observe(image);
}

function resizeArtwork(target: HTMLImageElement): void {
  const request = artworkRequests.get(target);
  if (!request || target.dataset.pnArtworkRequest !== request.id || document.documentElement.hasAttribute("data-deep-sleep")) return;
  if (!target.isConnected) {
    dimensionObserver?.unobserve(target);
    return;
  }
  const pixels = pixelsForFit(request.fit, target.getBoundingClientRect(), window.devicePixelRatio || 1);
  if (!pixels) return;
  const threshold = Math.max(8, Math.round(request.pixels * 0.12));
  if (Math.abs(pixels - request.pixels) < threshold) return;
  const optimized = optimizedArtworkURL(request.source, request.fit, pixels);
  if (optimized === request.thumbnail) return;
  request.pixels = pixels;
  request.thumbnail = optimized;
  target.src = optimized;
}

function scheduleArtworkSize(target: HTMLImageElement): void {
  const existing = artworkTimers.get(target);
  if (existing !== undefined) clearTimeout(existing);
  // Browser layouts can animate a card's width, firing ResizeObserver every
  // frame. Wait for the size to settle so the loader requests one thumbnail.
  const delay = typeof window.requestAnimationFrame === "function" ? 120 : 0;
  if (!delay) {
    artworkTimers.delete(target);
    resizeArtwork(target);
    return;
  }
  const timer = setTimeout(() => {
    artworkTimers.delete(target);
    resizeArtwork(target);
  }, delay);
  artworkTimers.set(target, timer);
}

export function setArtworkImage(image: HTMLImageElement, raw: string | null | undefined, role: ArtworkRole): void {
  loadArtworkImage(image, raw, role);
}

/** Keep the current image visible until its replacement has loaded and decoded. */
export function createArtworkCrossfade(
  first: HTMLImageElement,
  second: HTMLImageElement,
  role: ArtworkRole,
  onVisible?: (image: HTMLImageElement) => void,
): { set: (raw: string | null | undefined) => void; clear: () => void } {
  let visible = first.classList.contains("is-artwork-active") ? first : second.classList.contains("is-artwork-active") ? second : null;
  let sequence = 0;

  function clear(): void {
    sequence++;
    visible = null;
    for (const image of [first, second]) {
      image.classList.remove("is-artwork-active", "is-artwork-loading");
      setArtworkImage(image, "", role);
    }
  }

  function set(raw: string | null | undefined): void {
    const source = remoteImage(raw);
    const request = ++sequence;
    if (!source) {
      clear();
      return;
    }
    if (visible?.dataset.coverSrc === source && visible.complete && visible.naturalWidth > 0) {
      onVisible?.(visible);
      return;
    }

    const incoming = visible === first ? second : first;
    const previous = visible;
    incoming.classList.remove("is-artwork-active");
    incoming.classList.add("is-artwork-loading");
    let finished = false;
    const finish = () => {
      if (finished || request !== sequence || !incoming.isConnected || !incoming.complete || !incoming.naturalWidth) return;
      finished = true;
      incoming.classList.remove("is-artwork-loading");
      incoming.classList.add("is-artwork-active");
      previous?.classList.remove("is-artwork-active");
      visible = incoming;
      onVisible?.(incoming);
    };
    const fail = () => {
      if (request !== sequence) return;
      incoming.classList.remove("is-artwork-loading", "is-artwork-active");
      setArtworkImage(incoming, "", role);
    };
    incoming.addEventListener("load", finish, { once: true });
    incoming.addEventListener("error", fail, { once: true });
    setArtworkImage(incoming, source, role);
    if (incoming.complete && incoming.naturalWidth > 0) queueMicrotask(finish);
  }

  return { set, clear };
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
