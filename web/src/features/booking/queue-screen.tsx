"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Armchair, Check, ChevronLeft, LogOut } from "lucide-react";
import { ConcertStrip } from "@/components/banner";
import { Notice } from "@/components/notice";
import { Loading, Screen } from "@/components/screen";
import { Status } from "@/components/status";
import { messageOf } from "@/lib/api";
import { angka, jam, tanggal } from "@/lib/format";
import { useConcert, useLeaveQueue } from "./use-sale";
import { useTurn } from "./use-turn";

function Position({ position }: { position: number }) {
  const [start, setStart] = useState(position);
  if (position > start) setStart(position);
  return (
    <>
      <p key={position} className="appear mt-1 text-6xl font-bold tracking-tight tabular-nums sm:text-7xl">{angka(position)}</p>
      <div aria-hidden className="mx-auto mt-6 h-1.5 max-w-sm overflow-hidden rounded-full bg-line">
        <span className="block h-full origin-left rounded-full bg-brand transition-transform duration-700" style={{ scale: `${1 - position / (start + 1)} 1` }} />
      </div>
    </>
  );
}

export function QueueScreen({ eventId }: { eventId: string }) {
  const router = useRouter();
  const concert = useConcert(eventId);
  const leave = useLeaveQueue(eventId);
  const turn = useTurn(eventId, leave.isIdle || leave.isError);
  const admitted = turn.data?.admitted ?? false;

  useEffect(() => {
    if (!admitted) return;
    const timer = setTimeout(() => router.replace(`/events/${eventId}/seats`), 1100);
    return () => clearTimeout(timer);
  }, [admitted, router, eventId]);

  if (concert.isPending) return <Loading />;

  if (concert.isError || (turn.isError && !turn.data)) {
    return (
      <Screen>
        <h1 className="mb-6">{concert.data?.title ?? "Antrean"}</h1>
        <Notice tone="bad">{messageOf(concert.error ?? turn.error)}</Notice>
        <Link className="btn mt-6" href={concert.data ? `/events/${eventId}` : "/"}><ChevronLeft />Kembali</Link>
      </Screen>
    );
  }
  if (!turn.data) return <Loading>Mengambil nomor antrean</Loading>;

  const { position, seats_available: seats } = turn.data;
  const { title, starts_at, venue } = concert.data;
  return (
    <Screen>
      <ConcertStrip title={title}><p>{tanggal(starts_at)}, {jam(starts_at)}<br />{venue}</p></ConcertStrip>
      <p role="status" className="sr-only">
        {admitted ? "Giliranmu tiba, membuka peta kursi" : `Posisimu sekitar ${angka(Math.ceil(position / 10) * 10)}`}
      </p>
      <div className="card mt-6 px-5 py-10 text-center sm:px-10">
        {admitted ? (
          <Status icon={Check} tone="good" title="Giliranmu tiba">Membuka peta kursi.</Status>
        ) : (
          <>
            <h1 className="text-base font-semibold text-soft sm:text-base">Posisimu di antrean</h1>
            <Position position={position} />
            <p className="mx-auto mt-6 max-w-[48ch] text-soft">Biarkan halaman ini terbuka. Kamu pindah ke peta kursi sendiri begitu giliranmu tiba, dan posisimu tidak hilang saat halaman dimuat ulang.</p>
            <p className="mx-auto mt-4 flex max-w-[48ch] justify-center gap-2 font-semibold"><Armchair className="mt-0.5 text-brand" />{seats > 0 ? `${angka(seats)} kursi masih tersedia.` : "Semua kursi sedang dipegang pembeli lain. Kursi yang batal dibayar akan muncul lagi."}</p>
          </>
        )}
      </div>
      {!admitted && (
        <div className="mt-4 grid justify-items-center gap-3">
          {turn.isError && <Notice>Sambungan terganggu. Posisimu aman, halaman ini terus mencoba.</Notice>}
          {leave.isError && <Notice tone="bad">{messageOf(leave.error)}</Notice>}
          <button className="btn-text" onClick={() => leave.mutate()} disabled={leave.isPending}><LogOut className="size-4.5" />Keluar dari antrean</button>
        </div>
      )}
    </Screen>
  );
}
