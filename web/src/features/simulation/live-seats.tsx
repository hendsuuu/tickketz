"use client";

import { useSeatMap } from "@/features/seats/use-seat-map";
import { angka } from "@/lib/format";

const names = { available: "tersedia", held: "dipegang", sold: "terjual" };

export function LiveSeats({ eventId }: { eventId: string }) {
  const { data: seats } = useSeatMap(eventId);
  const rows = [...Map.groupBy(seats ?? [], (s) => `${s.section_id}:${s.row}`).values()];
  const count = (status: keyof typeof names) => seats?.filter((s) => s.status === status).length ?? 0;

  return (
    <>
      <div className="grid w-max max-w-full gap-1 overflow-x-auto p-1" role="img" aria-label={`Peta kursi: ${count("available")} tersedia, ${count("held")} dipegang, ${count("sold")} terjual`}>
        {rows.map((row) => (
          <div key={row[0]?.id} className="flex gap-1">
            {row.map((s) => <span key={s.id} className="seat" data-status={s.status} title={`${s.label}, ${names[s.status]}`} />)}
          </div>
        ))}
      </div>
      <p className="mt-4 text-sm text-soft tabular-nums">{angka(count("sold"))} terjual, {angka(count("held"))} dipegang, {angka(count("available"))} tersedia</p>
    </>
  );
}
