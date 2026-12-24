import type { Metadata } from "next";
import { RequireUser } from "@/features/auth/require-user";
import { BookingList } from "@/features/booking/booking-list";

export const metadata: Metadata = { title: "Pesanan saya" };

export default function Page() {
  return (
    <RequireUser>
      <BookingList />
    </RequireUser>
  );
}
