import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { RequireUser } from "@/features/auth/require-user";
import { QueueScreen } from "@/features/booking/queue-screen";
import { isId } from "@/lib/safe";

export const metadata: Metadata = { title: "Antrean" };

export default async function Page({ params }: PageProps<"/events/[id]/queue">) {
  const { id } = await params;
  if (!isId(id)) notFound();
  return (
    <RequireUser>
      <QueueScreen eventId={id} />
    </RequireUser>
  );
}
