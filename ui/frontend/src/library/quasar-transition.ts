/**
 * List → Big Picture transition.
 *
 * This is the quasar intro from the design mock, ported to the app: a
 * Keplerian accretion disc with relativistic beaming, a gravitational lens
 * ring, a photon ring, and jets, while the camera dives at the horizon. The
 * disc brightens to white — the white flash is the cut — and the flash fades
 * onto the screen that replaced the library.
 *
 * The caller opens the next screen at `peak`; `done` resolves when the overlay
 * is transparent again and can be removed.
 */

const TAU = Math.PI * 2;

/** Internal seconds per real second. 5 turns the 13 s mock into ~2.5 s. */
const SPEED = 5;
/** The canvas is cleared from here on: only the white flash remains. */
const DRAW_END = 10.2;
/** Full white. The screen swap happens here. */
const PEAK = 10;
/** The white has faded out. */
const END = 12.6;

function smooth(value: number): number {
  const x = Math.min(1, Math.max(0, value));
  return x * x * (3 - 2 * x);
}

function gauss(): number {
  return Math.random() + Math.random() + Math.random() - 1.5;
}

/** Units: horizon = 1, photon sphere = 2.6, disc from 3.6 to 11. */
const RS = 2.6;
const RIN = 3.6;
const ROUT = 11;
const PARTICLES = 4500;
const JETS = 280;
const STARS = 90;
const TILT = -0.489;
const COS_TILT = Math.cos(TILT);
const SIN_TILT = Math.sin(TILT);

interface Particle {
  r: number;
  a: number;
  w: number;
  h: number;
  s: number;
  u: number;
  b: number;
  heat: number;
}

let cached: Particle[] | null = null;

function particles(): Particle[] {
  if (cached) return cached;
  cached = Array.from({ length: PARTICLES }, () => {
    const r = RIN * Math.pow(ROUT / RIN, Math.pow(Math.random(), 1.25));
    return {
      r,
      a: Math.random() * TAU,
      w: 8 * Math.pow(r, -1.5),
      h: gauss() * 0.045 * r,
      s: 0.6 + Math.random() * 0.9,
      u: Math.random(),
      b: Math.min(0.6, Math.sqrt(0.5 / (r - 1.3))),
      heat: Math.pow(RIN / r, 0.55),
    };
  });
  return cached;
}

export interface QuasarTransition {
  /** Resolves at full white: the moment the next screen must already be there. */
  peak: Promise<void>;
  /** Resolves after the white has faded out. */
  done: Promise<void>;
  /** Stops the animation and removes the overlay nodes. */
  dispose(): void;
}

