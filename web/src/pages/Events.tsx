import { useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { AlertTriangle, RefreshCw } from "lucide-react";
import EventCard from "../components/EventCard";
import { getEvents, reviewEvent } from "../lib/api";
import type { EventItem } from "../lib/types";

export default function EventsPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [events, setEvents] = useState<EventItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const selectedEventId = Number(searchParams.get("event_id") || 0);

  useEffect(() => {
    void load();
  }, []);

  async function load() {
    setLoading(true);
    setError("");
    try {
      const nextEvents = await getEvents();
      setEvents(Array.isArray(nextEvents) ? nextEvents : []);
    } catch (err) {
      setError(err instanceof Error ? err.message : "加载事件失败");
    } finally {
      setLoading(false);
    }
  }

  async function handleReview(eventId: number) {
    await reviewEvent(eventId, true);
    setEvents((prev) =>
      prev.map((event) =>
        event.id === eventId ? { ...event, reviewed: true } : event,
      ),
    );
  }

  const selectedEvent = useMemo(
    () => events.find((event) => event.id === selectedEventId) || events[0] || null,
    [events, selectedEventId],
  );

  return (
    <div>
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 20 }}>
        <div>
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>事件记录</h2>
          <p style={{ fontSize: 13, color: "var(--text-muted)", margin: "4px 0 0" }}>查看真实风险事件、状态与相关上下文</p>
        </div>
        <button onClick={() => void load()} style={smallBtn}>
          <RefreshCw size={14} /> 刷新
        </button>
      </div>

      {error && (
        <div style={errorBox}>
          <AlertTriangle size={14} />
          <span>{error}</span>
        </div>
      )}

      <div style={{ display: "grid", gridTemplateColumns: "360px 1fr", gap: 20 }}>
        <div style={panelStyle}>
          <div style={{ fontSize: 13, color: "var(--text-muted)", marginBottom: 12 }}>
            {events.filter((event) => !event.reviewed).length} 个未查看
          </div>
          <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
            {loading ? (
              <div style={{ fontSize: 12, color: "var(--text-muted)" }}>加载事件中...</div>
            ) : events.length > 0 ? (
              events.map((event) => (
                <EventCard
                  key={event.id}
                  event={event}
                  onReview={() => void handleReview(event.id)}
                  onClick={() => setSearchParams({ event_id: String(event.id) })}
                />
              ))
            ) : (
              <div style={{ fontSize: 12, color: "var(--text-muted)" }}>暂无风险事件</div>
            )}
          </div>
        </div>

        <div style={panelStyle}>
          {selectedEvent ? (
            <>
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 12 }}>
                <div style={{ fontSize: 16, fontWeight: 600 }}>事件详情</div>
                <button
                  onClick={() => navigate(`/search`)}
                  style={smallBtn}
                >
                  打开录像检索
                </button>
              </div>
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 12, marginBottom: 16 }}>
                <InfoItem label="摄像头" value={selectedEvent.cameraName} />
                <InfoItem label="开始时间" value={selectedEvent.startTime} />
                <InfoItem label="结束时间" value={selectedEvent.endTime} />
                <InfoItem label="置信度" value={`${(selectedEvent.confidence * 100).toFixed(0)}%`} />
                <InfoItem label="涉及人物" value={selectedEvent.personLabels.length > 0 ? selectedEvent.personLabels.join(", ") : "未关联人物"} />
                <InfoItem label="状态" value={selectedEvent.reviewed ? "已查看" : "未查看"} />
              </div>
              <div style={{ borderRadius: 10, overflow: "hidden", border: "1px solid var(--border-color)", background: "#0a0a0a", minHeight: 260, display: "flex", alignItems: "center", justifyContent: "center" }}>
                {selectedEvent.snapshotUrl ? (
                  <img src={selectedEvent.snapshotUrl} alt="event snapshot" style={{ width: "100%", height: "100%", objectFit: "cover" }} />
                ) : (
                  <div style={{ color: "var(--text-muted)", fontSize: 12 }}>当前事件没有截图</div>
                )}
              </div>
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

const panelStyle: React.CSSProperties = {
  background: "var(--bg-secondary)",
  borderRadius: 10,
  border: "1px solid var(--border-color)",
  padding: 16,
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
