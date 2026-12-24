import { Clock } from "lucide-react";
import { sisaWaktu } from "@/lib/format";

type Props = { label: string; left: number | null; whole?: number };

// Berubah merah pada menit terakhir. Garis di bawahnya muncul bila lama waktunya diketahui.
export function Countdown({ label, left, whole }: Props) {
  const last = left !== null && left < 60_000;
  return (
    <div className={`overflow-hidden rounded-lg transition-colors duration-500 ${last ? "bg-bad/8 text-bad" : "bg-brand-soft text-brand-deep"}`}>
      <p className="flex min-h-11 items-center gap-2 px-3 py-2 text-sm font-medium whitespace-nowrap sm:px-4">
        <Clock />
        {label}
        <span role="timer" className="ml-auto text-lg font-bold tabular-nums">{left !== null && sisaWaktu(left)}</span>
      </p>
      {whole && <span aria-hidden className="block h-1 origin-left bg-current transition-transform duration-500 ease-linear" style={{ scale: `${Math.min(1, (left ?? whole) / whole)} 1` }} />}
    </div>
  );
}
