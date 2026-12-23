// Animation.finished without WebKit's leak. There the promise, once it is fulfilled, holds its
// animation and the animation its promise, so one whose `finished` was ever read is never let go,
// nor the element it moved. Measured in WebKit alone (2026-12-23): 25 of 25 kept after a full
// collection; in this app, 144 changes of channel left 77 of them and 43 MB, 2 and 11 MB with this.
// The same promise made from its events instead; put on the prototype, as Base UI reads it too, at
// each menu and window that closes.
export function finishedOf(a: Animation): Promise<Animation> {
  const p = new Promise<Animation>((ok, no) => {
    if (a.playState === "finished") return ok(a);
    a.addEventListener("finish", () => ok(a), { once: true });
    a.addEventListener("cancel", () => no(new DOMException("The animation was cancelled", "AbortError")), { once: true });
  });
  // As the browser's own: one cancelled that nobody waits for is no error.
  p.catch(() => {});
  return p;
}

if (typeof Animation !== "undefined")
  Object.defineProperty(Animation.prototype, "finished", {
    configurable: true,
    enumerable: true,
    get(this: Animation) {
      return finishedOf(this);
    },
  });
