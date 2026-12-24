import Link from "next/link";
import { SearchX } from "lucide-react";
import { Screen } from "@/components/screen";
import { Status } from "@/components/status";

export default function NotFound() {
  return (
    <Screen>
      <Status icon={SearchX} title="Halaman tidak ditemukan" action={<Link className="btn" href="/">Lihat konser</Link>}>Alamatnya salah, atau pesanan ini milik akun lain.</Status>
    </Screen>
  );
}
