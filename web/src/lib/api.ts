export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

let clockSkew = 0;

// Jam perangkat bisa meleset beberapa menit, sedangkan hitung mundur harus
// mengikuti jam server. Selisihnya diambil dari header Date setiap jawaban.
export const serverNow = () => Date.now() + clockSkew;

export async function readJson<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => null);
    throw new ApiError(
      res.status,
      body?.error?.code ?? "UNKNOWN",
      body?.error?.message ?? "Server sedang terganggu, coba lagi sebentar lagi",
    );
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body) headers.set("Content-Type", "application/json");

  let res: Response;
  try {
    res = await fetch(`/api${path}`, { ...init, headers, cache: "no-store" });
  } catch {
    throw new ApiError(0, "OFFLINE", "Tidak bisa menghubungi server. Periksa koneksimu");
  }
  const date = Date.parse(res.headers.get("Date") ?? "");
  if (!Number.isNaN(date) && Math.abs(date - serverNow()) > 1500) clockSkew = date - Date.now();
  return readJson<T>(res);
}

export const post = <T>(path: string, body?: unknown, headers?: HeadersInit) =>
  api<T>(path, { method: "POST", headers, body: body === undefined ? undefined : JSON.stringify(body) });

export const messageOf = (error: unknown) =>
  error instanceof ApiError ? error.message : "Terjadi kesalahan, muat ulang halaman ini";
