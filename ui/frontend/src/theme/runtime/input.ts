/**
 * Shared input for themes and the native Big Picture.
 *
 * Gamepad buttons and the keyboard are normalized into the same action names,
 * so a screen writes one navigation handler instead of two. Edge detection and
 * key repeat live here; the caller only reacts to actions.
 *
 * The default mapping is the standard browser gamepad layout (W3C "standard"
 * mapping): 0=A, 1=B, 2=X, 3=Y, 4=LB, 5=RB, 6=LT, 7=RT, 9=Menu, 10=LS,
 * 12-15=d-pad, axes 0/1=left stick.
 */

export type InputAction =
  | "left"
  | "right"
  | "up"
  | "down"
  | "accept"
  | "back"
  | "cancel"
  | "menu"
  | "view"
  | "options"
  | "leftShoulder"
  | "rightShoulder"
  | "leftTrigger"
  | "rightTrigger"
  | "leftStick";

export interface PadSnapshot {
  left: boolean;
  right: boolean;
  up: boolean;
  down: boolean;
  a: boolean;
  b: boolean;
  x: boolean;
  y: boolean;
  menu: boolean;
  leftShoulder: boolean;
  rightShoulder: boolean;
  leftTrigger: boolean;
  rightTrigger: boolean;
  leftStick: boolean;
}

export const EMPTY_PAD: PadSnapshot = {
  left: false,
  right: false,
  up: false,
  down: false,
  a: false,
  b: false,
  x: false,
  y: false,
  menu: false,
  leftShoulder: false,
  rightShoulder: false,
  leftTrigger: false,
  rightTrigger: false,
  leftStick: false,
};

export const DEAD_ZONE = 0.55;

/** Button indexes of the standard mapping. Override one to support a pad that
 *  reports a different layout. */
export interface PadBindings {
  accept: number;
  back: number;
  options: number;
  view: number;
  leftShoulder: number;
  rightShoulder: number;
  leftTrigger: number;
  rightTrigger: number;
  menu: number[];
  leftStick: number;
  dpadUp: number;
  dpadDown: number;
  dpadLeft: number;
  dpadRight: number;
  axes: [number, number];
}

export const STANDARD_BINDINGS: PadBindings = {
  accept: 0,
  back: 1,
  options: 2,
  view: 3,
  leftShoulder: 4,
  rightShoulder: 5,
  leftTrigger: 6,
  rightTrigger: 7,
  menu: [9, 16],
  leftStick: 10,
  dpadUp: 12,
  dpadDown: 13,
  dpadLeft: 14,
  dpadRight: 15,
  axes: [0, 1],
};

/** readPad snapshots the first connected pad; all-false when there is none. */
export function readPad(bindings: PadBindings = STANDARD_BINDINGS): PadSnapshot {
  if (typeof navigator.getGamepads !== "function") return { ...EMPTY_PAD };
  let pad: Gamepad | null = null;
  try {
    pad = Array.from(navigator.getGamepads()).find((candidate) => candidate !== null) || null;
  } catch {
    return { ...EMPTY_PAD };
  }
  if (!pad) return { ...EMPTY_PAD };
  const pressed = (index: number): boolean => Boolean(pad?.buttons[index]?.pressed);
  const axis = (index: number): number => Number(pad?.axes[index]) || 0;
  const [xAxis, yAxis] = bindings.axes;
  return {
    left: pressed(bindings.dpadLeft) || axis(xAxis) < -DEAD_ZONE,
    right: pressed(bindings.dpadRight) || axis(xAxis) > DEAD_ZONE,
    up: pressed(bindings.dpadUp) || axis(yAxis) < -DEAD_ZONE,
    down: pressed(bindings.dpadDown) || axis(yAxis) > DEAD_ZONE,
    a: pressed(bindings.accept),
    b: pressed(bindings.back),
    x: pressed(bindings.options),
    y: pressed(bindings.view),
    menu: bindings.menu.some((index) => pressed(index)),
    leftShoulder: pressed(bindings.leftShoulder),
    rightShoulder: pressed(bindings.rightShoulder),
    leftTrigger: pressed(bindings.leftTrigger),
    rightTrigger: pressed(bindings.rightTrigger),
    leftStick: pressed(bindings.leftStick),
  };
}

/** actionsOf maps a raw snapshot to the semantic action list. */
export function actionsOf(pad: PadSnapshot): InputAction[] {
  const actions: InputAction[] = [];
  if (pad.left) actions.push("left");
  if (pad.right) actions.push("right");
  if (pad.up) actions.push("up");
  if (pad.down) actions.push("down");
  if (pad.a) actions.push("accept");
  if (pad.b) actions.push("back");
  if (pad.x) actions.push("options");
  if (pad.y) actions.push("view");
  if (pad.menu) actions.push("menu");
  if (pad.leftShoulder) actions.push("leftShoulder");
  if (pad.rightShoulder) actions.push("rightShoulder");
  if (pad.leftTrigger) actions.push("leftTrigger");
  if (pad.rightTrigger) actions.push("rightTrigger");
  if (pad.leftStick) actions.push("leftStick");
  return actions;
}

