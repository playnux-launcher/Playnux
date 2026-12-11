/**
 * Big Picture search overlay.
 *
 * Every theme repeated the same search rules: open the overlay, clear the
 * field, filter the library while typing, fold the keyboard away on Enter and
 * hand the pad to the results, and drop the filter when the search closes. A
 * library left filtered behind a closed overlay is the bug this module exists
 * to prevent: the query only lives while the overlay is open, and Enter never
 * takes the result away from the user.
 *
 * The theme keeps its markup and skin. It passes the overlay, the field, the
 * optional on-screen keyboard, and a `games` reader; the runtime owns the
 * lifecycle and reports through `onChange`, `onSubmit`, and `onClose`.
 */
import { filterGames, type FilterName, type GameLike } from "./data";
import type { VirtualKeyboard } from "./keyboard";

export interface SearchOptions {
  /** Element hidden while the search is closed. */
  overlay: HTMLElement;
  /** Text field the query is typed into. */
  input: HTMLInputElement;
  /** Keyboard opened with the overlay, when the theme has one. */
  keyboard?: VirtualKeyboard | null;
  /** Current library snapshot; read on every keystroke. */
  games: () => GameLike[];
  /** Library filter the search narrows, such as `all` or `installed`. */
  filter?: FilterName;
  /** Sort applied to the results, when the theme wants an order. */
  sort?: string;
  /** Called with the filtered list on every query change and on open/close. */
  onChange?(results: GameLike[], query: string): void;
  /**
   * Called on Enter, after the keyboard folded away. The search stays open and
   * keeps the query and the results; Enter never leaves the screen.
   */
  onSubmit?(query: string): void;
  /**
   * Container the theme renders its result cards into. Enter hands the pad to
   * those cards, so a controller can pick a game without reopening the keys.
   */
  results?: HTMLElement | null | (() => HTMLElement | null);
  /** Called after the overlay closed and the query was cleared. */
  onClose?(query: string): void;
  onOpen?(): void;
  /** Control that gets focus back when the search closes. */
  returnFocus?: HTMLElement | null | (() => HTMLElement | null);
}

export interface SearchHandle {
  open(): void;
  /** close ends the search and clears the query behind it. */
  close(): void;
  /** submit is Enter: it hides the on-screen keyboard and nothing else. */
  submit(): void;
  isOpen(): boolean;
  query(): string;
  /** setQuery updates the field, the filter, and the results. */
  setQuery(value: string): void;
  /** results is the current filtered list, without applying the query twice. */
  results(): GameLike[];
  /**
   * handleAction consumes a pad action that belongs to the search overlay.
   * Returns false for the moves the theme still has to handle itself.
   */
  handleAction(action: string): boolean;
}

