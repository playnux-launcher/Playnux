import type { PluginInfo } from "../../../bindings/github.com/playnux/core/api/system/models.js";
import type { StoreInfo } from "../../../bindings/github.com/playnux/core/api/system/models.js";

/** Store status is attached to each store manifest by Core.GetPlugins. */
export function storeInfosFromPlugins(infos: PluginInfo[]): StoreInfo[] {
  return infos.flatMap((info) => info.kind === "store" && info.store ? [info.store] : []);
}
