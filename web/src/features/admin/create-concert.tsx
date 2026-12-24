"use client";

import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Plus, Save, Trash2, X } from "lucide-react";
import { Notice } from "@/components/notice";
import { messageOf, post } from "@/lib/api";
import { angka } from "@/lib/format";
import type { Concert } from "@/lib/types";

type Row = { key: number; name: string; price: string; rows: string; perRow: string };

const blank = (key: number): Row => ({ key, name: "", price: "", rows: "", perRow: "" });
const maxSeats = 2000;

// Isian datetime-local tidak membawa zona waktu; di sini selalu dibaca sebagai WIB
// supaya sama dengan jam yang ditampilkan ke pembeli.
const wib = (value: FormDataEntryValue | null) => new Date(`${String(value)}:00+07:00`).toISOString();

export function CreateConcert({ onDone }: { onDone: () => void }) {
  const queryClient = useQueryClient();
  const [sections, setSections] = useState<Row[]>([blank(0)]);
  const seats = sections.reduce((sum, s) => sum + Number(s.rows) * Number(s.perRow), 0);

  const create = useMutation({
    mutationFn: (form: FormData) =>
      post<Concert>("/v1/admin/events", {
        title: form.get("title"),
        venue: form.get("venue"),
        starts_at: wib(form.get("starts_at")),
        sale_opens_at: wib(form.get("sale_opens_at")),
        max_seats_per_user: Number(form.get("max_seats_per_user")),
        sections: sections.map((s) => ({ name: s.name, price_idr: Number(s.price), rows: Number(s.rows), seats_per_row: Number(s.perRow) })),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin-events"] });
      onDone();
    },
  });

  const edit = (key: number, patch: Partial<Row>) => setSections((old) => old.map((s) => (s.key === key ? { ...s, ...patch } : s)));
  const number = (s: Row, field: "price" | "rows" | "perRow", label: string, min: number, max: number) => (
    <label className="grid gap-1 text-sm font-semibold">
      {label}
      <input className="field" type="number" inputMode="numeric" required min={min} max={max} value={s[field]} onChange={(e) => edit(s.key, { [field]: e.target.value })} />
    </label>
  );

  return (
    <form
      className="card appear mb-8 grid gap-5 p-5 sm:p-8"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate(new FormData(e.currentTarget));
      }}
    >
      <h2>Konser baru</h2>
      <div className="grid gap-5 sm:grid-cols-2">
        <label className="grid gap-1 text-sm font-semibold">Nama konser<input className="field" name="title" required maxLength={120} /></label>
        <label className="grid gap-1 text-sm font-semibold">Tempat<input className="field" name="venue" required maxLength={120} /></label>
        <label className="grid gap-1 text-sm font-semibold">Konser mulai (WIB)<input className="field" type="datetime-local" name="starts_at" required /></label>
        <label className="grid gap-1 text-sm font-semibold">Penjualan dibuka (WIB)<input className="field" type="datetime-local" name="sale_opens_at" required /></label>
        <label className="grid gap-1 text-sm font-semibold">Batas kursi per akun<input className="field" type="number" name="max_seats_per_user" min={1} max={10} defaultValue={4} required /></label>
      </div>
      <fieldset className="grid gap-4">
        <legend className="mb-2 text-sm font-bold">Bagian, dari yang terdekat ke panggung</legend>
        {sections.map((s) => (
          <div key={s.key} className="grid grid-cols-2 items-end gap-3 border-b border-line pb-4 sm:grid-cols-[2fr_1.4fr_1fr_1fr_auto]">
            <label className="col-span-2 grid gap-1 text-sm font-semibold sm:col-span-1">Nama<input className="field" required maxLength={60} value={s.name} onChange={(e) => edit(s.key, { name: e.target.value })} /></label>
            {number(s, "price", "Harga (Rp)", 1, 100_000_000)}
            {number(s, "rows", "Baris", 1, 100)}
            {number(s, "perRow", "Kursi per baris", 1, 100)}
            <button type="button" className="btn-quiet" disabled={sections.length === 1} onClick={() => setSections((old) => old.filter((x) => x.key !== s.key))}><Trash2 className="size-4.5" />Hapus</button>
          </div>
        ))}
        <button type="button" className="btn-quiet justify-self-start" disabled={sections.length >= 10} onClick={() => setSections((old) => [...old, blank(Math.max(...old.map((x) => x.key)) + 1)])}><Plus />Tambah bagian</button>
      </fieldset>
      <p className={seats > maxSeats ? "font-semibold text-bad" : "text-soft"}>{angka(seats)} kursi, paling banyak {angka(maxSeats)}.</p>
      {create.isError && <Notice tone="bad">{messageOf(create.error)}</Notice>}
      <div className="flex flex-wrap gap-3">
        <button className="btn" disabled={create.isPending || seats > maxSeats}><Save className="size-4.5" />Simpan rancangan</button>
        <button type="button" className="btn-quiet" onClick={onDone}><X />Tutup</button>
      </div>
    </form>
  );
}
