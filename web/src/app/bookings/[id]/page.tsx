import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { RequireUser } from "@/features/auth/require-user";
import { BookingScreen } from "@/features/booking/booking-screen";
import { isId } from "@/lib/safe";

export const metadata: Metadata = { title: "Pesanan" };

export default async function Page({ params }: PageProps<"/bookings/[id]">) {
  const { id } = await params;
  if (!isId(id)) notFound();
  return (
    <RequireUser>
      <BookingScreen id={id} />
    </RequireUser>
  );
}
