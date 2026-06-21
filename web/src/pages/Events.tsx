import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { AlertTriangle, RefreshCw } from "lucide-react";
import EventCard from "../components/EventCard";
import VideoPlayer from "../components/VideoPlayer";
import { getEvents, getSearchEvents, reviewEvent, toThumbnailUrl } from "../lib/api";
import type { DetectionResult, EventItem } from "../lib/types";

export default function EventsPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [events, setEvents] = useState<EventItem[]>([]);
  const [rawEvidence, setRawEvidence] = useState<DetectionResult[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [selectedRawId, setSelectedRawId] = useState<number | null>(null);
  const selectedEventId = Number(searchParams.get("event_id") || 0);
  const [clusterView, setClusterView] = useState<"clustered" | "raw">(() =>
    searchParams.get("view") === "raw" ? "raw" : "clustered",
  );

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const params: Record<string, string> = {};
      const cameraId = searchParams.get("camera_id");
      const dateFrom = searchParams.get("date_from");
      const dateTo = searchParams.get("date_to");
      const hour = Number(searchParams.get("hour") || "");
      if (cameraId) params.camera_id = cameraId;
      if (dateFrom && Number.isInteger(hour) && hour >= 0 && hour <= 23) {
        const day = dateFrom.slice(0, 10);
        const hh = String(hour).padStart(2, "0");
        params.date_from = `${day}T${hh}:00:00`;
        params.date_to = `${day}T${hh}:59:59`;
      } else {
        if (dateFrom) params.date_from = dateFrom;
        if (dateTo) params.date_to = dateTo;
      }
      if (clusterView === "raw") {
        params.view = "raw";
        const data = await getSearchEvents(params);
        setRawEvidence(Array.isArray(data?.results) ? data.results : []);
        setEvents([]);
      } else {
        const nextEvents = await getEvents(params);
        setEvents(Array.isArray(nextEvents) ? nextEvents : []);
        setRawEvidence([]);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "加载事件失败");
    } finally {
      setLoading(false);
    }
  }, [clusterView, searchParams]);

  useEffect(() => {
    const next = new URLSearchParams(searchParams);
    if (clusterView === "raw") next.set("view", "raw");
    else next.delete("view");
    if (next.toString() !== searchParams.toString()) {
      setSearchParams(next, { replace: true });
    }
  }, [clusterView, searchParams, setSearchParams]);

  useEffect(() => {
    const handle = window.requestAnimationFrame(() => {
      void load();
    });
    return () => window.cancelAnimationFrame(handle);
  }, [load]);

  async function handleReview(eventId: number) {
    await reviewEvent(eventId, true);
    setEvents((prev) =>
      prev.map((event) =>
        event.id === eventId ? { ...event, reviewed: true } : event,
      ),
    );
  }

  const selectedEvent = useMemo(
    () => {
      if (selectedEventId) {
        return events.find((event) => event.id === selectedEventId) || null;
      }
      return events[0] || null;
    },
    [events, selectedEventId],
  );
  const selectedEventMissing = clusterView === "clustered" && selectedEventId > 0 && !loading && !selectedEvent;
  const selectedRaw = rawEvidence.find((item) => item.id === selectedRawId) || rawEvidence[0] || null;

  function formatDateTime(value: string) {
    if (!value) return "未记录";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleString("zh-CN");
  }

  function toEventDate(value: string) {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "";
    return date.toISOString().slice(0, 10);
  }

  return (
    <div>
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 20 }}>
        <div>
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>事件记录</h2>
          <p style={{ fontSize: 13, color: "var(--text-muted)", margin: "4px 0 0" }}>查看真实风险事件、状态与相关上下文</p>
        </div>
        <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
          <ViewSwitch value={clusterView} onChange={setClusterView} />
          <button onClick={() => void load()} style={smallBtn}>
            <RefreshCw size={14} /> 刷新
          </button>
        </div>
      </div>

      <ViewExplain view={clusterView} />

      {error && (
        <div style={errorBox}>
          <AlertTriangle size={14} />
          <span>{error}</span>
        </div>
      )}

      <div style={{ display: "grid", gridTemplateColumns: "360px 1fr", gap: 20 }}>
        <div style={panelStyle}>
          <div style={{ fontSize: 13, color: "var(--text-muted)", marginBottom: 12 }}>
            {clusterView === "raw"
              ? `${rawEvidence.length} 个证据帧`
              : `${events.filter((event) => !event.reviewed).length} 个未查看`}
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
            {loading ? (
              <div style={{ fontSize: 12, color: "var(--text-muted)" }}>加载事件中...</div>
            ) : clusterView === "raw" ? (
              rawEvidence.length > 0 ? (
                rawEvidence.map((item) => (
                  <RawEvidenceCard
                    key={item.id}
                    item={item}
                    selected={selectedRaw?.id === item.id}
                    onClick={() => setSelectedRawId(item.id)}
                  />
                ))
              ) : (
                <div style={{ fontSize: 12, color: "var(--text-muted)" }}>暂无危险事件证据帧</div>
              )
            ) : events.length > 0 ? (
              events.map((event) => (
                <EventCard
                  key={event.id}
                  event={event}
                  onReview={() => void handleReview(event.id)}
                  onClick={() => {
                    const nextParams = new URLSearchParams(searchParams);
                    nextParams.set("event_id", String(event.id));
                    setSearchParams(nextParams);
                  }}
                />
              ))
            ) : (
              <div style={{ fontSize: 12, color: "var(--text-muted)" }}>暂无风险事件</div>
            )}
          </div>
        </div>

        <div style={panelStyle}>
          {selectedEventMissing ? (
            <div style={{ fontSize: 12, color: "var(--text-muted)" }}>事件不在当前筛选结果中，请调整筛选条件或返回事件列表重新选择。</div>
          ) : clusterView === "raw" && selectedRaw ? (
            <>
              <div style={{ fontSize: 16, fontWeight: 600, marginBottom: 12 }}>证据帧详情</div>
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12, marginBottom: 16 }}>
                <InfoItem label="摄像头" value={selectedRaw.cameraName} />
                <InfoItem label="时间" value={formatDateTime(selectedRaw.timestamp)} />
                <InfoItem label="事件类型" value={selectedRaw.identityLabel || "危险事件"} />
                <InfoItem label="置信度" value={`${((selectedRaw.confidence || 0) * 100).toFixed(0)}%`} />
              </div>
              <VideoPlayer
                key={`${selectedRaw.id}-${selectedRaw.videoFileId}-${selectedRaw.frameOffsetSec}`}
                videoFileId={selectedRaw.videoFileId}
                videoFile={selectedRaw.fileName}
                cameraName={selectedRaw.cameraName}
                timestamp={selectedRaw.timestamp}
                frameOffsetSec={selectedRaw.frameOffsetSec}
                startOffsetSec={selectedRaw.startOffsetSec ?? selectedRaw.frameOffsetSec}
                endOffsetSec={selectedRaw.endOffsetSec ?? selectedRaw.frameOffsetSec}
                overlayMode="event"
                overlaySourceId={selectedRaw.eventId ?? selectedRaw.id}
              />
            </>
          ) : selectedEvent ? (
            <>
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 12 }}>
                <div style={{ fontSize: 16, fontWeight: 600 }}>事件详情</div>
                <button
                  onClick={() => {
                    if (!selectedEvent) return;
                    const params = new URLSearchParams();
                    if (selectedEvent.cameraId) {
                      params.set("camera_id", String(selectedEvent.cameraId));
                    }
                    const day = toEventDate(selectedEvent.startTime);
                    if (day) {
                      params.set("date_from", day);
                      params.set("date_to", day);
                    }
                    params.set("mode", "event");
                    params.set("event_id", String(selectedEvent.id));
                    navigate(`/search?${params.toString()}`);
                  }}
                  style={smallBtn}
                >
                  打开录像检索
                </button>
              </div>
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12, marginBottom: 16 }}>
                <InfoItem label="摄像头" value={selectedEvent.cameraName} />
                <InfoItem label="开始时间" value={formatDateTime(selectedEvent.startTime)} />
                <InfoItem label="结束时间" value={formatDateTime(selectedEvent.endTime)} />
                <InfoItem label="置信度" value={`${(selectedEvent.confidence * 100).toFixed(0)}%`} />
                <InfoItem label="涉及人物" value={selectedEvent.personLabels.length > 0 ? selectedEvent.personLabels.join(", ") : "未关联人物"} />
                <InfoItem label="状态" value={selectedEvent.reviewed ? "已查看" : "未查看"} />
              </div>
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12, marginBottom: 16 }}>
                <InfoItem label="关联录像" value={selectedEvent.fileName || "未找到关联录像"} />
                <InfoItem
                  label="命中时间段"
                  value={`${Math.round(selectedEvent.startOffsetSec ?? selectedEvent.frameOffsetSec ?? 0)}秒 - ${Math.round(selectedEvent.endOffsetSec ?? selectedEvent.frameOffsetSec ?? 0)}秒`}
                />
              </div>
              {(selectedEvent.ruleVersion || selectedEvent.evidenceJson) && (
                <div style={{ ...panelStyle, marginBottom: 16 }}>
                  <div style={{ fontSize: 13, fontWeight: 700, marginBottom: 8 }}>判定证据</div>
                  <div style={{ fontSize: 12, color: "var(--text-muted)", lineHeight: 1.8, whiteSpace: "pre-wrap" }}>
                    {formatEvidence(selectedEvent)}
                  </div>
                </div>
              )}
              <VideoPlayer
                key={`${selectedEvent.id}-${selectedEvent.videoFileId}-${selectedEvent.startOffsetSec ?? selectedEvent.frameOffsetSec ?? 0}`}
                videoFileId={selectedEvent.videoFileId}
                videoFile={selectedEvent.fileName}
                cameraName={selectedEvent.cameraName}
                timestamp={selectedEvent.startTime}
                frameOffsetSec={selectedEvent.frameOffsetSec ?? selectedEvent.startOffsetSec ?? 0}
                startOffsetSec={selectedEvent.startOffsetSec ?? selectedEvent.frameOffsetSec ?? 0}
                endOffsetSec={selectedEvent.endOffsetSec ?? selectedEvent.startOffsetSec ?? selectedEvent.frameOffsetSec ?? 0}
                overlayMode="event"
                overlaySourceId={selectedEvent.id}
              />
            </>
          ) : (
            <div style={{ fontSize: 12, color: "var(--text-muted)" }}>请选择一条事件</div>
          )}
        </div>
      </div>
    </div>
  );
}