export function createSearch(options: SearchOptions): SearchHandle {
  const { overlay, input, keyboard } = options;
  let open = false;
  let query = "";
  // While picking, the overlay stays (and keeps its query) but the pad drives
  // the result cards instead of the field.
  let picking = false;

  function results(): GameLike[] {
    return filterGames(options.games(), {
      filter: options.filter || "all",
      query,
      sort: options.sort,
    });
  }

  function emit(): void {
    options.onChange?.(results(), query);
  }

  function focusReturn(): void {
    const target = typeof options.returnFocus === "function"
      ? options.returnFocus()
      : options.returnFocus;
    target?.focus({ preventScroll: true });
  }

  function setQuery(value: string): void {
    query = value;
    picking = false;
    if (input.value !== value) input.value = value;
    emit();
  }

  function resultCards(): HTMLElement[] {
    const box = typeof options.results === "function" ? options.results() : options.results;
    if (!box) return [];
    return [...box.querySelectorAll<HTMLElement>("button, [role=\"button\"], a[href]")];
  }

  function focusFirstResult(): boolean {
    const [first] = resultCards();
    first?.focus({ preventScroll: true });
    return Boolean(first);
  }

  /** moveInResults picks the nearest card in the asked direction, so a pad
   *  walks the grid the way it looks instead of the DOM order. */
  function moveInResults(action: string): boolean {
    const cards = resultCards();
    const active = document.activeElement as HTMLElement | null;
    const current = active ? cards.indexOf(active) : -1;
    if (current < 0) return false;
    const from = active!.getBoundingClientRect();
    const cx = from.left + from.width / 2;
    const cy = from.top + from.height / 2;
    const horizontal = action === "left" || action === "right";
    let best: HTMLElement | null = null;
    let bestScore = Infinity;
    for (const card of cards) {
      if (card === active) continue;
      const rect = card.getBoundingClientRect();
      const dx = rect.left + rect.width / 2 - cx;
      const dy = rect.top + rect.height / 2 - cy;
      const forward = action === "left" ? dx < -1
        : action === "right" ? dx > 1
        : action === "up" ? dy < -1 : dy > 1;
      if (!forward) continue;
      const score = horizontal ? Math.abs(dx) + Math.abs(dy) * 4 : Math.abs(dy) + Math.abs(dx) * 4;
      if (score < bestScore) {
        bestScore = score;
        best = card;
      }
    }
    best?.focus({ preventScroll: true });
    return Boolean(best);
  }

  function openSearch(): void {
    if (open) return;
    open = true;
    picking = false;
    overlay.hidden = false;
    query = "";
    input.value = "";
    input.focus({ preventScroll: true });
    input.select();
    keyboard?.show();
    options.onOpen?.();
    // Render the unfiltered list behind the empty field, never the previous
    // session's narrowed result.
    emit();
  }

  function close(): void {
    if (!open) return;
    const closingQuery = query;
    open = false;
    picking = false;
    overlay.hidden = true;
    keyboard?.hide();
    input.value = "";
    query = "";
    // The library must not stay filtered: publish the cleared query before the
    // theme restores focus, so the grid already shows every game.
    emit();
    focusReturn();
    options.onClose?.(closingQuery);
  }

  // Enter ends typing, not the search: the keys fold away, the query stays in
  // the field, and the results stay on screen. Focus moves into the results so
  // a controller can pick a game; closing stays a separate, explicit gesture.
  // Without a results container the field keeps the focus.
  function submit(): void {
    if (keyboard?.visible()) keyboard.hide(true);
    options.onSubmit?.(query);
    picking = focusFirstResult();
    if (!picking) input.focus({ preventScroll: true });
  }

  function handleAction(action: string): boolean {
    if (!open) return false;
    const inKeys = Boolean(keyboard?.visible()) && document.activeElement !== input;
    if (inKeys && keyboard?.handleAction(action)) return true;
    if (action === "back" || action === "cancel") {
      if (picking) {
        // Back steps out of the results before it ends the search.
        picking = false;
        input.focus({ preventScroll: true });
      } else if (keyboard?.visible()) keyboard.hide();
      else close();
      return true;
    }
    if (picking) {
      if (action === "accept") {
        (document.activeElement as HTMLElement | null)?.click();
        return true;
      }
      if ((action === "left" || action === "right" || action === "up" || action === "down")
        && moveInResults(action)) {
        return true;
      }
      return false;
    }
    if (action === "accept") {
      // Accept only reopens the keys or moves into them; it never submits or
      // leaves the search.
      if (keyboard && !keyboard.visible()) keyboard.show();
      else if (document.activeElement !== input) keyboard?.focusFirst();
      return true;
    }
    return false;
  }

  input.addEventListener("input", () => setQuery(input.value));
  input.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      submit();
    } else if (event.key === "Escape") {
      event.preventDefault();
      close();
    }
  });
  overlay.addEventListener("click", (event) => {
    if (event.target === overlay) close();
  });

  // Start closed even when the markup ships the overlay visible.
  overlay.hidden = true;

  return { open: openSearch, close, submit, isOpen: () => open, query: () => query, setQuery, results, handleAction };
}
