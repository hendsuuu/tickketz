"use client";

import { useRef } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { ApiError, post } from "@/lib/api";
import type { Booking } from "@/lib/types";

export function useHoldSeats(eventId: string) {
  const router = useRouter();
  const queryClient = useQueryClient();
  // Pilihan yang sama memakai kunci yang sama, jadi klik ganda atau percobaan ulang
  // setelah koneksi putus tidak membuat dua pesanan.
  const attempt = useRef({ selection: "", key: "" });

  return useMutation({
    mutationFn: (seatIds: string[]) => {
      const selection = [...seatIds].sort().join(",");
      if (attempt.current.selection !== selection) attempt.current = { selection, key: crypto.randomUUID() };
      return post<Booking>("/v1/bookings", { event_id: eventId, seat_ids: seatIds }, { "Idempotency-Key": attempt.current.key });
    },
    onSuccess: (booking) => {
      queryClient.setQueryData(["booking", booking.id], booking);
      router.push(`/bookings/${booking.id}`);
    },
    onError: (error) => {
      if (!(error instanceof ApiError)) return;
      if (error.code === "SEAT_TAKEN") {
        attempt.current = { selection: "", key: "" };
        void queryClient.invalidateQueries({ queryKey: ["seats", eventId] });
      }
      if (error.code === "NOT_ADMITTED") router.replace(`/events/${eventId}/queue`);
    },
  });
}
