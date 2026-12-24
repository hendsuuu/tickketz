"use client";

import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { applyChanges, mergeSnapshot, type Seat, type SeatChange } from "./merge";

type Connection = "connecting" | "live" | "lost";

export function useSeatMap(eventId: string) {
  const queryClient = useQueryClient();
  const [connection, setConnection] = useState<Connection>("connecting");

  const query = useQuery({
    queryKey: ["seats", eventId],
    queryFn: () => api<Seat[]>(`/v1/events/${eventId}/seats`),
    structuralSharing: (old, fresh) => mergeSnapshot(old as Seat[] | undefined, fresh as Seat[]),
    refetchInterval: 30_000, // jaring pengaman bila ada kabar yang terlewat
  });

  useEffect(() => {
    let socket: WebSocket | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let attempt = 0;
    let stopped = false;

    const connect = () => {
      const scheme = location.protocol === "https:" ? "wss" : "ws";
      socket = new WebSocket(`${scheme}://${location.host}/ws?event_id=${eventId}`);

      socket.onopen = () => {
        attempt = 0;
        setConnection("live");
        // Kabar selama sambungan terputus tidak dikirim ulang, jadi ambil keadaan terbaru.
        void queryClient.invalidateQueries({ queryKey: ["seats", eventId] });
      };
      socket.onmessage = (e: MessageEvent<string>) => {
        const msg = JSON.parse(e.data) as { type: string; data: { seats: SeatChange[] } };
        if (msg.type !== "seat.changed") return;
        queryClient.setQueryData<Seat[]>(["seats", eventId], (old) => (old ? applyChanges(old, msg.data.seats) : old));
      };
      socket.onclose = () => {
        if (stopped) return;
        setConnection("lost");
        const base = Math.min(1000 * 2 ** attempt++, 15_000);
        timer = setTimeout(connect, base * (0.5 + Math.random() / 2));
      };
    };

    connect();
    return () => {
      stopped = true;
      clearTimeout(timer);
      socket?.close();
    };
  }, [eventId, queryClient]);

  return { ...query, connection };
}
