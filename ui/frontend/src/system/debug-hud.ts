import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import { byId } from "../components/ui";

export function setupDebugHUD(): void {
  const panel = byId<HTMLElement>("debug-hud");
  const cpu = byId<HTMLElement>("debug-cpu");
  const memory = byId<HTMLElement>("debug-memory");
  const fps = byId<HTMLElement>("debug-fps");
  const close = byId<HTMLButtonElement>("debug-hud-close");
  let frame = 0;
  let poll = 0;
  let frameCount = 0;
  let fpsStart = 0;

  const stop = () => {
    if (frame) cancelAnimationFrame(frame);
    if (poll) window.clearInterval(poll);
    frame = 0;
    poll = 0;
  };
  const sampleFPS = (now: number) => {
    if (panel.hidden) return;
    frameCount++;
    if (now - fpsStart >= 1000) {
      fps.textContent = String(Math.round(frameCount * 1000 / Math.max(1, now - fpsStart)));
      frameCount = 0;
      fpsStart = now;
    }
    frame = requestAnimationFrame(sampleFPS);
  };
  const sampleProcess = async () => {
    try {
      const sample = await Host.GetProcessMetrics();
      cpu.textContent = sample.available ? `${sample.cpuPercent.toFixed(0)}%` : "—";
      memory.textContent = sample.available ? `${(sample.memoryBytes / 1048576).toFixed(0)} MiB` : "—";
    } catch {
      cpu.textContent = "—";
      memory.textContent = "—";
    }
  };
  const setOpen = (open: boolean) => {
    panel.hidden = !open;
    stop();
    if (!open) return;
    frameCount = 0;
    fpsStart = performance.now();
    frame = requestAnimationFrame(sampleFPS);
    void sampleProcess();
    poll = window.setInterval(() => void sampleProcess(), 1000);
  };

  window.addEventListener("keydown", (event) => {
    if (event.code !== "KeyD" || !event.ctrlKey || !event.shiftKey || event.repeat) return;
    event.preventDefault();
    setOpen(panel.hidden);
  });
  close.addEventListener("click", () => setOpen(false));
}
