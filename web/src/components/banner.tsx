import Image from "next/image";
import { photoOf } from "@/lib/photos";

type Props = { title: string; className?: string; eager?: boolean };

export function Banner({ title, className, eager = false }: Props) {
  return <Image src={photoOf(title)} alt="" unoptimized placeholder="blur" loading={eager ? "eager" : "lazy"} className={className} />;
}

export function ConcertStrip({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-4">
      <div className="picture w-28 shrink-0 sm:w-36"><Banner title={title} /></div>
      <div className="min-w-0 text-sm text-soft">
        <p className="text-base font-bold text-ink">{title}</p>
        {children}
      </div>
    </div>
  );
}