export function playQuasar(host: HTMLElement, speed = SPEED): QuasarTransition {
  const canvas = document.createElement("canvas");
  canvas.className = "quasar-canvas";
  const flash = document.createElement("div");
  flash.className = "quasar-flash";
  host.append(canvas, flash);

  const context = canvas.getContext("2d");
  const discs = particles();
  const jets = Array.from({ length: JETS }, () => ({
    d: Math.random() < 0.5 ? -1 : 1,
    o: Math.random(),
    sp: 0.1 + 0.2 * Math.random(),
    x: gauss(),
    z: gauss(),
  }));
  const stars = Array.from({ length: STARS }, () => ({
    x: Math.random(),
    y: Math.random(),
    a: Math.random() * TAU,
  }));

  const sx = new Float32Array(PARTICLES);
  const sy = new Float32Array(PARTICLES);
  const size = new Float32Array(PARTICLES);
  const alpha = new Float32Array(PARTICLES);
  const cosA = new Float32Array(PARTICLES);
  const sinA = new Float32Array(PARTICLES);
  const front = new Uint8Array(PARTICLES);

  let width = 0;
  let height = 0;
  let ratio = 1;
  let frame = 0;
  let started = performance.now();
  let peakResolve: () => void = () => {};
  let doneResolve: () => void = () => {};
  const peak = new Promise<void>((resolve) => { peakResolve = resolve; });
  const done = new Promise<void>((resolve) => { doneResolve = resolve; });
  let peaked = false;
  let finished = false;

  function resize(): void {
    ratio = Math.min(1.5, window.devicePixelRatio || 1);
    width = window.innerWidth;
    height = window.innerHeight;
    canvas.width = width * ratio;
    canvas.height = height * ratio;
  }
  resize();
  window.addEventListener("resize", resize);

  function draw(t: number): void {
    if (!context) return;
    context.setTransform(ratio, 0, 0, ratio, 0, 0);
    context.clearRect(0, 0, width, height);
    if (t > DRAW_END) return;
    const cx = width / 2;
    const cy = height / 2;
    const focal = 0.75 * Math.min(width, height);
    const k = smooth((t - 0.1) / 1.2);
    const tau = Math.min(1, Math.max(0, (t - 4.2) / 5.4));
    const d0 = 22 - 2 * smooth(t / 4.2);
    const D = d0 - (d0 - 4.4) * Math.pow(tau, 1.8);
    const e = 0.347 - 0.2 * tau;
    const se = Math.sin(e);
    const ce = Math.cos(e);
    const scale = focal / D;
    const base = focal / 20;
    const lens = 1 - smooth((tau - 0.05) / 0.5);
    const glare = smooth((tau - 0.55) / 0.45);

    context.globalCompositeOperation = "source-over";
    context.globalAlpha = 0.97 * k;
    context.fillStyle = "#000";
    context.fillRect(0, 0, width, height);
    context.fillStyle = "#fff";
    for (const star of stars) {
      context.globalAlpha = 0.3 * k * (1 - tau) * (0.6 + 0.4 * Math.sin(t * 2 + star.a));
      context.fillRect(star.x * width, star.y * height, 1.2, 1.2);
    }

    context.globalCompositeOperation = "lighter";
    for (let i = 0; i < PARTICLES; i++) {
      const p = discs[i];
      const angle = p.a + p.w * t;
      const c = Math.cos(angle);
      const s = Math.sin(angle);
      const x = p.r * c;
      const z = p.r * s;
      const ry = p.h - D * se;
      const rz = z - D * ce;
      const zc = -ry * se - rz * ce;
      cosA[i] = c;
      sinA[i] = s;
      if (zc < 0.25) {
        alpha[i] = 0;
        continue;
      }
      const yc = ry * ce - rz * se;
      const kk = focal / zc;
      const beam = 1 / (1 - p.b * c * 0.97);
      const bm = Math.min(1, Math.pow(beam, 2.6) / 3.4);
      const dx = kk * x;
      const dy = -kk * yc;
      sx[i] = cx + dx * COS_TILT - dy * SIN_TILT;
      sy[i] = cy + dx * SIN_TILT + dy * COS_TILT;
      size[i] = p.s * Math.min(9, Math.max(0.8, Math.pow(kk / base, 0.6)));
      front[i] = zc >= D ? 1 : 0;
      alpha[i] = smooth((t - 0.2 - p.u * 2) / 0.9) * (0.1 + 0.9 * p.heat * bm)
        * smooth((zc - 0.25) / 1.2) * (0.85 + 0.15 * Math.random());
    }
    for (let i = 0; i < PARTICLES; i++) {
      if (front[i] && alpha[i] > 0.02) {
        context.globalAlpha = alpha[i];
        context.fillRect(sx[i], sy[i], size[i], size[i]);
      }
    }
    // Einstein ring: the far side of the disc wraps over the shadow.
    if (lens > 0.02) {
      for (let i = 0; i < PARTICLES; i++) {
        if (sinA[i] < 0 && (i & 1) && alpha[i] > 0.02) {
          const p = discs[i];
          const Rl = RS + 0.25 + (p.r - RIN) * 0.5;
          const lx = scale * cosA[i] * Rl;
          const ly = scale * -sinA[i] * Rl;
          context.globalAlpha = alpha[i] * 0.9 * lens;
          context.fillRect(cx + lx * COS_TILT + ly * SIN_TILT, cy + lx * SIN_TILT - ly * COS_TILT, p.s, p.s);
          context.globalAlpha = alpha[i] * 0.3 * lens;
          context.fillRect(cx + lx * COS_TILT - 0.9 * ly * SIN_TILT, cy + lx * SIN_TILT + 0.9 * ly * COS_TILT, p.s, p.s);
        }
      }
    }

    const shadow = RS * scale;
    context.globalCompositeOperation = "source-over";
    context.globalAlpha = 1;
    context.fillStyle = "#000";
    context.beginPath();
    context.arc(cx, cy, shadow, 0, TAU);
    context.fill();
    context.globalCompositeOperation = "lighter";
    context.strokeStyle = "#fff";
    context.beginPath();
    context.arc(cx, cy, shadow * 1.03, 0, TAU);
    context.lineWidth = 2 + glare * 20;
    context.globalAlpha = 0.1 + 0.2 * glare;
    context.stroke();
    context.lineWidth = 1.4;
    context.globalAlpha = 0.75 * smooth((t - 1.5) / 2);
    context.stroke();

    context.fillStyle = "#fff";
    for (let i = 0; i < PARTICLES; i++) {
      if (!front[i] && alpha[i] > 0.02) {
        context.globalAlpha = alpha[i];
        context.fillRect(sx[i], sy[i], size[i], size[i]);
      }
    }

    const jet = smooth((t - 1.5) / 1.5);
    for (const q of jets) {
      const phase = (t * q.sp + q.o) % 1;
      const h = 1.6 + phase * 24;
      const wd = 0.05 + 0.05 * h;
      const x = q.x * wd;
      const y = q.d * h;
      const z = q.z * wd;
      const ry = y - D * se;
      const rz = z - D * ce;
      const zc = -ry * se - rz * ce;
      if (zc < 0.25) continue;
      const kk = focal / zc;
      context.globalAlpha = Math.pow(1 - phase, 1.6) * 0.5 * jet * smooth((zc - 0.25) / 1.2);
      context.fillRect(cx + kk * x, cy - kk * (ry * ce - rz * se), 1.5, 1.5 + h * 0.05);
    }

    const glow = context.createRadialGradient(cx, cy, shadow, cx, cy, shadow * (1.6 + glare * 4));
    glow.addColorStop(0, `rgba(255,255,255,${0.12 * k + 0.6 * glare * glare})`);
    glow.addColorStop(1, "rgba(255,255,255,0)");
    context.globalAlpha = 1;
    context.fillStyle = glow;
    context.fillRect(0, 0, width, height);
  }

  function tick(now: number): void {
    const t = ((now - started) / 1000) * speed;
    draw(t);
    const white = t < 8.9 ? 0 : t < 10 ? smooth((t - 8.9) / 1.1) : 1 - smooth((t - 10) / 2.6);
    flash.style.opacity = String(white);
    if (!peaked && t >= PEAK) {
      peaked = true;
      peakResolve();
    }
    if (t < END) {
      frame = window.requestAnimationFrame(tick);
      return;
    }
    finished = true;
    doneResolve();
  }
  frame = window.requestAnimationFrame(tick);

  return {
    peak,
    done,
    dispose(): void {
      window.cancelAnimationFrame(frame);
      window.removeEventListener("resize", resize);
      if (!finished) {
        peakResolve();
        doneResolve();
      }
      canvas.remove();
      flash.remove();
    },
  };
}
