import QRCode from "qrcode";

// Digambar sebagai satu <path>, sehingga tidak perlu menyisipkan HTML mentah.
export function Qr({ text, className }: { text: string; className?: string }) {
  const { size, data } = QRCode.create(text, { errorCorrectionLevel: "M" }).modules;
  let path = "";
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) if (data[y * size + x]) path += `M${x} ${y}h1v1h-1z`;
  }
  return (
    <svg viewBox={`-3 -3 ${size + 6} ${size + 6}`} className={className} role="img" aria-label="Kode QR tiket" shapeRendering="crispEdges">
      <rect x="-3" y="-3" width={size + 6} height={size + 6} fill="#fff" />
      <path d={path} fill="#14203a" />
    </svg>
  );
}
