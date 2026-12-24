const uuid = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

// Potongan alamat dari URL hanya dipakai menyusun alamat API bila bentuknya benar.
export const isId = (value: string) => uuid.test(value);
export const isTicketCode = (value: string) => /^[A-Z2-7]{20,40}$/.test(value);

// Tujuan setelah masuk harus tetap di situs ini. "//jahat.example" dan
// "/\jahat.example" dibaca browser sebagai alamat situs lain.
export function localPath(value: string | null | undefined): string {
  if (!value || !value.startsWith("/") || /^\/[/\\]/.test(value) || /[\u0000-\u001f\\]/.test(value)) return "/";
  return value;
}

// Alamat halaman bayar datang dari server, tetapi tetap diperiksa sebelum menjadi tautan.
export function paymentLink(value: string): string | null {
  if (localPath(value) !== "/") return value;
  try {
    return new URL(value).protocol === "https:" ? value : null;
  } catch {
    return null;
  }
}
