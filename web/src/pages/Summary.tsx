import { useEffect, useMemo, useState } from "react";
import { AlertTriangle, CalendarDays, FileText, RefreshCw, Users, UserRound, Activity } from "lucide-react";
import { useNavigate } from "react-router-dom";
import { getCameras, getSettings, getSummaries } from "../lib/api";
import { getIdentityCategoryLabel, normalizeIdentityCategories, type IdentityCategory } from "../lib/categories";
import DateInput from "../components/DateInput";

type SummaryRecord = {
  id: number;
  date: string;
  cameraId?: number | null;
  generatedAt: string;
  content: {
    status: "ready" | "empty";
    statusMessage: string;
    persons: Array<{
      label: string;
      category: string;
      appearances: number;
      timeRanges: string[];
    }>;
    bodies: Array<{
      label: string;
      category: string;
      appearances: number;
      timeRanges: string[];
    }>;
    dangerEvents: Array<{
      eventType: string;
      count: number;
      timeRanges: string[];
    }>;
    faceAppearanceCount: number;
    bodyAppearanceCount: number;
    eventCount: number;
    eventTypeCounts: Record<string, number>;
    activityCount: number;
    activityPercent: number;
    hourlyFaceAppearances: number[];
    hourlyBodyAppearances: number[];
    hourlyEvents: number[];
    hourlyActivity: number[];
  };
};

const EVENT_LABELS: Record<string, string> = {
  danger_zone: "危险区域进入",
  climbing: "攀爬",
  fall: "跌倒/躺倒",
  still: "长时间静止",
  child_alone: "孩子独自出现",
  stranger_near_child: "陌生人靠近孩子",
};

function formatPercent(value: number) {
  return `${Number(value || 0).toFixed(1)}%`;
}

function renderIdentitySummaryCard(item: {
  label: string;
  category: string;
  appearances: number;
  timeRanges: string[];
}, categories: IdentityCategory[]) {
  return (
    <div
      key={`${item.label}-${item.timeRanges.join("|")}`}
      style={{
        borderRadius: 8,
        border: "1px solid var(--border-color)",
        background: "rgba(255,255,255,0.02)",
        padding: 10,
      }}
    >
      <div style={{ fontSize: 13, fontWeight: 600 }}>{item.label}</div>
      <div
        style={{
          fontSize: 11,
          color: "var(--text-muted)",
          marginTop: 4,
        }}
      >
        {getIdentityCategoryLabel(item.category, categories)} · 出现 {item.appearances} 次
      </div>
      <div
        style={{
          fontSize: 11,
          color: "var(--text-secondary)",
          marginTop: 8,
          display: "flex",
          flexDirection: "column",
          gap: 4,
        }}
      >
        {item.timeRanges.length > 0 ? (
          item.timeRanges.slice(0, 4).map((range) => (
            <span key={range}>{range}</span>
          ))
        ) : (
          <span>暂无可用时间段</span>
        )}
      </div>
    </div>
  );
}

function formatRatio(part: number, total: number) {
  if (total <= 0) {
    return "0%";
  }
  return `${Math.round((part / total) * 100)}%`;
}

function normalizeHourly(raw: number[] | undefined, total: number) {
  const values = Array.from({ length: 24 }, (_, hour) => Number(raw?.[hour] || 0));
  if (values.some((value) => value > 0) || total <= 0) {
    return values;
  }
  values[0] = total;
  return values;
}

function sumHourly(left: number[] | undefined, right: number[] | undefined) {
  return Array.from({ length: 24 }, (_, hour) => Number(left?.[hour] || 0) + Number(right?.[hour] || 0));
}

function mergeIdentityItems(
  items: Array<{ label: string; category: string; appearances: number; timeRanges: string[] }>,
) {
  const merged = new Map<string, { label: string; category: string; appearances: number; timeRanges: string[] }>();
  for (const item of items) {
    const key = `${item.category || "unknown"}:${item.label}`;
    const current = merged.get(key) || {
      label: item.label,
      category: item.category || "unknown",
      appearances: 0,
      timeRanges: [],
    };
    current.appearances += Number(item.appearances || 0);
    current.timeRanges.push(...(Array.isArray(item.timeRanges) ? item.timeRanges : []));
    merged.set(key, current);
  }
  return Array.from(merged.values()).sort((left, right) => right.appearances - left.appearances);
}

