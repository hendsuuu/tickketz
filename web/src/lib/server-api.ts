import "server-only";

import { headers } from "next/headers";
import { notFound } from "next/navigation";
import { ApiError, readJson } from "./api";

const base = process.env.API_INTERNAL_URL ?? "http://gateway:8080";

// Alamat IP pengunjung diteruskan, supaya batas laju di gateway dihitung per orang
// dan bukan untuk seluruh situs sekaligus.
export async function serverApi<T>(path: string): Promise<T> {
  const forwarded = (await headers()).get("x-forwarded-for");
  const res = await fetch(base + path, {
    cache: "no-store",
    signal: AbortSignal.timeout(8000),
    headers: forwarded ? { "X-Forwarded-For": forwarded } : undefined,
  });
  try {
    return await readJson<T>(res);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) notFound();
    throw error;
  }
}
