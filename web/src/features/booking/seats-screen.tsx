"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ChevronLeft, LoaderCircle, LockKeyhole, LogOut, X } from "lucide-react";
import { useTimeLeft } from "@/components/clock";
import { Countdown } from "@/components/countdown";
import { Notice } from "@/components/notice";
import { Loading, Screen } from "@/components/screen";
import type { Seat } from "@/features/seats/merge";
import { SeatGrid } from "@/features/seats/seat-grid";
import { useSeatMap } from "@/features/seats/use-seat-map";
import { ApiError, messageOf } from "@/lib/api";
import { rupiah } from "@/lib/format";
import { useHoldSeats } from "./use-hold-seats";
import { useConcert, useLeaveQueue } from "./use-sale";
import { useTurn } from "./use-turn";

const list = new Intl.ListFormat("id-ID", { type: "conjunction" });

export function SeatsScreen({ eventId }: { eventId: string }) {
  const router = useRouter();
  const hold = useHoldSeats(eventId);
  const leave = useLeaveQueue(eventId);
  const concert = useConcert(eventId);
  const map = useSeatMap(eventId);
  const turn = useTurn(eventId, !hold.isPending && !hold.isSuccess && !leave.isPending && !leave.isSuccess);
  const left = useTimeLeft(turn.data?.admitted_until);
  const { refetch } = turn;

  const sentBack = turn.data?.admitted === false;
  useEffect(() => {
    if (sentBack) router.replace(`/events/${eventId}/queue`);
  }, [sentBack, router, eventId]);
  const over = left === 0;
  useEffect(() => {
    if (over) void refetch(); // server yang menentukan apakah giliran benar-benar habis
  }, [over, refetch]);

  const max = concert.data?.max_seats_per_user ?? 0;
  const [{ picked, full }, setChoice] = useState<{ picked: Seat[]; full: boolean }>({ picked: [], full: false });
  const byId = useMemo(() => new Map(map.data?.map((s) => [s.id, s])), [map.data]);
  const isFree = (seat: Seat) => byId.get(seat.id)?.status === "available";
  const busy = hold.isPending || hold.isSuccess;
  const lost = busy ? [] : picked.filter((s) => !isFree(s));
  const selected = busy ? picked : picked.filter(isFree);
  const chosen = new Set(selected.map((s) => s.id));

  const { reset } = hold;
  const toggle = useCallback(
    (seat: Seat) => {
      if (busy) return;
      reset();
      // Dihitung dari pilihan terbaru, supaya dua klik yang sangat rapat sama-sama tercatat.
      setChoice(({ picked }) => {
        const kept = picked.filter((s) => byId.get(s.id)?.status === "available");
        if (kept.some((s) => s.id === seat.id)) return { picked: kept.filter((s) => s.id !== seat.id), full: false };
        if (kept.length >= max) return { picked: kept, full: true };
        return { picked: [...kept, seat], full: false };
      });
    },
    [busy, byId, max, reset],
  );

  const failure = concert.error ?? (map.data ? null : map.error) ?? (turn.data ? null : turn.error);
  if (failure) {
    return (
      <Screen>
        <h1 className="mb-6">Peta kursi</h1>
        <Notice tone="bad">{messageOf(failure)}</Notice>
        <Link className="btn mt-6" href={`/events/${eventId}`}><ChevronLeft />Kembali ke konser</Link>
      </Screen>
    );
  }
  if (!concert.data || !map.data || !turn.data?.admitted) return <Loading>Membuka peta kursi</Loading>;

  const total = selected.reduce((sum, s) => sum + s.price_idr, 0);
  const activeBooking = hold.error instanceof ApiError && hold.error.code === "ACTIVE_BOOKING_EXISTS";

  return (
    <>
      <main id="isi" className="appear mx-auto w-full max-w-6xl px-4 py-6 sm:px-6 sm:py-10">
        <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="text-sm text-soft">{concert.data.title}</p>
            <h1>Pilih kursi</h1>
          </div>
          <div className="flex items-center gap-2 max-sm:w-full sm:gap-3">
            <div className="grow sm:w-60"><Countdown label="Sisa giliran" left={left} /></div>
            <button className="btn-quiet shrink-0 text-sm max-sm:px-3" onClick={() => leave.mutate()} disabled={busy || leave.isPending || leave.isSuccess}><LogOut className="size-4.5" />Lepas giliran</button>
          </div>
        </div>
        {map.connection === "lost" && <div className="mb-4"><Notice>Menyambung ulang. Peta tetap bisa dipakai.</Notice></div>}
        <SeatGrid sections={concert.data.sections} seats={map.data} chosen={chosen} onToggle={toggle} />
      </main>

      <div className="sticky bottom-0 z-10 border-t border-line bg-white">
        <div className="mx-auto grid max-w-6xl gap-3 px-4 py-3 sm:px-6">
          {lost.length > 0 && <Notice tone="bad">Kursi {list.format(lost.map((s) => s.label))} baru saja diambil. Pilihanmu yang lain tetap.</Notice>}
          {full && selected.length >= max && <Notice>Paling banyak {max} kursi per akun. Lepas satu pilihan dulu untuk menggantinya.</Notice>}
          {hold.isError && lost.length === 0 && (
            <Notice tone="bad">
              {messageOf(hold.error)}
              {activeBooking && <>. <Link className="link" href="/bookings">Buka pesanan saya</Link></>}
            </Notice>
          )}
          <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
            <div className="mr-auto min-w-40 max-sm:w-full" aria-live="polite">
              {selected.length > 0 ? (
                <ul className="flex flex-wrap gap-1.5">
                  {selected.map((s) => (
                    <li key={s.id} className="appear">
                      <button className="flex items-center gap-1 rounded-md bg-brand-soft py-0.5 pr-1.5 pl-2.5 text-sm font-semibold text-brand-deep transition-colors hover:bg-brand hover:text-white" aria-label={`Lepas pilihan ${s.label}`} disabled={busy} onClick={() => toggle(s)}>{s.label}<X className="size-3.5" /></button>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="text-sm text-soft">Pilih 1 sampai {max} kursi</p>
              )}
              <p className="mt-1 text-xl font-bold tabular-nums">{rupiah(total)}</p>
            </div>
            <button className="btn max-sm:grow" disabled={selected.length === 0 || busy} onClick={() => hold.mutate(selected.map((s) => s.id))}>
              {busy ? <><LoaderCircle className="animate-spin" />Mengunci kursi</> : <><LockKeyhole />Kunci kursi dan bayar</>}
            </button>
          </div>
        </div>
      </div>
    </>
  );
}
