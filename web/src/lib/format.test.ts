import { expect, test } from "vitest";
import { dueDates, addMonths, linkTitle, moneyInput, nextDue, parseMoney, perYear } from "./format";

test("amounts as people type them", () => {
  for (const [s, want] of [["1.234,56", 123456], ["1,234.56", 123456], ["49,9", 4990], ["49.90", 4990], ["0,29", 29], ["1200", 120000], ["1.200", 120000],
    ["1.200.000", 120000000], ["-250 €", -25000], ["−3,50", -350], ["12.345.678,90", 1234567890]] as const) expect(parseMoney(s), s).toBe(want);
  for (const s of ["", "abc", "1,2,3", "1.23.456", "12,345,67", "1e5", "--1", "1.234.56"]) expect(parseMoney(s), s).toBeNull();
  for (const c of [0, 5, 29, 4990, -350, 123456]) expect(parseMoney(moneyInput(c))).toBe(c);
});

test("due dates follow the server's rules", () => {
  expect(addMonths("2027-01-31", 1)).toBe("2027-02-28");
  expect(addMonths("2026-12-31", 2)).toBe("2027-02-28");
  expect(nextDue({ first_due: "2026-01-31", end_date: null, interval: 1 }, "2027-03-01")).toBe("2027-03-31");
  expect(nextDue({ first_due: "2026-01-01", end_date: "2026-12-31", interval: 12 }, "2026-06-01")).toBeNull();
  expect(nextDue({ first_due: "2026-01-01", end_date: null, interval: 0 }, "2026-06-01")).toBeNull();
  expect(perYear({ amount_cents: 1000, interval: 3 })).toBe(4000);
});

test("names of linked documents", () => {
  const name = (url: string, title = "") => linkTitle({ url, title });
  expect(name("https://paperless.example.com/documents/123/details")).toBe("Paperless-Dokument 123");
  expect(name("https://example.com/dms/documents/7")).toBe("Paperless-Dokument 7");
  expect(name("https://paperless.example.com/view/4")).toBe("paperless.example.com");
  expect(name("https://x.example/documents/1/", "Police")).toBe("Police");
});

test("due dates within a range", () => {
  expect(dueDates({ first_due: "2026-01-31", end_date: "2026-04-30", interval: 1 }, "2026-02-01", "2026-12-31")).toEqual(["2026-02-28", "2026-03-31", "2026-04-30"]);
  expect(dueDates({ first_due: "2026-05-01", end_date: null, interval: 0 }, "2026-01-01", "2026-12-31")).toEqual(["2026-05-01"]);
  expect(dueDates({ first_due: null, end_date: null, interval: 1 }, "2026-01-01", "2026-12-31")).toEqual([]);
});
