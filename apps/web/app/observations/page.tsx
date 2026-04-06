"use client";

import React, { useState } from "react";

type ObservationRecord = {
  id: number;
  endpointId: number;
  observedPort: number;
  source: string;
  status: string;
  collectedAt: string;
};

export default function ObservationsPage() {
  const [items, setItems] = useState<ObservationRecord[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [observationForm, setObservationForm] = useState({
    endpointId: 0,
    observedPort: 0,
    status: "up",
    source: "manual"
  });
  const [targetForm, setTargetForm] = useState({
    endpointId: 0,
    checkUrl: "",
    intervalSeconds: 60
  });
  const [collectorForm, setCollectorForm] = useState({
    collectorName: "home-agent",
    token: ""
  });

  const loadObservations = async () => {
    const response = await fetch("/api/admin/observations", { credentials: "include" });
    if (!response.ok) {
      setError(`load observations failed: ${response.status}`);
      return;
    }
    const payload = (await response.json()) as { items: ObservationRecord[] };
    setItems(Array.isArray(payload.items) ? payload.items : []);
  };

  const writeObservation = async () => {
    setError("");
    setMessage("");
    const response = await fetch("/api/admin/observations", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        endpointId: Number(observationForm.endpointId),
        observedPort: Number(observationForm.observedPort),
        status: observationForm.status,
        source: observationForm.source
      })
    });
    if (!response.ok) {
      setError(`write observation failed: ${response.status}`);
      return;
    }
    setMessage("Observation 已写入。");
    await loadObservations();
  };

  const createTarget = async () => {
    setError("");
    setMessage("");
    const response = await fetch("/api/admin/health-check-targets", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        endpointId: Number(targetForm.endpointId),
        checkUrl: targetForm.checkUrl,
        intervalSeconds: Number(targetForm.intervalSeconds)
      })
    });
    if (!response.ok) {
      setError(`create target failed: ${response.status}`);
      return;
    }
    setMessage("HealthCheckTarget 已创建。");
  };

  const runTargets = async () => {
    setError("");
    setMessage("");
    const response = await fetch("/api/admin/health-check-targets/run", {
      method: "POST",
      credentials: "include"
    });
    if (!response.ok) {
      setError(`run health checks failed: ${response.status}`);
      return;
    }
    setMessage("已执行一次健康检查任务。");
    await loadObservations();
  };

  const registerCollector = async () => {
    setError("");
    setMessage("");
    const response = await fetch("/api/admin/collectors", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        collectorName: collectorForm.collectorName,
        token: collectorForm.token
      })
    });
    if (!response.ok) {
      setError(`register collector failed: ${response.status}`);
      return;
    }
    setMessage("Collector 已注册。");
  };

  return (
    <main className="page">
      <section className="hero">
        <h1>Observations</h1>
        <p>写入观测、配置健康检查目标并注册受信 Collector。</p>
      </section>
      {error ? <p className="card">Error: {error}</p> : null}
      {message ? <p className="card">{message}</p> : null}

      <section className="cards">
        <article className="card">
          <h2>写入 Observation</h2>
          <label>
            Endpoint ID
            <input
              type="number"
              value={observationForm.endpointId}
              onChange={(event) => setObservationForm({ ...observationForm, endpointId: Number(event.target.value) || 0 })}
            />
          </label>
          <label>
            Observed Port
            <input
              type="number"
              value={observationForm.observedPort}
              onChange={(event) =>
                setObservationForm({ ...observationForm, observedPort: Number(event.target.value) || 0 })
              }
            />
          </label>
          <label>
            Status
            <input value={observationForm.status} onChange={(event) => setObservationForm({ ...observationForm, status: event.target.value })} />
          </label>
          <label>
            Source
            <input value={observationForm.source} onChange={(event) => setObservationForm({ ...observationForm, source: event.target.value })} />
          </label>
          <div className="actions">
            <button type="button" onClick={() => void writeObservation()}>
              写入
            </button>
            <button type="button" onClick={() => void loadObservations()}>
              刷新列表
            </button>
          </div>
        </article>

        <article className="card">
          <h2>健康检查目标</h2>
          <label>
            Endpoint ID
            <input
              type="number"
              value={targetForm.endpointId}
              onChange={(event) => setTargetForm({ ...targetForm, endpointId: Number(event.target.value) || 0 })}
            />
          </label>
          <label>
            Check URL
            <input value={targetForm.checkUrl} onChange={(event) => setTargetForm({ ...targetForm, checkUrl: event.target.value })} />
          </label>
          <label>
            Interval Seconds
            <input
              type="number"
              value={targetForm.intervalSeconds}
              onChange={(event) =>
                setTargetForm({ ...targetForm, intervalSeconds: Number(event.target.value) || 60 })
              }
            />
          </label>
          <div className="actions">
            <button type="button" onClick={() => void createTarget()}>
              创建目标
            </button>
            <button type="button" onClick={() => void runTargets()}>
              立即执行检查
            </button>
          </div>
        </article>

        <article className="card">
          <h2>Collector 注册</h2>
          <label>
            Collector Name
            <input
              value={collectorForm.collectorName}
              onChange={(event) => setCollectorForm({ ...collectorForm, collectorName: event.target.value })}
            />
          </label>
          <label>
            Token
            <input value={collectorForm.token} onChange={(event) => setCollectorForm({ ...collectorForm, token: event.target.value })} />
          </label>
          <div className="actions">
            <button type="button" onClick={() => void registerCollector()}>
              注册
            </button>
          </div>
        </article>
      </section>

      <section className="card">
        <h2>Observation 列表</h2>
        {items.length === 0 ? <p>暂无观测数据</p> : null}
        {items.map((item) => (
          <p key={item.id}>
            #{item.id} endpoint:{item.endpointId} port:{item.observedPort} {item.status} source:{item.source}
          </p>
        ))}
      </section>
    </main>
  );
}
