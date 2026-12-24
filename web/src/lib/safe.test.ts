import { describe, expect, it } from "vitest";
import { isId, isTicketCode, localPath, paymentLink } from "./safe";
import { sisaWaktu } from "./format";
import { photoOf } from "./photos";

describe("alamat dari luar", () => {
  it("hanya menerima tujuan di situs sendiri", () => {
    expect(localPath("/events/1/queue?x=1")).toBe("/events/1/queue?x=1");
    for (const bad of ["//jahat.example", "/\\jahat.example", "https://jahat.example", "javascript:alert(1)", "/\t/jahat.example", "/a\\b", "", null]) {
      expect(localPath(bad)).toBe("/");
    }
  });

  it("hanya menautkan halaman bayar yang aman", () => {
    expect(paymentLink("/mock-payment/abc")).toBe("/mock-payment/abc");
    expect(paymentLink("https://app.midtrans.com/snap/v4/x")).toBe("https://app.midtrans.com/snap/v4/x");
    for (const bad of ["javascript:alert(1)", "data:text/html,x", "http://bayar.example", "//jahat.example", ""]) {
      expect(paymentLink(bad)).toBeNull();
    }
  });

  it("mengenali id dan kode tiket", () => {
    expect(isId("01a29ef4-167b-7e8f-b0d4-32d8372ff9f4")).toBe(true);
    expect(isId("../admin")).toBe(false);
    expect(isTicketCode("ABCDEFGHIJKLMNOPQRSTUVWXYZ")).toBe(true);
    expect(isTicketCode("..")).toBe(false);
  });
});

describe("tulisan", () => {
  it("membulatkan sisa waktu ke atas", () => {
    expect(sisaWaktu(93_500)).toBe("1:34");
    expect(sisaWaktu(1)).toBe("0:01");
    expect(sisaWaktu(-5)).toBe("0:00");
    expect(sisaWaktu(3_661_000)).toBe("1:01:01");
    expect(sisaWaktu(2 * 86_400_000 + 3_600_000)).toBe("2 hari 1 jam");
  });

  it("memberi gambar berbeda untuk konser contoh, dan selalu ada gambar untuk judul lain", () => {
    expect(new Set(["Senja di Pelabuhan", "Gamelan Listrik", "Riuh Kota Tua", "Malam Tanpa Listrik", "Gemuruh Timur", "Pesta Panen"].map(photoOf)).size).toBe(6);
    for (const title of ["", "constructor", "Konser 🎸"]) expect(photoOf(title)).toBeTruthy();
  });
});
