import type { Metadata } from "next";
import { AdminScreen } from "@/features/admin/admin-screen";
import { RequireUser } from "@/features/auth/require-user";

export const metadata: Metadata = { title: "Kelola konser" };

export default function Page() {
  return (
    <RequireUser role="admin">
      <AdminScreen />
    </RequireUser>
  );
}
