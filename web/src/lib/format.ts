const zone = { timeZone: "Asia/Jakarta" } as const;
const rupiahFormat = new Intl.NumberFormat("id-ID", { style: "currency", currency: "IDR", maximumFractionDigits: 0 });
const numberFormat = new Intl.NumberFormat("id-ID");
const dateFormat = new Intl.DateTimeFormat("id-ID", { ...zone, weekday: "long", day: "numeric", month: "long", year: "numeric" });
const shortDateFormat = new Intl.DateTimeFormat("id-ID", { ...zone, day: "numeric", month: "short" });
const timeFormat = new Intl.DateTimeFormat("id-ID", { ...zone, hour: "2-digit", minute: "2-digit" });

export const rupiah = (value: number) => rupiahFormat.format(value).replace(/\s/g, "");
export const angka = (value: number) => numberFormat.format(value);
export const tanggal = (iso: string) => dateFormat.format(new Date(iso));
export const tanggalPendek = (iso: string) => shortDateFormat.format(new Date(iso));
export const jam = (iso: string) => `${timeFormat.format(new Date(iso))} WIB`;

// 93.500 ms menjadi "1:34". Dibulatkan ke atas, jadi "0:00" berarti benar-benar habis.
export function sisaWaktu(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const days = Math.floor(total / 86_400);
  const hours = Math.floor((total % 86_400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const seconds = String(total % 60).padStart(2, "0");
  if (days > 0) return `${days} hari ${hours} jam`;
  if (hours > 0) return `${hours}:${String(minutes).padStart(2, "0")}:${seconds}`;
  return `${minutes}:${seconds}`;
}