function mergeDangerItems(
  items: Array<{ eventType: string; count: number; timeRanges: string[] }>,
) {
  const merged = new Map<string, { eventType: string; count: number; timeRanges: string[] }>();
  for (const item of items) {
    const current = merged.get(item.eventType) || {
      eventType: item.eventType,
      count: 0,
      timeRanges: [],
    };
    current.count += Number(item.count || 0);
    current.timeRanges.push(...(Array.isArray(item.timeRanges) ? item.timeRanges : []));
    merged.set(item.eventType, current);
  }
  return Array.from(merged.values()).sort((left, right) => right.count - left.count);
}

function aggregateSummaries(summaries: SummaryRecord[], date: string, cameraId: number | null): SummaryRecord | null {
  if (summaries.length === 0) {
    return null;
  }
  const status = summaries.some((summary) => summary.content.status === "ready") ? "ready" : "empty";
  const eventTypeCounts: Record<string, number> = {};
  let faceAppearanceCount = 0;
  let bodyAppearanceCount = 0;
  let eventCount = 0;
  let activityCount = 0;
  let activityPercent = 0;
  let hourlyFaceAppearances = Array(24).fill(0);
  let hourlyBodyAppearances = Array(24).fill(0);
  let hourlyEvents = Array(24).fill(0);
  let hourlyActivity = Array(24).fill(0);
  const people: SummaryRecord["content"]["persons"] = [];
  const bodies: SummaryRecord["content"]["bodies"] = [];
  const dangerEvents: SummaryRecord["content"]["dangerEvents"] = [];

  for (const summary of summaries) {
    const content = summary.content;
    faceAppearanceCount += Number(content.faceAppearanceCount || 0);
    bodyAppearanceCount += Number(content.bodyAppearanceCount || 0);
    eventCount += Number(content.eventCount || 0);
    activityCount += Number(content.activityCount || 0);
    activityPercent += Number(content.activityPercent || 0);
    hourlyFaceAppearances = sumHourly(hourlyFaceAppearances, content.hourlyFaceAppearances);
    hourlyBodyAppearances = sumHourly(hourlyBodyAppearances, content.hourlyBodyAppearances);
    hourlyEvents = sumHourly(hourlyEvents, content.hourlyEvents);
    hourlyActivity = sumHourly(hourlyActivity, content.hourlyActivity);
    people.push(...(Array.isArray(content.persons) ? content.persons : []));
    bodies.push(...(Array.isArray(content.bodies) ? content.bodies : []));
    dangerEvents.push(...(Array.isArray(content.dangerEvents) ? content.dangerEvents : []));
    for (const [eventType, count] of Object.entries(content.eventTypeCounts || {})) {
      eventTypeCounts[eventType] = (eventTypeCounts[eventType] || 0) + Number(count || 0);
    }
  }

  return {
    id: -1,
    date,
    cameraId,
    generatedAt: summaries[0]?.generatedAt || "",
    content: {
      status,
      statusMessage: cameraId == null ? "已汇总全部摄像头摘要" : "已生成真实摘要",
      persons: mergeIdentityItems(people),
      bodies: mergeIdentityItems(bodies),
      dangerEvents: mergeDangerItems(dangerEvents),
      faceAppearanceCount,
      bodyAppearanceCount,
      eventCount,
      eventTypeCounts,
      activityCount,
      activityPercent: summaries.length > 0 ? activityPercent / summaries.length : 0,
      hourlyFaceAppearances,
      hourlyBodyAppearances,
      hourlyEvents,
      hourlyActivity,
    },
  };
}

