"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ChevronLeft, CircleCheck, CircleX, FlaskConical } from "lucide-react";
import { Notice } from "@/components/notice";
import { Loading, Screen } from "@/components/screen";
import { api, messageOf, post } from "@/lib/api";
import { rupiah } from "@/lib/format";
import type { Payment } from "@/lib/types";

export function MockPayment({ bookingId }: { bookingId: string }) {
  const router = useRouter();
  const payment = useQuery({ queryKey: ["payment", bookingId], queryFn: () => api<Payment>(`/v1/bookings/${bookingId}/payment`), refetchInterval: ({ state }) => (state.data?.status === "preparing" ? 1000 : false) });
  const finish = useMutation({
    mutationFn: (success: boolean) => post(`/v1/mock-payments/${bookingId}`, { success }),
    onSuccess: () => router.replace(`/bookings/${bookingId}`),
  });
  const back = <Link className="link inline-flex items-center gap-1" href={`/bookings/${bookingId}`}><ChevronLeft className="size-4" />Kembali ke pesanan</Link>;

  if (payment.isError) return <Screen><Notice tone="bad">{messageOf(payment.error)}</Notice><p className="mt-6">{back}</p></Screen>;
  if (!payment.data || payment.data.status === "preparing") return <Loading>Menyiapkan pembayaran</Loading>;

  const { status, amount_idr: amount } = payment.data;
  // Tagihan yang sudah ditutup tetap bisa "dibayar" di sini untuk mencoba pengembalian dana.
  const payable = status === "pending" || status === "voided";
  return (
    <Screen>
      <div className="card mx-auto max-w-md p-6 sm:p-8">
        <p className="flex items-center gap-2 font-bold"><FlaskConical className="text-brand" />Halaman bayar tiruan</p>
        <p className="mt-1 text-sm text-soft">Tidak ada uang sungguhan dan tidak ada data kartu yang diminta. Pilih hasil yang mau dicoba.</p>
        <h1 className="mt-6">{rupiah(amount)}</h1>
        <div className="mt-6 grid gap-3">
          {status === "voided" && <Notice>Waktu bayar pesanan ini sudah habis. Bila tetap dibayar, dananya dikembalikan.</Notice>}
          {finish.isError && <Notice tone="bad">{messageOf(finish.error)}</Notice>}
          {payable ? (
            <>
              <button className="btn" disabled={finish.isPending || finish.isSuccess} onClick={() => finish.mutate(true)}><CircleCheck />Bayar berhasil</button>
              {status === "pending" && <button className="btn-quiet" disabled={finish.isPending || finish.isSuccess} onClick={() => finish.mutate(false)}><CircleX />Bayar gagal</button>}
            </>
          ) : (
            <Notice>Tagihan ini sudah selesai diproses.</Notice>
          )}
          <p className="mt-2 text-center">{back}</p>
        </div>
      </div>
    </Screen>
  );
}
