// The eight dots (internal/webapp/web/planet.js, dots): pressed, a planet is chosen; drawn along, the planets go
// with the hand and the nearest stays.
import { afterEach, expect, test, vi } from "vitest";
import { PLANETS, dots, type Planet } from "../../internal/webapp/web/planet.js";

const ROW = 24, BIG = 34;
let off: (() => void) | undefined;
afterEach(() => (off?.(), (off = undefined), document.body.replaceChildren()));

function made() {
  const host = document.body.appendChild(document.createElement("div"));
  const planet = { name: "venus", set: vi.fn(), scrub: vi.fn(), settle: vi.fn(), onName: () => () => {} };
  off = dots(host, planet as unknown as Planet, true);
  const keys = [...host.querySelectorAll("button")];
  host.style.setProperty("--row", `${ROW}px`);
  host.style.setProperty("--more", `${BIG - ROW}px`);
  host.getBoundingClientRect = () => new DOMRect(0, 0, ROW * 7 + BIG, 44);
  const at = (type: string, i: number, t: number) => {
    const e = new MouseEvent(type, { bubbles: true, clientX: BIG / 2 + i * ROW, button: 0 });
    Object.defineProperties(e, { pointerId: { value: 1 }, pointerType: { value: "touch" }, timeStamp: { value: t } });
    keys[Math.max(0, Math.min(7, Math.round(i)))]!.dispatchEvent(e);
  };
  return { host, planet, keys, at };
}

test("drawn along, the planets follow, back too, and the nearest stays", () => {
  const { host, planet, keys, at } = made();
  at("pointerdown", 1, 0);
  at("pointermove", 2.4, 100);
  expect(planet.scrub.mock.lastCall![0]).toBeCloseTo(2.4);
  expect(Number(keys[2]!.style.getPropertyValue("--k"))).toBeCloseTo(0.6);
  expect(Number(keys[3]!.style.getPropertyValue("--k"))).toBeCloseTo(0.4);
  at("pointermove", 1.7, 200);
  expect(planet.scrub.mock.lastCall![0]).toBeCloseTo(1.7);
  at("pointerup", 1.7, 600);
  expect(planet.settle).toHaveBeenCalledWith(2, 0);
  expect(host.classList.contains("drawn") || keys.some((b) => b.style.getPropertyValue("--k"))).toBe(false);
  expect(planet.set).not.toHaveBeenCalled();
});

test("flicked, it goes on to the next; past an end it gives a little and comes back", () => {
  const { planet, at } = made();
  at("pointerdown", 1, 0);
  at("pointermove", 1.2, 20);
  at("pointermove", 1.4, 40);
  at("pointerup", 1.4, 41);
  expect(planet.settle.mock.lastCall![0]).toBe(2);
  at("pointerdown", 6, 1000);
  at("pointermove", 12, 1100);
  expect(planet.scrub.mock.lastCall![0]).toBeGreaterThan(7);
  expect(planet.scrub.mock.lastCall![0]).toBeLessThan(7.36);
  at("pointerup", 12, 1500);
  expect(planet.settle.mock.lastCall![0]).toBe(7);
});

test("the pointer taken away by the system lets go; a dot's own given over to the row does not", () => {
  const { host, planet, keys, at } = made();
  const lost = (el: Element) => el.dispatchEvent(Object.defineProperties(new Event("lostpointercapture", { bubbles: true }), { pointerId: { value: 1 }, timeStamp: { value: 900 } }));
  at("pointerdown", 1, 0);
  at("pointermove", 3, 100);
  lost(keys[1]!);
  expect(planet.settle).not.toHaveBeenCalled();
  lost(host);
  expect(planet.settle).toHaveBeenCalledWith(3, 0);
});

test("a press alone, the hand a little unsteady, chooses", () => {
  const { planet, keys, at } = made();
  at("pointerdown", 4, 0);
  at("pointermove", 4.1, 30);
  at("pointerup", 4.1, 60);
  keys[4]!.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 }));
  expect(planet.set).toHaveBeenCalledWith(PLANETS[4]);
  expect(planet.scrub).not.toHaveBeenCalled();
});
