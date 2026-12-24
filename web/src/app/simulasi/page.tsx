import type { Metadata } from "next";
import { SimulationScreen } from "@/features/simulation/simulation-screen";

export const metadata: Metadata = { title: "Simulasi", description: "Jalankan ratusan pembeli virtual yang berebut 100 kursi." };

export default function Page() {
  return <SimulationScreen />;
}