export default function SummaryPage() {
  const navigate = useNavigate();
  const [selectedDate, setSelectedDate] = useState(
    new Date().toISOString().slice(0, 10),
  );
  const [selectedCameraId, setSelectedCameraId] = useState("all");
  const [summaries, setSummaries] = useState<SummaryRecord[]>([]);
  const [cameras, setCameras] = useState<any[]>([]);
  const [categories, setCategories] = useState<IdentityCategory[]>([]);

  async function load() {
    const [nextSummaries, nextCameras, settings] = await Promise.all([
      getSummaries(selectedDate).catch(() => []),
      getCameras().catch(() => []),
      getSettings().catch(() => ({})),
    ]);
    setSummaries(Array.isArray(nextSummaries) ? nextSummaries : []);
    setCameras(Array.isArray(nextCameras) ? nextCameras : []);
    setCategories(normalizeIdentityCategories((settings as any).identityCategories));
  }

  useEffect(() => {
    void Promise.all([
      getSummaries(selectedDate).catch(() => []),
      getCameras().catch(() => []),
      getSettings().catch(() => ({})),
    ]).then(([nextSummaries, nextCameras, settings]) => {
      setSummaries(Array.isArray(nextSummaries) ? nextSummaries : []);
      setCameras(Array.isArray(nextCameras) ? nextCameras : []);
      setCategories(normalizeIdentityCategories((settings as any).identityCategories));
    });
  }, [selectedDate]);

  const cameraNameMap = useMemo(
    () =>
      new Map<number, string>(
        cameras.map((camera: any) => [Number(camera.id), String(camera.name)]),
      ),
    [cameras],
  );

  const visibleSummary = useMemo(() => {
    const selected = selectedCameraId === "all" ? null : Number(selectedCameraId);
    const filtered = selected == null
      ? summaries
      : summaries.filter((summary) => Number(summary.cameraId) === selected);
    return aggregateSummaries(filtered, selectedDate, selected);
  }, [selectedCameraId, selectedDate, summaries]);

  function openSearchFromSummary(
    mode: "face" | "body",
    summary: SummaryRecord,
    hour?: number,
  ) {
    const params = new URLSearchParams({ mode });
    if (summary.cameraId != null) {
      params.set("camera_id", String(summary.cameraId));
    }
    params.set("date_from", summary.date);
    params.set("date_to", summary.date);
    if (hour != null) {
      params.set("hour", String(hour));
    }
    navigate(`/search?${params.toString()}`);
  }

  function openActivityFromSummary(summary: SummaryRecord, hour?: number) {
    const params = new URLSearchParams();
    if (summary.cameraId != null) {
      params.set("camera_id", String(summary.cameraId));
    }
    params.set("date_from", summary.date);
    params.set("date_to", summary.date);
    if (hour != null) {
      params.set("hour", String(hour));
    }
    navigate(`/search?${params.toString()}`);
  }

  function openEventsFromSummary(summary: SummaryRecord, hour?: number) {
    const params = new URLSearchParams();
    if (summary.cameraId != null) {
      params.set("camera_id", String(summary.cameraId));
    }
    params.set("date_from", summary.date);
    params.set("date_to", summary.date);
    if (hour != null) {
      params.set("hour", String(hour));
    }
    navigate(`/events?${params.toString()}`);
  }

  return (
    <div>
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          marginBottom: 16,
        }}
      >
        <div>
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>每日摘要</h2>
          <p
            style={{
              fontSize: 13,
              color: "var(--text-muted)",
              margin: "4px 0 0",
            }}
          >
            按日期查看真实摘要记录与识别统计
          </p>
        </div>
        <button onClick={() => void load()} style={actionBtn}>
          <RefreshCw size={14} /> 刷新
        </button>
      </div>

      <div style={panelStyle}>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 8,
            marginBottom: 16,
            flexWrap: "wrap",
          }}
        >
          <CalendarDays size={16} color="var(--accent-blue)" />
          <DateInput
            aria-label="摘要日期"
            value={selectedDate}
            onChange={(e) => setSelectedDate(e.target.value)}
            style={inputStyle}
          />
          <select
            aria-label="摘要摄像头"
            value={selectedCameraId}
            onChange={(event) => setSelectedCameraId(event.target.value)}
            style={{ ...inputStyle, minWidth: 180 }}
          >
            <option value="all">全部摄像头</option>
            {cameras.map((camera: any) => (
              <option key={camera.id} value={String(camera.id)}>
                {camera.name}
              </option>
            ))}
          </select>
        </div>

        {visibleSummary ? (
          <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
            {[visibleSummary].map((summary) => {
              const people = Array.isArray(summary.content.persons)
                ? summary.content.persons
                : [];
              const bodies = Array.isArray(summary.content.bodies)
                ? summary.content.bodies
                : [];
              const dangerEvents = Array.isArray(summary.content.dangerEvents)
                ? summary.content.dangerEvents
                : [];
              const eventDistribution = Object.entries(
                summary.content.eventTypeCounts || {},
              )
                .sort(([, left], [, right]) => right - left)
                .map(([eventType, count]) => ({
                  eventType,
                  label: EVENT_LABELS[eventType] || eventType,
                  count,
                  percent: formatRatio(count, summary.content.eventCount),
                }));
              const stats = [
                {
                  label: "人脸出现",
                  value: summary.content.faceAppearanceCount,
                  hourly: normalizeHourly(summary.content.hourlyFaceAppearances, summary.content.faceAppearanceCount),
                  icon: Users,
                  color: "var(--accent-blue)",
                  action: (hour: number) => openSearchFromSummary("face", summary, hour),
                  testId: "summary-hour-bar-face",
                },
                {
                  label: "人形出现",
                  value: summary.content.bodyAppearanceCount,
                  hourly: normalizeHourly(summary.content.hourlyBodyAppearances, summary.content.bodyAppearanceCount),
                  icon: UserRound,
                  color: "#34d399",
                  action: (hour: number) => openSearchFromSummary("body", summary, hour),
                  testId: "summary-hour-bar-body",
                },
                {
                  label: "危险事件",
                  value: summary.content.eventCount,
                  hourly: normalizeHourly(summary.content.hourlyEvents, summary.content.eventCount),
                  icon: AlertTriangle,
                  color: "#f59e0b",
                  action: (hour: number) => openEventsFromSummary(summary, hour),
                  testId: "summary-hour-bar-events",
                },
                {
                  label: "活动片段数",
                  value: summary.content.activityCount,
                  hourly: normalizeHourly(summary.content.hourlyActivity, summary.content.activityCount),
                  icon: Activity,
                  color: "#a78bfa",
                  action: (hour: number) => openActivityFromSummary(summary, hour),
                  testId: "summary-hour-bar-activity",
                },
              ];
              const cameraName =
                summary.cameraId != null
                  ? cameraNameMap.get(Number(summary.cameraId)) ||
                    `camera_id ${summary.cameraId}`
                  : "全部摄像头";

              return (
                <div key={summary.id} style={summaryCard}>
                  <div
                    style={{
                      display: "flex",
                      alignItems: "flex-start",
                      justifyContent: "space-between",
                      gap: 12,
                      marginBottom: 14,
                    }}
                  >
                    <div>
                      <div data-testid="summary-title" style={{ fontSize: 15, fontWeight: 600 }}>
                        {cameraName}
                      </div>
                      <div
                        style={{
                          fontSize: 11,
                          color: "var(--text-muted)",
                          marginTop: 4,
                        }}
                      >
                        {summary.date} ·{" "}
                        {summary.content.status === "empty"
                          ? "已分析但无命中"
                          : "已生成真实摘要"}
                      </div>
                    </div>
                    <div style={statusBadge(summary.content.status)}>
                      {summary.content.status === "empty" ? "空摘要" : "完成"}
                    </div>
                  </div>

                  <div
                    style={{
                      display: "grid",
                      gridTemplateColumns: "repeat(4, minmax(0, 1fr))",
                      gap: 12,
                      marginBottom: 14,
                      alignItems: "end",
                    }}
                  >
                    {stats.map((item) => {
                      const Icon = item.icon;
                      const maxHour = Math.max(...item.hourly, 1);
                      return (
                        <div
                          key={item.label}
                          style={{
                            background: "var(--bg-tertiary)",
                            border: "1px solid var(--border-color)",
                            borderRadius: 8,
                            padding: 10,
                            minHeight: 142,
                            display: "flex",
                            flexDirection: "column",
                            justifyContent: "flex-end",
                            gap: 8,
                            textAlign: "left",
                            width: "100%",
                          }}
                        >
                          <div
                            style={{
                              width: "100%",
                              height: 78,
                              display: "grid",
                              gridTemplateColumns: "repeat(24, minmax(0, 1fr))",
                              alignItems: "end",
                              gap: 2,
                              borderBottom: "1px solid rgba(255,255,255,0.08)",
                              paddingBottom: 1,
                            }}
                            aria-label={`${item.label} 小时分布`}
                          >
                            {item.hourly.map((count, hour) => (
                              <button
                                key={hour}
                                type="button"
                                data-testid={item.testId}
                                title={`${hour.toString().padStart(2, "0")}:00 · ${count}`}
                                onClick={() => item.action(hour)}
                                style={{
                                  height: `${Math.max(3, (count / maxHour) * 72)}px`,
                                  minWidth: 0,
                                  border: 0,
                                  borderRadius: "3px 3px 0 0",
                                  background: count > 0
                                    ? `linear-gradient(to top, ${item.color}, rgba(255,255,255,0.28))`
                                    : "rgba(255,255,255,0.08)",
                                  cursor: "pointer",
                                  padding: 0,
                                }}
                              />
                            ))}
                          </div>
                          <div
                            style={{
                              display: "flex",
                              alignItems: "center",
                              gap: 6,
                              fontSize: 11,
                              color: "var(--text-muted)",
                            }}
                          >
                            <Icon size={13} color={item.color} />
                            {item.label}
                          </div>
                          <div style={{ fontSize: 18, fontWeight: 600 }}>
                            {item.value}
                          </div>
                        </div>
                      );
                    })}
                  </div>

                  <div
                    style={{
                      display: "grid",
                      gridTemplateColumns: "1.4fr 1fr",
                      gap: 14,
                    }}
                  >
                    <div style={contentBlockStyle}>
                      <div style={sectionTitle}>摘要说明</div>
                      <div
                        style={{
                          fontSize: 12,
                          color: "var(--text-secondary)",
                          lineHeight: 1.8,
                        }}
                      >
                        <div>{summary.content.statusMessage}</div>
                        <div>活动占比：{formatPercent(summary.content.activityPercent)}</div>
                        <div>生成人脸身份：{people.length} 个</div>
                      </div>
                    </div>

                    <div style={contentBlockStyle}>
                      <div style={sectionTitle}>风险事件分布</div>
                      <div
                        style={{
                          fontSize: 11,
                          color: "var(--text-muted)",
                          marginBottom: 10,
                        }}
                      >
                        按事件类型统计当日命中次数
                      </div>
                      {eventDistribution.length > 0 ? (
                        <div
                          style={{
                            display: "flex",
                            flexDirection: "column",
                            gap: 10,
                            fontSize: 12,
                            color: "var(--text-secondary)",
                          }}
                        >
                          {eventDistribution.map((item) => (
                            <div key={item.eventType}>
                              <div
                                style={{
                                  display: "flex",
                                  alignItems: "center",
                                  justifyContent: "space-between",
                                  gap: 12,
                                  marginBottom: 6,
                                }}
                              >
                                <span>{item.label}</span>
                                <span
                                  style={{
                                    color: "var(--text-primary)",
                                    fontVariantNumeric: "tabular-nums",
                                  }}
                                >
                                  {item.count} · {item.percent}
                                </span>
                              </div>
                              <div
                                style={{
                                  width: "100%",
                                  height: 8,
                                  borderRadius: 999,
                                  background: "rgba(255,255,255,0.06)",
                                  overflow: "hidden",
                                }}
                              >
                                <div
                                  data-testid={`summary-event-bar-${item.eventType}`}
                                  style={{
                                    width: item.percent,
                                    height: "100%",
                                    borderRadius: 999,
                                    background:
                                      "linear-gradient(90deg, #f59e0b, #fbbf24)",
                                  }}
                                />
                              </div>
                            </div>
                          ))}
                        </div>
                      ) : (
                        <div style={emptyTextStyle}>当日没有风险事件命中</div>
                      )}
                    </div>
                  </div>

                    <div style={{ ...contentBlockStyle, marginTop: 14 }}>
                      <div style={sectionTitle}>人脸身份摘要</div>
                      {people.length > 0 ? (
                        <div
                        style={{
                          display: "grid",
                          gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))",
                          gap: 10,
                        }}
                      >
                        {people.map((person) =>
                          renderIdentitySummaryCard(person, categories),
                        )}
                      </div>
                    ) : (
                      <div style={emptyTextStyle}>当日没有生成人脸身份摘要</div>
                    )}
                  </div>

                  <div style={{ ...contentBlockStyle, marginTop: 14 }}>
                    <div style={sectionTitle}>人形身份摘要</div>
                    {bodies.length > 0 ? (
                      <div
                        style={{
                          display: "grid",
                          gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))",
                          gap: 10,
                        }}
                      >
                        {bodies.map((body) =>
                          renderIdentitySummaryCard(body, categories),
                        )}
                      </div>
                    ) : (
                      <div style={emptyTextStyle}>当日没有生成人形身份摘要</div>
                    )}
                  </div>

                  <div style={{ ...contentBlockStyle, marginTop: 14 }}>
                    <div style={sectionTitle}>危险事件摘要</div>
                    {dangerEvents.length > 0 ? (
                      <div
                        style={{
                          display: "grid",
                          gridTemplateColumns: "repeat(auto-fit, minmax(220px, 1fr))",
                          gap: 10,
                        }}
                      >
                        {dangerEvents.map((event) => (
                          <div
                            key={`${event.eventType}-${event.timeRanges.join("|")}`}
                            style={{
                              borderRadius: 8,
                              border: "1px solid var(--border-color)",
                              background: "rgba(255,255,255,0.02)",
                              padding: 10,
                            }}
                          >
                            <div style={{ fontSize: 13, fontWeight: 600 }}>
                              {EVENT_LABELS[event.eventType] || event.eventType}
                            </div>
                            <div
                              style={{
                                fontSize: 11,
                                color: "var(--text-muted)",
                                marginTop: 4,
                              }}
                            >
                              出现 {event.count} 次
                            </div>
                            <div
                              style={{
                                fontSize: 11,
                                color: "var(--text-secondary)",
                                marginTop: 8,
                                display: "flex",
                                flexDirection: "column",
                                gap: 4,
                              }}
                            >
                              {event.timeRanges.length > 0 ? (
                                event.timeRanges.slice(0, 4).map((range) => (
                                  <span key={range}>{range}</span>
                                ))
                              ) : (
                                <span>暂无可用时间段</span>
                              )}
                            </div>
                          </div>
                        ))}
                      </div>
                    ) : (
                      <div style={emptyTextStyle}>当日没有危险事件摘要</div>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        ) : (
          <div
            style={{
              fontSize: 12,
              color: "var(--text-muted)",
              display: "flex",
              alignItems: "center",
              gap: 8,
            }}
          >
            <FileText size={14} /> 当前日期暂无摘要记录，可能尚未生成或当天没有可分析录像
          </div>
        )}
      </div>
    </div>
  );
}

