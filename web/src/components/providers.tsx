"use client";

import { useState } from "react";
import { QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ApiError } from "@/lib/api";

function makeClient() {
  const client: QueryClient = new QueryClient({
    queryCache: new QueryCache({
      // Sesi yang habis di tengah jalan langsung dianggap keluar di semua halaman.
      onError: (error, query) => {
        if (error instanceof ApiError && error.status === 401 && query.queryKey[0] !== "me") {
          client.setQueryData(["me"], null);
        }
      },
    }),
    defaultOptions: {
      queries: {
        staleTime: 0,
        // Penolakan dari server tidak akan berubah bila diulang; gangguan bisa pulih.
        retry: (count, error) => count < 2 && !(error instanceof ApiError && error.status >= 400 && error.status < 500),
      },
    },
  });
  return client;
}

export function Providers({ children }: { children: React.ReactNode }) {
  const [client] = useState(makeClient);
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}
