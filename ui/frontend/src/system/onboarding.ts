import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";

import { language, t } from "../i18n";

interface StepAction {
  label: string;
  selector: string;
}

interface Step {
  target?: string;
  menu?: boolean;
  title: string;
  text: string;
  actions?: StepAction[];
}

interface Nodes {
  root: HTMLElement;
  shade: HTMLElement;
  spotlight: HTMLElement;
  card: HTMLElement;
  arrow: HTMLElement;
  stepLabel: HTMLElement;
  title: HTMLElement;
  text: HTMLElement;
  actions: HTMLElement;
  skip: HTMLButtonElement;
  previous: HTMLButtonElement;
  next: HTMLButtonElement;
}

type Placement = "right" | "left" | "below" | "above";

const languageKey = "playnux:language";

let active = false;
let nodes: Nodes | null = null;
let index = 0;
let steps: Step[] = [];
let previousFocus: HTMLElement | null = null;
let bound = false;

function menuTrigger(): HTMLButtonElement | null {
  return document.getElementById("system-menu-trigger") as HTMLButtonElement | null;
}

function openMenu(): void {
  const trigger = menuTrigger();
  if (trigger && trigger.getAttribute("aria-expanded") !== "true") trigger.click();
}

function closeMenu(): void {
  const trigger = menuTrigger();
  if (trigger && trigger.getAttribute("aria-expanded") === "true") trigger.click();
}

function buildSteps(): Step[] {
  return [
    {
      title: t("Welcome to Playnux"),
      text: t("This quick tour shows how to install store and metadata plugins, load your library, and add games manually."),
    },
    {
      target: ".search",
      title: t("Search and filters"),
      text: t("Use the search bar (or press /), quick filters, and view switcher at the top to browse your library."),
    },
    {
      target: '[data-tour="plugins"]',
      menu: true,
      title: t("1. Install your stores"),
      text: t("Open Settings → Plugins → Store and install the stores you want. A new plugin loads on the next Playnux launch. If your store is missing, please open an issue on our GitHub."),
    },
    {
      target: '[data-tour="plugins"]',
      menu: true,
      title: t("2. Install a metadata plugin"),
      text: t("In the same Store tab, install a metadata plugin to fetch game covers, descriptions, and info automatically. Configure it later under Installed."),
    },
    {
      target: '[data-tour="plugins"]',
      menu: true,
      title: t("3. Connect a store"),
      text: t("Open Plugins, install a store from the Store list, then choose it under Installed and sign in. Then sync to load your library. Click Next when you are ready."),
    },
    {
      target: '[data-tour="add-game"]',
      menu: true,
      title: t("4. Add games manually"),
      text: t("Back on the main screen, you can also add any local game or app manually from here."),
    },
    {
      title: t("You're ready"),
      text: t("Enjoy Playnux! If you run into any problem or bug, please let us know by opening an issue on GitHub."),
    },
  ];
}

function createNodes(): Nodes {
  const root = document.createElement("div");
  root.id = "onboarding";
  root.className = "onboarding";
  root.hidden = true;
  root.setAttribute("aria-hidden", "true");

  const shade = document.createElement("div");
  shade.className = "onboarding-shade";

  const spotlight = document.createElement("div");
  spotlight.className = "onboarding-spotlight";

  const card = document.createElement("article");
  card.className = "onboarding-card";
  card.setAttribute("role", "dialog");
  card.setAttribute("aria-modal", "true");
  card.setAttribute("aria-labelledby", "onboarding-title");
  card.setAttribute("aria-describedby", "onboarding-text");
  card.tabIndex = -1;

  const arrow = document.createElement("div");
  arrow.className = "onboarding-arrow";
  arrow.setAttribute("aria-hidden", "true");

  const stepLabel = document.createElement("span");
  stepLabel.className = "onboarding-step";

  const title = document.createElement("h2");
  title.id = "onboarding-title";

  const text = document.createElement("p");
  text.id = "onboarding-text";

  const actions = document.createElement("div");
  actions.className = "onboarding-ctas";

  const footer = document.createElement("div");
  footer.className = "onboarding-actions";

  const skip = document.createElement("button");
  skip.type = "button";
  skip.className = "ghost-button onboarding-skip";
  skip.textContent = t("Skip");

  const navigation = document.createElement("div");
  navigation.className = "onboarding-navigation";

  const previous = document.createElement("button");
  previous.type = "button";
  previous.className = "ghost-button";
  previous.textContent = t("Back");

  const next = document.createElement("button");
  next.type = "button";
  next.className = "primary-button";
  next.textContent = t("Next");

  navigation.append(previous, next);
  footer.append(skip, navigation);
  card.append(arrow, stepLabel, title, text, actions, footer);
  root.append(shade, spotlight, card);
  document.body.append(root);

  return { root, shade, spotlight, card, arrow, stepLabel, title, text, actions, skip, previous, next };
}

function clamp(value: number, minimum: number, maximum: number): number {
  return Math.min(Math.max(value, minimum), maximum);
}

