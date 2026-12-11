/**
 * Controller and keyboard glyphs.
 *
 * The runtime draws the four face buttons, the shoulder buttons, and the
 * keyboard icon; the theme only says which scheme it wants and where the glyph
 * goes. Colors come from `--pn-pad-*` tokens so a skin restyles them in CSS.
 */

export type ControllerScheme = "xbox" | "playstation";

/** Logical buttons: a theme says what the button means, not which letter it
 *  carries. The scheme decides the drawn symbol. */
export type GlyphButton = "accept" | "back" | "options" | "view";

export interface HintItem {
  button: GlyphButton;
  label: string;
}

let currentScheme: ControllerScheme = "xbox";

export function scheme(): ControllerScheme {
  return currentScheme;
}

export function setScheme(next: string | null | undefined): ControllerScheme {
  currentScheme = next === "playstation" ? "playstation" : "xbox";
  // A skin can branch its `--pn-pad-*` tokens on the scheme without listening
  // to JavaScript itself.
  document.documentElement.dataset.padScheme = currentScheme;
  return currentScheme;
}

const SVG_NS = "http://www.w3.org/2000/svg";

function svg(markup: string, className: string): SVGElement {
  const template = document.createElement("template");
  template.innerHTML = `<svg xmlns="${SVG_NS}" class="${className}" viewBox="0 0 24 24" aria-hidden="true">${markup}</svg>`;
  return template.content.firstElementChild as SVGElement;
}

function face(draw: string, color: string): string {
  return `<circle cx="12" cy="12" r="10" fill="var(--pn-pad-face, #171a21)" stroke="var(${color}, #dfe3e6)" stroke-width="1.8"/>${draw}`;
}

/** padIcon returns the face button for a logical button in a scheme. */
export function padIcon(button: GlyphButton, style: ControllerScheme = currentScheme): SVGElement {
  if (style === "playstation") {
    switch (button) {
      // Cross
      case "accept":
        return svg(face('<path d="M8.5 8.5l7 7M15.5 8.5l-7 7" fill="none" stroke="var(--pn-pad-accept, #5c9ce6)" stroke-width="2" stroke-linecap="round"/>', "--pn-pad-accept"), "pn-pad-svg");
      // Circle
      case "back":
        return svg(face('<circle cx="12" cy="12" r="4.2" fill="none" stroke="var(--pn-pad-back, #e35b66)" stroke-width="2"/>', "--pn-pad-back"), "pn-pad-svg");
      // Square
      case "options":
        return svg(face('<rect x="8.2" y="8.2" width="7.6" height="7.6" rx="1" fill="none" stroke="var(--pn-pad-options, #e08fc0)" stroke-width="1.9"/>', "--pn-pad-options"), "pn-pad-svg");
      // Triangle
      default:
        return svg(face('<path d="M12 7.2l4.6 8.6H7.4z" fill="none" stroke="var(--pn-pad-view, #5fd0a0)" stroke-width="1.9" stroke-linejoin="round"/>', "--pn-pad-view"), "pn-pad-svg");
    }
  }
  switch (button) {
    case "accept":
      return svg(face('<path d="M8.5 16.5L12 7.5l3.5 9M9.7 13.8h4.6" fill="none" stroke="var(--pn-pad-accept, #59bf40)" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>', "--pn-pad-accept"), "pn-pad-svg");
    case "back":
      return svg(face('<path d="M9.5 7.5h3.2a2.2 2.2 0 0 1 0 4.4H9.5zm0 4.4h3.5a2.3 2.3 0 0 1 0 4.6H9.5z" fill="none" stroke="var(--pn-pad-back, #e35b66)" stroke-width="1.8" stroke-linejoin="round"/>', "--pn-pad-back"), "pn-pad-svg");
    case "options":
      return svg(face('<path d="M8.8 8.5l6.4 7M15.2 8.5l-6.4 7" fill="none" stroke="var(--pn-pad-options, #5c9ce6)" stroke-width="2" stroke-linecap="round"/>', "--pn-pad-options"), "pn-pad-svg");
    default:
      return svg(face('<path d="M9 8.2l3 4 3-4M12 12.2v4.4" fill="none" stroke="var(--pn-pad-view, #e6c25c)" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"/>', "--pn-pad-view"), "pn-pad-svg");
  }
}

/** shoulderIcon draws LB/RB (Xbox) or L1/R1 (PlayStation). */
export function shoulderIcon(side: "left" | "right", style: ControllerScheme = currentScheme): SVGElement {
  const label = style === "playstation" ? (side === "left" ? "L1" : "R1") : (side === "left" ? "LB" : "RB");
  const node = svg(
    `<rect x="1" y="1" width="22" height="22" rx="5" fill="var(--pn-pad-face, #171a21)"/>` +
    `<text x="12" y="15" text-anchor="middle" fill="var(--pn-pad-glyph, #f4f5f6)" font-size="8.5" font-weight="700" font-family="sans-serif">${label}</text>`,
    "pn-shoulder-svg",
  );
  node.setAttribute("role", "img");
  node.setAttribute("aria-label", label);
  return node;
}

/** keyboardIcon is the on-screen keyboard marker used by hint rows. */
export function keyboardIcon(): SVGElement {
  return svg(
    '<path d="M3 6h18v12H3zM6 9h1m3 0h1m3 0h1m3 0h1M6 12h1m3 0h1m3 0h1m3 0h1M8 15h8"/>',
    "pn-keyboard-icon",
  );
}

/** render fills a hint container with glyph + label pairs. */
export function render(container: Element | null, items: HintItem[]): void {
  if (!container) return;
  container.replaceChildren(...items.map(({ button, label }) => {
    const item = document.createElement("span");
    item.className = "pn-hint";
    item.append(padIcon(button), document.createTextNode(` ${label}`));
    return item;
  }));
}

/**
 * fill replaces every `[data-pn-icon]` placeholder inside a root. `button` is a
 * logical button, `shoulder` a side, and `keyboard` the keyboard marker.
 */
export function fill(root: ParentNode = document): void {
  root.querySelectorAll<HTMLElement>("[data-pn-icon]").forEach((node) => {
    const kind = node.dataset.pnIcon;
    if (kind === "keyboard") node.replaceChildren(keyboardIcon());
    else if (kind === "left" || kind === "right") node.replaceChildren(shoulderIcon(kind));
    else node.replaceChildren(padIcon(kind as GlyphButton));
  });
  root.querySelectorAll<HTMLElement>("[data-pn-key-hint]").forEach((node) => {
    const type = node.dataset.pnKeyHint ?? "";
    node.textContent = currentScheme === "playstation"
      ? ({ leftTrigger: "L2", leftStick: "L3", rightTrigger: "R2" } as Record<string, string>)[type] || ""
      : ({ leftTrigger: "LT", leftStick: "LS", rightTrigger: "RT" } as Record<string, string>)[type] || "";
  });
}
