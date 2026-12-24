export type Section = { id: string; name: string; price_idr: number; seat_count: number };

export type Concert = {
  id: string;
  title: string;
  venue: string;
  starts_at: string;
  sale_opens_at: string;
  status: "draft" | "published";
  max_seats_per_user: number;
  sections: Section[];
};

export type User = { id: string; email: string; role: "buyer" | "admin" | "simulated" };

export type Turn = {
  admitted: boolean;
  position: number;
  admitted_until?: string;
  seats_available: number;
};

export type Booking = {
  id: string;
  event_id: string;
  event_title: string;
  status: "pending_payment" | "paid" | "expired" | "cancelled";
  total_idr: number;
  expires_at: string;
  created_at: string;
  seats: { seat_id: string; label: string; price_idr: number }[];
};

export type Payment =
  | { status: "preparing" }
  | {
      status: "pending" | "succeeded" | "failed" | "voided" | "refund_pending" | "refunded";
      amount_idr: number;
      redirect_url: string;
    };

export type Ticket = {
  code: string;
  event_id: string;
  event_title: string;
  venue: string;
  starts_at: string;
  seat_label: string;
};

export type SalesStats = {
  available: number;
  held: number;
  sold: number;
  double_booked: number;
  revenue_idr: number;
  queue_waiting: number;
  queue_active: number;
};

export type Simulation = {
  event_id?: string;
  buyers: number;
  status: "preparing" | "running" | "done" | "failed";
  stages: Partial<Record<"queue" | "pick" | "pay" | "done", number>>;
  outcomes: Partial<Record<"paid" | "payment_failed" | "abandoned" | "sold_out" | "unlucky" | "still_waiting" | "error", number>>;
  lost_races: number;
  double_sold: number;
  hold_p95_ms: number;
  hold_samples: number;
};
