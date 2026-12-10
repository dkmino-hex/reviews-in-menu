import type { ManagedReview } from "../api/client";

export type ReviewInput = { rating: number; body: string };

export type ReviewConflict = { field: keyof ReviewInput; latest: string | number; draft: string | number };

type ReviewDraft = { input: ReviewInput; base?: ManagedReview; conflicts: ReviewConflict[] };

export function reviewDraftKey(userID: number, kind: "new" | "edit", id: number) {
  return "review-breaker:review:" + userID + ":" + kind + ":" + id;
}

export function readReviewDraft(key: string): ReviewDraft | undefined {
  try {
    const saved = JSON.parse(sessionStorage.getItem(key) ?? "null") as ReviewDraft | null;
    if (!saved || !saved.input || !Number.isInteger(saved.input.rating) || saved.input.rating < 0 ||
        saved.input.rating > 5 || typeof saved.input.body !== "string" || !Array.isArray(saved.conflicts)) return;
    if (saved.base && (!Number.isSafeInteger(saved.base.id) || saved.base.id < 1 ||
        !Number.isSafeInteger(saved.base.version) || saved.base.version < 1 ||
        typeof saved.base.body !== "string" || typeof saved.base.dish_name !== "string" ||
        typeof saved.base.created_at !== "string" || Number.isNaN(Date.parse(saved.base.created_at)))) return;
    if (!saved.conflicts.every(item => item && ((item.field === "body" && typeof item.latest === "string" && typeof item.draft === "string") ||
        (item.field === "rating" && Number.isInteger(item.latest) && Number.isInteger(item.draft))))) return;
    return saved;
  } catch { return undefined; }
}

export function writeReviewDraft(key: string, value?: ReviewDraft) {
  try {
    if (value) sessionStorage.setItem(key, JSON.stringify(value));
    else sessionStorage.removeItem(key);
  } catch { /* The form remains editable without browser storage. */ }
}

export function restoredReviews(userID?: number): Record<number, ManagedReview> {
  const reviews: Record<number, ManagedReview> = {};
  if (userID === undefined) return reviews;
  const prefix = "review-breaker:review:" + userID + ":edit:";
  try {
    for (let i = 0; i < sessionStorage.length; i++) {
      const key = sessionStorage.key(i);
      if (!key?.startsWith(prefix)) continue;
      const base = readReviewDraft(key)?.base;
      if (base && key === reviewDraftKey(userID, "edit", base.id)) reviews[base.id] = base;
    }
  } catch { return reviews; }
  return reviews;
}
