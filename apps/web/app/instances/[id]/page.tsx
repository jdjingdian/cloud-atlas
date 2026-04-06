"use client";

import React, { useEffect, useState } from "react";
import { useParams } from "next/navigation";

type Endpoint = {
  id: number;
  protocol: string;
  host: string;
  plannedPort: number;
  observedPort: number;
  publicUrl: string;
  sourceType: string;
  lastVerifiedAt?: string;
};

type AccessPath = {
  id: number;
  name: string;
  pathType: string;
  value: string;
};

type InstanceDetail = {
  instance: {
    id: number;
    name: string;
    environment: string;
    runbookSummary: string;
    sourceType: string;
    lastVerifiedAt?: string;
  };
  server: {
    id: number;
    name: string;
    privateIp: string;
    publicIp: string;
    environment: string;
  };
  service: {
    id: number;
    name: string;
  };
  endpoints: Endpoint[];
  accessPaths: AccessPath[];
};

type PortStatus = {
  plannedPorts: number[];
  reservedPorts: number[];
  conflictingPorts: number[];
};

type ObservationEndpointStatus = {
  endpointId: number;
  observedPort: number;
  freshness: string;
  drift: boolean;
  health: string;
  source: string;
};

type ObservationSummary = {
  endpoints: ObservationEndpointStatus[];
};

type LaunchpadFormState = {
  endpointId: number;
  title: string;
  icon: string;
  section: string;
  summary: string;
  sortOrder: number;
  visibility: "public" | "admin-only";
};

function formatPort(endpoint: Endpoint) {
  if (endpoint.plannedPort && endpoint.observedPort && endpoint.plannedPort !== endpoint.observedPort) {
    return `${endpoint.plannedPort} (observed ${endpoint.observedPort})`;
  }
  return String(endpoint.plannedPort || endpoint.observedPort || "-");
}

