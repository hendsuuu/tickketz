"use client";

import { RefreshCw, ServerCrash } from "lucide-react";
import { Screen } from "@/components/screen";
import { Status } from "@/components/status";

export default function ErrorPage({ reset }: { error: Error; reset: () => void }) {
  return (
    <Screen>
      <Status icon={ServerCrash} tone="bad" title="Halaman ini gagal dimuat" action={<button className="btn" onClick={reset}><RefreshCw />Muat ulang</button>}>
        Server sedang terganggu. Kursi dan pesananmu tidak terpengaruh.
      </Status>
    </Screen>
  );
}