function InfoItem({ label, value }: { label: string; value: string }) {
  return (
    <div style={{ padding: "10px 12px", borderRadius: 8, border: "1px solid var(--border-color)", background: "var(--bg-tertiary)" }}>
      <div style={{ fontSize: 11, color: "var(--text-muted)", marginBottom: 4 }}>{label}</div>
      <div style={{ fontSize: 13, color: "var(--text-primary)" }}>{value}</div>
    </div>
  );
}

function ViewSwitch({
  value,
  onChange,
}: {
  value: "clustered" | "raw";
  onChange: (value: "clustered" | "raw") => void;
}) {
  return (
    <div style={switchStyle}>
      <button
        type="button"
        onClick={() => onChange("clustered")}
        style={{
          ...switchButtonStyle,
          background: value === "clustered" ? "var(--accent-blue)" : "transparent",
          color: value === "clustered" ? "#fff" : "var(--text-secondary)",
        }}
      >
        聚类后
      </button>
      <button
        type="button"
        onClick={() => onChange("raw")}
        style={{
          ...switchButtonStyle,
          background: value === "raw" ? "var(--accent-blue)" : "transparent",
          color: value === "raw" ? "#fff" : "var(--text-secondary)",
        }}
      >
        聚类前
      </button>
    </div>
  );
}

