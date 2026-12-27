// The dependency map: a graph overwatch serves as JSON, laid out by dagre and drawn by Cytoscape.js. This is a script of
// its own because of those two libraries: only a map page loads it (<div class="map" data-graph="...">), and it has a
// budget of its own in cmd/build. What it draws, and the list page, come from internal/graph.

import cytoscape from "./vendor/cytoscape.js";
import { type Box, type Crit, type Edge, type MapGraph, type Plan, type Step, type Unit, crit, gap, plan, step } from "./maplayout.js";

// Where a step is unfinished, what it still waits for.
const before = (g: MapGraph, id: string, kinds: Edge["kind"][]) => g.edges.filter((e) => e.to === id && kinds.includes(e.kind)).map((e) => e.from);

// ready says which steps could be started now: nothing they need or follow is unfinished. The first of a phase follows
// the phase before it, unless the doc says what it needs.
function ready(g: MapGraph): Step[] {
  const nodes = new Map(g.nodes.map((n) => [n.id, n]));
  const boxes = new Map(g.boxes.map((b) => [b.id, b]));
  return g.nodes.filter((n) => {
    if (n.finished || n.state === "blocked" || boxes.get(n.box)!.other) return false;
    const first = before(g, n.id, ["needs", "order"]);
    if (first.length) return first.every((id) => nodes.get(id)?.finished);
    return before(g, n.box, ["order"]).every((id) => boxes.get(id)!.done === boxes.get(id)!.total);
  });
}

// upNext is the ready step that most unfinished work waits on, so an old loose end doesn't come before the real work.
function upNext(g: MapGraph): Step | undefined {
  const nodes = new Map(g.nodes.map((n) => [n.id, n]));
  const waiting = (id: string, seen = new Set<string>()): number => {
    for (const e of g.edges) {
      if (e.from !== id || e.kind === "criterion" || seen.has(e.to) || !nodes.has(e.to) || nodes.get(e.to)!.finished) continue;
      seen.add(e.to);
      waiting(e.to, seen);
    }
    return seen.size;
  };
  const from = ready(g);
  const most = Math.max(...from.map((n) => waiting(n.id)));
  return from.find((n) => waiting(n.id) === most) ?? g.nodes.find((n) => !n.finished) ?? g.nodes[0];
}

// Cytoscape adds a <style> element unless one with this id is there, and the CSP refuses it. The one rule in it, a
// position for the container, is .map's in tailwind.css.
function keepStylesOut(): void {
  const id = "__________cytoscape_stylesheet";
  if (document.getElementById(id)) return;
  const mark = document.createElement("meta");
  mark.id = id;
  document.head.append(mark);
}

const cut = (s: string, n: number) => (s.length > n ? s.slice(0, n - 1).trimEnd() + "…" : s);

function words(n: Step): string {
  return n.state + (n.cycle ? " - cycle" : "") + (n.yours ? " - yours" : "");
}

