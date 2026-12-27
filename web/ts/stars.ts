// A star, a line put first and the order of the home page are saved without leaving the page, which then puts its lists
// in their new order.

import htmx from "./vendor/htmx.js";

document.addEventListener("submit", (e) => {
  const form = e.target as HTMLFormElement;
  if (!form.matches("#main form:is([data-star], [data-quiet])")) return;
  const what = form.dataset.quiet ?? "star";
  e.preventDefault();
  if (form.dataset.sending !== undefined) return;
  form.dataset.sending = "";
  // with none chosen, Roadmaps opens the first one, which this may change: the one being read stays
  const reading = document.querySelector<HTMLAnchorElement>("#main .reader-list a[aria-current]");
  if (reading && location.pathname === "/roadmaps") history.replaceState(null, "", reading.href);
  const body = new URLSearchParams();
  new FormData(form, e.submitter).forEach((v, k) => body.append(k, String(v)));
  const failed = (text: string) => {
    let at = document.getElementById("star-failed");
    if (!at) {
      at = document.createElement("p");
      at.id = "star-failed";
      at.className = "notes mt-4";
      at.setAttribute("role", "alert");
      (document.querySelector("#main h1")?.parentElement ?? form).after(at);
    }
    at.textContent = text;
  };
  fetch(form.action, { method: "POST", body, redirect: "manual" })
    .then(
      (r) => {
        if (r.type !== "opaqueredirect") return failed(`The ${what} wasn't saved. Reload the page and try again.`);
        const next = form.querySelector<HTMLInputElement>("[name=on]");
        if (next) {
          const on = next.value === "1";
          form.querySelector("button")?.setAttribute("aria-pressed", String(on));
          next.value = on ? "0" : "1";
        }
        form.closest("details")?.removeAttribute("open");
        document.getElementById("star-failed")?.remove();
        if (document.querySelector("#main[hx-get]")) htmx.trigger("#main", "sse:board");
      },
      () => failed(`Overwatch can't be reached, so the ${what} wasn't saved.`),
    )
    .finally(() => delete form.dataset.sending);
});
