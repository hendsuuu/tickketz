import Link from "next/link";
import { ArrowRight, CalendarDays, Clock, MapPin, SearchX, Zap } from "lucide-react";
import { Banner } from "@/components/banner";
import { Slides } from "@/components/slides";
import { Status } from "@/components/status";
import { SaleState } from "@/features/booking/sale-state";
import { jam, rupiah, tanggal, tanggalPendek } from "@/lib/format";
import { serverApi } from "@/lib/server-api";
import type { Concert } from "@/lib/types";

const cityOf = (venue: string) => venue.split(",").at(-1)?.trim() ?? venue;
const lowestPrice = (c: Concert) => rupiah(Math.min(...c.sections.map((s) => s.price_idr)));
const matches = (c: Concert, query: string) => `${c.title} ${c.venue}`.toLowerCase().includes(query.toLowerCase());
const onSale = (c: Concert) => Date.parse(c.sale_opens_at) <= Date.now();

function Slide({ concert: c, first }: { concert: Concert; first: boolean }) {
  return (
    <Link href={`/events/${c.id}`} className="relative block aspect-4/3 overflow-hidden text-white sm:aspect-5/2 lg:aspect-3/1">
      <Banner title={c.title} eager={first} className="absolute inset-0 size-full object-cover object-[70%_50%]" />
      <div className="absolute inset-0 grid content-end bg-linear-to-t from-black/85 via-black/55 to-transparent p-5 pb-16 sm:content-center sm:bg-linear-to-r sm:via-black/35 sm:p-10 lg:p-14">
        <h2 className="max-w-[16ch] text-2xl leading-tight font-bold sm:text-4xl lg:text-[2.75rem]">{c.title}</h2>
        <div className="mt-2 grid gap-1 text-sm sm:mt-4 sm:gap-1.5 sm:text-base">
          <p className="flex items-center gap-2"><CalendarDays className="size-4.5" />{tanggal(c.starts_at)}</p>
          <p className="flex items-center gap-2"><MapPin className="size-4.5" />{c.venue}</p>
        </div>
        <span className="btn mt-5 justify-self-start max-sm:hidden">Lihat tiket<ArrowRight className="size-4.5" /></span>
      </div>
    </Link>
  );
}

function Card({ concert: c }: { concert: Concert }) {
  return (
    <li>
      <Link href={`/events/${c.id}`} className="group block">
        <div className="picture"><Banner title={c.title} /></div>
        <p className="mt-3 flex items-center gap-1.5 text-xs text-soft sm:text-sm"><MapPin className="size-3.5" />{cityOf(c.venue)}</p>
        <h3 className="mt-0.5 line-clamp-2 font-bold transition-colors group-hover:text-brand sm:text-lg">{c.title}</h3>
        <p className="flex items-center gap-1.5 mt-1 text-xs text-soft sm:text-sm"><CalendarDays className="size-3.5" />{tanggalPendek(c.starts_at)}, {jam(c.starts_at)}</p>
        <p className="mt-3 border-t border-dashed border-line pt-3 text-xs text-soft">Mulai dari<br /><span className="text-base font-bold text-ink">{lowestPrice(c)}</span></p>
      </Link>
    </li>
  );
}

function Upcoming({ concert: c }: { concert: Concert }) {
  const [day, month] = tanggalPendek(c.sale_opens_at).split(" ");
  return (
    <li className="reveal border-b border-line last:border-0">
      <Link href={`/events/${c.id}`} className="group flex items-center gap-4 py-4 sm:gap-6">
        <p className="card grid w-14 shrink-0 justify-items-center py-2 text-xs text-soft"><span className="text-xl leading-tight font-bold text-ink">{day}</span>{month}</p>
        <div className="min-w-0 grow">
          <h3 className="font-bold transition-colors group-hover:text-brand sm:text-lg">{c.title}</h3>
          <p className="flex gap-1.5 text-sm text-soft"><MapPin className="mt-0.5 size-4" />{c.venue}</p>
          <p className="mt-1 flex items-center gap-1.5 text-sm font-semibold"><Clock className="size-4 text-brand" /><SaleState opensAt={c.sale_opens_at} startsAt={c.starts_at} /></p>
        </div>
        <div className="picture w-28 shrink-0 max-sm:hidden sm:w-44"><Banner title={c.title} /></div>
      </Link>
    </li>
  );
}

const Grid = ({ concerts }: { concerts: Concert[] }) => (
  <ul className="stagger mt-5 grid grid-cols-2 gap-x-4 gap-y-8 sm:gap-x-6 lg:grid-cols-4">{concerts.map((c) => <Card key={c.id} concert={c} />)}</ul>
);

export default async function HomePage({ searchParams }: PageProps<"/">) {
  const { q } = await searchParams;
  const query = typeof q === "string" ? q.trim() : "";
  const concerts = await serverApi<Concert[]>("/v1/events");

  if (query) {
    const found = concerts.filter((c) => matches(c, query));
    return (
      <main id="isi" className="mx-auto w-full max-w-6xl px-4 py-8 sm:px-6 sm:py-12">
        {found.length > 0 ? (
          <>
            <h1 className="break-words">Hasil pencarian “{query}”</h1>
            <Grid concerts={found} />
          </>
        ) : (
          <Status icon={SearchX} title={`Tidak ada hasil untuk “${query}”`} action={<Link className="btn" href="/">Lihat semua konser</Link>}>Coba judul lain, nama kota, atau nama tempatnya.</Status>
        )}
      </main>
    );
  }

  const selling = concerts.filter(onSale);
  const later = concerts.filter((c) => !onSale(c));
  return (
    <main id="isi" className="mx-auto grid w-full max-w-6xl gap-12 px-4 py-6 sm:gap-16 sm:px-6 sm:pb-16">
      <h1 className="sr-only">Tiket konser</h1>
      {concerts.length === 0 && <p className="py-10 text-soft">Belum ada konser yang dijual. Sambil menunggu, coba <Link className="link" href="/simulasi">jalankan simulasi</Link>.</p>}
      {concerts.length > 0 && <Slides label="Konser pilihan">{concerts.slice(0, 4).map((c, i) => <Slide key={c.id} concert={c} first={i === 0} />)}</Slides>}

      {selling.length > 0 && (
        <section aria-labelledby="dijual">
          <h2 id="dijual">Sedang dijual</h2>
          <Grid concerts={selling} />
        </section>
      )}

      {later.length > 0 && (
        <section aria-labelledby="segera">
          <h2 id="segera">Segera dibuka</h2>
          <ul className="mt-2">{later.map((c) => <Upcoming key={c.id} concert={c} />)}</ul>
        </section>
      )}

      <section aria-labelledby="simulasi" className="reveal flex flex-wrap items-center gap-x-6 gap-y-5 rounded-xl bg-mist p-6 sm:p-8">
        <span className="grid size-12 place-items-center rounded-full bg-brand text-white"><Zap className="size-6" /></span>
        <div className="mr-auto">
          <h2 id="simulasi">1.000 pembeli, 100 kursi</h2>
          <p className="mt-1 max-w-[56ch] text-soft">Lihat apa yang terjadi saat semuanya membeli bersamaan, dan periksa sendiri apakah ada kursi yang terjual dua kali.</p>
        </div>
        <Link href="/simulasi" className="btn-quiet">Jalankan simulasi</Link>
      </section>
    </main>
  );
}