function styles(): cytoscape.StylesheetStyle[] {
  const css = getComputedStyle(document.documentElement);
  const c = (name: string) => css.getPropertyValue(`--c-${name}`).trim();
  const font = css.getPropertyValue("--f-ui").trim();
  const line = (color: string) => ({ "line-color": color, "target-arrow-color": color });
  return [
    { selector: "node", style: { shape: "round-rectangle", width: step.w, height: step.h, label: "data(label)", "font-family": font, "font-size": 13, "text-valign": "center", "text-wrap": "wrap", "line-height": 1.35, color: c("hl"), "background-color": c("raised"), "border-width": 1.5, "border-color": c("edge") } },
    { selector: "node.done", style: { height: step.done, color: c("dim"), "border-color": c("line-firm") } },
    { selector: "node.fold", style: { height: step.fold, color: c("body"), "border-color": c("line-firm") } },
    { selector: "node.current", style: { "font-weight": 600, "background-color": c("now"), "border-color": c("acc"), "border-width": 3 } },
    { selector: "node.blocked", style: { color: c("warn"), "border-color": c("warn"), "border-width": 2 } },
    { selector: "node.cycle", style: { "border-style": "double", "border-width": 5, "border-color": c("warn"), color: c("warn") } },
    { selector: "node.aside", style: { color: c("dim"), "border-color": c("dim"), "border-style": "dotted" } },
    { selector: "node.box", style: { "text-valign": "top", "text-events": "yes", "text-margin-y": -6, "font-weight": 600, "font-size": 14, "text-wrap": "ellipsis", "text-max-width": "data(room)", color: c("hl"), "background-color": c("sunken"), "border-width": 1, "border-color": c("edge"), padding: `${gap.pad}px` } },
    { selector: "node.crit", style: { width: crit.w, height: crit.h, "font-size": 10, color: c("body"), "background-color": c("surface") } },
    { selector: "edge", style: { width: 2, "curve-style": "bezier", "target-arrow-shape": "triangle", "arrow-scale": 1.1, ...line(c("edge")) } },
    { selector: "edge.needs", style: { width: 2.5, ...line(c("body")) } },
    { selector: "edge.order", style: { "line-style": "dashed" } },
    { selector: "edge.routed", style: { "curve-style": "round-segments", "segment-radii": 6, "segment-weights": "data(weights)", "segment-distances": "data(distances)", "edge-distances": "endpoints", "source-endpoint": "data(out)", "target-endpoint": "data(into)" } },
    { selector: "edge.across", style: { "curve-style": "round-taxi", "taxi-direction": "horizontal", "taxi-turn": "-22px", "taxi-turn-min-distance": 4, "taxi-radius": 6 } },
    { selector: "edge.past", style: { display: "none" } },
    { selector: "edge.criterion", style: { "line-style": "dotted", "target-arrow-shape": "none" } },
    { selector: "edge.cycle", style: { ...line(c("warn")) } },
    { selector: ".off", style: { display: "none" } },
    { selector: "edge.near", style: { display: "element", width: 3, "z-index": 9, ...line(c("acc")) } },
    { selector: "node.at", style: { "border-color": c("acc"), "border-style": "solid", "border-width": 4 } },
  ] as cytoscape.StylesheetStyle[];
}

// make is an element with text and children: doc text is only ever text here, never HTML.
function make(tag: string, text = "", ...children: Node[]): HTMLElement {
  const el = document.createElement(tag);
  el.textContent = text;
  el.append(...children);
  return el;
}

function link(text: string, href: string): HTMLElement {
  const a = make("a", text) as HTMLAnchorElement;
  a.href = href;
  return a;
}

const wide = 25; // the letters that fit across a step

const foldLabel = (u: Unit, b: Box) => {
  const many = `${u.steps.length} step${u.steps.length === 1 ? "" : "s"} done`;
  return u.parent ? `✓ ${many}` : `${cut(`✓ ${b.label}`, wide)}\n${many}`;
};

