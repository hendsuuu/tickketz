"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Armchair, CalendarDays, CircleCheck, CircleX, Clock, Hourglass, Ticket } from "lucide-react";
import { ConcertStrip } from "@/components/banner";
import { Notice } from "@/components/notice";
import { Loading, Screen } from "@/components/screen";
import { Status } from "@/components/status";
import { api, messageOf } from "@/lib/api";
import { jam, rupiah, tanggalPendek } from "@/lib/format";
import type { Booking } from "@/lib/types";

const status = {
  pending_payment: ["Menunggu pembayaran", "text-brand", Clock],
  paid: ["Lunas", "text-good", CircleCheck],
  expired: ["Waktu bayar habis", "text-soft", Hourglass],
  cancelled: ["Dibatalkan", "text-soft", CircleX],
} as const;

function Row({ booking: b }: { booking: Booking }) {
  const [label, color, Icon] = status[b.status];
  return (
    <li>
      <Link href={`/bookings/${b.id}`} className="card flex flex-wrap items-center justify-between gap-x-6 gap-y-3 p-4 transition-colors hover:border-ink">
        <ConcertStrip title={b.event_title}>
          <p className="mt-1 flex gap-1.5"><Armchair className="mt-0.5 size-4" />{b.seats.map((s) => s.label).join(", ")}</p>
          <p className="flex gap-1.5"><CalendarDays className="mt-0.5 size-4" />{tanggalPendek(b.created_at)}, {jam(b.created_at)}</p>
        </ConcertStrip>
        <div className="flex text-sm max-sm:w-full max-sm:justify-between sm:flex-col sm:items-end sm:gap-1">
          <p className={`flex items-center gap-1.5 font-semibold ${color}`}><Icon className="size-4" />{label}</p>
          <p className="font-bold tabular-nums">{rupiah(b.total_idr)}</p>
        </div>
      </Link>
    </li>
  );
}

export function BookingList() {
  const bookings = useQuery({ queryKey: ["bookings"], queryFn: () => api<Booking[]>("/v1/bookings") });
  if (bookings.isPending) return <Loading>Memuat pesanan</Loading>;

  return (
    <Screen>
      {bookings.data?.length !== 0 && <h1>Pesanan saya</h1>}
      {bookings.isError && <div className="mt-6"><Notice tone="bad">{messageOf(bookings.error)}</Notice></div>}
      {bookings.data?.length === 0 && (
        <Status icon={Ticket} title="Belum ada pesanan" action={<Link className="btn" href="/">Lihat konser</Link>}>Pesanan muncul di sini begitu kamu mengunci kursi.</Status>
      )}
      <ul className="stagger mt-6 grid gap-3">{bookings.data?.map((b) => <Row key={b.id} booking={b} />)}</ul>
    </Screen>
  );
}
