export function lastActivityDay(days?: string[]): string {
  if (!days || days.length === 0) return "";
  return [...days].sort().at(-1) ?? "";
}

// isStaleDay reports whether the day is more than a year before today — the "might be outdated"
// marker for notes that stopped being touched.
export function isStaleDay(day: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return false;
  const cutoff = new Date();
  cutoff.setFullYear(cutoff.getFullYear() - 1);
  return new Date(`${day}T00:00:00`) < cutoff;
}
