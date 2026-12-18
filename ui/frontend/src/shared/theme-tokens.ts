/**
 * Reads the active Playnux theme's CSS custom properties from the main
 * document so an isolated frame can apply the same tokens.
 */
export function collectThemeTokens(): Record<string, string> {
  const styles = getComputedStyle(document.documentElement);
  const tokens: Record<string, string> = {};
  for (let i = 0; i < styles.length; i++) {
    const key = styles.item(i);
    if (key.startsWith("--")) tokens[key] = styles.getPropertyValue(key).trim();
  }
  return tokens;
}
