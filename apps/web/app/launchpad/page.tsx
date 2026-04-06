"use client";

import React, { useEffect, useMemo, useState } from "react";

type LaunchpadItem = {
  id: number;
  endpointId: number;
  title: string;
  icon: string;
  summary: string;
  section: string;
  sortOrder: number;
  visibility: "public" | "admin-only";
  enabled: boolean;
  targetUrl: string;
};

function visibleByMode(items: LaunchpadItem[], mode: "public" | "admin") {
  return items
    .filter((item) => item.enabled)
    .filter((item) => mode === "admin" || item.visibility === "public")
    .sort((a, b) => (a.sortOrder || 0) - (b.sortOrder || 0));
}

export default function LaunchpadManagePage() {
  const [items, setItems] = useState<LaunchpadItem[]>([]);
  const [error, setError] = useState("");
  const [savingID, setSavingID] = useState<number | null>(null);

  useEffect(() => {
    let mounted = true;
    const load = async () => {
      try {
        const response = await fetch("/api/admin/launchpad/items", { credentials: "include" });
        if (!response.ok) {
          throw new Error(`load launchpad manage items failed: ${response.status}`);
        }
        const payload = (await response.json()) as { items: LaunchpadItem[] };
        if (!mounted) {
          return;
        }
        setItems(Array.isArray(payload.items) ? payload.items : []);
      } catch (err) {
        if (!mounted) {
          return;
        }
        setError(err instanceof Error ? err.message : "load failed");
      }
    };
    void load();
    return () => {
      mounted = false;
    };
  }, []);

  const previewPublic = useMemo(() => visibleByMode(items, "public"), [items]);
  const previewAdmin = useMemo(() => visibleByMode(items, "admin"), [items]);

  const updateItem = async (itemID: number, payload: Partial<LaunchpadItem>) => {
    setSavingID(itemID);
    setError("");
    try {
      const response = await fetch(`/api/admin/launchpad/items/${itemID}`, {
        method: "PATCH",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload)
      });
      if (!response.ok) {
        throw new Error(`update launchpad item failed: ${response.status}`);
      }
      const updated = (await response.json()) as LaunchpadItem;
      setItems((current) => current.map((item) => (item.id === itemID ? updated : item)));
    } catch (err) {
      setError(err instanceof Error ? err.message : "update failed");
    } finally {
      setSavingID(null);
    }
  };

  return (
    <main className="page">
      <section className="hero">
        <h1>Launchpad 管理</h1>
        <p>调整导航项的启用状态、排序和可见性，并预览公开/管理员展示效果。</p>
      </section>

      {error ? <p className="card">Error: {error}</p> : null}

      <section className="card">
        <h2>导航项配置</h2>
        {items.length === 0 ? <p>暂无导航项</p> : null}
        <div className="list">
          {items.map((item) => (
            <article className="card" key={item.id}>
              <p>
                <strong>{item.title}</strong> (endpoint #{item.endpointId})
              </p>
              <p>{item.targetUrl}</p>
              <label>
                可见性
                <select
                  value={item.visibility}
                  onChange={(event) =>
                    void updateItem(item.id, { visibility: event.target.value as "public" | "admin-only" })
                  }
                  disabled={savingID === item.id}
                >
                  <option value="public">public</option>
                  <option value="admin-only">admin-only</option>
                </select>
              </label>
              <label>
                排序
                <input
                  type="number"
                  value={item.sortOrder}
                  onChange={(event) => void updateItem(item.id, { sortOrder: Number(event.target.value) || 0 })}
                  disabled={savingID === item.id}
                />
              </label>
              <label>
                启用
                <input
                  type="checkbox"
                  checked={item.enabled}
                  onChange={(event) => void updateItem(item.id, { enabled: event.target.checked })}
                  disabled={savingID === item.id}
                />
              </label>
            </article>
          ))}
        </div>
      </section>

      <section className="cards">
        <article className="card">
          <h2>公开页预览</h2>
          {previewPublic.length === 0 ? <p>暂无公开入口</p> : null}
          {previewPublic.map((item) => (
            <p key={item.id}>
              {item.icon ? `${item.icon} ` : ""}
              {item.title}
            </p>
          ))}
        </article>
        <article className="card">
          <h2>管理员页预览</h2>
          {previewAdmin.length === 0 ? <p>暂无入口</p> : null}
          {previewAdmin.map((item) => (
            <p key={item.id}>
              {item.icon ? `${item.icon} ` : ""}
              {item.title}
            </p>
          ))}
        </article>
      </section>
    </main>
  );
}
