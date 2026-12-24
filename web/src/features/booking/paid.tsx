"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Check, ChevronRight, Ticket as TicketIcon } from "lucide-react";
import { ConcertStrip } from "@/components/banner";
import { Notice } from "@/components/notice";
import { Status } from "@/components/status";
import { api, messageOf } from "@/lib/api";
import type { Booking, Ticket } from "@/lib/types";
import { Order } from "./order";

export function Paid({ booking }: { booking: Booking }) {
  const tickets = useQuery({ queryKey: ["tickets", booking.id], queryFn: () => api<Ticket[]>(`/v1/bookings/${booking.id}/tickets`), staleTime: Infinity });
  return (
    <>
      <Status icon={Check} tone="good" title="Tiketmu siap">Kami juga mengirimnya ke email akunmu. Satu tiket untuk satu orang.</Status>
      <div className="card mt-8 overflow-hidden">
        <div className="p-4 sm:p-5"><ConcertStrip title={booking.event_title}>{booking.seats.length} tiket</ConcertStrip></div>
        {tickets.isError && <div className="p-4"><Notice tone="bad">{messageOf(tickets.error)}</Notice></div>}
        {tickets.data && (
          <ul className="stagger border-t border-dashed border-line">
            {tickets.data.map((t) => (
              <li key={t.code} className="border-b border-line last:border-0">
                <Link href={`/tickets/${t.code}`} className="flex min-h-14 items-center gap-3 px-4 transition-colors hover:bg-mist sm:px-5">
                  <TicketIcon className="text-brand" />
                  <span className="font-semibold">Kursi {t.seat_label}</span>
                  <span className="ml-auto text-sm font-semibold text-brand">Buka tiket</span>
                  <ChevronRight className="size-4 text-brand" />
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
      <Order booking={booking} />
    </>
  );
}
