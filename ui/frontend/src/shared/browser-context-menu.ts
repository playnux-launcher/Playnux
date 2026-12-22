/**
 * Hide the WebView's browser navigation menu in System, themes and plugin pages.
 *
 * Playnux owns every game context menu through System actions. Browser entries
 * such as Reload, Back, Open in new frame and Inspect must never appear, not
 * even inside editable fields; keyboard editing and custom HTML menus remain.
 */
export function hideBrowserContextMenu(target: Document = document): void {
  target.addEventListener("contextmenu", (event) => {
    event.preventDefault();
  }, { capture: true });
}
