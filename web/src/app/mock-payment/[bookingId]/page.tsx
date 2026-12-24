import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { RequireUser } from "@/features/auth/require-user";
import { MockPayment } from "@/features/booking/mock-payment";
import { isId } from "@/lib/safe";

export const metadata: Metadata = { title: "Bayar tiruan" };

export default async function Page({ params }: PageProps<"/mock-payment/[bookingId]">) {
  const { bookingId } = await params;
  if (!isId(bookingId)) notFound();
  return (
    <RequireUser>
      <MockPayment bookingId={bookingId} />
    </RequireUser>
  );
}
