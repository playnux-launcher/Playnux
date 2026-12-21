import { t } from "./big-picture/i18n";
import { bridge } from "./host";
const get = (key: string) => bridge().preferences.get(key, "");
const set = (key: string, value: string) => bridge().preferences.set(key, value);
const sidebarMin = 185;
const sidebarMax = 440;

export function configureDetailsSidebar(view: HTMLElement, button: HTMLButtonElement, openList: () => void): void {
  const sidebar = view.querySelector<HTMLElement>("#details-sidebar")!;
  const handle = view.querySelector<HTMLElement>("#details-sidebar-resize")!;
  const widthKey = "playnux:details-sidebar-width";
  const visibilityKey = "playnux:details-sidebar-hidden";

  function resize(width: number): void {
    const size = Math.round(Math.min(sidebarMax, Math.max(sidebarMin, width)));
    view.style.setProperty("--details-sidebar-width", `${size}px`);
    handle.setAttribute("aria-valuenow", String(size));
  }

  function setHidden(hidden: boolean): void {
    sidebar.hidden = handle.hidden = hidden;
    view.classList.toggle("is-sidebar-hidden", hidden);
    button.setAttribute("aria-expanded", String(!hidden));
    button.title = hidden ? t("Show game sidebar") : t("Hide game sidebar");
  }

  const stored = Number(get(widthKey));
  if (stored > 0) resize(stored);
  else handle.setAttribute("aria-valuenow", "236");
  setHidden(get(visibilityKey) === "true");
  button.addEventListener("click", () => {
    if (view.hidden) {
      setHidden(false);
      openList();
    } else {
      setHidden(!sidebar.hidden);
    }
    set(visibilityKey, String(sidebar.hidden));
  });

  handle.addEventListener("pointerdown", (event) => {
    if (event.button !== 0) return;
    handle.setPointerCapture(event.pointerId);
  });
  handle.addEventListener("pointermove", (event) => {
    if (handle.hasPointerCapture(event.pointerId)) resize(event.clientX - view.getBoundingClientRect().left);
  });
  function saveWidth(): void {
    set(widthKey, handle.getAttribute("aria-valuenow")!);
  }
  handle.addEventListener("lostpointercapture", saveWidth);
  handle.addEventListener("keydown", (event) => {
    const width = sidebar.getBoundingClientRect().width;
    const next = { ArrowLeft: width - 16, ArrowRight: width + 16, Home: sidebarMin, End: sidebarMax }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    resize(next);
    saveWidth();
  });
}

export function configureGridCards(grid: HTMLElement): void {
  const options = document.querySelector<HTMLDetailsElement>("#grid-card-options")!;
  const ratio = options.querySelector<HTMLSelectElement>("#grid-cover-ratio")!;
  const fields = options.querySelectorAll<HTMLInputElement>("[data-grid-field]");
  const columns = options.querySelector<HTMLSelectElement>("#grid-columns")!;
  const zoom = document.querySelector<HTMLInputElement>("#grid-zoom")!;
  const viewport = document.querySelector<HTMLElement>("#grid-view")!;
  const columnKey = "playnux:grid-columns";
  const columnsSaved = get(columnKey);
  if (columnsSaved && [...columns.options].some((item) => item.value === columnsSaved)) columns.value = columnsSaved;
  function applyColumns(): void {
    const wanted = Number(columns.value);
    const style = getComputedStyle(viewport);
    const available = viewport.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    const fit = Math.max(1, Math.floor((available + 12) / 118));
    zoom.disabled = Boolean(wanted);
    if (wanted) viewport.style.setProperty("--library-columns", `repeat(${Math.min(wanted, fit)}, minmax(0, 1fr))`);
    else viewport.style.removeProperty("--library-columns");
  }
  new ResizeObserver(applyColumns).observe(viewport);
  const ratioKey = "playnux:grid-cover-ratio";
  const stored = get(ratioKey);
  if (stored && [...ratio.options].some((option) => option.value === stored)) ratio.value = stored;
  function apply(): void {
    applyColumns();
    grid.dataset.ratio = ratio.value;
    for (const field of fields) grid.classList.toggle(`hide-${field.dataset.gridField}`, !field.checked);
  }
  function fieldKey(field: HTMLInputElement): string {
    return field.dataset.gridField === "title" ? "playnux:grid-title-on-covers" : `playnux:grid-field:${field.dataset.gridField}`;
  }
  for (const field of fields) {
    const saved = get(fieldKey(field));
    if (saved !== null) field.checked = saved === "on";
  }
  apply();
  options.addEventListener("change", () => {
    apply();
    set(ratioKey, ratio.value);
    set(columnKey, columns.value);
    for (const field of fields) set(fieldKey(field), field.checked ? "on" : "off");
  });
  options.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && options.open) {
      options.open = false;
      options.querySelector("summary")?.focus();
    }
  });
  options.addEventListener("focusout", (event) => {
    if (event.relatedTarget instanceof Node && !options.contains(event.relatedTarget)) options.open = false;
  });
  grid.addEventListener("keydown", (event) => {
    if (!(event.target instanceof HTMLElement) || !event.target.classList.contains("game-card")) return;
    if (!event.key.startsWith("Arrow")) return;
    const columns = getComputedStyle(grid).gridTemplateColumns.split(" ").length;
    const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -columns, ArrowDown: columns }[event.key];
    if (step === undefined) return;
    const cards = [...grid.children];
    const index = cards.indexOf(event.target.parentElement!);
    const next = cards[index + step]?.querySelector<HTMLElement>(".game-card");
    event.preventDefault();
    next?.focus();
  });
}