export default function InstanceDetailPage() {
  const params = useParams<{ id: string }>();
  const instanceID = params.id;
  const [detail, setDetail] = useState<InstanceDetail | null>(null);
  const [error, setError] = useState<string>("");
  const [portStatus, setPortStatus] = useState<PortStatus | null>(null);
  const [observationSummary, setObservationSummary] = useState<ObservationSummary | null>(null);
  const [launchpadForm, setLaunchpadForm] = useState<LaunchpadFormState | null>(null);
  const [launchpadMessage, setLaunchpadMessage] = useState<string>("");
  const [isSavingLaunchpad, setIsSavingLaunchpad] = useState(false);

  useEffect(() => {
    if (!instanceID) {
      return;
    }
    let mounted = true;
    const load = async () => {
      try {
        const response = await fetch(`/api/admin/registry/instances/${instanceID}`, {
          credentials: "include"
        });
        if (!response.ok) {
          throw new Error(`detail request failed with status ${response.status}`);
        }
        const payload = (await response.json()) as InstanceDetail;
        const statusResponse = await fetch(`/api/admin/ports/status?instanceId=${instanceID}`, {
          credentials: "include"
        });
        const statusPayload = statusResponse.ok ? ((await statusResponse.json()) as PortStatus) : null;
        const observationResponse = await fetch(`/api/admin/observations/summary?instanceId=${instanceID}`, {
          credentials: "include"
        });
        const observationPayload = observationResponse.ok ? ((await observationResponse.json()) as ObservationSummary) : null;
        if (mounted) {
          setDetail(payload);
          setPortStatus(statusPayload);
          setObservationSummary(observationPayload);
        }
      } catch (err) {
        if (mounted) {
          setError(err instanceof Error ? err.message : "load failed");
        }
      }
    };
    void load();
    return () => {
      mounted = false;
    };
  }, [instanceID]);

  const submitLaunchpadItem = async () => {
    if (!launchpadForm) {
      return;
    }
    setIsSavingLaunchpad(true);
    setLaunchpadMessage("");
    try {
      const response = await fetch("/api/admin/launchpad/items", {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          endpointId: launchpadForm.endpointId,
          title: launchpadForm.title,
          icon: launchpadForm.icon,
          section: launchpadForm.section,
          summary: launchpadForm.summary,
          sortOrder: Number(launchpadForm.sortOrder) || 0,
          visibility: launchpadForm.visibility
        })
      });
      if (!response.ok) {
        throw new Error(`create launchpad item failed with status ${response.status}`);
      }
      setLaunchpadMessage("已添加到云图。");
      setLaunchpadForm(null);
    } catch (err) {
      setLaunchpadMessage(err instanceof Error ? err.message : "提交失败");
    } finally {
      setIsSavingLaunchpad(false);
    }
  };

  return (
    <main className="page">
      <section className="hero">
        <h1>Instance Detail</h1>
        <p>Shows deployment location, endpoints, access paths, source and verification metadata.</p>
      </section>

      {error ? <p className="card">Failed to load instance detail: {error}</p> : null}

      {!detail && !error ? <p className="card">Loading instance detail...</p> : null}

      {detail ? (
        <>
          <section className="card">
            <h2>{detail.instance.name}</h2>
            <p>Service: {detail.service.name}</p>
            <p>Environment: {detail.instance.environment}</p>
            <p>Server: {detail.server.name}</p>
            <p>Server IP: {detail.server.privateIp || detail.server.publicIp || "-"}</p>
            <p>Runbook: {detail.instance.runbookSummary || "-"}</p>
            <p>Source: {detail.instance.sourceType}</p>
            <p>Last Verified: {detail.instance.lastVerifiedAt || "-"}</p>
          </section>

          <section className="card">
            <h2>Endpoints</h2>
            {portStatus ? (
              <p>
                Reserved Ports: {portStatus.reservedPorts.length > 0 ? portStatus.reservedPorts.join(", ") : "-"} | Conflicts:{" "}
                {portStatus.conflictingPorts.length > 0 ? portStatus.conflictingPorts.join(", ") : "none"}
              </p>
            ) : null}
            {detail.endpoints.length === 0 ? <p>No endpoints</p> : null}
            {detail.endpoints.map((endpoint) => (
              <div key={endpoint.id}>
                {(() => {
                  const observation = observationSummary?.endpoints?.find((item) => item.endpointId === endpoint.id);
                  return (
                    <>
                      <p>
                        {endpoint.protocol}://{endpoint.host}
                      </p>
                      <p>Port: {formatPort(endpoint)}</p>
                      {portStatus && portStatus.conflictingPorts.includes(endpoint.plannedPort) ? (
                        <p>Port Status: conflict</p>
                      ) : (
                        <p>Port Status: normal</p>
                      )}
                      <p>Health: {observation?.health || "unknown"}</p>
                      <p>Freshness: {observation?.freshness || "unknown"}</p>
                      <p>Drift: {observation?.drift ? "yes" : "no"}</p>
                      <p>Observation Source: {observation?.source || "-"}</p>
                    </>
                  );
                })()}
                <p>Public URL: {endpoint.publicUrl || "-"}</p>
                <p>Source: {endpoint.sourceType}</p>
                <p>Verified: {endpoint.lastVerifiedAt || "-"}</p>
                {endpoint.protocol === "http" || endpoint.protocol === "https" ? (
                  <div className="actions">
                    <button
                      type="button"
                      onClick={() =>
                        setLaunchpadForm({
                          endpointId: endpoint.id,
                          title: detail.instance.name,
                          icon: "🌐",
                          section: detail.instance.environment || "General",
                          summary: "",
                          sortOrder: 10,
                          visibility: "public"
                        })
                      }
                    >
                      添加到云图
                    </button>
                  </div>
                ) : null}
              </div>
            ))}
            {launchpadForm ? (
              <div className="card">
                <h3>添加端点到云图</h3>
                <p>Endpoint ID: {launchpadForm.endpointId}</p>
                <label>
                  标题
                  <input
                    value={launchpadForm.title}
                    onChange={(event) =>
                      setLaunchpadForm({
                        ...launchpadForm,
                        title: event.target.value
                      })
                    }
                  />
                </label>
                <label>
                  图标
                  <input
                    value={launchpadForm.icon}
                    onChange={(event) =>
                      setLaunchpadForm({
                        ...launchpadForm,
                        icon: event.target.value
                      })
                    }
                  />
                </label>
                <label>
                  分组
                  <input
                    value={launchpadForm.section}
                    onChange={(event) =>
                      setLaunchpadForm({
                        ...launchpadForm,
                        section: event.target.value
                      })
                    }
                  />
                </label>
                <label>
                  简短说明
                  <input
                    value={launchpadForm.summary}
                    onChange={(event) =>
                      setLaunchpadForm({
                        ...launchpadForm,
                        summary: event.target.value
                      })
                    }
                  />
                </label>
                <label>
                  排序
                  <input
                    type="number"
                    value={launchpadForm.sortOrder}
                    onChange={(event) =>
                      setLaunchpadForm({
                        ...launchpadForm,
                        sortOrder: Number(event.target.value) || 0
                      })
                    }
                  />
                </label>
                <label>
                  可见性
                  <select
                    value={launchpadForm.visibility}
                    onChange={(event) =>
                      setLaunchpadForm({
                        ...launchpadForm,
                        visibility: event.target.value as "public" | "admin-only"
                      })
                    }
                  >
                    <option value="public">public</option>
                    <option value="admin-only">admin-only</option>
                  </select>
                </label>
                <div className="actions">
                  <button type="button" onClick={() => void submitLaunchpadItem()} disabled={isSavingLaunchpad || !launchpadForm.title.trim()}>
                    {isSavingLaunchpad ? "提交中..." : "确认添加"}
                  </button>
                  <button type="button" onClick={() => setLaunchpadForm(null)} disabled={isSavingLaunchpad}>
                    取消
                  </button>
                </div>
              </div>
            ) : null}
            {launchpadMessage ? <p>{launchpadMessage}</p> : null}
          </section>

          <section className="card">
            <h2>Access Paths</h2>
            {detail.accessPaths.length === 0 ? <p>No access paths</p> : null}
            {detail.accessPaths.map((path) => (
              <div key={path.id}>
                <p>{path.name}</p>
                <p>{path.pathType}</p>
                <p>{path.value}</p>
              </div>
            ))}
          </section>
        </>
      ) : null}
    </main>
  );
}
