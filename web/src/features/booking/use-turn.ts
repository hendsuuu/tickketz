"use client";

import { useQuery } from "@tanstack/react-query";
import { ApiError, post } from "@/lib/api";
import type { Turn } from "@/lib/types";

const rejected = (error: unknown) =>
  error instanceof ApiError && error.status >= 400 && error.status < 500 && error.status !== 429;

// Memanggil antrean aman diulang: posisi yang sudah didapat tidak berubah. Panggilan
// berkala ini sekaligus tanda bahwa pengguna masih menunggu, jadi tetap berjalan
// walau tab sedang tidak dilihat.
export function useTurn(eventId: string, enabled = true) {
  return useQuery({
    queryKey: ["turn", eventId],
    enabled,
    gcTime: 0,
    queryFn: () => post<Turn>(`/v1/events/${eventId}/queue`),
    refetchIntervalInBackground: true,
    refetchInterval: ({ state }) => (state.data?.admitted || rejected(state.error) ? false : 2000),
  });
}
