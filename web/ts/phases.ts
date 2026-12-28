// The Phases page shows each project as a list or as a small map. The choice is kept in this browser, by project.

const KEY = "overwatch.phases-as-map";

function chosen(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? "[]");
    return Array.isArray(v) ? v.filter((x) => typeof x === "string") : [];
  } catch {
    return [];
  }
}

let maps = new Set(chosen());

function show(section: HTMLElement): void {
  const map = maps.has(section.dataset.phases!);
  section.querySelector<HTMLElement>(".map-list")!.hidden = map;
  section.querySelector<HTMLElement>(".flow")!.hidden = !map;
  const b = section.querySelector<HTMLElement>("[data-show]")!;
  b.hidden = false; // it does nothing without this script
  b.setAttribute("aria-checked", String(map));
}

const calm = window.matchMedia("(prefers-reduced-motion: reduce)");
const views = (section: HTMLElement) => [...section.querySelectorAll<HTMLElement>(":scope > :is(.map-list, .flow):not(.leaving)")];
const running = new WeakMap<HTMLElement, Animation>();

// turn shows the other view: the old one fades out over the new one while the box, and so the page below it, glides to
// its new height. A second click starts again from where the first had got to.
function turn(section: HTMLElement): void {
  const from = section.getBoundingClientRect().height;
  running.get(section)?.cancel();
  section.querySelectorAll(".leaving").forEach((x) => x.remove());
  const old = views(section).find((x) => !x.hidden)!;
  const { offsetTop, offsetLeft, offsetWidth } = old;
  const ghost = old.cloneNode(true) as HTMLElement;
  show(section);
  if (calm.matches) return;
  const to = section.getBoundingClientRect().height;
  const timing = { duration: 280, easing: "cubic-bezier(0.3, 0, 0.2, 1)" };
  section.classList.add("turning");
  ghost.classList.add("leaving");
  ghost.inert = true;
  ghost.ariaHidden = "true";
  Object.assign(ghost.style, { top: `${offsetTop - section.offsetTop}px`, left: `${offsetLeft - section.offsetLeft}px`, width: `${offsetWidth}px` });
  section.append(ghost);
  ghost.animate([{ opacity: 1 }, { opacity: 0 }], { duration: 160, easing: "ease-out", fill: "forwards" });
  views(section).find((x) => !x.hidden)!.animate([{ opacity: 0 }, { opacity: 1 }], timing);
  const grow = section.animate([{ height: `${from}px` }, { height: `${to}px` }], timing);
  running.set(section, grow);
  grow.onfinish = () => {
    ghost.remove();
    section.classList.remove("turning");
  };
}

// The button that turns them all back to lists is there only while one is a map.
function offerReset(): void {
  const b = document.querySelector<HTMLElement>("[data-all-lists]");
  if (b) b.hidden = ![...document.querySelectorAll<HTMLElement>("[data-phases]")].some((s) => maps.has(s.dataset.phases!));
}

function keep(): void {
  try {
    if (maps.size) localStorage.setItem(KEY, JSON.stringify([...maps]));
    else localStorage.removeItem(KEY);
  } catch {
    // private browsing: it lasts as long as the page
  }
  offerReset();
}

const all = () => {
  document.querySelectorAll<HTMLElement>("[data-phases]").forEach(show);
  offerReset();
};

document.addEventListener("click", (e) => {
  const b = (e.target as Element).closest<HTMLElement>("[data-show]");
  const section = b?.closest<HTMLElement>("[data-phases]");
  if (!b || !section) return;
  const id = section.dataset.phases!;
  if (!maps.delete(id)) maps.add(id);
  keep();
  turn(section);
});
document.addEventListener("click", (e) => {
  if (!(e.target as Element).closest("[data-all-lists]")) return;
  const turned = [...document.querySelectorAll<HTMLElement>("[data-phases]")].filter((s) => maps.has(s.dataset.phases!));
  maps.clear();
  keep();
  turned.forEach(turn);
  turned[0]?.querySelector<HTMLElement>("[data-show]")?.focus({ preventScroll: true }); // the button has gone
});
document.addEventListener("htmx:afterSwap", all); // a live update brings the lists back
document.addEventListener("overwatch:page", all);
all();

// A project's phases open and close one by one. This does them all: it closes them while any is open.
const folds = () => [...document.querySelectorAll<HTMLDetailsElement>("#main .fold")];
function sayAll(): void {
  const b = document.querySelector<HTMLElement>("#main [data-fold-all]");
  if (!b) return;
  b.hidden = !folds().length;
  b.textContent = folds().some((d) => d.open) ? "Close all" : "Open all";
}
document.addEventListener("click", (e) => {
  if (!(e.target as Element).closest("[data-fold-all]")) return;
  const open = !folds().some((d) => d.open);
  folds().forEach((d) => (d.open = open));
});
document.addEventListener("toggle", sayAll, true); // toggle doesn't bubble
document.addEventListener("htmx:afterSwap", sayAll);
document.addEventListener("overwatch:page", sayAll);
sayAll();
