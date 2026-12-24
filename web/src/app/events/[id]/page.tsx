import type { Metadata } from "next";
import { cache } from "react";
import { notFound } from "next/navigation";
import { Armchair, CalendarDays, CreditCard, MapPin, QrCode, Users } from "lucide-react";
import { Banner } from "@/components/banner";
import { EnterQueue } from "@/features/booking/sale-state";
import { angka, jam, rupiah, tanggal } from "@/lib/format";
import { isId } from "@/lib/safe";
import { serverApi } from "@/lib/server-api";
import type { Concert } from "@/lib/types";

const getConcert = cache(async (id: string) => {
  if (!isId(id)) notFound();
  return serverApi<Concert>(`/v1/events/${id}`);
});

export async function generateMetadata({ params }: PageProps<"/events/[id]">): Promise<Metadata> {
  return { title: (await getConcert((await params).id)).title };
}

export default async function ConcertPage({ params }: PageProps<"/events/[id]">) {
  const concert = await getConcert((await params).id);

  return (
    <main id="isi">
      <section className="relative isolate overflow-hidden bg-ink text-white">
        <Banner title={concert.title} eager className="absolute inset-0 -z-1 size-full scale-110 object-cover opacity-45 blur-2xl" />
        <Banner title={concert.title} eager className="w-full lg:hidden" />
        <div className="appear mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:py-14">
          <div className="grid gap-3 lg:max-w-[60%]">
            <h1 className="break-words lg:text-4xl">{concert.title}</h1>
            <p className="flex gap-3"><CalendarDays className="mt-0.5" />{tanggal(concert.starts_at)}, {jam(concert.starts_at)}</p>
            <p className="flex gap-3"><MapPin className="mt-0.5" />{concert.venue}</p>
          </div>
        </div>
      </section>

      <div className="mx-auto grid max-w-6xl gap-x-12 px-4 sm:px-6 lg:grid-cols-[1fr_23rem]">
        <div className="grid content-start gap-10 py-8 sm:py-12">
          <section aria-labelledby="tiket">
            <h2 id="tiket">Tiket</h2>
            <table className="card mt-4 w-full border-separate border-spacing-0 text-left">
              <thead className="sr-only"><tr><th>Bagian</th><th>Harga</th></tr></thead>
              <tbody className="[&>tr:not(:last-child)>td]:border-b [&>tr:not(:last-child)>td]:border-line">
                {concert.sections.map((s) => (
                  <tr key={s.id}>
                    <td className="flex items-center gap-4 px-4 py-4 sm:px-6"><span className="grid size-10 place-items-center rounded-lg bg-brand-soft text-brand max-sm:hidden"><Armchair /></span><span><span className="font-semibold">{s.name}</span><br /><span className="text-sm text-soft">{angka(s.seat_count)} kursi bernomor</span></span></td>
                    <td className="px-4 py-4 text-right font-bold sm:px-6">{rupiah(s.price_idr)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
          <section aria-labelledby="cara">
            <h2 id="cara">Cara membeli</h2>
            <ol className="mt-4 grid gap-4 text-soft">
              {[
                { Icon: Users, text: "Masuk antrean. Semua orang dilayani sesuai urutan datang." },
                { Icon: Armchair, text: `Pilih sampai ${concert.max_seats_per_user} kursi di peta. Kursinya langsung terkunci atas namamu.` },
                { Icon: CreditCard, text: "Bayar sebelum hitung mundurnya habis. Lewat dari itu, kursinya dilepas lagi." },
                { Icon: QrCode, text: "Tiket dengan kode QR dikirim ke email akunmu." },
              ].map(({ Icon, text }) => (
                <li key={text} className="flex items-center gap-4"><span className="grid size-10 shrink-0 place-items-center rounded-full bg-brand-soft text-brand"><Icon /></span>{text}</li>
              ))}
            </ol>
          </section>
        </div>

        <aside aria-label="Beli" className="sticky z-10 max-lg:bottom-0 max-lg:-mx-4 max-lg:border-t max-lg:border-line max-lg:bg-white sm:max-lg:-mx-6 lg:top-24 lg:-mt-44 lg:mb-12 lg:self-start">
          <div className="overflow-hidden lg:rounded-xl lg:border lg:border-line lg:bg-white lg:shadow-lg lg:shadow-ink/8">
            <Banner title={concert.title} className="w-full max-lg:hidden" />
            <div className="flex items-center justify-between gap-4 px-4 py-3 sm:px-6 lg:py-5">
              <p className="text-sm text-soft">Mulai dari<br /><span className="text-lg font-bold text-ink">{rupiah(Math.min(...concert.sections.map((s) => s.price_idr)))}</span></p>
              <EnterQueue eventId={concert.id} opensAt={concert.sale_opens_at} startsAt={concert.starts_at} />
            </div>
          </div>
        </aside>
      </div>
    </main>
  );
}
