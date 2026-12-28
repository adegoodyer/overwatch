// Going from page to page without starting again. A link to another of overwatch's pages fetches it and puts only its
// content in place, so the menu, the scripts and the live connection stay as they are. Whatever this can't do, such as a
// map or a page from a newer overwatch, the browser loads as usual, and so does every link without this script.

import { showing } from "./live";

const calm = window.matchMedia("(prefers-reduced-motion: reduce)");
const bare = (href: string) => href.split("#")[0];
const main = () => document.getElementById("main")!;

let at = bare(location.href); // the address of the page that is shown
export const samePath = () => new URL(at).pathname === location.pathname;
document.addEventListener("htmx:afterSwap", () => (at = bare(location.href)));

// The menu says which page is being opened as soon as it is chosen.
const nav = document.querySelector<HTMLElement>(".site-nav");
function mark(path: string | null): void {
  if (!nav) return;
  const was = nav.querySelector<HTMLElement>("[aria-current]");
  const now = [...nav.querySelectorAll<HTMLAnchorElement>("a")].find((a) => a.getAttribute("href") === path) ?? null;
  if (was === now) return;
  was?.removeAttribute("aria-current");
  now?.setAttribute("aria-current", "page");
  centre();
}
// Where the menu is one row that scrolls sideways, it opens at the page being read and fades where there is more.
function more(): void {
  nav?.toggleAttribute("data-before", nav.scrollLeft > 4);
  nav?.toggleAttribute("data-after", nav.scrollLeft + nav.clientWidth < nav.scrollWidth - 4);
}
function centre(): void {
  const here = nav?.querySelector<HTMLElement>("[aria-current]");
  if (nav && here) {
    const [n, h] = [nav.getBoundingClientRect(), here.getBoundingClientRect()];
    // one that shows already leaves the menu as it is
    if (h.right > n.right - 40 || h.left < n.left) nav.scrollLeft += h.left - n.left - (n.width - h.width) / 2;
  }
  more();
}
centre();
nav?.addEventListener("scroll", more, { passive: true });
window.addEventListener("resize", more);

// How far down each page was is kept with its place in the history, for coming back to it.
const keepPlace = () => history.replaceState({ ...history.state, y: scrollY }, "");
window.addEventListener("pagehide", () => history.scrollRestoration === "manual" && keepPlace());
if (history.scrollRestoration === "manual" && history.state?.y) scrollTo({ top: history.state.y, behavior: "instant" });

// read by a screen reader, which would otherwise not know that the page changed
const told = document.createElement("p");
told.className = "sr-only";
told.setAttribute("role", "status");
document.body.append(told);

const asset = (d: Document) => [...d.querySelectorAll("head script[src], head link[rel=stylesheet]")].map((e) => e.getAttribute("src") ?? e.getAttribute("href")).join();
let going: AbortController | null = null;

async function go(href: string, back = false): Promise<void> {
  going?.abort();
  const mine = (going = new AbortController());
  const { pathname, hash } = new URL(href);
  mark(pathname);
  try {
    const r = await fetch(bare(href), { signal: mine.signal });
    const html = await r.text();
    if (mine.signal.aborted) return;
    const page = new DOMParser().parseFromString(html, "text/html");
    const next = page.getElementById("main");
    const live = !!next?.hasAttribute("hx-get");
    if (!next || r.status >= 500 || new URL(r.url).pathname === "/signin" || asset(page) !== asset(document) || page.body.classList.contains("canvas") || next.querySelector("script") || (live && !main().hasAttribute("hx-get"))) {
      going = null;
      return leave(href, back);
    }
    if (!back) {
      keepPlace();
      history.scrollRestoration = "manual";
      history.pushState(null, "", bare(r.url));
      history.scrollRestoration = "manual";
    }
    at = bare(location.href);
    document.title = page.title;
    told.textContent = page.title;
    showing(html);
    main().toggleAttribute("data-still", !live); // such as Settings: nothing on it changes by itself
    const liveAt = document.querySelector<HTMLElement>(".live-at");
    if (liveAt) liveAt.hidden = !live;
    const lost = main().contains(document.activeElement);
    main().replaceChildren(...next.childNodes);
    mark(page.querySelector(".site-nav [aria-current]")?.getAttribute("href") ?? null);
    document.dispatchEvent(new Event("overwatch:page"));
    if (lost) {
      const h = main().querySelector<HTMLElement>("h1");
      if (h) {
        h.tabIndex = -1;
        h.focus({ preventScroll: true });
      }
    }
    scrollTo({ top: back ? (history.state?.y ?? 0) : 0, behavior: "instant" });
    if (hash && !back) location.replace(hash); // the browser finds the place, and marks it
    if (!calm.matches) main().animate([{ opacity: 0.3 }, { opacity: 1 }], { duration: 140, easing: "ease-out" });
    going = null;
  } catch {
    if (!mine.signal.aborted) leave(href, back); // the browser says what is wrong
  }
}
function leave(href: string, back: boolean): void {
  if (back) location.reload(); // the address is there already
  else location.assign(href);
}

// Last of all, so a link that does something else on its own page has done it. On window, after every document listener.
window.addEventListener("click", (e) => {
  const a = (e.target as Element | null)?.closest?.<HTMLAnchorElement>("a[href]");
  if (!a || e.defaultPrevented || e.button || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
  if (a.origin !== location.origin || (a.target && a.target !== "_self") || a.hasAttribute("download") || a.dataset.chat !== undefined || a.pathname.startsWith("/static/")) return;
  if (document.body.classList.contains("canvas") || !document.getElementById("main")) return;
  if (bare(a.href) === bare(location.href)) {
    if (a.hash) keepPlace();
    if (a.hash || a.href !== location.href) return;
  }
  e.preventDefault();
  void go(a.href);
});
window.addEventListener("popstate", () => {
  if (bare(location.href) === at) {
    if (history.scrollRestoration === "manual" && history.state?.y !== undefined) scrollTo({ top: history.state.y, behavior: "instant" });
    return;
  }
  if (document.body.classList.contains("canvas")) return;
  if (samePath() && document.querySelector("#main a[data-swap]")) return; // toggles.ts does those
  void go(location.href, true);
});
