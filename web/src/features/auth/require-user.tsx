"use client";

import { useEffect } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { LockKeyhole } from "lucide-react";
import { Notice } from "@/components/notice";
import { Loading, Screen } from "@/components/screen";
import { Status } from "@/components/status";
import { messageOf } from "@/lib/api";
import { useMe } from "./use-me";

type Props = { role?: "admin"; children: React.ReactNode };

// Hanya mengatur tampilan. Hak akses yang sebenarnya diperiksa gateway di setiap request.
export function RequireUser({ role, children }: Props) {
  const me = useMe();
  const router = useRouter();
  const pathname = usePathname();
  const signedOut = me.data === null;

  useEffect(() => {
    if (signedOut) router.replace(`/masuk?next=${encodeURIComponent(pathname)}`);
  }, [signedOut, router, pathname]);

  if (me.isError) {
    return (
      <Screen>
        <Notice tone="bad">{messageOf(me.error)}</Notice>
      </Screen>
    );
  }
  if (!me.data) return <Loading />;
  if (role && me.data.role !== role) {
    return (
      <Screen>
        <Status icon={LockKeyhole} title="Halaman ini untuk penyelenggara" action={<Link href="/" className="btn">Lihat konser</Link>}>Akun {me.data.email} tidak punya akses ke sini.</Status>
      </Screen>
    );
  }
  return children;
}
