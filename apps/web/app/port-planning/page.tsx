"use client";

import React, { useEffect, useState } from "react";

type PortPool = {
  id: number;
  name: string;
  environment: string;
  rangeStart: number;
  rangeEnd: number;
  exclusions: number[];
};

type PortRule = {
  id: number;
  poolId: number;
  ruleName: string;
  matchService: string;
  matchServerGroup: string;
};

type PortReservation = {
  id: number;
  poolId: number;
  instanceId: number;
  reservedPort: number;
  status: string;
};

type CandidatePort = {
  poolId: number;
  port: number;
};

export default function PortPlanningPage() {
  const [pools, setPools] = useState<PortPool[]>([]);
  const [rules, setRules] = useState<PortRule[]>([]);
  const [reservations, setReservations] = useState<PortReservation[]>([]);
  const [candidates, setCandidates] = useState<CandidatePort[]>([]);
  const [error, setError] = useState("");

  const [poolForm, setPoolForm] = useState({
    name: "home-web",
    environment: "home",
    rangeStart: 8000,
    rangeEnd: 8999,
    exclusions: ""
  });
  const [ruleForm, setRuleForm] = useState({
    poolId: 0,
    ruleName: "default-rule",
    matchService: "",
    matchServerGroup: ""
  });
  const [reservationForm, setReservationForm] = useState({
    poolId: 0,
    instanceId: 0,
    reservedPort: 0
  });
  const [candidateInstanceID, setCandidateInstanceID] = useState(0);

  const loadData = async () => {
    try {
      const [poolResp, ruleResp, reservationResp] = await Promise.all([
        fetch("/api/admin/ports/pools", { credentials: "include" }),
        fetch("/api/admin/ports/rules", { credentials: "include" }),
        fetch("/api/admin/ports/reservations", { credentials: "include" })
      ]);
      if (!poolResp.ok || !ruleResp.ok || !reservationResp.ok) {
        throw new Error("load port planning data failed");
      }
      const poolPayload = (await poolResp.json()) as { items: PortPool[] };
      const rulePayload = (await ruleResp.json()) as { items: PortRule[] };
      const reservationPayload = (await reservationResp.json()) as { items: PortReservation[] };
      setPools(Array.isArray(poolPayload.items) ? poolPayload.items : []);
      setRules(Array.isArray(rulePayload.items) ? rulePayload.items : []);
      setReservations(Array.isArray(reservationPayload.items) ? reservationPayload.items : []);
    } catch (err) {
      setError(err instanceof Error ? err.message : "load failed");
    }
  };

  useEffect(() => {
    void loadData();
  }, []);

  const createPool = async () => {
    setError("");
    const exclusions = poolForm.exclusions
      .split(",")
      .map((value) => Number(value.trim()))
      .filter((value) => Number.isFinite(value) && value > 0);
    const response = await fetch("/api/admin/ports/pools", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        name: poolForm.name,
        environment: poolForm.environment,
        rangeStart: Number(poolForm.rangeStart),
        rangeEnd: Number(poolForm.rangeEnd),
        exclusions
      })
    });
    if (!response.ok) {
      setError(`create pool failed: ${response.status}`);
      return;
    }
    await loadData();
  };

  const createRule = async () => {
    setError("");
    const response = await fetch("/api/admin/ports/rules", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        poolId: Number(ruleForm.poolId),
        ruleName: ruleForm.ruleName,
        matchService: ruleForm.matchService,
        matchServerGroup: ruleForm.matchServerGroup
      })
    });
    if (!response.ok) {
      setError(`create rule failed: ${response.status}`);
      return;
    }
    await loadData();
  };

  const createReservation = async () => {
    setError("");
    const response = await fetch("/api/admin/ports/reservations", {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        poolId: Number(reservationForm.poolId),
        instanceId: Number(reservationForm.instanceId),
        reservedPort: Number(reservationForm.reservedPort)
      })
    });
    if (!response.ok) {
      setError(`create reservation failed: ${response.status}`);
      return;
    }
    await loadData();
  };

  const loadCandidates = async () => {
    setError("");
    const response = await fetch(`/api/admin/ports/candidates?instanceId=${candidateInstanceID}&limit=20`, {
      credentials: "include"
    });
    if (!response.ok) {
      setError(`load candidates failed: ${response.status}`);
      return;
    }
    const payload = (await response.json()) as { items: CandidatePort[] };
    setCandidates(Array.isArray(payload.items) ? payload.items : []);
  };

  return (
    <main className="page">
      <section className="hero">
        <h1>Port Planning</h1>
        <p>管理端口池、规则和预留，并为实例生成可用候选端口。</p>
      </section>
      {error ? <p className="card">Error: {error}</p> : null}

      <section className="cards">
        <article className="card">
          <h2>新建端口池</h2>
          <label>
            名称
            <input value={poolForm.name} onChange={(event) => setPoolForm({ ...poolForm, name: event.target.value })} />
          </label>
          <label>
            环境
            <input
              value={poolForm.environment}
              onChange={(event) => setPoolForm({ ...poolForm, environment: event.target.value })}
            />
          </label>
          <label>
            Range Start
            <input
              type="number"
              value={poolForm.rangeStart}
              onChange={(event) => setPoolForm({ ...poolForm, rangeStart: Number(event.target.value) || 0 })}
            />
          </label>
          <label>
            Range End
            <input
              type="number"
              value={poolForm.rangeEnd}
              onChange={(event) => setPoolForm({ ...poolForm, rangeEnd: Number(event.target.value) || 0 })}
            />
          </label>
          <label>
            Exclusions (comma separated)
            <input
              value={poolForm.exclusions}
              onChange={(event) => setPoolForm({ ...poolForm, exclusions: event.target.value })}
            />
          </label>
          <div className="actions">
            <button type="button" onClick={() => void createPool()}>
              创建端口池
            </button>
          </div>
        </article>

        <article className="card">
          <h2>新建规则</h2>
          <label>
            Pool ID
            <input
              type="number"
              value={ruleForm.poolId}
              onChange={(event) => setRuleForm({ ...ruleForm, poolId: Number(event.target.value) || 0 })}
            />
          </label>
          <label>
            规则名
            <input
              value={ruleForm.ruleName}
              onChange={(event) => setRuleForm({ ...ruleForm, ruleName: event.target.value })}
            />
          </label>
          <label>
            Match Service
            <input
              value={ruleForm.matchService}
              onChange={(event) => setRuleForm({ ...ruleForm, matchService: event.target.value })}
            />
          </label>
          <label>
            Match Server Group
            <input
              value={ruleForm.matchServerGroup}
              onChange={(event) => setRuleForm({ ...ruleForm, matchServerGroup: event.target.value })}
            />
          </label>
          <div className="actions">
            <button type="button" onClick={() => void createRule()}>
              创建规则
            </button>
          </div>
        </article>

        <article className="card">
          <h2>新建预留</h2>
          <label>
            Pool ID
            <input
              type="number"
              value={reservationForm.poolId}
              onChange={(event) => setReservationForm({ ...reservationForm, poolId: Number(event.target.value) || 0 })}
            />
          </label>
          <label>
            Instance ID
            <input
              type="number"
              value={reservationForm.instanceId}
              onChange={(event) =>
                setReservationForm({ ...reservationForm, instanceId: Number(event.target.value) || 0 })
              }
            />
          </label>
          <label>
            Reserved Port
            <input
              type="number"
              value={reservationForm.reservedPort}
              onChange={(event) =>
                setReservationForm({ ...reservationForm, reservedPort: Number(event.target.value) || 0 })
              }
            />
          </label>
          <div className="actions">
            <button type="button" onClick={() => void createReservation()}>
              创建预留
            </button>
          </div>
        </article>
      </section>

      <section className="card">
        <h2>候选端口生成</h2>
        <label>
          Instance ID
          <input
            type="number"
            value={candidateInstanceID}
            onChange={(event) => setCandidateInstanceID(Number(event.target.value) || 0)}
          />
        </label>
        <div className="actions">
          <button type="button" onClick={() => void loadCandidates()}>
            生成候选端口
          </button>
        </div>
        {candidates.length === 0 ? <p>暂无候选端口</p> : null}
        {candidates.map((candidate, index) => (
          <p key={`${candidate.poolId}-${candidate.port}-${index}`}>
            Pool #{candidate.poolId}: {candidate.port}
          </p>
        ))}
      </section>

      <section className="cards">
        <article className="card">
          <h2>端口池</h2>
          {pools.length === 0 ? <p>暂无端口池</p> : null}
          {pools.map((pool) => (
            <p key={pool.id}>
              #{pool.id} {pool.name} ({pool.environment}) {pool.rangeStart}-{pool.rangeEnd}
            </p>
          ))}
        </article>
        <article className="card">
          <h2>规则</h2>
          {rules.length === 0 ? <p>暂无规则</p> : null}
          {rules.map((rule) => (
            <p key={rule.id}>
              #{rule.id} pool:{rule.poolId} {rule.ruleName}
            </p>
          ))}
        </article>
        <article className="card">
          <h2>预留</h2>
          {reservations.length === 0 ? <p>暂无预留</p> : null}
          {reservations.map((reservation) => (
            <p key={reservation.id}>
              #{reservation.id} port:{reservation.reservedPort} instance:{reservation.instanceId} ({reservation.status})
            </p>
          ))}
        </article>
      </section>
    </main>
  );
}
