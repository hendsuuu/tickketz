export type SeatStatus = "available" | "held" | "sold";

export type Seat = {
  id: string;
  section_id: string;
  label: string;
  row: number;
  col: number;
  price_idr: number;
  status: SeatStatus;
  version: number;
};

export type SeatChange = { seat_id: string; status: SeatStatus; version: number };

// Kabar dari WebSocket diterapkan ke data di cache. Kursi yang tidak berubah tetap
// objek yang sama, sehingga React tidak menggambar ulang seluruh peta.
export function applyChanges(seats: Seat[], changes: SeatChange[]): Seat[] {
  const byId = new Map(changes.map((c) => [c.seat_id, c]));
  return seats.map((seat) => {
    const change = byId.get(seat.id);
    return change && change.version > seat.version
      ? { ...seat, status: change.status, version: change.version }
      : seat;
  });
}

// Snapshot dari REST bisa kalah cepat dari WebSocket, jadi versi terbaru dipertahankan.
export function mergeSnapshot(cached: Seat[] | undefined, fresh: Seat[]): Seat[] {
  if (!cached) return fresh;
  const byId = new Map(cached.map((s) => [s.id, s]));
  return fresh.map((seat) => {
    const old = byId.get(seat.id);
    return old && old.version >= seat.version ? old : seat;
  });
}
