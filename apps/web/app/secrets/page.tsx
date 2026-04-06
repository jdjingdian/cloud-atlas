"use client";

import React, { useEffect, useState } from "react";

type SecretMeta = {
  id: number;
  scopeType: string;
  scopeId: number;
  name: string;
  purpose: string;
  updatedAt: string;
};

export default function SecretsPage() {
  const [items, setItems] = useState<SecretMeta[]>([]);
  const [error, setError] = useState("");
  const [revealValue, setRevealValue] = useState<Record<number, string>>({});
  const [form, setForm] = useState({
    scopeType: "instance",
    scopeId: 0,
    name: "",
    purpose: "",
    value: ""
  });

  const load = async () => {
    const response = await fetch("/api/admin/secrets", { credentials: "include" });
    if (!response.ok) {
      throw new Error(`load secrets failed: ${response.status}`);
    }
    const payload = (await response.json()) as { items: SecretMeta[] };
    setItems(Array.isArray(payload.items) ? payload.items : []);
  };

  useEffect(() => {
    void load().catch((err) => setError(err instanceof Error ? err.message : "load failed"));
  }, []);

  const createSecret = async () => {
    setError("");
    const response = await fetch("/api/admin/secrets", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        scopeType: form.scopeType,
        scopeId: Number(form.scopeId),
        name: form.name,
        purpose: form.purpose,
        value: form.value
      })
    });
    if (!response.ok) {
      setError(`create secret failed: ${response.status}`);
      return;
    }
    setForm({ ...form, name: "", purpose: "", value: "" });
    await load();
  };

  const revealSecret = async (id: number, operation: "reveal" | "copy") => {
    const confirmed = window.confirm("确认查看/复制明文吗？此操作会记录审计日志。");
    if (!confirmed) {
      return;
    }
    const response = await fetch(`/api/admin/secrets/${id}/${operation}`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ confirm: true })
    });
    if (!response.ok) {
      setError(`${operation} secret failed: ${response.status}`);
      return;
    }
    const payload = (await response.json()) as { value: string };
    if (operation === "copy" && navigator.clipboard) {
      await navigator.clipboard.writeText(payload.value);
    }
    setRevealValue((current) => ({ ...current, [id]: payload.value }));
  };

  return (
    <main className="page">
      <section className="hero">
        <h1>Secrets</h1>
        <p>默认仅展示元数据；查看或复制明文需显式确认并写入审计。</p>
      </section>
      {error ? <p className="card">Error: {error}</p> : null}

      <section className="card">
        <h2>创建 Secret</h2>
        <label>
          Scope Type
          <input value={form.scopeType} onChange={(event) => setForm({ ...form, scopeType: event.target.value })} />
        </label>
        <label>
          Scope ID
          <input
            type="number"
            value={form.scopeId}
            onChange={(event) => setForm({ ...form, scopeId: Number(event.target.value) || 0 })}
          />
        </label>
        <label>
          名称
          <input value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} />
        </label>
        <label>
          用途
          <input value={form.purpose} onChange={(event) => setForm({ ...form, purpose: event.target.value })} />
        </label>
        <label>
          密文值
          <input value={form.value} onChange={(event) => setForm({ ...form, value: event.target.value })} />
        </label>
        <div className="actions">
          <button type="button" onClick={() => void createSecret()} disabled={!form.name.trim() || !form.value.trim()}>
            创建
          </button>
        </div>
      </section>

      <section className="card">
        <h2>Secret 元数据</h2>
        {items.length === 0 ? <p>暂无 secret</p> : null}
        {items.map((item) => (
          <article className="card" key={item.id}>
            <p>
              <strong>{item.name}</strong> ({item.scopeType}#{item.scopeId})
            </p>
            <p>Purpose: {item.purpose || "-"}</p>
            <p>Updated: {item.updatedAt}</p>
            <p>Masked: ********</p>
            {revealValue[item.id] ? <p>Revealed: {revealValue[item.id]}</p> : null}
            <div className="actions">
              <button type="button" onClick={() => void revealSecret(item.id, "reveal")}>
                Reveal
              </button>
              <button type="button" onClick={() => void revealSecret(item.id, "copy")}>
                Copy
              </button>
            </div>
          </article>
        ))}
      </section>
    </main>
  );
}
