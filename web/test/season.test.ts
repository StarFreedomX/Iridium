import { expect, test } from "vitest";
import { activeFestival, festivalForDate } from "../src/festival/calendar";
import { dongzhiDay, qingmingDay, springZodiacIndex, toLunarDate } from "../src/festival/lunar";
import { readDongzhiFood, readSeason } from "../src/fun";
import { frost } from "../src/season";

test("auto follows the four solar-term seasons across the year and respects pinned or off modes", () => {
  const auto = (month: number, day: number) => frost("auto", new Date(2026, month - 1, day));
  expect(auto(2, 3)).toBe("winter");
  expect(auto(2, 4)).toBe("spring");
  expect(auto(5, 4)).toBe("spring");
  expect(auto(5, 5)).toBe("summer");
  expect(auto(8, 6)).toBe("summer");
  expect(auto(8, 7)).toBe("autumn");
  expect(auto(11, 6)).toBe("autumn");
  expect(auto(11, 7)).toBe("winter");
  expect(auto(12, 17)).toBe("winter");
  expect(frost("spring", new Date(2026, 11, 22))).toBe("spring");
  expect(frost("summer", new Date(2026, 11, 22))).toBe("summer");
  expect(frost("autumn", new Date(2026, 11, 22))).toBe("autumn");
  expect(frost("winter", new Date(2026, 5, 1))).toBe("winter");
  expect(frost("off", new Date(2026, 11, 22))).toBeNull();
});

test("festival calendar activates Christmas on Dec 23-26 in flow/auto and stays off for pinned seasons or off", () => {
  expect(festivalForDate(new Date(2026, 11, 20))).toBeNull();
  expect(festivalForDate(new Date(2026, 11, 22))).toBe("dongzhi");
  expect(festivalForDate(new Date(2026, 11, 23))).toBe("christmas");
  expect(festivalForDate(new Date(2026, 11, 24))).toBe("christmas");
  expect(festivalForDate(new Date(2026, 11, 25))).toBe("christmas");
  expect(festivalForDate(new Date(2026, 11, 26))).toBe("christmas");
  expect(festivalForDate(new Date(2026, 11, 27))).toBeNull();

  const eve = new Date(2026, 11, 24);
  expect(activeFestival("flow", eve)).toBe("christmas");
  expect(activeFestival("auto", eve)).toBe("christmas");
  expect(activeFestival("winter", eve)).toBeNull();
  expect(activeFestival("spring", eve)).toBeNull();
  expect(activeFestival("off", eve)).toBeNull();
});

test("readSeason defaults unset and legacy values to flow while keeping explicit choices", () => {
  expect(readSeason(null)).toBe("flow");
  expect(readSeason("")).toBe("flow");
  expect(readSeason("solstice")).toBe("flow");
  expect(readSeason("mixed")).toBe("flow");
  expect(readSeason("christmas")).toBe("flow");
  expect(readSeason("auto")).toBe("auto");
  expect(readSeason("flow")).toBe("flow");
  expect(readSeason("spring")).toBe("spring");
  expect(readSeason("summer")).toBe("summer");
  expect(readSeason("autumn")).toBe("autumn");
  expect(readSeason("winter")).toBe("winter");
  expect(readSeason("off")).toBe("off");
});

test("lunar calendar matches HKO/PMO dates including 2027 CNY, small/large 除夕, and 2033 leap 11th month", () => {
  // 2026 CNY Feb 17 (丙午马年), 除夕 Feb 16 (腊月廿九, 29-day small month)
  expect(toLunarDate(new Date(2026, 1, 16))).toEqual({ year: 2025, month: 12, day: 29, isLeap: false, monthDays: 29 });
  expect(toLunarDate(new Date(2026, 1, 17))).toEqual({ year: 2026, month: 1, day: 1, isLeap: false, monthDays: 30 });
  expect(springZodiacIndex(new Date(2026, 1, 16))).toBe(6); // 除夕 welcomes 马年
  expect(springZodiacIndex(new Date(2026, 1, 17))).toBe(6);

  // 2027 CNY Feb 6 (丁未羊年), 除夕 Feb 5
  expect(toLunarDate(new Date(2027, 1, 5))).toEqual({ year: 2026, month: 12, day: 29, isLeap: false, monthDays: 29 });
  expect(toLunarDate(new Date(2027, 1, 6))).toEqual({ year: 2027, month: 1, day: 1, isLeap: false, monthDays: 30 });
  expect(springZodiacIndex(new Date(2027, 1, 5))).toBe(7); // 羊年

  // 2030 CNY Feb 3 (庚戌狗年), 除夕 Feb 2 (腊月三十, 30-day large month)
  expect(toLunarDate(new Date(2030, 1, 2))).toEqual({ year: 2029, month: 12, day: 30, isLeap: false, monthDays: 30 });
  expect(toLunarDate(new Date(2030, 1, 3))).toEqual({ year: 2030, month: 1, day: 1, isLeap: false, monthDays: 29 });

  // 2033 leap 11th month (0x04afb): Mid-Autumn is Sep 8, 2033 (not Oct 7!)
  expect(toLunarDate(new Date(2033, 8, 8))).toEqual({ year: 2033, month: 8, day: 15, isLeap: false, monthDays: 29 });
  expect(toLunarDate(new Date(2033, 11, 22))?.isLeap).toBe(true);
  expect(toLunarDate(new Date(2033, 11, 22))?.month).toBe(11);
});

