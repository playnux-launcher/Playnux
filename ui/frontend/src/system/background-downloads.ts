export interface DownloadProgress {
  active: boolean;
  label: string;
  item: string;
  total: number;
  finished: number;
  failures: number;
  error?: string;
}

/** System owns queue execution; themes receive only the display snapshot. */
export function createBackgroundDownloads(
  errorMessage: (error: unknown) => string,
  onProgress: (progress: DownloadProgress) => void = () => undefined,
) {
  let queue = Promise.resolve();
  let batches = 0;
  let total = 0;
  let finished = 0;
  let failures = 0;
  let latestError = "";
  let active = "";
  let activeItem = "";

  function publish(): void {
    onProgress({
      active: batches > 0,
      label: active,
      item: activeItem,
      total,
      finished,
      failures,
      ...(latestError ? { error: latestError } : {}),
    });
  }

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
        active = label;
      }
      batches++;
      total += items.length;
      publish();
      queue = queue.then(async () => {
        const results: Result[] = [];
        active = label;
        publish();
        for (const item of items) {
          activeItem = itemName(item);
          publish();
          try {
            results.push(await download(item));
          } catch (error) {
            failures++;
            latestError = errorMessage(error);
          }
          finished++;
          activeItem = "";
          publish();
        }
        try {
          if (results.length) await apply(results);
        } catch (error) {
          failures++;
          latestError = errorMessage(error);
        }
        batches--;
        activeItem = "";
        publish();
      });
    },
  };
}
