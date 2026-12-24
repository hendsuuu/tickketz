import type { Metadata } from "next";
import { AuthForm } from "@/features/auth/auth-form";

export const metadata: Metadata = { title: "Buat akun" };

export default function Page() {
  return <AuthForm mode="daftar" />;
}
