"use client";

import { useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Eye, EyeOff, LoaderCircle, LockKeyhole, LogIn, Mail, UserPlus } from "lucide-react";
import { Notice } from "@/components/notice";
import { Screen } from "@/components/screen";
import { messageOf, post } from "@/lib/api";
import { photos } from "@/lib/photos";
import { localPath } from "@/lib/safe";
import type { User } from "@/lib/types";

export function AuthForm({ mode }: { mode: "masuk" | "daftar" }) {
  const isNew = mode === "daftar";
  const title = isNew ? "Buat akun" : "Masuk";
  const router = useRouter();
  const queryClient = useQueryClient();
  const next = localPath(useSearchParams().get("next"));
  const [visible, setVisible] = useState(false);

  const submit = useMutation({
    mutationFn: (form: FormData) =>
      post<User>(isNew ? "/v1/auth/register" : "/v1/auth/login", {
        email: form.get("email"),
        password: form.get("password"),
      }),
    onSuccess: (user) => {
      queryClient.clear();
      queryClient.setQueryData(["me"], user);
      router.replace(next);
    },
  });
  const busy = submit.isPending || submit.isSuccess;
  const Show = visible ? EyeOff : Eye;
  const Enter = busy ? LoaderCircle : isNew ? UserPlus : LogIn;

  return (
    <Screen wide>
      <div className="card mx-auto grid max-w-md overflow-hidden md:max-w-4xl md:grid-cols-2">
        <Image src={photos.asap.image} alt="" unoptimized placeholder="blur" className="size-full object-cover max-md:hidden" />
        <div className="p-6 sm:p-8 md:py-14">
          <h1>{title}</h1>
          <p className="mt-1 text-sm text-soft">{isNew ? "Tiketmu dikirim ke email ini." : "Lanjutkan ke antrean dan tiketmu."}</p>
          <form
            className="mt-6 grid gap-5"
            onSubmit={(e) => {
              e.preventDefault();
              submit.mutate(new FormData(e.currentTarget));
            }}
          >
            <div className="grid gap-1.5">
              <label htmlFor="email" className="text-sm font-semibold">Email</label>
              <div className="relative">
                <Mail className="field-icon" />
                <input id="email" className="field pl-11" type="email" name="email" autoComplete="email" placeholder="nama@contoh.com" required maxLength={254} />
              </div>
            </div>
            <div className="grid gap-1.5">
              <label htmlFor="password" className="text-sm font-semibold">Password</label>
              <div className="relative">
                <LockKeyhole className="field-icon" />
                <input
                  id="password"
                  className="field px-11"
                  type={visible ? "text" : "password"}
                  name="password"
                  autoComplete={isNew ? "new-password" : "current-password"}
                  minLength={isNew ? 10 : undefined}
                  maxLength={72}
                  required
                  aria-describedby={isNew ? "aturan-password" : undefined}
                />
                <button type="button" aria-label={visible ? "Sembunyikan password" : "Lihat password"} title={visible ? "Sembunyikan password" : "Lihat password"} className="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-lg text-soft transition-colors hover:text-ink" onClick={() => setVisible((v) => !v)}>
                  <Show />
                </button>
              </div>
              {isNew && <p id="aturan-password" className="text-sm text-soft">Minimal 10 karakter. Beberapa kata acak lebih kuat dari satu kata bersimbol.</p>}
            </div>
            {submit.isError && <Notice tone="bad">{messageOf(submit.error)}</Notice>}
            <button className="btn" disabled={busy}><Enter className={busy ? "animate-spin" : ""} />{title}</button>
            <p className="text-center text-sm text-soft">
              {isNew ? "Sudah punya akun? " : "Belum punya akun? "}
              <Link className="link" href={`${isNew ? "/masuk" : "/daftar"}?next=${encodeURIComponent(next)}`}>{isNew ? "Masuk" : "Buat akun"}</Link>
            </p>
          </form>
        </div>
      </div>
    </Screen>
  );
}
