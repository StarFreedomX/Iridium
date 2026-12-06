// The conversation's type sizes (chat/size.ts): unset, the page's own (a 28px face, 16px logo,
// 23px lines); set, kept on this browser and put on the page; one out of its limits not taken.
import { expect, test } from "vitest";
import { applyChatSizes, chatBodyLine, chatFace, chatLogoSize, chatSizeLimits, setChatSize } from "../src/chat/size";

const css = (name: string) => document.documentElement.style.getPropertyValue(name);

test("unset: the page's own sizes", () => {
  expect(chatFace(chatSizeLimits.sender.initial)).toBe(28);
  expect(chatLogoSize(28)).toBe(16);
  expect(chatBodyLine(chatSizeLimits.body.initial)).toBe(23);
  expect(chatFace(4)).toBe(20);
  expect(chatFace(48)).toBe(64);
});

test("set: kept and on the page; out of its limits, not taken", () => {
  applyChatSizes();
  setChatSize("sender", 15);
  setChatSize("body", 17.5);
  expect(localStorage.getItem("chat-size-px:sender")).toBe("15");
  expect(css("--chat-name-size")).toBe("15px");
  expect(css("--chat-name-line")).toBe("21px");
  expect(css("--chat-body-size")).toBe("17.5px");
  expect(css("--chat-body-line")).toBe("26px");
  setChatSize("body", 200);
  setChatSize("sender", Number.NaN);
  expect(css("--chat-body-size")).toBe("17.5px");
  expect(localStorage.getItem("chat-size-px:sender")).toBe("15");
});
