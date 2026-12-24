"use client";

import { useEffect, useRef, useState } from "react";
import { ChevronLeft, ChevronRight, Pause, Play } from "lucide-react";

const pause = 6000;

const show = (track: HTMLElement | null, to: number) => {
  if (track) track.scrollLeft = (to % track.childElementCount) * track.clientWidth;
};

export function Slides({ label, children }: { label: string; children: React.ReactNode[] }) {
  const track = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(0);
  const [stopped, setStopped] = useState(false);
  const [touched, setTouched] = useState(false);
  const count = children.length;

  useEffect(() => {
    if (count < 2 || stopped || touched || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const timer = setTimeout(() => show(track.current, index + 1), pause);
    return () => clearTimeout(timer);
  }, [index, count, stopped, touched]);

  return (
    <section
      aria-label={label}
      className="group/slides relative"
      onPointerEnter={() => setTouched(true)}
      onPointerLeave={() => setTouched(false)}
      onFocus={() => setTouched(true)}
      onBlur={() => setTouched(false)}
    >
      <div
        ref={track}
        className="flex snap-x snap-mandatory [scrollbar-width:none] overflow-x-auto rounded-xl bg-ink motion-safe:scroll-smooth"
        onScroll={(e) => setIndex(Math.round(e.currentTarget.scrollLeft / e.currentTarget.clientWidth))}
      >
        {children.map((slide, i) => <div key={i} className="min-w-full snap-center">{slide}</div>)}
      </div>
      {count > 1 && (
        <div className="absolute right-3 bottom-3 flex items-center gap-1 text-white sm:right-5 sm:bottom-5">
          <span aria-hidden className="flex h-9 items-center gap-1.5 rounded-full bg-black/50 px-3">
            {children.map((_, i) => <i key={i} className={`h-1.5 rounded-full bg-white transition-all duration-300 ${i === index ? "w-5" : "w-1.5 opacity-60"}`} />)}
          </span>
          <button className="slide-button" aria-label="Sebelumnya" onClick={() => show(track.current, index - 1 + count)}><ChevronLeft /></button>
          <button className="slide-button" aria-label={stopped ? "Putar otomatis" : "Hentikan putaran"} onClick={() => setStopped((v) => !v)}>{stopped ? <Play /> : <Pause />}</button>
          <button className="slide-button" aria-label="Berikutnya" onClick={() => show(track.current, index + 1)}><ChevronRight /></button>
        </div>
      )}
    </section>
  );
}
