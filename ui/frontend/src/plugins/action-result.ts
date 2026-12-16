/** Shared readers for structured JSON results returned by plugin actions. */
export interface ActionOption {
  id: string;
  title: string;
  thumbnail?: string;
  value?: unknown;
}

export function actionMessage(result: unknown, fallback: string): string {
  if (typeof result === "string" && result) return result;
  if (result && typeof result === "object" && !Array.isArray(result)) {
    const record = result as Record<string, unknown>;
    for (const key of ["message", "status"]) {
      if (typeof record[key] === "string" && record[key]) return record[key] as string;
    }
  }
  return fallback;
}

export function actionOptions(result: unknown): ActionOption[] {
  const list = Array.isArray(result)
    ? result
    : result && typeof result === "object" && Array.isArray((result as { options?: unknown }).options)
      ? (result as { options: unknown[] }).options
      : [];
  return list.flatMap((item) => {
    if (!item || typeof item !== "object") return [];
    const option = item as Record<string, unknown>;
    const id = typeof option.id === "string" ? option.id
      : typeof option.value === "string" ? option.value : "";
    if (!id) return [];
    const title = typeof option.title === "string" ? option.title
      : typeof option.label === "string" ? option.label : id;
    const thumbnail = typeof option.thumbnail === "string" ? option.thumbnail
      : typeof option.thumbnailUrl === "string" ? option.thumbnailUrl : undefined;
    return [{ id, title, thumbnail, value: option.value }];
  });
}

export function actionURL(result: unknown): string {
  const raw = typeof result === "string"
    ? result
    : result && typeof result === "object" && typeof (result as { url?: unknown }).url === "string"
      ? (result as { url: string }).url
      : "";
  if (!raw) return "";
  try {
    const protocol = new URL(raw).protocol;
    return protocol === "steam:" || protocol === "https:" || protocol === "http:" ? raw : "";
  } catch {
    return "";
  }
}
