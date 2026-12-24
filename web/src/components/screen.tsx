export function Screen({ wide = false, children }: { wide?: boolean; children: React.ReactNode }) {
  return <main id="isi" className={`appear mx-auto w-full px-4 py-8 sm:px-6 sm:py-12 ${wide ? "max-w-6xl" : "max-w-2xl"}`}>{children}</main>;
}

export function Loading({ children = "Memuat" }: { children?: React.ReactNode }) {
  return (
    <Screen>
      <p role="status" className="mb-6 text-soft">{children}</p>
      <div aria-hidden className="grid gap-4">
        <div className="skeleton h-9 w-2/3" />
        <div className="skeleton h-28" />
        <div className="skeleton h-28" />
      </div>
    </Screen>
  );
}
