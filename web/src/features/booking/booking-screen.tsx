"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Armchair, CircleX, CreditCard, Hourglass, LoaderCircle, SearchX, Ticket, Users, X } from "lucide-react";
import { ConcertStrip } from "@/components/banner";
import { useTimeLeft } from "@/components/clock";
import { Countdown } from "@/components/countdown";
import { Notice } from "@/components/notice";
import { Loading, Screen } from "@/components/screen";
import { Status } from "@/components/status";
import { api, ApiError, messageOf } from "@/lib/api";
import { rupiah } from "@/lib/format";
import { paymentLink } from "@/lib/safe";
import type { Booking, Payment } from "@/lib/types";
import { Order } from "./order";
import { Paid } from "./paid";
import { useBooking, usePayment } from "./use-booking";

function PayButton({ payment, error }: { payment: Payment | undefined; error: Error | null }) {
  if (error) return <Notice>{messageOf(error)}. Halaman ini mencoba lagi sendiri.</Notice>;
  if (!payment || payment.status === "preparing") return <button className="btn" disabled><LoaderCircle className="animate-spin" />Menyiapkan pembayaran</button>;
  if (payment.status === "succeeded") return <Notice tone="good">Pembayaran diterima. Tiketmu sedang dibuat.</Notice>;
  if (payment.status !== "pending") return <Notice>Memeriksa status pembayaran.</Notice>;

  const href = paymentLink(payment.redirect_url);
  if (!href) return <Notice tone="bad">Alamat halaman pembayaran tidak valid.</Notice>;
  return <a className="btn" href={href}><CreditCard />Bayar {rupiah(payment.amount_idr)}</a>;
}

function Pending({ booking, payment, error }: { booking: Booking; payment: Payment | undefined; error: Error | null }) {
  const left = useTimeLeft(booking.expires_at);
  const queryClient = useQueryClient();
  const [asking, setAsking] = useState(false);
  const cancel = useMutation({
    mutationFn: () => api(`/v1/bookings/${booking.id}`, { method: "DELETE" }),
    onSettled: () => queryClient.invalidateQueries({ queryKey: ["booking", booking.id] }),
  });
  const over = left === 0;
  const whole = Date.parse(booking.expires_at) - Date.parse(booking.created_at);

  return (
    <>
      <h1>Selesaikan pembayaran</h1>
      <div className="mt-5"><Countdown label={over ? "Waktu bayar habis" : "Kursimu terkunci selama"} left={left} whole={whole} /></div>
      <div className="card mt-4 p-4 sm:p-5"><ConcertStrip title={booking.event_title}><p className="mt-1 flex items-center gap-1.5"><Armchair className="size-4" />{booking.seats.length} kursi</p></ConcertStrip></div>
      <Order booking={booking} />
      <div className="mt-6 grid gap-4">
        {over ? <Notice>Melepas kursi. Pembayaran yang masuk setelah ini dikembalikan penuh.</Notice> : <PayButton payment={payment} error={error} />}
        {cancel.isError && <Notice tone="bad">{messageOf(cancel.error)}</Notice>}
        {!over && payment?.status !== "succeeded" && (
          asking ? (
            <div className="flex flex-wrap items-center gap-3">
              <p className="mr-auto text-sm font-semibold">Batalkan pesanan? Kursimu langsung bisa diambil orang lain.</p>
              <button className="btn-quiet" onClick={() => setAsking(false)}>Tidak jadi</button>
              <button className="btn" onClick={() => cancel.mutate()} disabled={cancel.isPending}>Batalkan pesanan</button>
            </div>
          ) : (
            <button className="btn-text justify-self-center" onClick={() => setAsking(true)}><X className="size-4.5" />Batalkan pesanan</button>
          )
        )}
      </div>
    </>
  );
}

function Closed({ booking, payment }: { booking: Booking; payment: Payment | undefined }) {
  const status = payment?.status;
  const refund = status === "succeeded" || status === "refund_pending" || status === "refunded";
  const heading = booking.status === "expired" ? "Waktu bayar habis" : status === "failed" ? "Pembayaran gagal" : "Pesanan dibatalkan";
  return (
    <>
      <Status
        icon={booking.status === "expired" ? Hourglass : CircleX}
        title={heading}
        action={<Link className="btn" href={`/events/${booking.event_id}/queue`}><Users />Masuk antrean lagi</Link>}
      >
        Kursi {booking.seats.map((s) => s.label).join(", ")} sudah dilepas dan bisa diambil orang lain.
      </Status>
      {refund && (
        <div className="mt-6">
          <Notice tone={status === "refunded" ? "good" : "info"}>
            {status === "refunded"
              ? `Pembayaranmu masuk setelah pesanan ditutup, jadi ${rupiah(booking.total_idr)} sudah dikembalikan.`
              : `Pembayaranmu masuk setelah pesanan ditutup. ${rupiah(booking.total_idr)} sedang dikembalikan.`}
          </Notice>
        </div>
      )}
    </>
  );
}

export function BookingScreen({ id }: { id: string }) {
  const booking = useBooking(id);
  const payment = usePayment(booking.data);

  if (booking.data) {
    const b = booking.data;
    return (
      <Screen>
        {b.status === "pending_payment" && <Pending booking={b} payment={payment.data} error={payment.error} />}
        {b.status === "paid" && <Paid booking={b} />}
        {(b.status === "expired" || b.status === "cancelled") && <Closed booking={b} payment={payment.data} />}
      </Screen>
    );
  }
  if (booking.isError) {
    const missing = booking.error instanceof ApiError && booking.error.status === 404;
    return (
      <Screen>
        <Status icon={SearchX} title={missing ? "Pesanan tidak ditemukan" : "Pesanan gagal dimuat"} action={<Link className="btn" href="/bookings"><Ticket />Pesanan saya</Link>}>
          {missing ? "Alamatnya salah, atau pesanan ini milik akun lain." : messageOf(booking.error)}
        </Status>
      </Screen>
    );
  }
  return <Loading>Memuat pesanan</Loading>;
}