// elements is the graph as Cytoscape takes it, in place, with what is switched off hidden.
function elements(g: MapGraph, p: Plan, on: { order: boolean; criteria: boolean; finished: boolean }): cytoscape.ElementDefinition[] {
  const nodes = new Map(g.nodes.map((n) => [n.id, n]));
  const boxes = new Map(g.boxes.map((b) => [b.id, b]));
  // a box's title gets the width its steps take up
  const room = (id: string) => {
    const xs = p.units.filter((u) => u.parent === id).map((u) => p.at.get(u.id)!.x);
    return Math.max(...xs) - Math.min(...xs) + step.w;
  };
  const around = g.boxes.filter((b) => p.units.some((u) => u.parent === b.id));
  const crits = g.criteria.filter((c) => p.owner.has(c.id));
  const drawn = new Set([...around.map((b) => b.id), ...p.units.map((u) => u.id), ...crits.map((c) => c.id)]);
  const off = { needs: "", order: on.order ? "" : "off", criterion: on.criteria ? "" : "off" };

  const edges = new Map<string, cytoscape.ElementDefinition>();
  for (const e of g.edges) {
    const [from, to] = [p.home.get(e.from) ?? e.from, p.home.get(e.to) ?? e.to];
    const key = JSON.stringify([from, to, e.kind]);
    if (from === to || !drawn.has(from) || !drawn.has(to) || edges.has(key)) continue;
    const past = !on.finished && nodes.get(e.from)?.finished && nodes.get(e.to)?.finished;
    const way = e.kind === "needs" || (e.kind === "order" && !boxes.has(from)) ? p.route(from, to) : e.kind === "order" ? p.over(from, to) : undefined;
    edges.set(key, { data: { source: from, target: to, weights: way?.weights, distances: way?.distances, out: way?.out, into: way?.into }, classes: [e.kind, e.cycle ? "cycle" : "", past ? "past" : "", way ? "routed" : "", p.columns.has(from) && p.columns.get(from) !== p.columns.get(to) && !way ? "across" : "", off[e.kind]].join(" ") });
  }
  return [
    ...around.map((b) => ({ data: { id: b.id, label: `${cut(b.label, Math.floor((room(b.id) + 2 * gap.pad) / 7.5) - 8)} - ${b.done} / ${b.total}`, room: `${room(b.id) + 2 * gap.pad}px` }, classes: "box", grabbable: false, pannable: true })),
    ...p.units.map((u) => {
      const n = u.steps[0];
      const name = `${n.label} ${n.title}`.trim();
      const parent = u.parent || undefined;
      if (u.fold) return { data: { id: u.id, parent, label: foldLabel(u, boxes.get(n.box)!) }, position: p.at.get(u.id), classes: "fold", grabbable: false, pannable: true };
      return {
        data: { id: u.id, parent, label: n.state === "done" ? cut(`✓ ${name}`, wide) : `${cut(name, wide)}\n${words(n)}` },
        position: p.at.get(u.id),
        classes: [n.state === "set aside" ? "aside" : n.state.replace(" ", ""), n.cycle ? "cycle" : "", n.now ? "current" : ""].join(" "),
        grabbable: false, pannable: true,
      };
    }),
    ...crits.map((c) => ({
      data: { id: c.id, parent: nodes.get(p.owner.get(c.id)!)!.box, label: (c.done ? "✓ " : "") + c.label },
      position: p.at.get(c.id) ?? { ...p.at.get(p.owner.get(c.id)!)! },
      classes: `crit ${off.criterion}`,
      grabbable: false, pannable: true,
    })),
    ...edges.values(),
  ];
}

