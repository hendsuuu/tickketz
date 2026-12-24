import type { MetadataRoute } from "next";

// Halaman pribadi tidak perlu muncul di mesin pencari.
export default function robots(): MetadataRoute.Robots {
  return { rules: { userAgent: "*", allow: "/", disallow: ["/api/", "/bookings", "/tickets/", "/mock-payment/", "/admin"] } };
}
