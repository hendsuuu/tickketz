import type { Metadata, Viewport } from "next";
import { connection } from "next/server";
import Link from "next/link";
import { Logo } from "@/components/logo";
import { Providers } from "@/components/providers";
import { SiteHeader } from "@/components/site-header";
import "./globals.css";

export const metadata: Metadata = {
  title: { default: "Tick Ketz", template: "%s · Tick Ketz" },
  description: "Beli tiket konser. Satu kursi hanya untuk satu pembeli.",
};

export const viewport: Viewport = { themeColor: "#ffffff" };

export default async function RootLayout({ children }: LayoutProps<"/">) {
  await connection(); // nonce CSP harus baru di setiap kunjungan, jadi halaman tidak boleh statis
  return (
    <html lang="id">
      <body className="flex min-h-dvh flex-col">
        <Providers>
          <SiteHeader />
          <div className="grow">{children}</div>
        </Providers>
        <footer className="border-t border-line">
          <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-8 gap-y-3 px-4 py-6 text-sm text-soft sm:px-6">
            <Logo className="text-lg text-ink" />
            <p className="mr-auto">Proyek portofolio. Konser, tiket, dan pembayarannya tiruan.</p>
            <Link className="hover:text-ink hover:underline" href="/kredit">Kredit foto</Link>
          </div>
        </footer>
      </body>
    </html>
  );
}
