export function filterVisibleItems(items, isAdmin) {
  const normalized = normalizeItems(items);
  if (isAdmin) {
    return normalized.filter((item) => item.visibility === "public" || item.visibility === "admin-only");
  }
  return normalized.filter((item) => item.visibility === "public");
}

export function normalizeItems(items) {
  const normalized = Array.isArray(items) ? items : [];
  return normalized.filter((item) => item && item.enabled !== false);
}

export function groupBySection(items) {
  const grouped = new Map();
  for (const item of normalizeItems(items)) {
    const section = item.section?.trim() || "General";
    if (!grouped.has(section)) {
      grouped.set(section, []);
    }
    grouped.get(section).push(item);
  }
  return Array.from(grouped.entries()).map(([section, sectionItems]) => ({
    section,
    items: [...sectionItems].sort((a, b) => (a.sortOrder || 0) - (b.sortOrder || 0))
  }));
}
