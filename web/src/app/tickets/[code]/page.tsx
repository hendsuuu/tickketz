import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { CalendarDays, Clock, MapPin } from "lucide-react";
import { Banner } from "@/components/banner";
import { Logo } from "@/components/logo";
import { PrintButton } from "@/components/print-button";
import { Qr } from "@/components/qr";
import { Screen } from "@/components/screen";
import { jam, tanggal } from "@/lib/format";
import { isTicketCode } from "@/lib/safe";
import { serverApi } from "@/lib/server-api";
import type { Ticket } from "@/lib/types";

// Siapa pun yang memegang alamat ini bisa masuk konser, jadi jangan sampai tercatat di mesin pencari.
export const metadata: Metadata = { title: "Tiket", robots: { index: false, follow: false }, referrer: "no-referrer" };

export default async function TicketPage({ params }: PageProps<"/tickets/[code]">) {
  const { code } = await params;
  if (!isTicketCode(code)) notFound();
  const ticket = await serverApi<Ticket>(`/v1/tickets/${code}`);

  return (
    <Screen>
      <article className="card mx-auto max-w-md overflow-hidden shadow-lg shadow-ink/8">
        <Banner title={ticket.event_title} eager className="w-full" />
        <div className="grid grid-cols-[1fr_auto] gap-x-6 gap-y-4 p-5 sm:p-6">
          <h1 className="col-span-2 text-xl sm:text-2xl">{ticket.event_title}</h1>
          <div className="grid content-start gap-2 text-sm font-semibold">
            <p className="flex gap-2.5"><CalendarDays className="text-brand" />{tanggal(ticket.starts_at)}</p>
            <p className="flex gap-2.5"><Clock className="text-brand" />{jam(ticket.starts_at)}</p>
            <p className="flex gap-2.5"><MapPin className="text-brand" />{ticket.venue}</p>
          </div>
          <p className="text-right text-sm text-soft">Kursi<br /><span className="text-3xl font-bold text-ink">{ticket.seat_label}</span></p>
        </div>
        <div className="ticket-stub grid justify-items-center gap-2 px-5 py-6">
          <Qr text={`${process.env.PUBLIC_URL ?? ""}/tickets/${ticket.code}`} className="w-52" />
          <p className="max-w-52 text-center font-mono text-xs break-all text-soft">{ticket.code}</p>
          <Logo className="mt-3 text-base" />
        </div>
      </article>
      <div className="no-print mx-auto mt-6 grid max-w-md gap-4">
        <p className="text-sm text-soft">Tunjukkan kode ini di pintu masuk. Jangan bagikan alamat atau fotonya, karena siapa pun yang memegang kode ini bisa memakainya.</p>
        <PrintButton />
      </div>
    </Screen>
  );
}
