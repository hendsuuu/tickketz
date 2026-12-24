import { CircleAlert, CircleCheck, Info } from "lucide-react";

type Props = { tone?: "bad" | "good" | "info"; children: React.ReactNode };

const tones = {
  bad: { icon: CircleAlert, look: "border-bad/25 bg-bad/5 text-bad" },
  good: { icon: CircleCheck, look: "border-good/25 bg-good/5 text-good" },
  info: { icon: Info, look: "border-brand/20 bg-brand-soft text-ink" },
};

export function Notice({ tone = "info", children }: Props) {
  const { icon: Icon, look } = tones[tone];
  return (
    <div role={tone === "bad" ? "alert" : "status"} className={`appear flex gap-2.5 rounded-lg border px-4 py-3 text-sm font-medium ${look}`}>
      <Icon />
      <div>{children}</div>
    </div>
  );
}