// draw shows the graph and returns what puts a newer one in its place.
export function draw(el: HTMLElement, first: MapGraph): (g: MapGraph) => void {
  keepStylesOut();
  const panel = document.getElementById("map-panel");
  const side = document.getElementById("map-side") as HTMLDetailsElement | null;
  const said = document.getElementById("map-said");
  const key = document.getElementById("map-key") as HTMLDetailsElement | null;
  const small = window.matchMedia("(max-width: 900px), (max-height: 560px)"); // as in tailwind.css
  // on a small screen the two are sheets in the same place
  for (const [a, b] of [[side, key], [key, side]]) a?.addEventListener("toggle", () => small.matches && a.open && b && (b.open = false));
  let g: MapGraph;
  let boxes: Map<string, Box>;
  let nodes: Map<string, Step>;
  let crits: Map<string, Crit>;
  const read = (now: MapGraph) => {
    g = now;
    boxes = new Map(g.boxes.map((b) => [b.id, b]));
    nodes = new Map(g.nodes.map((n) => [n.id, n]));
    crits = new Map(g.criteria.map((c) => [c.id, c]));
  };
  read(first);
  // The way back from a step leads to the map as it was left, which the browser keeps with the page in its history.
  type Left = { zoom: number; pan: cytoscape.Position; on: typeof on };
  const on = { order: true, criteria: false, finished: false };
  const back = (history.state as { map?: Left } | null)?.map;
  Object.assign(on, back?.on);
  let at = ""; // the step the keyboard is on
  let now = plan(first, on);
  const cy = cytoscape({
    container: el,
    elements: elements(first, now, on),
    layout: { name: "preset" },
    style: styles(),
    minZoom: 0.08,
    maxZoom: 2.5,
    boxSelectionEnabled: false,
    autounselectify: true, // a click goes somewhere, so nothing is selected
  });

  // room is the part of the canvas nothing floats over: what is fitted or centred goes there. The key and the panel take
  // their side away on a wide screen and the bottom on a small one.
  const room = () => {
    const top = document.getElementById("map-head")?.offsetHeight ?? 0;
    const taken = small.matches ? 0 : Math.max(...[side, key].map((d) => (d?.open ? d.offsetWidth + 12 : 0)));
    const sheet = [side, key].find((d) => d?.open)?.lastElementChild as HTMLElement | undefined;
    const below = small.matches ? 64 + (sheet?.offsetHeight ?? 0) : 0;
    return { x: 0, y: top + 12, w: cy.width() - taken, h: Math.max(cy.height() - top - 12 - below, 40) };
  };
  const centre = (what: cytoscape.CollectionReturnValue) => {
    const [r, b, z] = [room(), what.boundingBox(), cy.zoom()];
    cy.pan({ x: r.x + r.w / 2 - ((b.x1 + b.x2) / 2) * z, y: r.y + r.h / 2 - ((b.y1 + b.y2) / 2) * z });
  };
  const fitTo = (what: cytoscape.CollectionReturnValue, pad: number) => {
    const [r, b] = [room(), what.boundingBox()];
    cy.zoom(Math.min((r.w - 2 * pad) / b.w, (r.h - 2 * pad) / b.h));
    centre(what);
  };

  const leave = () => {
    const left: Left = { zoom: cy.zoom(), pan: { ...cy.pan() }, on: { ...on } };
    history.replaceState({ ...history.state, map: left }, "");
  };
  const go = (url: string, apart = false) => {
    if (apart) {
      window.open(url, "_blank", "noopener");
      return;
    }
    leave();
    location.assign(url);
  };

  // show puts the keyboard on a step or a fold and brings it into view.
  const show = (id: string) => {
    at = id;
    mark();
    const n = cy.getElementById(id);
    const [r, p] = [room(), n.renderedPosition()];
    if (p.x < r.x || p.x > r.x + r.w || p.y < r.y || p.y > r.y + r.h || cy.zoom() < 0.5) {
      cy.zoom(Math.max(cy.zoom(), 0.9));
      centre(n);
    }
  };

  const list = (title: string, items: HTMLElement[]) => (items.length ? [make("h3", title), make("ul", "", ...items)] : []);
  const entry = (n: Step, after = "") => make("li", "", link(`${n.label} ${n.title}`.trim(), n.url), ...(after ? [make("span", `- ${after}`)] : []));

  // summary is what the panel says: what can be done next and what can't, and why.
  function summary(): Node[] {
    const mine = g.nodes.filter((n) => !n.finished && !boxes.get(n.box)!.other);
    const can = ready(g);
    const stuck = mine.filter((n) => n.state === "blocked");
    const why = (n: Step) => {
      const names = before(g, n.id, ["needs"]).map((id) => nodes.get(id)!).filter((o) => !o.finished).map((o) => {
        const b = boxes.get(o.box)!;
        return `${b.group === boxes.get(n.box)!.group ? "" : b.project + " "}${o.label || o.title}`;
      });
      return names.length ? `waits for ${names.join(", ")}` : "";
    };
    const later = mine.length - can.length - stuck.length;
    const more = make("p", later ? `${later} more step${later === 1 ? " comes" : "s come"} after those.` : "");
    more.className = "panel-state";
    return [
      make("h2", mine.length ? "What's left" : "Everything is finished"),
      ...list("Ready to start", can.map((n) => entry(n, n.yours ? "yours" : ""))),
      ...list("Blocked", stuck.map((n) => entry(n, [n.yours ? "yours" : "", why(n)].filter(Boolean).join(", ")))),
      ...(later ? [more] : []),
    ];
  }

  // about is what a box on the map is, in full: its label there may be cut short.
  const about = (id: string): string => {
    const n = nodes.get(id);
    const u = now.units.find((u) => u.fold && u.id === id);
    if (n && !u) return [`${n.label} ${n.title}`.trim(), words(n), ...(n.missing ?? []).map((m) => `needs ${m}, but no step has this number`), ...(n.notes ?? []).map((m) => `needs ${m}`)].join("\n");
    const c = crits.get(id);
    if (c) return `Criterion ${c.label}, ${c.done ? "met" : "not met yet"}\n${c.text}`;
    const b = boxes.get(u?.steps[0].box ?? id)!;
    return `${b.label}\n${b.done} of ${b.total} done${u ? "\nClick to go to its finished steps" : ""}`;
  };

  // mark shows where the keyboard is, with the arrows of that step.
  const mark = () => {
    if (at && cy.getElementById(at).empty()) at = now.home.get(at) ?? "";
    cy.elements().removeClass("at near");
    el.dataset.at = at;
    if (said) said.textContent = at && about(at);
    if (!at) return;
    const n = cy.getElementById(at).addClass("at");
    n.connectedEdges().not(".order, .off").addClass("near");
  };

  // A click goes to the step or the criterion, and for finished ones folded together to the first of them.
  const where = (id: string) => now.units.find((u) => u.id === id)?.steps[0].url ?? crits.get(id)?.url;
  const act = (id: string, apart = false) => {
    const url = where(id);
    if (url) go(url, apart);
  };
  cy.on("tap", (e) => {
    if (e.target === cy || e.target.isEdge()) return;
    const by = e.originalEvent as MouseEvent | undefined;
    act(e.target.id(), by?.ctrlKey || by?.metaKey);
  });
  cy.on("mouseover mouseout", (e) => {
    const id = e.type === "mouseover" && e.target !== cy && e.target.isNode() ? (e.target.id() as string) : "";
    el.title = id && about(id);
    el.classList.toggle("points", id !== "" && !!where(id));
  });
  panel?.addEventListener("click", (e) => (e.target as HTMLElement).closest("a") && leave());
  panel?.replaceChildren(...summary());

  // Two views to go between, the current step and the whole map. Moving the map by hand leaves both, and then the button
  // leads back to the current step.
  const look = document.querySelector<HTMLElement>("[data-map=look]");
  const current = () => cy.getElementById(now.home.get((g.nodes.find((n) => n.now) ?? upNext(g))?.id ?? "") ?? "");
  let own = false; // the map is being moved from here, not by the reader
  const say = (to: "now" | "whole") => {
    if (!look || look.dataset.to === to) return;
    look.dataset.to = to;
    const words = to === "now" ? "Current step" : "Whole map";
    look.querySelector("span")!.textContent = look.title = look.ariaLabel = words;
  };
  const unfinished = () => g.nodes.some((n) => !n.finished) && current().nonempty();
  cy.on("viewport", () => {
    if (!own && unfinished()) say("now");
  });
  const fit = () => {
    fitTo(cy.elements(), 24);
    if (cy.zoom() <= 1.2) return;
    cy.zoom(1.2);
    centre(cy.elements());
  };
  const near = () => {
    fit();
    cy.zoom(Math.min(1.5, Math.max(1, cy.zoom() * 1.3)));
    centre(current());
  };
  const calm = window.matchMedia("(prefers-reduced-motion: reduce)");
  // Where a view ends is worked out by going there, before anything is drawn. The map then glides to it.
  const view = (to: "now" | "whole", glide = true) => {
    cy.stop();
    own = true;
    const from = { zoom: cy.zoom(), pan: { ...cy.pan() } };
    (to === "now" ? near : fit)();
    say(to === "now" || !unfinished() ? "whole" : "now");
    if (!glide || calm.matches) {
      own = false;
      return;
    }
    const end = { zoom: cy.zoom(), pan: { ...cy.pan() } };
    cy.viewport(from);
    cy.animate({ ...end, duration: 320, easing: "ease-in-out-cubic", complete: () => requestAnimationFrame(() => (own = false)) });
  };
  for (const kind of ["wheel", "pointerdown"]) {
    el.addEventListener(kind, () => {
      if (!own) return;
      cy.stop(); // the reader takes over
      own = false;
    }, { capture: true, passive: true });
  }
  // The first view is the whole map when it can be read at that size, or else the current step in the middle.
  const least = 0.8; // smaller than this, the words are hard to read
  view("whole", false);
  if (cy.zoom() < least && unfinished()) view("now", false);
  if (back) cy.viewport({ zoom: back.zoom, pan: back.pan });

  const zoom = (by: number) => cy.zoom({ level: cy.zoom() * by, renderedPosition: { x: cy.width() / 2, y: cy.height() / 2 } });
  const acts: Record<string, (b: HTMLElement) => void> = {
    in: () => zoom(1.25),
    out: () => zoom(0.8),
    look: () => view(look!.dataset.to as "now" | "whole"),
    order: (b) => {
      on.order = press(b);
      cy.$("edge.order").toggleClass("off", !on.order);
    },
    criteria: (b) => {
      on.criteria = press(b);
      rebuild();
    },
    finished: (b) => {
      on.finished = press(b);
      at = ""; // or the phase the keyboard is in would stay open
      rebuild();
      view("whole", false);
    },
  };
  function press(b: HTMLElement): boolean {
    const pressed = b.getAttribute("aria-pressed") !== "true";
    b.setAttribute("aria-pressed", String(pressed));
    return pressed;
  }
  document.querySelectorAll<HTMLElement>("[data-map]").forEach((b) => b.addEventListener("click", () => acts[b.dataset.map!]?.(b)));

  for (const [name, is] of Object.entries(on)) document.querySelector(`[data-map=${name}]`)?.setAttribute("aria-pressed", String(is));

  const walk = (by: number) => {
    const ids = now.units.map((u) => u.id);
    const i = ids.indexOf(at);
    const from = i < 0 ? ids.indexOf(now.home.get(upNext(g)?.id ?? "") ?? "") - by : i;
    show(ids[(from + by + ids.length) % ids.length]);
  };
  const pan = (x: number, y: number) => cy.panBy({ x, y });
  const keys: Record<string, () => void> = {
    ArrowLeft: () => pan(60, 0),
    ArrowRight: () => pan(-60, 0),
    ArrowUp: () => pan(0, 60),
    ArrowDown: () => pan(0, -60),
    "+": () => zoom(1.25),
    "=": () => zoom(1.25),
    "-": () => zoom(0.8),
    "0": () => view("whole"),
    c: () => unfinished() && view("now"),
    n: () => walk(1),
    p: () => walk(-1),
    Enter: () => act(at),
    Escape: () => {
      at = "";
      mark();
    },
  };
  el.addEventListener("keydown", (e) => {
    const does = e.ctrlKey || e.metaKey || e.altKey ? undefined : keys[e.key.length === 1 ? e.key.toLowerCase() : e.key];
    if (does) {
      e.preventDefault();
      does();
    }
  });

  // the canvas takes its colours and font from the page, so it follows the theme and Settings
  const restyle = () => cy.style(styles());
  new MutationObserver(restyle).observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-font"] });
  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", restyle);
  void document.fonts.ready.then(restyle);
  el.dataset.drawn = String(first.nodes.length);

  // The view stays as it is: a change shows where the reader is looking.
  function rebuild(): void {
    now = plan(g, on, at); // at: a step finished while the keyboard is on it stays in view
    cy.batch(() => {
      cy.elements().remove();
      cy.add(elements(g, now, on));
    });
    mark();
    panel?.replaceChildren(...summary());
    el.dataset.drawn = String(g.nodes.length);
  }
  return (newer) => {
    read(newer);
    rebuild();
  };
}

