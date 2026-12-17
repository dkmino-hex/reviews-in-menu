export type Category = { id: number; name: string; version: number };
export type DishInput = {
  category_id: number; name: string; description: string; ingredients: string;
  price: string; portion: string | null; unit: string | null; aliases: string[];
};
export type Tone = "positive" | "negative" | "neutral" | "mixed";
export type OpinionSummary = {
  sample: number;
  tones: Partial<Record<Tone, number>>;
  highlights: { label: string; tone: Exclude<Tone, "mixed">; count: number }[];
};
export type Dish = DishInput & {
  id: number;
  version: number;
  visible: boolean;
  photo: string | null;
  average_rating: number | null;
  rating_count: number;
  review_excerpt: string | null;
  opinions: OpinionSummary;
  allergens: string[];
  my_review_state?: "pending" | "published" | "hidden" | "removed";
};
export type User = { id: number; login: string; name: string; role: "visitor" | "admin" };
export type Visitor = User & { blocked: boolean; version: number };
export type AuditEvent = {
  id: number;
  actor_id: number;
  actor_name?: string | null;
  entity_name?: string | null;
  action: string;
  entity_type: string;
  entity_id: number;
  created_at: string;
  details: Record<string, string>;
  field_changes?: Record<string, { before: string; after: string }> | null;
};
export type Page<T> = { items: T[]; has_more: boolean; pending_count?: number };
export type Review = { id: number; rating: number; body: string; created_at: string; tone?: Tone | null };
export type ReviewFeedback = { helpful: number; unhelpful: number; my_vote: -1 | 0 | 1; can_vote: boolean };
export type PublicReview = Review & ReviewFeedback;
export type ManagedReview = Review & {
  dish_id: number;
  dish_name: string;
  dish_visible: boolean;
  content_version: number;
  publication_state: "pending" | "published" | "hidden" | "archived" | "removed";
  resubmitted: boolean;
  submitted_at: string;
  version: number;
  moderation_reason: string | null;
  archived_at: string | null;
};

export class APIError extends Error {
  constructor(readonly status: number, message: string, readonly code?: string, readonly data?: unknown) { super(message); }
}

export async function api<T = void>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch("/api/v1" + path, options);
  if (!response.ok) {
    const checksSession = path === "/me" && !options?.method;
    if (response.status === 401 && path !== "/auth/login" && !checksSession) {
      window.dispatchEvent(new Event("reviews-session-check"));
    }
    const body = await response.json().catch(() => null);
    const fallback = response.status === 429 ? "Слишком много запросов. Попробуйте позже." : `Ошибка запроса (${response.status})`;
    throw new APIError(response.status, body?.error ?? fallback, body?.code, body);
  }
  if (response.status === 204 || (response.status === 201 && !response.headers.get("Content-Type")?.includes("application/json"))) return undefined as T;
  return response.json() as Promise<T>;
}

export function json<T = void>(path: string, method: string, body: object, headers?: Record<string, string>) {
  return api<T>(path, { method, headers: { "Content-Type": "application/json", ...headers }, body: JSON.stringify(body) });
}

export function message(error: unknown) {
  return error instanceof Error ? error.message : "Не удалось выполнить запрос";
}
