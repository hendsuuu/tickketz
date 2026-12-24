"use client";

import Link from "next/link";
import { Ticket } from "lucide-react";
import { useTimeLeft } from "@/components/clock";
import { sisaWaktu } from "@/lib/format";

type Props = { opensAt: string; startsAt: string };

export function SaleState({ opensAt, startsAt }: Props) {
  const untilOpen = useTimeLeft(opensAt);
  const untilStart = useTimeLeft(startsAt);
  if (untilOpen === null || untilStart === null) return <span>&nbsp;</span>;
  if (untilStart === 0) return <span>Penjualan ditutup</span>;
  if (untilOpen === 0) return <span>Dijual sekarang</span>;
  return <span>Dibuka dalam <span className="tabular-nums">{sisaWaktu(untilOpen)}</span></span>;
}

export function EnterQueue({ eventId, opensAt, startsAt }: Props & { eventId: string }) {
  const open = useTimeLeft(opensAt) === 0;
  const closed = useTimeLeft(startsAt) === 0;

  if (open && !closed) return <Link className="btn appear" href={`/events/${eventId}/queue`}><Ticket />Beli tiket</Link>;
  return (
    <p className="text-sm font-semibold max-lg:text-right" role="timer">
      <SaleState opensAt={opensAt} startsAt={startsAt} />
      {!closed && <span className="block font-normal text-soft">Tombol beli muncul di sini.</span>}
    </p>
  );
}
