import type { LucideIcon } from "lucide-react";

const tones = { good: "bg-good/10 text-good", info: "bg-brand-soft text-brand", bad: "bg-bad/8 text-bad" };

type Props = { icon: LucideIcon; tone?: keyof typeof tones; title: string; children: React.ReactNode; action?: React.ReactNode };

export function Status({ icon: Icon, tone = "info", title, children, action }: Props) {
  return (
    <div className="grid justify-items-center text-center">
      <span className={`grid size-14 place-items-center rounded-full ${tones[tone]}`}><Icon className={`size-7 ${tone === "good" ? "check" : ""}`} /></span>
      <h1 className="mt-4 max-w-full wrap-anywhere">{title}</h1>
      <p className="mt-2 max-w-[48ch] text-soft">{children}</p>
      {action && <div className="mt-6">{action}</div>}
    </div>
  );
}