function placementPosition(
  placement: Placement,
  target: DOMRect,
  cardWidth: number,
  cardHeight: number,
  gap: number,
): { left: number; top: number } {
  const centerX = target.left + target.width / 2;
  const centerY = target.top + target.height / 2;
  switch (placement) {
    case "right":
      return { left: target.right + gap, top: centerY - cardHeight / 2 };
    case "left":
      return { left: target.left - gap - cardWidth, top: centerY - cardHeight / 2 };
    case "below":
      return { left: centerX - cardWidth / 2, top: target.bottom + gap };
    default:
      return { left: centerX - cardWidth / 2, top: target.top - gap - cardHeight };
  }
}

function position(): void {
  if (!nodes) return;
  const step = steps[index];
  const target = step?.target ? document.querySelector<HTMLElement>(step.target) : null;
  const viewportWidth = window.innerWidth;
  const viewportHeight = window.innerHeight;

  if (!target) {
    nodes.root.classList.add("is-centered");
    nodes.shade.hidden = false;
    nodes.spotlight.style.opacity = "0";
    nodes.arrow.hidden = true;
    nodes.card.dataset.placement = "center";
    const width = nodes.card.offsetWidth;
    const height = nodes.card.offsetHeight;
    nodes.card.style.left = `${Math.max(16, (viewportWidth - width) / 2)}px`;
    nodes.card.style.top = `${Math.max(16, (viewportHeight - height) / 2)}px`;
    return;
  }

  nodes.root.classList.remove("is-centered");
  nodes.shade.hidden = false;
  nodes.spotlight.style.opacity = "1";
  nodes.arrow.hidden = false;

  const rect = target.getBoundingClientRect();
  const padding = 6;
  nodes.spotlight.style.left = `${rect.left - padding}px`;
  nodes.spotlight.style.top = `${rect.top - padding}px`;
  nodes.spotlight.style.width = `${rect.width + padding * 2}px`;
  nodes.spotlight.style.height = `${rect.height + padding * 2}px`;

  const cardWidth = nodes.card.offsetWidth;
  const cardHeight = nodes.card.offsetHeight;
  const gap = 18;
  const edge = 12;
  const order: Placement[] = ["right", "left", "below", "above"];
  let chosen: Placement = "below";
  let chosenPosition = placementPosition(chosen, rect, cardWidth, cardHeight, gap);
  let found = false;

  for (const placement of order) {
    const candidate = placementPosition(placement, rect, cardWidth, cardHeight, gap);
    if (
      candidate.left >= edge &&
      candidate.top >= edge &&
      candidate.left + cardWidth <= viewportWidth - edge &&
      candidate.top + cardHeight <= viewportHeight - edge
    ) {
      chosen = placement;
      chosenPosition = candidate;
      found = true;
      break;
    }
  }

  if (!found) {
    // No side fits: use the side with the most room and clamp to the viewport.
    // The gap still keeps the card outside the target unless the viewport is
    // smaller than the card itself.
    const space = {
      right: viewportWidth - rect.right,
      left: rect.left,
      below: viewportHeight - rect.bottom,
      above: rect.top,
    };
    chosen = order.reduce((best, side) => space[side] > space[best] ? side : best, order[0]);
    chosenPosition = placementPosition(chosen, rect, cardWidth, cardHeight, gap);
  }

  const left = clamp(chosenPosition.left, edge, Math.max(edge, viewportWidth - cardWidth - edge));
  const top = clamp(chosenPosition.top, edge, Math.max(edge, viewportHeight - cardHeight - edge));
  nodes.card.style.left = `${left}px`;
  nodes.card.style.top = `${top}px`;
  nodes.card.dataset.placement = chosen;

  const anchorX = rect.left + rect.width / 2;
  const anchorY = rect.top + rect.height / 2;
  nodes.arrow.style.left = "";
  nodes.arrow.style.right = "";
  nodes.arrow.style.top = "";
  nodes.arrow.style.bottom = "";

  if (chosen === "right") {
    nodes.arrow.style.left = "-7px";
    nodes.arrow.style.top = `${clamp(anchorY - top - 7, 16, cardHeight - 30)}px`;
  } else if (chosen === "left") {
    nodes.arrow.style.right = "-7px";
    nodes.arrow.style.top = `${clamp(anchorY - top - 7, 16, cardHeight - 30)}px`;
  } else if (chosen === "below") {
    nodes.arrow.style.top = "-7px";
    nodes.arrow.style.left = `${clamp(anchorX - left - 7, 16, cardWidth - 30)}px`;
  } else {
    nodes.arrow.style.bottom = "-7px";
    nodes.arrow.style.left = `${clamp(anchorX - left - 7, 16, cardWidth - 30)}px`;
  }
}

