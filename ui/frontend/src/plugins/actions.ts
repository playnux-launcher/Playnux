import * as Host from "../../bindings/github.com/playnux/ui/host/host.js";
import type { Manifest } from "../../bindings/github.com/playnux/core/plugins/api/models.js";

/** Returns the declared action ID of one type, or throws when the plugin has none. */
export function actionForType(manifest: Manifest | null | undefined, type: string): string {
  const action = (manifest?.actions ?? []).find((item) => item.type === type);
  if (!action) {
    throw new Error(`The plugin does not declare a "${type}" action.`);
  }
  return action.id;
}

/** RawMessage results may arrive as a JSON string; both shapes are accepted. */
export function parseActionResult<T>(result: unknown): T {
  if (typeof result === "string") return JSON.parse(result) as T;
  return result as T;
}

export async function run<T>(actionID: string, args: unknown = {}): Promise<T> {
  return parseActionResult<T>(await Host.Run(actionID, args));
}
