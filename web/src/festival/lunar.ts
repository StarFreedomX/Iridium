/**
 * Chinese lunisolar calendar lookup (2020-2040, Beijing Standard Time / UTC+8),
 * verified against Hong Kong Observatory and Purple Mountain Observatory tables
 * (including the 2033 leap 11th month: 0x04afb).
 *
 * Each 20-bit entry encodes one lunar year:
 * - bits 0..3:  leap month number (0 = none, 1..12 = leap after month k)
 * - bits 4..15: regular months 1..12 lengths (bit 0x8000 = month 1 ... 0x10 = month 12; 1 = 30d, 0 = 29d)
 * - bit 16:     leap month length (1 = 30d, 0 = 29d)
 */
const LUNAR_BASE_YEAR = 2020;
const LUNAR_BASE_UTC = Date.UTC(2020, 0, 25); // 2020-01-25 = 庚子年 正月初一
const DAY_MS = 86_400_000;

const LUNAR_INFO: readonly number[] = [
  0x07954, // 2020 (闰4月)
  0x06aa0, // 2021
  0x0ad50, // 2022
  0x05b52, // 2023 (闰2月)
  0x04b60, // 2024
  0x0a6e6, // 2025 (闰6月)
  0x0a4e0, // 2026
  0x0d260, // 2027 (CNY 2027-02-06)
  0x0ea65, // 2028 (闰5月)
  0x0d530, // 2029
  0x05aa0, // 2030 (CNY 2030-02-03)
  0x076a3, // 2031 (闰3月)
  0x096d0, // 2032
  0x04afb, // 2033 (闰11月, PMO/HKO verified)
  0x04ad0, // 2034
  0x0a4d0, // 2035
  0x1d0b6, // 2036 (闰6月)
  0x0d250, // 2037
  0x0d520, // 2038
  0x0dd45, // 2039 (闰5月)
  0x0b5a0, // 2040
];

export type LunarDate = {
  year: number;
  month: number;
  day: number;
  isLeap: boolean;
  monthDays: number;
};

function leapMonth(info: number): number {
  return info & 0xf;
}

function leapDays(info: number): number {
  return leapMonth(info) ? (info & 0x10000 ? 30 : 29) : 0;
}

function regularMonthDays(info: number, month: number): number {
  return info & (0x10000 >> month) ? 30 : 29;
}

function lunarYearDays(info: number): number {
  let days = 348;
  for (let bit = 0x8000; bit > 0x8; bit >>= 1) {
    if (info & bit) days += 1;
  }
  return days + leapDays(info);
}

/** Converts a local calendar Date into its Chinese lunisolar date (returns null outside 2020-2040). */
export function toLunarDate(date: Date): LunarDate | null {
  const utcDay = Date.UTC(date.getFullYear(), date.getMonth(), date.getDate());
  let offset = Math.round((utcDay - LUNAR_BASE_UTC) / DAY_MS);
  if (offset < 0) return null;

  let idx = 0;
  while (idx < LUNAR_INFO.length) {
    const yd = lunarYearDays(LUNAR_INFO[idx]!);
    if (offset < yd) break;
    offset -= yd;
    idx++;
  }
  if (idx >= LUNAR_INFO.length) return null;

  const info = LUNAR_INFO[idx]!;
  const leap = leapMonth(info);
  let isLeap = false;
  let month = 1;
  let days = 29;

  for (month = 1; month <= 12; month++) {
    days = regularMonthDays(info, month);
    if (offset < days) break;
    offset -= days;
    if (leap > 0 && month === leap) {
      days = leapDays(info);
      if (offset < days) {
        isLeap = true;
        break;
      }
      offset -= days;
    }
  }

  return {
    year: LUNAR_BASE_YEAR + idx,
    month,
    day: offset + 1,
    isLeap,
    monthDays: days,
  };
}

/** Returns true on Chinese New Year's Eve (除夕: the final day of the 12th regular lunar month, day 29 or 30). */
export function isLunarNewYearsEve(lunar: LunarDate): boolean {
  return !lunar.isLeap && lunar.month === 12 && lunar.day === lunar.monthDays;
}

/** Returns the 0..11 zodiac index (0=鼠 .. 6=马 .. 11=猪), advancing on 除夕 to welcome the incoming year. */
export function springZodiacIndex(date: Date): number {
  const lunar = toLunarDate(date);
  const year = lunar ? (isLunarNewYearsEve(lunar) ? lunar.year + 1 : lunar.year) : date.getFullYear();
  return (((year - 4) % 12) + 12) % 12;
}

/** Day of April (4 or 5) on which Qingming (清明) falls in China Standard Time (UTC+8).
 *  Uses the standard 21st-century solar-term formula (verified against PMO/HKO 2020-2040). */
export function qingmingDay(year: number): number {
  if (year >= 2000 && year <= 2099) {
    const yy = year % 100;
    return Math.floor(yy * 0.2422 + 4.81) - Math.floor(yy / 4);
  }
  return 5;
}

/** Day of December (21 or 22) on which Winter Solstice (冬至) falls in China Standard Time (UTC+8).
 *  Uses the 21st-century solar-term formula with the 2021 ShouXing correction (verified 2020-2040). */
export function dongzhiDay(year: number): number {
  if (year === 2021) return 21;
  if (year >= 2000 && year <= 2099) {
    const yy = year % 100;
    return Math.floor(yy * 0.2422 + 21.94) - Math.floor(yy / 4);
  }
  return 22;
}