function render(): void {
  if (!nodes) return;
  const step = steps[index];
  nodes.stepLabel.textContent = t("Step {0} of {1}", index + 1, steps.length);
  nodes.title.textContent = step.title;
  nodes.text.textContent = step.text;
  nodes.previous.disabled = index === 0;
  nodes.next.textContent = index === steps.length - 1 ? t("Finish") : t("Next");
  nodes.skip.textContent = t("Skip");

  nodes.actions.replaceChildren();
  for (const action of step.actions ?? []) {
    const control = document.createElement("button");
    control.type = "button";
    control.className = "ghost-button";
    control.textContent = action.label;
    control.addEventListener("click", (event) => {
      event.stopPropagation();
      const selector = action.selector;
      finish();
      document.querySelector<HTMLElement>(selector)?.click();
    });
    nodes.actions.append(control);
  }
  nodes.actions.hidden = !(step.actions?.length);

  if (step.menu) openMenu();
  else closeMenu();
  // Wait for the menu geometry before placing the spotlight.
  requestAnimationFrame(() => requestAnimationFrame(position));
}

function finish(): void {
  if (!active || !nodes) return;
  active = false;
  closeMenu();
  nodes.root.hidden = true;
  nodes.root.setAttribute("aria-hidden", "true");
  document.removeEventListener("keydown", onKeyDown);
  window.removeEventListener("resize", position);
  previousFocus?.focus?.();
  previousFocus = null;
  void Host.AddPreferences({ onboarding: { completed: true } }).catch(() => undefined);
}

function next(): void {
  if (index >= steps.length - 1) {
    finish();
    return;
  }
  index += 1;
  render();
}

function previous(): void {
  if (index === 0) return;
  index -= 1;
  render();
}

function onKeyDown(event: KeyboardEvent): void {
  if (!active) return;
  if (event.key === "Escape") {
    event.preventDefault();
    finish();
  } else if (event.key === "ArrowRight") {
    event.preventDefault();
    next();
  } else if (event.key === "ArrowLeft") {
    event.preventDefault();
    previous();
  }
}

function bindNodeEvents(): void {
  if (bound || !nodes) return;
  bound = true;
  // Keep the system menu open while the tour points at one of its items.
  nodes.card.addEventListener("click", (event) => event.stopPropagation());
  nodes.skip.addEventListener("click", (event) => { event.stopPropagation(); finish(); });
  nodes.previous.addEventListener("click", (event) => { event.stopPropagation(); previous(); });
  nodes.next.addEventListener("click", (event) => { event.stopPropagation(); next(); });
  nodes.card.addEventListener("keydown", (event) => {
    if (event.key !== "Tab") return;
    const focusable = [nodes!.skip, nodes!.previous, nodes!.next].filter((button) => !button.disabled);
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    } else if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    }
  });
}

export function startOnboarding(): void {
  if (active) return;
  nodes ??= createNodes();
  bindNodeEvents();
  steps = buildSteps();
  index = 0;
  active = true;
  previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  nodes.root.hidden = false;
  nodes.root.setAttribute("aria-hidden", "false");
  document.addEventListener("keydown", onKeyDown);
  window.addEventListener("resize", position);
  render();
  requestAnimationFrame(() => nodes?.card.focus());
}

function showLanguagePrompt(): void {
  const dialog = document.createElement("dialog");
  dialog.className = "language-prompt";
  dialog.setAttribute("aria-labelledby", "language-prompt-title");

  const title = document.createElement("h2");
  title.id = "language-prompt-title";
  title.textContent = "Choose your language";

  const text = document.createElement("p");
  text.textContent = "Playnux will use this language for the interface. You can change it later in Settings.";

  const choices = document.createElement("div");
  choices.className = "language-prompt-choices";

  const choose = async (value: "en" | "pt-BR"): Promise<void> => {
    localStorage.setItem(languageKey, value);
    const reloadLocally = value === language;
    try {
      await Host.AddPreferences({ general: { language: value } });
    } catch {
      // Keep the local choice even if persistence fails.
    }
    // A different language reloads from the preferences:changed event.
    if (reloadLocally) location.reload();
  };

  const english = document.createElement("button");
  english.type = "button";
  english.className = "primary-button";
  english.textContent = "English";
  english.addEventListener("click", () => void choose("en"));

  const portuguese = document.createElement("button");
  portuguese.type = "button";
  portuguese.className = "ghost-button";
  portuguese.textContent = "Português (Brasil)";
  portuguese.addEventListener("click", () => void choose("pt-BR"));

  choices.append(english, portuguese);
  dialog.append(title, text, choices);
  dialog.addEventListener("cancel", (event) => event.preventDefault());
  document.body.append(dialog);
  dialog.showModal();
  english.focus();
}

export async function setupOnboarding(): Promise<void> {
  let completed = true;
  let languageChosen = "";
  try {
    const preferences = await Host.GetPreferences("");
    completed = preferences?.onboarding?.completed ?? false;
    languageChosen = preferences?.general?.language ?? "";
  } catch {
    return;
  }
  if (!languageChosen) {
    showLanguagePrompt();
    return;
  }
  if (completed) return;
  startOnboarding();
}

// Allows reopening without going through the first-run flow.
export function replayOnboarding(): void {
  startOnboarding();
}
