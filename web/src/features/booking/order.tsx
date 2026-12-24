import { rupiah } from "@/lib/format";
import type { Booking } from "@/lib/types";

export function Order({ booking }: { booking: Booking }) {
  return (
    <table className="mt-8 w-full text-left">
      <caption className="pb-2 text-left text-lg font-bold">Rincian</caption>
      <thead className="sr-only"><tr><th>Kursi</th><th>Harga</th></tr></thead>
      <tbody>
        {booking.seats.map((s) => (
          <tr key={s.seat_id} className="border-b border-line">
            <td className="py-3 text-soft">Kursi {s.label}</td>
            <td className="py-3 text-right tabular-nums">{rupiah(s.price_idr)}</td>
          </tr>
        ))}
        <tr>
          <th className="py-4 font-bold">Total</th>
          <td className="py-4 text-right text-xl font-bold tabular-nums">{rupiah(booking.total_idr)}</td>
        </tr>
      </tbody>
    </table>
  );
}