function ViewExplain({ view }: { view: "clustered" | "raw" }) {
  return (
    <div style={explainStyle}>
      {view === "raw"
        ? "聚类前显示危险事件生成前的证据帧，用来排查规则命中依据；证据帧不是最终事件，因此不能标记已查看。"
        : "聚类后显示按危险规则和时间段聚合后的最终事件，适合查看、复核、标记已查看和统计。"}
    </div>
  );
}

function RawEvidenceCard({
  item,
  selected,
  onClick,
}: {
  item: DetectionResult;
  selected: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      style={{
        display: "grid",
        gridTemplateColumns: "84px 1fr",
        gap: 10,
        padding: 10,
        textAlign: "left",
        borderRadius: 8,
        border: selected ? "2px solid var(--accent-blue)" : "1px solid var(--border-color)",
        background: "var(--bg-tertiary)",
        color: "var(--text-primary)",
        cursor: "pointer",
      }}
    >
      <div style={{ width: 84, height: 64, borderRadius: 6, overflow: "hidden", background: "#05070b" }}>
        {item.thumbnailUrl ? (
          <img src={toThumbnailUrl(item.thumbnailUrl)} alt="" style={{ width: "100%", height: "100%", objectFit: "cover" }} />
        ) : null}
      </div>
      <div style={{ minWidth: 0 }}>
        <div style={{ fontSize: 12, fontWeight: 700 }}>{item.identityLabel || "危险事件证据"}</div>
        <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 4 }}>
          {item.cameraName} · {formatDateValue(item.timestamp)}
        </div>
        <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 4 }}>
          证据帧 · {Math.round((item.confidence || 0) * 100)}%
        </div>
      </div>
    </button>
  );
}

