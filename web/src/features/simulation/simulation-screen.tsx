"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Armchair, CircleCheck, CreditCard, LoaderCircle, Play, ShieldCheck, Users } from "lucide-react";
import { Notice } from "@/components/notice";
import { Screen } from "@/components/screen";
import { api, ApiError, messageOf, post } from "@/lib/api";
import { angka } from "@/lib/format";
import type { Simulation } from "@/lib/types";
import { LiveSeats } from "./live-seats";

const sizes = [100, 300, 1000];
const active = (s: Simulation | null | undefined) => s?.status === "preparing" || s?.status === "running";

const stages = [
  ["queue", "Antre", Users],
  ["pick", "Pilih kursi", Armchair],
  ["pay", "Bayar", CreditCard],
  ["done", "Selesai", CircleCheck],
] as const;

const outcomes = [
  ["paid", "Dapat tiket"],
  ["sold_out", "Kehabisan kursi"],
  ["payment_failed", "Pembayaran gagal"],
  ["abandoned", "Pergi tanpa membayar"],
  ["unlucky", "Tiga kali kalah cepat"],
  ["still_waiting", "Belum selesai saat waktu habis"],
  ["error", "Gangguan"],
] as const;

function Result({ run }: { run: Simulation }) {
  return (
    <div className="appear mt-12 grid gap-12">
      <section aria-labelledby="tahap">
        <h2 id="tahap">Posisi {angka(run.buyers)} pembeli</h2>
        <ol className="mt-4 grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
          {stages.map(([key, label, Icon]) => {
            const count = run.stages[key] ?? 0;
            return (
              <li key={key} className="card p-4 sm:p-5">
                <p className="flex items-center justify-between text-sm text-soft">{label}<Icon className="text-brand" /></p>
                <p className="mt-1 text-3xl font-bold tabular-nums">{angka(count)}</p>
                <div aria-hidden className="mt-4 h-1.5 overflow-hidden rounded-full bg-line"><span className="block h-full origin-left rounded-full bg-brand transition-transform duration-700" style={{ scale: `${count / run.buyers} 1` }} /></div>
              </li>
            );
          })}
        </ol>
      </section>

      <div className="grid gap-12 md:grid-cols-2">
        <section aria-labelledby="kursi">
          <h2 id="kursi" className="mb-4">100 kursi</h2>
          {run.event_id ? <LiveSeats key={run.event_id} eventId={run.event_id} /> : <p className="text-soft">Menyiapkan konser simulasi.</p>}
        </section>
        <section aria-labelledby="hasil">
          <h2 id="hasil" className="mb-2">Hasil</h2>
          <table className="w-full text-left">
            <tbody>
              {outcomes.map(([key, label]) => {
                const value = run.outcomes[key] ?? 0;
                if (value === 0 && key !== "paid") return null;
                return <tr key={key} className="border-b border-line"><th className="py-2.5 font-normal text-soft">{label}</th><td className="py-2.5 text-right font-semibold tabular-nums">{angka(value)}</td></tr>;
              })}
              <tr className="border-b border-line"><th className="py-2.5 font-normal text-soft">Kalah cepat berebut kursi</th><td className="py-2.5 text-right font-semibold tabular-nums">{angka(run.lost_races)} kali</td></tr>
              {run.hold_samples > 0 && <tr className="border-b border-line"><th className="py-2.5 font-normal text-soft">95% penguncian kursi selesai dalam</th><td className="py-2.5 text-right font-semibold tabular-nums">{angka(Math.ceil(run.hold_p95_ms))} ms</td></tr>}
              <tr><th className="py-3 font-bold"><span className="flex items-center gap-2"><ShieldCheck className={run.double_sold === 0 ? "text-good" : "text-bad"} />Kursi terjual ganda</span></th><td className={`py-3 text-right text-3xl font-bold tabular-nums ${run.double_sold === 0 ? "text-good" : "text-bad"}`}>{angka(run.double_sold)}</td></tr>
            </tbody>
          </table>
        </section>
      </div>
    </div>
  );
}

export function SimulationScreen() {
  const queryClient = useQueryClient();
  const [buyers, setBuyers] = useState(300);
  const current = useQuery({
    queryKey: ["simulation"],
    queryFn: async () => {
      try {
        return await api<Simulation>("/v1/simulations/current");
      } catch (error) {
        if (error instanceof ApiError && error.code === "SIMULATION_NOT_FOUND") return null;
        throw error;
      }
    },
    refetchInterval: ({ state }) => (active(state.data) ? 700 : 10_000),
  });
  const start = useMutation({
    mutationFn: () => post<Simulation>("/v1/simulations", { buyers }),
    onSuccess: (run) => queryClient.setQueryData(["simulation"], run),
    onError: () => queryClient.invalidateQueries({ queryKey: ["simulation"] }),
  });
  const running = active(current.data);

  return (
    <Screen wide>
      <h1>Simulasi rebutan tiket</h1>
      <p className="mt-2 max-w-[68ch] text-soft">Setiap pembeli virtual memakai alamat yang sama seperti browsermu: antre, memilih kursi acak, lalu membayar. Sebagian gagal bayar, sebagian pergi begitu saja.</p>

      <div className="mt-6 flex flex-wrap items-end gap-4">
        <fieldset disabled={running}>
          <legend className="mb-2 text-sm font-semibold">Jumlah pembeli</legend>
          <div className="flex gap-2">
            {sizes.map((n) => (
              <label key={n} className="cursor-pointer">
                <input type="radio" name="buyers" className="peer sr-only" checked={buyers === n} onChange={() => setBuyers(n)} />
                <span className="grid min-h-11 min-w-16 place-items-center rounded-lg border border-line px-4 font-semibold tabular-nums transition-colors hover:border-ink peer-checked:border-brand peer-checked:bg-brand-soft peer-checked:text-brand-deep peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-brand peer-disabled:opacity-60">{angka(n)}</span>
              </label>
            ))}
          </div>
        </fieldset>
        <button className="btn" disabled={running || start.isPending} onClick={() => start.mutate()}>{running ? <><LoaderCircle className="animate-spin" />Simulasi berjalan</> : <><Play />Jalankan simulasi</>}</button>
      </div>

      {start.isError && <div className="mt-6"><Notice tone="bad">{messageOf(start.error)}</Notice></div>}
      {current.isError && <div className="mt-6"><Notice tone="bad">{messageOf(current.error)}</Notice></div>}
      {current.data?.status === "failed" && <div className="mt-6"><Notice tone="bad">Simulasi gagal disiapkan. Pastikan semua service berjalan, lalu coba lagi.</Notice></div>}
      {current.data && current.data.status !== "failed" && <Result run={current.data} />}
    </Screen>
  );
}
