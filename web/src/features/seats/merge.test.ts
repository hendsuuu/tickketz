import { describe, expect, it } from "vitest";
import { applyChanges, mergeSnapshot, type Seat } from "./merge";

const seat = (id: string, status: Seat["status"], version: number): Seat => ({
  id, section_id: "s", label: id, row: 1, col: 1, price_idr: 1000, status, version,
});

describe("peta kursi", () => {
  it("menerapkan kabar yang lebih baru saja", () => {
    const seats = [seat("a", "held", 3), seat("b", "available", 1)];
    const next = applyChanges(seats, [
      { seat_id: "a", status: "available", version: 2 },
      { seat_id: "b", status: "sold", version: 2 },
      { seat_id: "tidak-ada", status: "sold", version: 9 },
    ]);
    expect(next.map((s) => s.status)).toEqual(["held", "sold"]);
    expect(next[0]).toBe(seats[0]);
  });

  it("tidak memundurkan kursi saat snapshot lama datang belakangan", () => {
    const cached = [seat("a", "sold", 5), seat("b", "available", 1)];
    const merged = mergeSnapshot(cached, [seat("a", "held", 4), seat("b", "held", 2)]);
    expect(merged.map((s) => s.status)).toEqual(["sold", "held"]);
  });

  it("memakai snapshot apa adanya saat cache kosong", () => {
    const fresh = [seat("a", "held", 1)];
    expect(mergeSnapshot(undefined, fresh)).toBe(fresh);
  });

  it("sampai di keadaan yang sama apa pun urutan kabarnya", () => {
    const start = [seat("a", "available", 0)];
    const held = { seat_id: "a", status: "held", version: 1 } as const;
    const sold = { seat_id: "a", status: "sold", version: 2 } as const;
    expect(applyChanges(applyChanges(start, [held]), [sold])).toEqual(applyChanges(applyChanges(start, [sold]), [held]));
  });
});
