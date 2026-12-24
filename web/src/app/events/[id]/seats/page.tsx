import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { RequireUser } from "@/features/auth/require-user";
import { SeatsScreen } from "@/features/booking/seats-screen";
import { isId } from "@/lib/safe";

export const metadata: Metadata = { title: "Pilih kursi" };

export default async function Page({ params }: PageProps<"/events/[id]/seats">) {
  const { id } = await params;
  if (!isId(id)) notFound();
  return (
    <RequireUser>
      <SeatsScreen eventId={id} />
    </RequireUser>
  );
}