/** Default keyboard mapping. Keys are `KeyboardEvent.key` values. */
export const DEFAULT_KEYS: Record<string, InputAction> = {
  ArrowLeft: "left",
  ArrowRight: "right",
  ArrowUp: "up",
  ArrowDown: "down",
  Enter: "accept",
  " ": "accept",
  // Escape leaves the surface; Backspace goes back one level, like B.
  Escape: "cancel",
  Backspace: "back",
  x: "options",
  X: "options",
  y: "view",
  Y: "view",
  m: "menu",
  M: "menu",
  "[": "leftShoulder",
  "]": "rightShoulder",
};

const REPEATABLE: InputAction[] = ["left", "right", "up", "down"];

export interface InputOptions {
  /** When it returns false the poller keeps reading but emits nothing, so a
   *  closed overlay cannot act on a stale press. */
  isActive?(): boolean;
  /** Edge-triggered action: one call per press. */
  onAction?(action: InputAction): void;
  /** Fired while a direction stays held, after `repeatDelay`. */
  onRepeat?(action: InputAction): void;
  repeatDelay?: number;
  repeatInterval?: number;
  pollMs?: number;
  keyboard?: boolean;
  gamepad?: boolean;
  keys?: Record<string, InputAction>;
  bindings?: PadBindings;
}

export interface InputHandle {
  stop(): void;
  /** poll runs one edge-detection pass; the interval calls it automatically. */
  poll(): void;
  snapshot(): PadSnapshot;
}

function isTypingTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  if (target.isContentEditable) return true;
  return target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.tagName === "SELECT";
}

/** createInput starts the merged gamepad/keyboard poller. */
export function createInput(options: InputOptions = {}): InputHandle {
  const keys = options.keys ?? DEFAULT_KEYS;
  const heldKeys = new Map<string, InputAction>();
  let previous = new Set<InputAction>();
  let repeatAction: InputAction | null = null;
  let repeatAt = 0;
  const repeatDelay = options.repeatDelay ?? 320;
  const repeatInterval = options.repeatInterval ?? 110;
  let snapshot: PadSnapshot = { ...EMPTY_PAD };

  const onKeyDown = (event: KeyboardEvent): void => {
    if (event.repeat || isTypingTarget(event.target)) return;
    const action = keys[event.key];
    if (!action) return;
    const keyID = event.code || event.key;
    if (heldKeys.has(keyID)) return;
    const alreadyHeld = [...heldKeys.values()].includes(action);
    heldKeys.set(keyID, action);
    if (alreadyHeld || (options.isActive && !options.isActive())) return;

    // Keyboard taps can begin and end between gamepad poll ticks. Emit their
    // first edge from keydown, then consume that edge in the next poll.
    const padHasAction = actionsOf(snapshot).includes(action);
    if (!padHasAction) {
      options.onAction?.(action);
      previous.add(action);
      if (options.onRepeat && REPEATABLE.includes(action)) {
        repeatAction = action;
        repeatAt = performance.now() + repeatDelay;
      }
    }
  };
  const onKeyUp = (event: KeyboardEvent): void => {
    const keyID = event.code || event.key;
    const action = heldKeys.get(keyID) ?? keys[event.key];
    heldKeys.delete(keyID);
    if (action && [...heldKeys.values()].includes(action)) return;
    if (action && !actionsOf(snapshot).includes(action)) previous.delete(action);
    if (action === repeatAction && !actionsOf(snapshot).includes(action)) repeatAction = null;
  };
  // A window that loses focus would otherwise keep the last key held forever.
  const onBlur = (): void => {
    for (const action of heldKeys.values()) {
      if (!actionsOf(snapshot).includes(action)) previous.delete(action);
    }
    heldKeys.clear();
    repeatAction = null;
  };

  if (options.keyboard !== false) {
    document.addEventListener("keydown", onKeyDown);
    document.addEventListener("keyup", onKeyUp);
    window.addEventListener("blur", onBlur);
  }

  function poll(): void {
    const pad = options.gamepad === false ? { ...EMPTY_PAD } : readPad(options.bindings);
    snapshot = pad;
    const current = new Set(actionsOf(pad));
    for (const action of heldKeys.values()) current.add(action);
    const active = options.isActive ? options.isActive() : true;
    const now = performance.now();

    if (!active) {
      previous = current;
      repeatAction = null;
      return;
    }

    for (const action of current) {
      if (!previous.has(action)) {
        options.onAction?.(action);
        if (options.onRepeat && REPEATABLE.includes(action)) {
          repeatAction = action;
          repeatAt = now + repeatDelay;
        }
      }
    }
    // A new direction, or no direction, restarts the repeat window.
    if (repeatAction !== null && !current.has(repeatAction)) {
      repeatAction = null;
    }
    if (repeatAction !== null && now >= repeatAt) {
      options.onRepeat?.(repeatAction);
      repeatAt = now + repeatInterval;
    }
    previous = current;
  }

  const timer = window.setInterval(poll, options.pollMs ?? 50);

  return {
    poll,
    snapshot: () => ({ ...snapshot }),
    stop() {
      window.clearInterval(timer);
      document.removeEventListener("keydown", onKeyDown);
      document.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("blur", onBlur);
    },
  };
}

/** bindKeys maps one action to a key, for themes that want a different map. */
export function bindKeys(overrides: Record<string, InputAction>): Record<string, InputAction> {
  return { ...DEFAULT_KEYS, ...overrides };
}
