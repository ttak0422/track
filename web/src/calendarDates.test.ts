import { expect, it } from "vitest";
import { calendarWeek, calendarDateKey, calendarDayRange, isCalendarDay } from "./calendarDates";

it("finds display-zone boundaries independent of the device, including folds and gaps", () => {
  expect(calendarDayRange("2026-03-08","America/New_York")).toEqual({start:Date.parse("2026-03-08T00:00:00-05:00"),end:Date.parse("2026-03-09T00:00:00-04:00"),minutes:1380});
  expect(calendarDayRange("2026-11-01","America/New_York").minutes).toBe(1500);
  expect(calendarDayRange("2026-09-06","America/Santiago")).toEqual({start:Date.parse("2026-09-06T01:00:00-03:00"),end:Date.parse("2026-09-07T00:00:00-03:00"),minutes:1380});
  expect(calendarDayRange("2026-04-05","Australia/Lord_Howe").minutes).toBe(1470);
  const skipped=calendarDayRange("2011-12-30","Pacific/Apia"); expect(skipped.minutes).toBe(0); expect(skipped.start).toBe(skipped.end);
});

it("uses the display zone for today", () => {
  const instant=Date.parse("2027-01-01T00:30:00Z");
  expect(calendarDateKey(instant,"America/Los_Angeles")).toBe("2026-12-31");
  expect(calendarDateKey(instant,"Asia/Tokyo")).toBe("2027-01-01");
});

it("rejects impossible civil dates rather than normalizing them into another day", () => {
  expect(isCalendarDay("2024-02-29")).toBe(true);
  for (const day of ["2026-02-29","2026-13-01","2026-01-32","2026-1-1"]) {
    expect(isCalendarDay(day)).toBe(false); expect(calendarDayRange(day,"UTC").minutes).toBe(0);
  }
});

it("aligns Sunday weeks across years, leap days and DST boundaries", () => {
  expect(calendarWeek("2027-01-01")).toEqual([
    "2026-12-27", "2026-12-28", "2026-12-29", "2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02",
  ]);
  expect(calendarWeek("2024-02-29")[4]).toBe("2024-02-29");
  expect(calendarWeek("2026-03-08")).toEqual([
    "2026-03-08", "2026-03-09", "2026-03-10", "2026-03-11", "2026-03-12", "2026-03-13", "2026-03-14",
  ]);
  expect(calendarWeek("2026-11-01")[6]).toBe("2026-11-07");
});

it("aligns Monday weeks by civil dates, retaining Sunday at the end", () => {
  expect(calendarWeek("2027-01-03", 1)).toEqual(["2026-12-28","2026-12-29","2026-12-30","2026-12-31","2027-01-01","2027-01-02","2027-01-03"]);
  expect(calendarWeek("2011-12-30", 1)).toContain("2011-12-30");
});
