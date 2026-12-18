import { Browser } from "@wailsio/runtime";
import { el } from "../../components/ui";

type LinkFactory = (url: string, label: string) => HTMLElement;

function safeURL(value: string, baseURL: string, image = false): string | null {
  try {
    const base = new URL(baseURL, window.location.href);
    const url = new URL(value, base);
    if (url.protocol === "https:") return url.href;
    if (image && base.origin === url.origin && baseURL.startsWith("/") &&
        url.pathname.startsWith(base.pathname.slice(0, base.pathname.lastIndexOf("/") + 1)) &&
        /\.(png|jpe?g|webp|gif|avif|svg)$/i.test(url.pathname)) return url.href;
    if (url.protocol === "http:" && url.origin === base.origin &&
        ["127.0.0.1", "localhost"].includes(url.hostname)) return url.href;
    return null;
  } catch {
    return null;
  }
}

function inlineMarkdown(source: string, baseURL: string, linkFactory: LinkFactory): DocumentFragment {
  const fragment = document.createDocumentFragment();
  const token = /(!\[([^\]]*)\]\(([^)]+)\)|\[([^\]]+)\]\(([^)]+)\)|`([^`]+)`|\*\*([^*]+)\*\*|\*([^*]+)\*)/g;
  let cursor = 0;
  for (const match of source.matchAll(token)) {
    const index = match.index ?? 0;
    if (index > cursor) fragment.append(document.createTextNode(source.slice(cursor, index)));
    if (match[1].startsWith("![")) {
      const src = safeURL(match[3], baseURL, true);
      if (src) {
        const image = el("img", { src, alt: match[2], loading: "lazy", referrerpolicy: "no-referrer" });
        if (!baseURL.startsWith("/") && (src.startsWith("https:") || src.startsWith("http:"))) image.addEventListener("click", () => Browser.OpenURL(src));
        fragment.append(image);
      } else fragment.append(document.createTextNode(match[2]));
    } else if (match[4] !== undefined) {
      const href = safeURL(match[5], baseURL);
      fragment.append(href ? linkFactory(href, match[4]) : document.createTextNode(match[4]));
    } else if (match[6] !== undefined) {
      fragment.append(el("code", {}, match[6]));
    } else if (match[7] !== undefined) {
      fragment.append(el("strong", {}, match[7]));
    } else if (match[8] !== undefined) {
      fragment.append(el("em", {}, match[8]));
    }
    cursor = index + match[0].length;
  }
  if (cursor < source.length) fragment.append(document.createTextNode(source.slice(cursor)));
  return fragment;
}

/** Render the useful Markdown subset used by package READMEs without parsing HTML. */
export function renderPluginReadme(markdown: string, baseURL: string, openExternal: LinkFactory): HTMLElement {
  const root = el("article", { class: "plugin-readme-content" });
  const lines = markdown.replace(/\r\n?/g, "\n").split("\n");
  let paragraph: string[] = [];
  let list: HTMLOListElement | HTMLUListElement | null = null;
  let code: string[] | null = null;
  const tableCells = (line: string): string[] => line.trim().replace(/^\|/, "").replace(/\|$/, "").split("|").map((cell) => cell.trim());
  const isTableRule = (line: string): boolean => {
    const cells = tableCells(line);
    return cells.length > 0 && cells.every((cell) => /^:?-{3,}:?$/.test(cell));
  };

  const flushParagraph = (): void => {
    if (paragraph.length) root.append(el("p", {}, inlineMarkdown(paragraph.join(" "), baseURL, openExternal)));
    paragraph = [];
  };
  const flushList = (): void => { list = null; };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    if (line.startsWith("```")) {
      flushParagraph(); flushList();
      if (code) {
        root.append(el("pre", {}, el("code", {}, code.join("\n"))));
        code = null;
      } else code = [];
      continue;
    }
    if (code) { code.push(line); continue; }
    if (line.includes("|") && lines[i + 1]?.includes("|") && isTableRule(lines[i + 1])) {
      flushParagraph(); flushList();
      const table = el("table", { class: "plugin-readme-table" });
      const head = el("thead");
      const headerRow = el("tr");
      for (const cell of tableCells(line)) headerRow.append(el("th", {}, inlineMarkdown(cell, baseURL, openExternal)));
      head.append(headerRow);
      table.append(head);
      const body = el("tbody");
      let next = i + 2;
      while (next < lines.length && lines[next].includes("|")) {
        const row = el("tr");
        for (const cell of tableCells(lines[next])) row.append(el("td", {}, inlineMarkdown(cell, baseURL, openExternal)));
        body.append(row);
        next++;
      }
      table.append(body);
      root.append(table);
      i = next - 1;
      continue;
    }
    const heading = /^(#{1,4})\s+(.+)$/.exec(line);
    const bullet = /^\s*[-*+]\s+(.+)$/.exec(line);
    const numbered = /^\s*\d+[.)]\s+(.+)$/.exec(line);
    if (heading) {
      flushParagraph(); flushList();
      root.append(el(`h${heading[1].length + 1}`, {}, inlineMarkdown(heading[2], baseURL, openExternal)));
    } else if (bullet || numbered) {
      flushParagraph();
      const nextListType = bullet ? "ul" : "ol";
      if (!list || list.tagName.toLowerCase() !== nextListType) {
        flushList();
        list = document.createElement(nextListType);
        root.append(list);
      }
      list.append(el("li", {}, inlineMarkdown((bullet ?? numbered)![1], baseURL, openExternal)));
    } else if (/^\s*>/.test(line)) {
      flushParagraph(); flushList();
      root.append(el("blockquote", {}, inlineMarkdown(line.replace(/^\s*>\s?/, ""), baseURL, openExternal)));
    } else if (/^\s*([-*_])\1\1+\s*$/.test(line)) {
      flushParagraph(); flushList(); root.append(document.createElement("hr"));
    } else if (!line.trim()) {
      flushParagraph(); flushList();
    } else {
      flushList(); paragraph.push(line.trim());
    }
  }
  flushParagraph();
  if (code) root.append(el("pre", {}, el("code", {}, code.join("\n"))));
  return root;
}

export function externalReadmeLink(url: string, label: string): HTMLElement {
  const anchor = el("a", { href: url, rel: "noopener noreferrer", text: label });
  anchor.addEventListener("click", (event) => { event.preventDefault(); Browser.OpenURL(url); });
  return anchor;
}
