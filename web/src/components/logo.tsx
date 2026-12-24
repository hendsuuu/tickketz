// Sambungan kedua katanya satu tanda: centang (tick) yang lengannya petir. Bentuknya sama dengan app/icon.svg.
export function Logo({ className = "text-xl" }: { className?: string }) {
  return (
    <span role="img" aria-label="Tick Ketz" className={`inline-flex items-center leading-none font-extrabold tracking-tight ${className}`}>
      <span className="-skew-x-10">Tick</span>
      <svg viewBox="0 0 44 51" aria-hidden className="mr-px ml-0.5 h-[1.1em] text-brand" fill="currentColor" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round">
        <path d="M1 25.5H11L17.5 35.25L25 24H17L33 0H43L31 18H40L18 51Z" />
      </svg>
      <span className="-skew-x-10">Ketz</span>
    </span>
  );
}
