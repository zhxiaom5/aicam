export type IdentityCategory = {
  value: string;
  label: string;
  builtin: boolean;
};

export const DEFAULT_IDENTITY_CATEGORIES: IdentityCategory[] = [
  { value: "child", label: "孩子", builtin: true },
  { value: "family", label: "家人", builtin: true },
  { value: "stranger", label: "陌生人", builtin: true },
  { value: "unknown", label: "未分类", builtin: true },
];

export function normalizeIdentityCategories(
  raw: unknown,
): IdentityCategory[] {
  const defaults = new Map(
    DEFAULT_IDENTITY_CATEGORIES.map((item) => [item.value, item] as const),
  );
  const customs: IdentityCategory[] = [];

  if (Array.isArray(raw)) {
    raw.forEach((item) => {
      if (!item || typeof item !== "object") return;
      const value = String((item as Record<string, unknown>).value || "").trim();
      const label = String((item as Record<string, unknown>).label || "").trim();
      if (!value) return;
      if (defaults.has(value)) {
        const next = defaults.get(value)!;
        defaults.set(value, {
          value,
          label: label || next.label,
          builtin: true,
        });
        return;
      }
      customs.push({
        value,
        label: label || value,
        builtin: false,
      });
    });
  }

  return [...DEFAULT_IDENTITY_CATEGORIES.map((item) => defaults.get(item.value) || item), ...customs];
}

export function getIdentityCategoryLabel(
  value: string,
  categories?: IdentityCategory[],
): string {
  const normalized = normalizeIdentityCategories(categories);
  return normalized.find((item) => item.value === value)?.label || value || "未分类";
}
