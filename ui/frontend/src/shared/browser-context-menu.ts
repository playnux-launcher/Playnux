/** Hide WebView's browser navigation menu in System and sandboxed pages. */
export function hideBrowserContextMenu(target: Document = document): void {
  target.addEventListener("contextmenu", (event) => {
    const node = event.target;
    // Keep the usual text-editing menu inside form fields. Everywhere else,
    // native WebView entries such as Back, Reload and Open in new frame are
    // not part of the Playnux UI.
    if (node instanceof Element && node.closest("input, textarea, [contenteditable='true']")) return;
    event.preventDefault();
  }, { capture: true });
}
