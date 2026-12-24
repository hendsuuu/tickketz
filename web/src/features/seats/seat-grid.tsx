"use client";

import { memo, useMemo, useState, type KeyboardEvent } from "react";
import { MicVocal } from "lucide-react";
import { rupiah } from "@/lib/format";
import type { Section } from "@/lib/types";
import type { Seat } from "./merge";

const statusText = { available: "tersedia", held: "sedang dipegang orang lain", sold: "terjual" };

type SeatButtonProps = {
  seat: Seat;
  chosen: boolean;
  tabbable: boolean;
  onToggle: (seat: Seat) => void;
};

// Peta bisa berisi 2.000 kursi. Memo membuat satu kabar hanya menggambar ulang kursinya sendiri.
const SeatButton = memo(function SeatButton({ seat, chosen, tabbable, onToggle }: SeatButtonProps) {
  const free = seat.status === "available";
  return (
    <button
      type="button"
      className="seat"
      data-pos={`${seat.row}:${seat.col}`}
      data-status={seat.status}
      aria-pressed={chosen}
      aria-disabled={!free}
      aria-label={`Kursi ${seat.label}, ${rupiah(seat.price_idr)}, ${chosen ? "kamu pilih" : statusText[seat.status]}`}
      tabIndex={tabbable ? 0 : -1}
      onClick={() => free && onToggle(seat)}
    >
      <span aria-hidden>{seat.col}</span>
    </button>
  );
});

const moves: Record<string, [number, number]> = { ArrowUp: [-1, 0], ArrowDown: [1, 0], ArrowLeft: [0, -1], ArrowRight: [0, 1] };

type SectionGridProps = {
  section: Section;
  seats: Seat[];
  chosen: ReadonlySet<string>;
  onToggle: (seat: Seat) => void;
};

function SectionGrid({ section, seats, chosen, onToggle }: SectionGridProps) {
  const rows = useMemo(() => [...Map.groupBy(seats, (s) => s.row).values()], [seats]);
  // Satu bagian cukup satu perhentian Tab; di dalamnya berpindah dengan tombol panah.
  const [active, setActive] = useState("");
  const first = seats[0];
  const current = active || (first ? `${first.row}:${first.col}` : "");

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const move = moves[e.key];
    const pos = (e.target as HTMLElement).dataset.pos;
    if (!move || !pos) return;
    e.preventDefault();
    const [row = 0, col = 0] = pos.split(":").map(Number);
    e.currentTarget.querySelector<HTMLElement>(`[data-pos="${row + move[0]}:${col + move[1]}"]`)?.focus();
  };

  return (
    <section aria-labelledby={`bagian-${section.id}`} className="mt-8">
      <h2 id={`bagian-${section.id}`} className="flex items-baseline justify-center gap-3">
        {section.name}
        <span className="text-sm font-medium text-soft">{rupiah(section.price_idr)}</span>
      </h2>
      <div className="mt-3 overflow-x-auto pb-2">
        <div
          role="group"
          aria-label={`Kursi ${section.name}`}
          className="mx-auto grid w-max gap-1 p-1 sm:gap-1.5"
          onKeyDown={onKeyDown}
          onFocus={(e) => setActive((e.target as HTMLElement).dataset.pos ?? "")}
        >
          {rows.map((row) => (
            <div key={row[0]?.row} className="flex items-center gap-1 sm:gap-1.5">
              <span aria-hidden className="w-5 text-center text-xs sm:w-6 font-semibold text-soft">{row[0]?.label.split("-")[0]}</span>
              {row.map((seat) => (
                <SeatButton key={seat.id} seat={seat} chosen={chosen.has(seat.id)} tabbable={`${seat.row}:${seat.col}` === current} onToggle={onToggle} />
              ))}
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}

const legend = [
  ["Tersedia", "available", false],
  ["Pilihanmu", "available", true],
  ["Dipegang", "held", false],
  ["Terjual", "sold", false],
] as const;

type Props = {
  sections: Section[];
  seats: Seat[];
  chosen: ReadonlySet<string>;
  onToggle: (seat: Seat) => void;
};

export function SeatGrid({ sections, seats, chosen, onToggle }: Props) {
  const bySection = useMemo(() => Map.groupBy(seats, (s) => s.section_id), [seats]);
  return (
    <div className="card px-3 py-6 sm:px-6">
      <ul className="flex flex-wrap justify-center gap-x-5 gap-y-2 text-sm text-soft" aria-label="Keterangan">
        {legend.map(([label, status, chosen]) => (
          <li key={label} className="flex items-center gap-2">
            <span className="seat !size-4 !rounded" data-status={status} aria-pressed={chosen} aria-hidden />
            {label}
          </li>
        ))}
      </ul>
      <p className="mx-auto mt-6 flex max-w-lg items-center justify-center gap-2 rounded-lg bg-mist py-2.5 text-sm font-semibold text-soft"><MicVocal className="size-4.5" />Panggung</p>
      {sections.map((s) => <SectionGrid key={s.id} section={s} seats={bySection.get(s.id) ?? []} chosen={chosen} onToggle={onToggle} />)}
    </div>
  );
}