test("festival calendar activates Spring Festival from 除夕 through 正月初七", () => {
  // 2027: 除夕 Feb 5 -> 初七 Feb 12
  expect(festivalForDate(new Date(2027, 1, 4))).toBeNull();
  expect(festivalForDate(new Date(2027, 1, 5))).toBe("spring-festival");
  expect(festivalForDate(new Date(2027, 1, 6))).toBe("spring-festival");
  expect(festivalForDate(new Date(2027, 1, 12))).toBe("spring-festival");
  expect(festivalForDate(new Date(2027, 1, 13))).toBeNull();
  expect(activeFestival("flow", new Date(2027, 1, 6))).toBe("spring-festival");
  expect(activeFestival("auto", new Date(2027, 1, 6))).toBe("spring-festival");
  expect(activeFestival("winter", new Date(2027, 1, 6))).toBeNull();
  expect(activeFestival("off", new Date(2027, 1, 6))).toBeNull();
});

test("festival calendar activates Lantern Festival from 正月十四 through 正月十六", () => {
  // 2026: 正月十五 is Mar 3 -> Mar 2..4
  expect(festivalForDate(new Date(2026, 2, 1))).toBeNull();
  expect(festivalForDate(new Date(2026, 2, 2))).toBe("lantern");
  expect(festivalForDate(new Date(2026, 2, 3))).toBe("lantern");
  expect(festivalForDate(new Date(2026, 2, 4))).toBe("lantern");
  expect(festivalForDate(new Date(2026, 2, 5))).toBeNull();

  // 2027: 正月初一 is Feb 6 -> 正月十五 is Feb 20 -> Feb 19..21
  expect(festivalForDate(new Date(2027, 1, 18))).toBeNull();
  expect(festivalForDate(new Date(2027, 1, 19))).toBe("lantern");
  expect(festivalForDate(new Date(2027, 1, 20))).toBe("lantern");
  expect(festivalForDate(new Date(2027, 1, 21))).toBe("lantern");
  expect(festivalForDate(new Date(2027, 1, 22))).toBeNull();
  expect(activeFestival("flow", new Date(2027, 1, 20))).toBe("lantern");
  expect(activeFestival("auto", new Date(2027, 1, 20))).toBe("lantern");
  expect(activeFestival("spring", new Date(2027, 1, 20))).toBeNull();
});

test("festival calendar activates Qingming across solar-term April 4/5 years", () => {
  expect(qingmingDay(2025)).toBe(4);
  expect(qingmingDay(2026)).toBe(5);
  expect(qingmingDay(2027)).toBe(5);
  expect(qingmingDay(2028)).toBe(4);
  expect(qingmingDay(2030)).toBe(5);

  // 2025: Apr 4 -> Apr 3..5
  expect(festivalForDate(new Date(2025, 3, 2))).toBeNull();
  expect(festivalForDate(new Date(2025, 3, 3))).toBe("qingming");
  expect(festivalForDate(new Date(2025, 3, 4))).toBe("qingming");
  expect(festivalForDate(new Date(2025, 3, 5))).toBe("qingming");
  expect(festivalForDate(new Date(2025, 3, 6))).toBeNull();

  // 2026: Apr 5 -> Apr 4..6
  expect(festivalForDate(new Date(2026, 3, 3))).toBeNull();
  expect(festivalForDate(new Date(2026, 3, 4))).toBe("qingming");
  expect(festivalForDate(new Date(2026, 3, 5))).toBe("qingming");
  expect(festivalForDate(new Date(2026, 3, 6))).toBe("qingming");
  expect(festivalForDate(new Date(2026, 3, 7))).toBeNull();
  expect(activeFestival("flow", new Date(2026, 3, 5))).toBe("qingming");
  expect(activeFestival("spring", new Date(2026, 3, 5))).toBeNull();
});

