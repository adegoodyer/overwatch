// The highlight of a toggle slides to what is chosen, wherever the page changes it. A link marked data-swap changes
// what the page shows without loading another: its address is the same page with other choices, so Back and a copied
// address work as if it had. Without this script it is a plain link.

import { samePath } from "./pages";
import htmx from "./vendor/htmx.js";

const calm = window.matchMedia("(prefers-reduced-motion: reduce)");
const CHOSEN = ':scope > :is([aria-pressed="true"], [aria-current], .on)';
type Spot = { left: number; width: number };

const toggles = () => [...document.querySelectorAll<HTMLElement>("#main .seg")];
// a refresh makes every toggle anew, so one is known by its label, or by its place on the page
const nameOf = (t: HTMLElement, i: number) => t.getAttribute("aria-label")?.replace(/ as a (map|list)$/, "") ?? t.getAttribute("aria-labelledby") ?? String(i);
function chosenIn(t: HTMLElement): HTMLElement | null {
  const on = t.getAttribute("aria-checked");
  if (on !== null) return t.querySelector<HTMLElement>(on === "true" ? ":scope > span:last-child" : ":scope > span:first-child");
  return t.querySelector<HTMLElement>(CHOSEN);
}

let before = new Map<string, Spot>();
function note(): void {
  before = new Map();
  toggles().forEach((t, i) => {
    const at = chosenIn(t);
    if (at?.offsetWidth) before.set(nameOf(t, i), { left: at.offsetLeft, width: at.offsetWidth });
  });
}
function slide(): void {
  if (calm.matches) return;
  toggles().forEach((t, i) => {
    const [was, at] = [before.get(nameOf(t, i)), chosenIn(t)];
    if (!was || !at?.offsetWidth || Math.abs(was.left - at.offsetLeft) < 1) return;
    at.animate(
      [
        { transform: `translateX(${was.left - at.offsetLeft}px) scaleX(${was.width / at.offsetWidth})` },
        { transform: "none" },
      ],
      { duration: 260, easing: "cubic-bezier(0.3, 0, 0.2, 1)", pseudoElement: "::before" },
    );
  });
  before.clear();
}

let waiting = ""; // the address a swap is on its way to
document.addEventListener("click", note, true); // before anything changes
document.addEventListener("click", (e) => {
  const a = (e.target as Element | null)?.closest<HTMLAnchorElement>("#main a[data-swap]");
  if (a && e.button === 0 && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) {
    e.preventDefault();
    if (a.href !== location.href) {
      history.pushState({ swap: true }, "", a.href);
      swap();
    }
    return;
  }
  slide(); // what the page's own buttons have just changed
});
function swap(): void {
  waiting = location.href;
  htmx.trigger("#main", "sse:board");
}
window.addEventListener("popstate", () => {
  if (samePath() && document.querySelector("#main a[data-swap]")) swap();
});
document.addEventListener("htmx:beforeSwap", note);
document.addEventListener("htmx:afterSwap", () => {
  waiting = "";
  slide();
});
// what can't be fetched is left to the browser, which says why
for (const failed of ["htmx:sendError", "htmx:responseError"]) {
  document.addEventListener(failed, () => {
    if (waiting && waiting === location.href) location.assign(waiting);
  });
}
