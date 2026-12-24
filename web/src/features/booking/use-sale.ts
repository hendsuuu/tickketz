"use client";

import { useRouter } from "next/navigation";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import type { Concert } from "@/lib/types";

export const useConcert = (id: string) =>
  useQuery({ queryKey: ["event", id], queryFn: () => api<Concert>(`/v1/events/${id}`), staleTime: 60_000 });

export function useLeaveQueue(eventId: string) {
  const router = useRouter();
  return useMutation({
    mutationFn: () => api(`/v1/events/${eventId}/queue`, { method: "DELETE" }),
    onSuccess: () => router.replace(`/events/${eventId}`),
  });
}