test("festival calendar activates Dragon Boat Festival from 五月初四 through 五月初六", () => {
  // 2026: 五月初五 is Jun 19 -> Jun 18..20
  expect(festivalForDate(new Date(2026, 5, 17))).toBeNull();
  expect(festivalForDate(new Date(2026, 5, 18))).toBe("duanwu");
  expect(festivalForDate(new Date(2026, 5, 19))).toBe("duanwu");
  expect(festivalForDate(new Date(2026, 5, 20))).toBe("duanwu");
  expect(festivalForDate(new Date(2026, 5, 21))).toBeNull();

  // 2027: 五月初五 is Jun 9 -> Jun 8..10
  expect(festivalForDate(new Date(2027, 5, 7))).toBeNull();
  expect(festivalForDate(new Date(2027, 5, 8))).toBe("duanwu");
  expect(festivalForDate(new Date(2027, 5, 9))).toBe("duanwu");
  expect(festivalForDate(new Date(2027, 5, 10))).toBe("duanwu");
  expect(festivalForDate(new Date(2027, 5, 11))).toBeNull();
  expect(activeFestival("flow", new Date(2026, 5, 19))).toBe("duanwu");
  expect(activeFestival("summer", new Date(2026, 5, 19))).toBeNull();
});

test("festival calendar activates Qixi from 七月初六 through 七月初八", () => {
  // 2026: 七月初七 is Aug 19 -> Aug 18..20
  expect(festivalForDate(new Date(2026, 7, 17))).toBeNull();
  expect(festivalForDate(new Date(2026, 7, 18))).toBe("qixi");
  expect(festivalForDate(new Date(2026, 7, 19))).toBe("qixi");
  expect(festivalForDate(new Date(2026, 7, 20))).toBe("qixi");
  expect(festivalForDate(new Date(2026, 7, 21))).toBeNull();

  // 2027: 七月初七 is Aug 8 -> Aug 7..9
  expect(festivalForDate(new Date(2027, 7, 6))).toBeNull();
  expect(festivalForDate(new Date(2027, 7, 7))).toBe("qixi");
  expect(festivalForDate(new Date(2027, 7, 8))).toBe("qixi");
  expect(festivalForDate(new Date(2027, 7, 9))).toBe("qixi");
  expect(festivalForDate(new Date(2027, 7, 10))).toBeNull();
  expect(activeFestival("flow", new Date(2026, 7, 19))).toBe("qixi");
  expect(activeFestival("autumn", new Date(2026, 7, 19))).toBeNull();
});

test("festival calendar activates Mid-Autumn from 八月十四 through 八月十六 including 2033", () => {
  // 2026: 八月十五 is Sep 25 -> Sep 24..26
  expect(festivalForDate(new Date(2026, 8, 23))).toBeNull();
  expect(festivalForDate(new Date(2026, 8, 24))).toBe("midautumn");
  expect(festivalForDate(new Date(2026, 8, 25))).toBe("midautumn");
  expect(festivalForDate(new Date(2026, 8, 26))).toBe("midautumn");
  expect(festivalForDate(new Date(2026, 8, 27))).toBeNull();

  // 2033: verified leap-11th-month year -> 八月十五 is Sep 8 -> Sep 7..9
  expect(festivalForDate(new Date(2033, 8, 6))).toBeNull();
  expect(festivalForDate(new Date(2033, 8, 7))).toBe("midautumn");
  expect(festivalForDate(new Date(2033, 8, 8))).toBe("midautumn");
  expect(festivalForDate(new Date(2033, 8, 9))).toBe("midautumn");
  expect(festivalForDate(new Date(2033, 8, 10))).toBeNull();
  expect(activeFestival("flow", new Date(2026, 8, 25))).toBe("midautumn");
  expect(activeFestival("autumn", new Date(2026, 8, 25))).toBeNull();
});

