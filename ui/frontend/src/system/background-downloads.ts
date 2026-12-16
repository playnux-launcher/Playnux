import { t } from "../i18n";
export function createBackgroundDownloads(errorMessage: (error: unknown) => string) {
  const panel = document.querySelector<HTMLElement>("#background-downloads")!;
  const bar = panel.querySelector<HTMLProgressElement>("progress")!;
  const status = panel.querySelector<HTMLElement>("[role=status]")!;
  const dismiss = panel.querySelector<HTMLButtonElement>("button")!;
  let queue = Promise.resolve();
  let batches = 0;
  let total = 0;
  let finished = 0;
  let failures = 0;
  let latestError = "";
  let active = "";
  let activeItem = "";

  function render(): void {
    const running = batches > 0;
    bar.max = Math.max(total, 1);
    bar.value = finished;
    bar.hidden = total === 0;
    dismiss.hidden = running;
    const progressText = t("{0} · {1} of {2}", active || "Downloads", Math.min(finished + (activeItem ? 1 : 0), total), total);
    const text = running ? activeItem ? `${progressText} · ${activeItem}` : progressText
      : failures ? t("Downloads finished · {0} of {1} · {2} failed", finished, total, failures)
        : t("Downloads finished · {0} of {1}", finished, total);
    status.textContent = text;
    panel.title = latestError ? `${text}. ${latestError}` : text;
    panel.classList.toggle("has-errors", failures > 0);
    panel.classList.toggle("is-complete", !running);
    panel.hidden = false;
  }

  dismiss.addEventListener("click", () => { panel.hidden = true; });

  return {
    enqueue<T, Result>(
      label: string,
      items: T[],
      download: (item: T) => Promise<Result>,
      apply: (results: Result[]) => void | Promise<void>,
      itemName: (item: T) => string = () => "",
    ): void {
      if (!items.length) return;
      if (batches === 0) {
        finished = total = failures = 0;
        latestError = "";
      }
      batches++;
      total += items.length;
      render();
      queue = queue.then(async () => {
        const results: Result[] = [];
        active = label;
        for (const item of items) {
          activeItem = itemName(item);
          render();
          try {
            results.push(await download(item));
          } catch (error) {
            failures++;
            latestError = errorMessage(error);
          }
          finished++;
          activeItem = "";
          if (finished < total) render();
        }
        try {
          if (results.length) await apply(results);
        } catch (error) {
          failures++;
          latestError = errorMessage(error);
        }
        batches--;
        active = "";
        activeItem = "";
        render();
      });
    },
  };
}