function formatDateValue(value: string) {
  if (!value) return "未记录";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleString("zh-CN");
}

function formatEvidence(event: EventItem) {
  const lines: string[] = [];
  if (event.ruleVersion) {
    lines.push(`规则版本: ${event.ruleVersion}`);
  }
  if (event.reviewStatus) {
    lines.push(`复核状态: ${event.reviewStatus}`);
  }
  if (!event.evidenceJson) {
    return lines.join("\n");
  }
  try {
    const evidence = JSON.parse(event.evidenceJson) as Record<string, unknown>;
    if (evidence.rule) lines.push(`触发规则: ${String(evidence.rule)}`);
    if (evidence.track_observations) lines.push(`命中帧数: ${String(evidence.track_observations)}`);
    if (evidence.min_duration_sec !== undefined) lines.push(`最短持续: ${String(evidence.min_duration_sec)} 秒`);
    if (evidence.start_offset_sec !== undefined && evidence.end_offset_sec !== undefined) {
      lines.push(`证据区间: ${String(evidence.start_offset_sec)} - ${String(evidence.end_offset_sec)} 秒`);
    }
  } catch {
    lines.push(event.evidenceJson);
  }
  return lines.join("\n");
}

const panelStyle: React.CSSProperties = {
  background: "var(--bg-secondary)",
  borderRadius: 10,
  border: "1px solid var(--border-color)",
  padding: 16,
};

const switchStyle: React.CSSProperties = {
  display: "flex",
  padding: 4,
  borderRadius: 8,
  border: "1px solid var(--border-color)",
  background: "var(--bg-secondary)",
};

const switchButtonStyle: React.CSSProperties = {
  border: "none",
  borderRadius: 6,
  padding: "6px 10px",
  fontSize: 12,
  cursor: "pointer",
};

const explainStyle: React.CSSProperties = {
  marginBottom: 16,
  padding: "10px 12px",
  borderRadius: 8,
  border: "1px solid var(--border-color)",
  background: "var(--bg-secondary)",
  color: "var(--text-muted)",
  fontSize: 12,
  lineHeight: 1.6,
};

const smallBtn: React.CSSProperties = {
  display: "flex",
  alignItems: "center",
  gap: 6,
  padding: "8px 12px",
  borderRadius: 8,
  border: "1px solid var(--border-color)",
  background: "transparent",
  color: "var(--text-secondary)",
  cursor: "pointer",
  fontSize: 12,
};

const errorBox: React.CSSProperties = {
  display: "flex",
  alignItems: "center",
  gap: 8,
  padding: "10px 12px",
  borderRadius: 8,
  border: "1px solid rgba(248,113,113,0.4)",
  color: "var(--accent-red)",
  marginBottom: 16,
};
