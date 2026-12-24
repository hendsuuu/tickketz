"use client";

import Form from "next/form";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { LogIn, LogOut, Menu, Search, Settings2, Ticket, Users, X, type LucideIcon } from "lucide-react";
import { useMe } from "@/features/auth/use-me";
import { post } from "@/lib/api";
import { Logo } from "./logo";

export function SiteHeader() {
  const me = useMe();
  const pathname = usePathname();
  const query = useSearchParams().get("q") ?? "";
  const router = useRouter();
  const queryClient = useQueryClient();
  const logout = useMutation({
    mutationFn: () => post("/v1/auth/logout"),
    onSuccess: () => {
      queryClient.clear();
      queryClient.setQueryData(["me"], null);
      router.replace("/");
    },
  });

  const item = (href: string, Icon: LucideIcon, label: string) => (
    <Link href={href} aria-current={pathname === href ? "page" : undefined} className="nav-link"><Icon className="size-4.5" />{label}</Link>
  );
  const items = (
    <>
      {item("/simulasi", Users, "Simulasi")}
      {me.data && item("/bookings", Ticket, "Pesanan saya")}
      {me.data?.role === "admin" && item("/admin/events", Settings2, "Kelola")}
      {me.data ? (
        <button className="nav-link" onClick={() => logout.mutate()} disabled={logout.isPending} title={me.data.email}><LogOut className="size-4.5" />Keluar</button>
      ) : (
        <Link href="/masuk" className="nav-pill"><LogIn className="size-4.5" />Masuk</Link>
      )}
    </>
  );

  return (
    <header className="z-30 border-b border-line bg-white sm:sticky sm:top-0">
      <a href="#isi" className="btn sr-only focus:not-sr-only focus:absolute focus:z-50 focus:m-2">Langsung ke isi</a>
      <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-2.5 sm:px-6">
        <Link href="/" className="py-2"><Logo className="text-[1.4rem]" /></Link>
        <Form action="/" role="search" className="relative order-last w-full sm:order-none sm:w-0 sm:grow">
          <input key={query} type="search" name="q" defaultValue={query} maxLength={60} aria-label="Cari konser" placeholder="Cari konser, kota, atau tempat" className="h-11 w-full rounded-lg bg-mist pr-12 pl-4 text-base placeholder:text-soft sm:text-sm" />
          <button aria-label="Cari" className="absolute inset-y-0 right-0 grid w-11 place-items-center text-soft transition-colors hover:text-ink"><Search /></button>
        </Form>
        <nav aria-label="Utama" className="flex items-center gap-1 max-lg:hidden">{items}</nav>
        <details key={pathname} className="group relative ml-auto lg:hidden">
          <summary aria-label="Menu" className="grid size-11 list-none place-items-center rounded-lg [&::-webkit-details-marker]:hidden"><Menu className="size-6 group-open:hidden" /><X className="hidden size-6 group-open:block" /></summary>
          <nav aria-label="Menu" className="card appear absolute top-full right-0 z-30 grid w-52 gap-1 p-2 shadow-lg shadow-ink/10">{items}</nav>
        </details>
      </div>
    </header>
  );
}
