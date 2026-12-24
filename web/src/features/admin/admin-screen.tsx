"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarDays, ChartColumn, MapPin, Plus, Send } from "lucide-react";
import { Banner } from "@/components/banner";
import { Notice } from "@/components/notice";
import { Loading, Screen } from "@/components/screen";
import { api, messageOf, post } from "@/lib/api";
import { angka, jam, rupiah, tanggal } from "@/lib/format";
import type { Concert, SalesStats } from "@/lib/types";
import { CreateConcert } from "./create-concert";

function Sales({ concert }: { concert: Concert }) {
  const stats = useQuery({ queryKey: ["stats", concert.id], queryFn: () => api<SalesStats>(`/v1/admin/events/${concert.id}/stats`), refetchInterval: 2000 });
  if (stats.isError && !stats.data) return <Notice tone="bad">{messageOf(stats.error)}</Notice>;
  if (!stats.data) return <p className="text-soft">Memuat penjualan</p>;
  const s = stats.data;
  const all = Math.max(1, s.available + s.held + s.sold);

  return (
    <div className="appear grid gap-5">
      <div className="flex h-2.5 overflow-hidden rounded-full [&>span]:transition-[width] [&>span]:duration-700" role="img" aria-label={`Terjual ${s.sold}, dipegang ${s.held}, tersedia ${s.available}`}>
        <span className="bg-brand" style={{ width: `${(s.sold / all) * 100}%` }} />
        <span className="bg-brand/35" style={{ width: `${(s.held / all) * 100}%` }} />
        <span className="grow bg-line" />
      </div>
      <dl className="grid grid-cols-2 gap-x-6 gap-y-4 sm:grid-cols-4">
        {[
          ["Terjual", angka(s.sold)],
          ["Dipegang", angka(s.held)],
          ["Tersedia", angka(s.available)],
          ["Pendapatan", rupiah(s.revenue_idr)],
          ["Menunggu di antrean", angka(s.queue_waiting)],
          ["Sedang memilih kursi", angka(s.queue_active)],
          ["Kursi terjual ganda", angka(s.double_booked)],
        ].map(([name, value]) => (
          <div key={name}>
            <dt className="text-sm text-soft">{name}</dt>
            <dd className="text-lg font-bold tabular-nums">{value}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

function ConcertRow({ concert }: { concert: Concert }) {
  const queryClient = useQueryClient();
  const [asking, setAsking] = useState(false);
  const [open, setOpen] = useState(false);
  const publish = useMutation({
    mutationFn: () => post(`/v1/admin/events/${concert.id}/publish`),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["admin-events"] }),
  });
  const seats = concert.sections.reduce((sum, s) => sum + s.seat_count, 0);
  const draft = concert.status === "draft";

  return (
    <li className="card grid gap-5 p-4 sm:p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex gap-4">
          <div className="picture w-28 shrink-0 self-start sm:w-44"><Banner title={concert.title} /></div>
          <div>
            <h2 className="sm:text-lg">{concert.title}</h2>
            <div className="mt-1 grid gap-0.5 text-sm text-soft">
              <p className="flex gap-1.5"><MapPin className="mt-0.5 size-4" />{concert.venue}</p>
              <p className="flex gap-1.5"><CalendarDays className="mt-0.5 size-4" />{tanggal(concert.starts_at)}</p>
              <p>{angka(seats)} kursi, dijual mulai {tanggal(concert.sale_opens_at)} {jam(concert.sale_opens_at)}</p>
            </div>
          </div>
        </div>
        {draft ? (
          !asking && <button className="btn" onClick={() => setAsking(true)}><Send className="size-4.5" />Terbitkan</button>
        ) : (
          <button className="btn-quiet" aria-expanded={open} onClick={() => setOpen((v) => !v)}><ChartColumn className="size-4.5" />{open ? "Sembunyikan penjualan" : "Lihat penjualan"}</button>
        )}
      </div>
      {draft && asking && (
        <div className="appear flex flex-wrap items-center gap-3">
          <p className="mr-auto max-w-[60ch] text-sm font-semibold">Setelah terbit, konser tampil ke semua orang dan denah serta harganya tidak bisa diubah.</p>
          <button className="btn-quiet" onClick={() => setAsking(false)}>Belum dulu</button>
          <button className="btn" disabled={publish.isPending} onClick={() => publish.mutate()}><Send className="size-4.5" />Terbitkan</button>
        </div>
      )}
      {publish.isError && <Notice tone="bad">{messageOf(publish.error)}</Notice>}
      {open && <Sales concert={concert} />}
    </li>
  );
}

export function AdminScreen() {
  const [creating, setCreating] = useState(false);
  const concerts = useQuery({ queryKey: ["admin-events"], queryFn: () => api<Concert[]>("/v1/admin/events") });
  if (concerts.isPending) return <Loading>Memuat konser</Loading>;

  return (
    <Screen wide>
      <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
        <h1>Kelola konser</h1>
        {!creating && <button className="btn" onClick={() => setCreating(true)}><Plus />Buat konser</button>}
      </div>
      {creating && <CreateConcert onDone={() => setCreating(false)} />}
      {concerts.isError && <Notice tone="bad">{messageOf(concerts.error)}</Notice>}
      {concerts.data?.length === 0 && <p className="py-10 text-center text-soft">Belum ada konser. Buat yang pertama.</p>}
      <ul className="grid gap-3">{concerts.data?.map((c) => <ConcertRow key={c.id} concert={c} />)}</ul>
    </Screen>
  );
}
