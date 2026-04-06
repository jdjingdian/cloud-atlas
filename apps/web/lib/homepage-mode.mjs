import { filterVisibleItems, groupBySection } from "./launchpad-visibility.mjs";

export function buildHomepageModel(items, session) {
  const isAdmin = Boolean(session?.username);
  const visibleItems = filterVisibleItems(items, isAdmin);

  return {
    isAdmin,
    groupedItems: groupBySection(visibleItems),
    shortcuts: isAdmin
      ? [
          { href: "/launchpad", label: "Launchpad 管理" },
          { href: "/console", label: "控制台" }
        ]
      : []
  };
}