test("festival calendar activates Chongyang from 九月初八 through 九月初十", () => {
  // 2026: 九月初九 is Oct 18 -> Oct 17..19
  expect(festivalForDate(new Date(2026, 9, 16))).toBeNull();
  expect(festivalForDate(new Date(2026, 9, 17))).toBe("chongyang");
  expect(festivalForDate(new Date(2026, 9, 18))).toBe("chongyang");
  expect(festivalForDate(new Date(2026, 9, 19))).toBe("chongyang");
  expect(festivalForDate(new Date(2026, 9, 20))).toBeNull();

  // 2027: 九月初九 is Oct 8 -> Oct 7..9
  expect(festivalForDate(new Date(2027, 9, 6))).toBeNull();
  expect(festivalForDate(new Date(2027, 9, 7))).toBe("chongyang");
  expect(festivalForDate(new Date(2027, 9, 8))).toBe("chongyang");
  expect(festivalForDate(new Date(2027, 9, 9))).toBe("chongyang");
  expect(festivalForDate(new Date(2027, 9, 10))).toBeNull();
  expect(activeFestival("flow", new Date(2026, 9, 18))).toBe("chongyang");
  expect(activeFestival("autumn", new Date(2026, 9, 18))).toBeNull();
});

test("festival calendar activates Halloween Oct 30-Nov 1 with lunar Chongyang precedence on 2025-10-30", () => {
  // Normal year 2026: Oct 30..Nov 1
  expect(festivalForDate(new Date(2026, 9, 29))).toBeNull();
  expect(festivalForDate(new Date(2026, 9, 30))).toBe("halloween");
  expect(festivalForDate(new Date(2026, 9, 31))).toBe("halloween");
  expect(festivalForDate(new Date(2026, 10, 1))).toBe("halloween");
  expect(festivalForDate(new Date(2026, 10, 2))).toBeNull();

  // Rare overlap year 2025: Chongyang is Oct 29 (9/9) -> 9/10 is Oct 30 (lunar precedence)
  expect(festivalForDate(new Date(2025, 9, 29))).toBe("chongyang");
  expect(festivalForDate(new Date(2025, 9, 30))).toBe("chongyang");
  expect(festivalForDate(new Date(2025, 9, 31))).toBe("halloween");
  expect(festivalForDate(new Date(2025, 10, 1))).toBe("halloween");
  expect(activeFestival("flow", new Date(2026, 9, 31))).toBe("halloween");
  expect(activeFestival("autumn", new Date(2026, 9, 31))).toBeNull();
});

test("festival calendar activates Dongzhi for 2 days ending Dec 21/22 with zero overlap with Christmas", () => {
  expect(dongzhiDay(2021)).toBe(21);
  expect(dongzhiDay(2025)).toBe(21);
  expect(dongzhiDay(2026)).toBe(22);
  expect(dongzhiDay(2027)).toBe(22);
  expect(dongzhiDay(2028)).toBe(21);

  // 2025: Dec 21 -> Dec 20..21
  expect(festivalForDate(new Date(2025, 11, 19))).toBeNull();
  expect(festivalForDate(new Date(2025, 11, 20))).toBe("dongzhi");
  expect(festivalForDate(new Date(2025, 11, 21))).toBe("dongzhi");
  expect(festivalForDate(new Date(2025, 11, 22))).toBeNull();

  // 2026: Dec 22 -> Dec 21..22, then Dec 23 -> Christmas (clean handoff)
  expect(festivalForDate(new Date(2026, 11, 20))).toBeNull();
  expect(festivalForDate(new Date(2026, 11, 21))).toBe("dongzhi");
  expect(festivalForDate(new Date(2026, 11, 22))).toBe("dongzhi");
  expect(festivalForDate(new Date(2026, 11, 23))).toBe("christmas");
  expect(activeFestival("flow", new Date(2026, 11, 22))).toBe("dongzhi");
  expect(activeFestival("winter", new Date(2026, 11, 22))).toBeNull();

  // North/South preference defaults to dumpling and accepts tangyuan
  expect(readDongzhiFood(null)).toBe("dumpling");
  expect(readDongzhiFood("")).toBe("dumpling");
  expect(readDongzhiFood("dumpling")).toBe("dumpling");
  expect(readDongzhiFood("tangyuan")).toBe("tangyuan");
});