const panelStyle: React.CSSProperties = {
  background: "var(--bg-secondary)",
  borderRadius: 10,
  border: "1px solid var(--border-color)",
  padding: 16,
};

const summaryCard: React.CSSProperties = {
  padding: "14px 16px",
  borderRadius: 10,
  border: "1px solid var(--border-color)",
  background: "var(--bg-tertiary)",
};

const contentBlockStyle: React.CSSProperties = {
  padding: "12px 14px",
  borderRadius: 8,
  border: "1px solid var(--border-color)",
  background: "rgba(255,255,255,0.02)",
};

const sectionTitle: React.CSSProperties = {
  fontSize: 13,
  fontWeight: 600,
  marginBottom: 8,
};

const emptyTextStyle: React.CSSProperties = {
  fontSize: 12,
  color: "var(--text-muted)",
};

const actionBtn: React.CSSProperties = {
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

const inputStyle: React.CSSProperties = {
  padding: "8px 10px",
  borderRadius: 6,
  border: "1px solid var(--border-color)",
  background: "var(--bg-tertiary)",
  color: "var(--text-primary)",
  fontSize: 12,
};

function statusBadge(status: "ready" | "empty"): React.CSSProperties {
  return {
    padding: "4px 8px",
    borderRadius: 999,
    fontSize: 11,
    fontWeight: 600,
    color: status === "empty" ? "#fbbf24" : "#34d399",
    background:
      status === "empty"
        ? "rgba(251,191,36,0.12)"
        : "rgba(52,211,153,0.12)",
    border:
      status === "empty"
        ? "1px solid rgba(251,191,36,0.25)"
        : "1px solid rgba(52,211,153,0.25)",
  };
}
