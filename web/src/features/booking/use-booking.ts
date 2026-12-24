"use client";

import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Booking, Payment } from "@/lib/types";

export function useBooking(id: string) {
  return useQuery({
    queryKey: ["booking", id],
    queryFn: () => api<Booking>(`/v1/bookings/${id}`),
    refetchInterval: ({ state }) => (state.data?.status === "pending_payment" ? 2000 : false),
  });
}

export function usePayment(booking: Booking | undefined) {
  return useQuery({
    queryKey: ["payment", booking?.id],
    enabled: booking !== undefined && booking.status !== "paid",
    queryFn: () => api<Payment>(`/v1/bookings/${booking?.id}/payment`),
    retry: false, // diulang oleh jadwal di bawah
    refetchInterval: ({ state }) => {
      if (state.status === "error") return 3000;
      switch (state.data?.status) {
        case "preparing":
          return 1000;
        case "failed":
        case "refunded":
          return false;
        default:
          // Uang bisa datang setelah pesanan ditutup, jadi tetap dipantau.
          return booking?.status === "pending_payment" ? 2000 : 4000;
      }
    },
  });
}
