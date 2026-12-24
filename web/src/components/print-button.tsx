"use client";

import { Printer } from "lucide-react";

export function PrintButton() {
  return <button className="btn-quiet" onClick={() => window.print()}><Printer />Cetak tiket</button>;
}
