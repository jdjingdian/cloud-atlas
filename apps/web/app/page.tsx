"use client";

import React, { useEffect, useState } from "react";

type LaunchpadItem = {
  id: number;
  title: string;
  icon: string;
  summary: string;
  section: string;
  sortOrder: number;
  visibility: string;
  enabled?: boolean;
  targetUrl: string;
};

type Session = {
  username: string;
};

type HomeModel = {
  isAdmin: boolean;
  groupedItems: { section: string; items: LaunchpadItem[] }[];
  shortcuts: { href: string; label: string }[];
};

async function loadPublicItems(): Promise<LaunchpadItem[]> {
  const response = await fetch("/api/launchpad/items", { credentials: "include" });
  if (!response.ok) {
    throw new Error(`load public launchpad failed: ${response.status}`);
  }
  const payload = (await response.json()) as { items: LaunchpadItem[] };
  return Array.isArray(payload.items) ? payload.items : [];
}

async function loadSession(): Promise<Session | null> {
  const response = await fetch("/api/admin/session", { credentials: "include" });
  if (!response.ok) {
    return null;
  }
  return (await response.json()) as Session;
}

async function loadAdminPreviewItems(): Promise<LaunchpadItem[]> {
  const response = await fetch("/api/admin/launchpad/items?preview=admin", { credentials: "include" });
  if (!response.ok) {
    throw new Error(`load admin launchpad failed: ${response.status}`);
  }
  const payload = (await response.json()) as { items: LaunchpadItem[] };
  return Array.isArray(payload.items) ? payload.items : [];
}

function filterVisibleItems(items: LaunchpadItem[], isAdmin: boolean): LaunchpadItem[] {
  return items.filter((item) => {
    if (item.enabled === false) {
      return false;
    }
    if (item.visibility === "public") {
      return true;
    }
    return isAdmin && item.visibility === "admin-only";
  });
}

function buildHomepageModel(items: LaunchpadItem[], session: Session | null): HomeModel {
  const isAdmin = Boolean(session?.username);
  const grouped = new Map<string, LaunchpadItem[]>();

  for (const item of filterVisibleItems(items, isAdmin)) {
    const section = item.section?.trim() || "General";
    if (!grouped.has(section)) {
      grouped.set(section, []);
    }
    grouped.get(section)?.push(item);
  }

  const groupedItems = Array.from(grouped.entries()).map(([section, sectionItems]) => ({
    section,
    items: [...sectionItems].sort((a, b) => (a.sortOrder || 0) - (b.sortOrder || 0))
  }));

  return {
    isAdmin,
    groupedItems,
    shortcuts: isAdmin
      ? [
          { href: "/launchpad", label: "Launchpad 管理" },
          { href: "/port-planning", label: "端口规划" },
          { href: "/secrets", label: "Secrets" },
          { href: "/observations", label: "Observations" },
          { href: "/console", label: "控制台" }
        ]
      : []
  };
}

export default function HomePage() {
  const [items, setItems] = useState<LaunchpadItem[]>([]);
  const [session, setSession] = useState<Session | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    let mounted = true;

    const run = async () => {
      try {
        const publicItems = await loadPublicItems();
        const currentSession = await loadSession();
        const sourceItems = currentSession ? await loadAdminPreviewItems() : publicItems;
        if (!mounted) {
          return;
        }
        setSession(currentSession);
        setItems(sourceItems);
      } catch (err) {
        if (!mounted) {
          return;
        }
        setError(err instanceof Error ? err.message : "load failed");
      }
    };

    void run();
    return () => {
      mounted = false;
    };
  }, []);

  const model = buildHomepageModel(items, session);

  return (
    <main className="page">
      <section className="hero">
        <h1>Cloud Atlas / 云图</h1>
        <p>Public launchpad for shared services, with private admin controls after login.</p>
      </section>

      {error ? <p className="card">Failed to load launchpad: {error}</p> : null}

      {model.isAdmin ? (
        <section className="card">
          <h2>Admin Shortcuts</h2>
          <div className="actions">
            {model.shortcuts.map((shortcut) => (
              <a className="button-link" key={shortcut.href} href={shortcut.href}>
                {shortcut.label}
              </a>
            ))}
          </div>
        </section>
      ) : (
        <section className="card">
          <h2>Public Mode</h2>
          <p>Anonymous visitors only see public entries selected by admin.</p>
        </section>
      )}

      <section className="cards">
        {model.groupedItems.length === 0 ? <article className="card">暂无可展示导航项</article> : null}
        {model.groupedItems.map((group) => (
          <article className="card" key={group.section}>
            <h2>{group.section}</h2>
            <div className="list">
              {group.items.map((item) => (
                <a className="launchpad-item" key={item.id} href={item.targetUrl} target="_blank" rel="noreferrer">
                  <strong>{item.icon ? `${item.icon} ` : ""}{item.title}</strong>
                  {item.summary ? <span>{item.summary}</span> : null}
                </a>
              ))}
            </div>
          </article>
        ))}
      </section>
    </main>
  );
}
