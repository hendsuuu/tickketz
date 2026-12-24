import type { Metadata } from "next";
import Image from "next/image";
import { ExternalLink } from "lucide-react";
import { Screen } from "@/components/screen";
import { photos } from "@/lib/photos";

export const metadata: Metadata = { title: "Kredit foto" };

const licenses = {
  "CC0 1.0": "https://creativecommons.org/publicdomain/zero/1.0/",
  "CC BY 2.0": "https://creativecommons.org/licenses/by/2.0/",
};

export default function CreditsPage() {
  return (
    <Screen wide>
      <h1>Kredit foto</h1>
      <p className="mt-2 max-w-[68ch] text-soft">Semua foto diambil dari Wikimedia Commons, lalu dipotong dan dikecilkan. Orang dan acara di dalamnya tidak ada hubungannya dengan konser contoh di situs ini.</p>
      <ul className="stagger mt-8 grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
        {Object.entries(photos).map(([key, { image, by, license, source }]) => (
          <li key={key}>
            <div className="picture"><Image src={image} alt="" unoptimized placeholder="blur" /></div>
            <p className="mt-3 font-semibold">{by}</p>
            <p className="flex flex-wrap gap-x-4 text-sm">
              <a className="link" href={licenses[license]} rel="noreferrer">{license}</a>
              <a className="link inline-flex items-center gap-1" href={source} rel="noreferrer">Foto asli<ExternalLink className="size-3.5" /></a>
            </p>
          </li>
        ))}
      </ul>
    </Screen>
  );
}
