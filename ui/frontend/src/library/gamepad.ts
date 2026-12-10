/**
 * Gamepad reading for Big Picture.
 *
 * The browser exposes one standard mapping, and this module turns it into named
 * buttons with a dead zone on the sticks. It keeps no state: the caller stores
 * the previous snapshot and compares, which is how edge-triggered navigation
 * stays in one place.
 */

export interface PadState {
  left: boolean;
  right: boolean;
  up: boolean;
  down: boolean;
  a: boolean;
  b: boolean;
  x: boolean;
  y: boolean;
  previousPage: boolean;
  nextPage: boolean;
}

export const EMPTY_PAD: PadState = {
  left: false,
  right: false,
  up: false,
  down: false,
  a: false,
  b: false,
  x: false,
  y: false,
  previousPage: false,
  nextPage: false,
};

const DEAD_ZONE = 0.55;

/** Snapshot of the first connected pad; all-false when there is none. */
export function readPad(): PadState {
  if (typeof navigator.getGamepads !== "function") {
    return { ...EMPTY_PAD };
  }
  let pad: Gamepad | null = null;
  try {
    pad = Array.from(navigator.getGamepads()).find((candidate) => candidate !== null) || null;
  } catch {
    return { ...EMPTY_PAD };
  }
  if (!pad) {
    return { ...EMPTY_PAD };
  }
  const pressed = (button: number): boolean => Boolean(pad?.buttons[button]?.pressed);
  const axis = (value: number | undefined): number => value || 0;
  return {
    left: pressed(14) || axis(pad.axes[0]) < -DEAD_ZONE,
    right: pressed(15) || axis(pad.axes[0]) > DEAD_ZONE,
    up: pressed(12) || axis(pad.axes[1]) < -DEAD_ZONE,
    down: pressed(13) || axis(pad.axes[1]) > DEAD_ZONE,
    a: pressed(0),
    b: pressed(1),
    x: pressed(2),
    y: pressed(3),
    previousPage: pressed(4),
    nextPage: pressed(5),
  };
}