async function start(): Promise<void> {
  const el = document.querySelector<HTMLElement>(".map[data-graph]");
  if (!el) return;
  const get = async () => {
    const res = await fetch(el.dataset.graph!);
    if (!res.ok) throw new Error(String(res.status));
    return res.text();
  };
  let shown: string;
  let update: (g: MapGraph) => void;
  try {
    shown = await get();
    // the canvas measures a label once, so the fonts have to be there first
    const font = getComputedStyle(document.documentElement).getPropertyValue("--f-ui").trim();
    await Promise.all(["400", "600"].map((w) => document.fonts.load(`${w} 13px ${font}`))).catch(() => undefined);
    update = draw(el, JSON.parse(shown));
  } catch (e) {
    el.textContent = "The map couldn't be drawn. The list has the same steps and what they need.";
    throw e;
  }

  // live.ts says when the board has changed. One fetch at a time, and one more if it changed meanwhile.
  let busy = false;
  let again = false;
  const refresh = async () => {
    again = true;
    if (busy) return;
    busy = true;
    while (again && el.isConnected) {
      again = false;
      const now = await get().catch(() => shown); // the page's own banner says when overwatch has gone
      if (now !== shown) {
        shown = now;
        update(JSON.parse(now));
      }
    }
    busy = false;
  };
  document.addEventListener("overwatch:board", () => void refresh());
}
void start();
