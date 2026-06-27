import { useState, useEffect } from "react";
import { useSearchParams } from "react-router-dom";
import {
  Search as SearchIcon,
  Filter,
  Grid3X3,
  List,
  Calendar,
  User,
  Camera,
  ChevronLeft,
  ChevronRight,
  AlertTriangle,
} from "lucide-react";
import {
  getBodies,
  getPersons,
  getCameras,
  getSettings,
  getSearchBodies,
  getSearchEvents,
  getSearchFaces,
  toThumbnailUrl,
} from "../lib/api";
import VideoPlayer from "../components/VideoPlayer";
import DateInput from "../components/DateInput";
import { getIdentityCategoryLabel, normalizeIdentityCategories, type IdentityCategory } from "../lib/categories";
import { EVENT_TYPE_LABELS, type DetectionResult, type EventItem, type EventType } from "../lib/types";

function formatDuration(seconds?: number) {
  const total = Math.max(0, Math.round(seconds || 0));
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const secs = total % 60;
  if (hours > 0) return `${hours}小时${minutes}分`;
  if (minutes > 0) return `${minutes}分${secs}秒`;
  return `${secs}秒`;
}

const severityLabels: Record<string, string> = {
  low: "低危",
  medium: "中危",
  high: "高危",
};

function toDateOnly(value: string) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return date.toISOString().slice(0, 10);
}

function initialDateRange(params: URLSearchParams) {
  const hour = Number(params.get("hour") || "");
  const baseDate = params.get("date_from") || params.get("date_to") || "";
  if (baseDate && Number.isInteger(hour) && hour >= 0 && hour <= 23) {
    const day = baseDate.slice(0, 10);
    return {
      from: day,
      to: day,
    };
  }
  return {
    from: params.get("date_from") || "",
    to: params.get("date_to") || "",
  };
}

function adaptEventResult(event: EventItem): DetectionResult {
  const startOffset = event.startOffsetSec ?? event.frameOffsetSec ?? 0;
  const endOffset = event.endOffsetSec ?? startOffset;
  const duration = Math.max(0, endOffset - startOffset);
  const eventType = event.eventType as EventType;
  const label = EVENT_TYPE_LABELS[eventType] || String(event.eventType || "危险事件");
  return {
    id: event.id,
    videoFileId: event.videoFileId,
    cameraName: event.cameraName,
    timestamp: event.startTime,
    startTime: event.startTime,
    endTime: event.endTime,
    videoFile: event.fileName,
    fileName: event.fileName,
    frameOffsetSec: event.frameOffsetSec ?? startOffset,
    startOffsetSec: startOffset,
    endOffsetSec: endOffset,
    durationSec: duration,
    detectionCount: 1,
    confidence: event.confidence,
    thumbnailUrl: event.snapshotUrl,
    identityLabel: label,
    identityType: "event",
    status: event.reviewed ? "已查看" : "未查看",
    eventType,
    severity: event.severity,
    reviewed: event.reviewed,
    personLabels: event.personLabels,
  };
}

function ViewExplain({
  view,
  mode,
}: {
  view: "clustered" | "raw";
  mode: "face" | "body" | "event";
}) {
  const rawText =
    mode === "event"
      ? "聚类前显示危险事件生成前的证据帧，用来排查规则命中依据；证据帧不能等同于最终风险事件。"
      : "聚类前显示逐帧原始检测样本，用来排查漏聚类、误聚类或阈值过严；这些样本不等同于最终身份。";
  const clusteredText =
    mode === "event"
      ? "聚类后显示按危险规则和时间段聚合后的最终事件，适合查看、复核和统计。"
      : "聚类后显示按身份和连续出现片段聚合后的结果，适合检索、标注、合并和统计。";
  return (
    <div
      style={{
        marginBottom: 16,
        padding: "10px 12px",
        borderRadius: 8,
        border: "1px solid var(--border-color)",
        background: "var(--bg-secondary)",
        color: "var(--text-muted)",
        fontSize: 12,
        lineHeight: 1.6,
      }}
    >
      {view === "raw" ? rawText : clusteredText}
    </div>
  );
}

export default function SearchPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [searchMode, setSearchMode] = useState<"face" | "body" | "event">(() => {
    const initialMode = searchParams.get("mode");
    if (initialMode === "event") return "event";
    return initialMode === "body" ? "body" : "face";
  });
  const [selectedPerson, setSelectedPerson] = useState<number | undefined>(() => {
    const initialPersonId = searchParams.get("person_id");
    return initialPersonId ? Number(initialPersonId) : undefined;
  });
  const [selectedBody, setSelectedBody] = useState<number | undefined>(() => {
    const initialBodyId = searchParams.get("body_id");
    return initialBodyId ? Number(initialBodyId) : undefined;
  });
  const [selectedCamera, setSelectedCamera] = useState<number | undefined>(() => {
    const initialCameraId = searchParams.get("camera_id");
    return initialCameraId ? Number(initialCameraId) : undefined;
  });
  const [dateFrom, setDateFrom] = useState(() => initialDateRange(searchParams).from);
  const [dateTo, setDateTo] = useState(() => initialDateRange(searchParams).to);
  const [hourFilter] = useState(() => searchParams.get("hour") || "");
  const [selectedEventId] = useState<number | undefined>(() => {
    const initialEventId = searchParams.get("event_id");
    return initialEventId ? Number(initialEventId) : undefined;
  });
  const [selectedEventType, setSelectedEventType] = useState(() => searchParams.get("event_type") || "");
  const [selectedSeverity, setSelectedSeverity] = useState(() => searchParams.get("severity") || "");
  const [selectedReviewed, setSelectedReviewed] = useState(() => searchParams.get("reviewed") || "");
  const [clusterView, setClusterView] = useState<"clustered" | "raw">(() =>
    searchParams.get("view") === "raw" ? "raw" : "clustered",
  );
  const [viewMode, setViewMode] = useState<"grid" | "list">("grid");
  const [page, setPage] = useState(1);
  const [selectedResult, setSelectedResult] = useState<DetectionResult | null>(null);
  const [showFilters, setShowFilters] = useState(true);
  const [persons, setPersons] = useState<any[]>([]);
  const [bodies, setBodies] = useState<any[]>([]);
  const [cameras, setCameras] = useState<any[]>([]);
  const [categories, setCategories] = useState<IdentityCategory[]>([]);
  const [results, setResults] = useState<DetectionResult[]>([]);
  const [totalResults, setTotalResults] = useState(0);
  const pageSize = 24;
  const totalPages = Math.max(1, Math.ceil(totalResults / pageSize));
  const pageResults = results;

  useEffect(() => {
    getPersons().then(setPersons).catch(() => {});
    getBodies().then(setBodies).catch(() => {});
    getCameras().then(setCameras).catch(() => {});
    getSettings()
      .then((settings) =>
        setCategories(normalizeIdentityCategories((settings as any).identityCategories)),
      )
      .catch(() => {});
  }, []);

  useEffect(() => {
    const params: Record<string, string> = {};
    if (searchMode === "face" && selectedPerson)
      params.person_id = String(selectedPerson);
    if (searchMode === "body" && selectedBody)
      params.body_id = String(selectedBody);
    if (searchMode === "event") {
      if (selectedEventType) params.event_type = selectedEventType;
      if (selectedSeverity) params.severity = selectedSeverity;
      if (selectedReviewed) params.reviewed = selectedReviewed;
    }
    if (selectedCamera) params.camera_id = String(selectedCamera);
    const trimmedHour = hourFilter.trim();
    const hour = Number(trimmedHour);
    const hasHourFilter =
      trimmedHour !== "" && Number.isInteger(hour) && hour >= 0 && hour <= 23 && dateFrom;
    if (hasHourFilter) {
      const hh = String(hour).padStart(2, "0");
      params.date_from = `${dateFrom.slice(0, 10)}T${hh}:00:00`;
      params.date_to = `${dateFrom.slice(0, 10)}T${hh}:59:59`;
    } else {
      if (dateFrom) params.date_from = dateFrom;
      if (dateTo) params.date_to = dateTo;
    }
    params.page = String(page);
    params.page_size = String(pageSize);
    params.view = clusterView;

    const nextSearchParams = new URLSearchParams();
    nextSearchParams.set("mode", searchMode);
    if (clusterView === "raw") nextSearchParams.set("view", "raw");
    if (searchMode === "face" && selectedPerson) nextSearchParams.set("person_id", String(selectedPerson));
    if (searchMode === "body" && selectedBody) nextSearchParams.set("body_id", String(selectedBody));
    if (searchMode === "event" && selectedEventId) nextSearchParams.set("event_id", String(selectedEventId));
    if (searchMode === "event" && selectedEventType) nextSearchParams.set("event_type", selectedEventType);
    if (searchMode === "event" && selectedSeverity) nextSearchParams.set("severity", selectedSeverity);
    if (searchMode === "event" && selectedReviewed) nextSearchParams.set("reviewed", selectedReviewed);
    if (selectedCamera) nextSearchParams.set("camera_id", String(selectedCamera));
    if (dateFrom) nextSearchParams.set("date_from", dateFrom);
    if (dateTo) nextSearchParams.set("date_to", dateTo);
    if (hourFilter) nextSearchParams.set("hour", hourFilter);
    const currentParams = searchParams.toString();
    const targetParams = nextSearchParams.toString();
    if (currentParams !== targetParams) {
      setSearchParams(nextSearchParams, { replace: true });
    }

    const searchRequest =
      searchMode === "face"
        ? getSearchFaces(params)
        : searchMode === "body"
          ? getSearchBodies(params)
          : getSearchEvents(params).then((data) => ({
              ...data,
              results:
                clusterView === "raw"
                  ? Array.isArray(data.results) ? data.results : []
                  : (Array.isArray(data.results) ? data.results : []).map(adaptEventResult),
            }));
    searchRequest
      .then((data) => {
        const nextResults = data && (data as any).results ? (data as any).results : [];
        setResults(nextResults);
        setTotalResults(Number((data as any)?.total ?? nextResults.length));
        if (searchMode === "event" && selectedEventId) {
          setSelectedResult(nextResults.find((item: DetectionResult) => item.id === selectedEventId) || null);
        }
      })
      .catch(() => {
        setResults([]);
        setTotalResults(0);
      });
  }, [
    searchMode,
    selectedPerson,
    selectedBody,
    selectedEventId,
    selectedEventType,
    selectedSeverity,
    selectedReviewed,
    selectedCamera,
    dateFrom,
    dateTo,
    hourFilter,
    page,
    clusterView,
    searchParams,
    setSearchParams,
  ]);

  return (
    <div>
      {/* Page header */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          marginBottom: 16,
        }}
      >
        <div>
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>录像检索</h2>
          <p
            style={{
              fontSize: 13,
              color: "var(--text-muted)",
              margin: "4px 0 0",
            }}
          >
            按人脸身份、人形身份或危险事件、摄像头、日期检索录像片段
          </p>
        </div>
        <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
          <div
            style={{
              display: "flex",
              padding: 4,
              borderRadius: 8,
              border: "1px solid var(--border-color)",
              background: "var(--bg-secondary)",
            }}
          >
            <button
              onClick={() => {
                setClusterView("clustered");
                setSelectedResult(null);
                setPage(1);
              }}
              style={{
                ...segBtn,
                background: clusterView === "clustered" ? "var(--accent-blue)" : "transparent",
                color: clusterView === "clustered" ? "#fff" : "var(--text-secondary)",
              }}
            >
              聚类后
            </button>
            <button
              onClick={() => {
                setClusterView("raw");
                setSelectedResult(null);
                setPage(1);
              }}
              style={{
                ...segBtn,
                background: clusterView === "raw" ? "var(--accent-blue)" : "transparent",
                color: clusterView === "raw" ? "#fff" : "var(--text-secondary)",
              }}
            >
              聚类前
            </button>
          </div>
          <div
            style={{
              display: "flex",
              padding: 4,
              borderRadius: 8,
              border: "1px solid var(--border-color)",
              background: "var(--bg-secondary)",
            }}
          >
            <button
              onClick={() => {
                setSearchMode("face");
                setSelectedBody(undefined);
                setSelectedResult(null);
                setPage(1);
              }}
              style={{
                ...segBtn,
                background:
                  searchMode === "face" ? "var(--accent-blue)" : "transparent",
                color: searchMode === "face" ? "#fff" : "var(--text-secondary)",
              }}
            >
              人脸搜索
            </button>
            <button
              onClick={() => {
                setSearchMode("body");
                setSelectedPerson(undefined);
                setSelectedResult(null);
                setPage(1);
              }}
              style={{
                ...segBtn,
                background:
                  searchMode === "body" ? "var(--accent-blue)" : "transparent",
                color: searchMode === "body" ? "#fff" : "var(--text-secondary)",
              }}
            >
              人形搜索
            </button>
            <button
              onClick={() => {
                setSearchMode("event");
                setSelectedPerson(undefined);
                setSelectedBody(undefined);
                setSelectedResult(null);
                setPage(1);
              }}
              style={{
                ...segBtn,
                background:
                  searchMode === "event" ? "var(--accent-blue)" : "transparent",
                color: searchMode === "event" ? "#fff" : "var(--text-secondary)",
              }}
            >
              危险事件搜索
            </button>
          </div>
          <div style={{ display: "flex", gap: 6 }}>
            <button
              onClick={() => setViewMode("grid")}
              style={{
                ...modeBtn,
                background:
                  viewMode === "grid" ? "var(--bg-tertiary)" : "transparent",
              }}
            >
              <Grid3X3 size={15} />
            </button>
            <button
              onClick={() => setViewMode("list")}
              style={{
                ...modeBtn,
                background:
                  viewMode === "list" ? "var(--bg-tertiary)" : "transparent",
              }}
            >
              <List size={15} />
            </button>
          </div>
        </div>
      </div>

      <ViewExplain view={clusterView} mode={searchMode} />

      {/* Filters */}
      <div
        style={{
          background: "var(--bg-secondary)",
          borderRadius: 10,
          border: "1px solid var(--border-color)",
          padding: 16,
          marginBottom: 20,
        }}
      >
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            marginBottom: showFilters ? 14 : 0,
            cursor: "pointer",
          }}
          onClick={() => setShowFilters(!showFilters)}
        >
          <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
            <Filter size={15} color="var(--accent-blue)" />
            <span style={{ fontSize: 14, fontWeight: 500 }}>筛选条件</span>
          </div>
          <span style={{ fontSize: 12, color: "var(--text-muted)" }}>
            {totalResults} 条结果
          </span>
        </div>

        {showFilters && (
          <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
            {searchMode !== "event" ? (
              <div style={filterGroupStyle}>
                <User size={14} color="var(--text-muted)" />
                <select
                  value={
                    searchMode === "face"
                      ? selectedPerson || ""
                      : selectedBody || ""
                  }
                  onChange={(e) => {
                    if (searchMode === "face")
                      setSelectedPerson(
                        e.target.value ? Number(e.target.value) : undefined,
                      );
                    else
                      setSelectedBody(
                        e.target.value ? Number(e.target.value) : undefined,
                      );
                    setPage(1);
                  }}
                  style={filterSelectStyle}
                >
                  <option value="">
                    {searchMode === "face" ? "全部人脸身份" : "全部人形身份"}
                  </option>
                  {searchMode === "face"
                    ? persons.map((p: any) => (
                        <option key={p.id} value={p.id}>
                          {p.label} (
                          {getIdentityCategoryLabel(String(p.category || "unknown"), categories)}
                          )
                        </option>
                      ))
                    : bodies.map((b: any) => (
                        <option key={b.id} value={b.id}>
                          {b.label}
                          {b.linkedFaceLabel ? ` -> ${b.linkedFaceLabel}` : ""}
                        </option>
                      ))}
                </select>
              </div>
            ) : (
              <>
                <div style={filterGroupStyle}>
                  <AlertTriangle size={14} color="var(--text-muted)" />
                  <select
                    value={selectedEventType}
                    onChange={(e) => {
                      setSelectedEventType(e.target.value);
                      setPage(1);
                    }}
                    style={filterSelectStyle}
                  >
                    <option value="">全部事件类型</option>
                    {Object.entries(EVENT_TYPE_LABELS).map(([value, label]) => (
                      <option key={value} value={value}>
                        {label}
                      </option>
                    ))}
                  </select>
                </div>
                <div style={filterGroupStyle}>
                  <select
                    value={selectedSeverity}
                    onChange={(e) => {
                      setSelectedSeverity(e.target.value);
                      setPage(1);
                    }}
                    style={filterSelectStyle}
                  >
                    <option value="">全部风险等级</option>
                    <option value="low">低危</option>
                    <option value="medium">中危</option>
                    <option value="high">高危</option>
                  </select>
                </div>
                <div style={filterGroupStyle}>
                  <select
                    value={selectedReviewed}
                    onChange={(e) => {
                      setSelectedReviewed(e.target.value);
                      setPage(1);
                    }}
                    style={filterSelectStyle}
                  >
                    <option value="">全部查看状态</option>
                    <option value="false">未查看</option>
                    <option value="true">已查看</option>
                  </select>
                </div>
              </>
            )}
            <div style={filterGroupStyle}>
              <Camera size={14} color="var(--text-muted)" />
              <select
                value={selectedCamera || ""}
                onChange={(e) => {
                  setSelectedCamera(
                    e.target.value ? Number(e.target.value) : undefined,
                  );
                  setPage(1);
                }}
                style={filterSelectStyle}
              >
                <option value="">全部摄像头</option>
                {cameras
                  .filter((c: any) => c.enabled)
                  .map((c: any) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
              </select>
            </div>
            <div style={filterGroupStyle}>
              <Calendar size={14} color="var(--text-muted)" />
              <DateInput
                aria-label="开始日期"
                value={dateFrom}
                onChange={(e) => {
                  setDateFrom(e.target.value);
                  setPage(1);
                }}
                style={{ ...filterSelectStyle, width: 140 }}
                placeholder="开始日期"
              />
            </div>
            <div style={filterGroupStyle}>
              <span style={{ color: "var(--text-muted)", fontSize: 12 }}>
                至
              </span>
              <DateInput
                aria-label="结束日期"
                value={dateTo}
                onChange={(e) => {
                  setDateTo(e.target.value);
                  setPage(1);
                }}
                style={{ ...filterSelectStyle, width: 140 }}
                placeholder="结束日期"
              />
            </div>
            <button
              onClick={() => {
                setSelectedPerson(undefined);
                setSelectedBody(undefined);
                setSelectedEventType("");
                setSelectedSeverity("");
                setSelectedReviewed("");
                setSelectedCamera(undefined);
                setDateFrom("");
                setDateTo("");
                setPage(1);
              }}
              style={{
                padding: "6px 12px",
                borderRadius: 6,
                border: "1px solid var(--border-color)",
                background: "transparent",
                color: "var(--text-muted)",
                fontSize: 12,
                cursor: "pointer",
              }}
            >
              重置
            </button>
          </div>
        )}
      </div>

      {/* Results area */}
      <div style={{ display: "flex", gap: 20 }}>
        {/* Results */}
        <div style={{ flex: 1 }}>
          {pageResults.length === 0 ? (
            <div
              style={{
                textAlign: "center",
                padding: 60,
                color: "var(--text-muted)",
                background: "var(--bg-secondary)",
                borderRadius: 10,
                border: "1px solid var(--border-color)",
              }}
            >
              <SearchIcon
                size={32}
                style={{ marginBottom: 12, opacity: 0.3 }}
              />
              <div style={{ fontSize: 14 }}>暂无结果</div>
              <div style={{ fontSize: 12, marginTop: 4 }}>
                请调整筛选条件后重试
              </div>
            </div>
          ) : (
            <>
              {viewMode === "grid" ? (
                <div
                  style={{
                    display: "grid",
                    gridTemplateColumns:
                      "repeat(auto-fill, minmax(160px, 1fr))",
                    gap: 10,
                  }}
                >
                  {pageResults.map((r) => (
                    <div
                      key={r.id}
                      data-testid="search-result"
                      onClick={() => setSelectedResult(r)}
                      style={{
                        background: "var(--bg-secondary)",
                        borderRadius: 8,
                        border:
                          selectedResult?.id === r.id
                            ? "2px solid var(--accent-blue)"
                            : "1px solid var(--border-color)",
                        overflow: "hidden",
                        cursor: "pointer",
                        transition: "all 0.15s",
                      }}
                      onMouseEnter={(e) => {
                        if (selectedResult?.id !== r.id)
                          e.currentTarget.style.borderColor =
                            "var(--text-muted)";
                      }}
                      onMouseLeave={(e) => {
                        if (selectedResult?.id !== r.id)
                          e.currentTarget.style.borderColor =
                            "var(--border-color)";
                      }}
                    >
                      <div
                        style={{
                          aspectRatio: "4/3",
                          background: "#0a0a0a",
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "center",
                          position: "relative",
                        }}
                      >
                        {r.thumbnailUrl ? (
                          <img
                            src={toThumbnailUrl(r.thumbnailUrl)}
                            alt={r.identityLabel || r.personLabel || r.fileName || "检索结果"}
                            style={{
                              width: "100%",
                              height: "100%",
                              objectFit: "cover",
                            }}
                          />
                        ) : (
                          <User
                            size={24}
                            color="var(--text-muted)"
                            style={{ opacity: 0.3 }}
                          />
                        )}
                        {/* Person label badge */}
                        <div
                          style={{
                            position: "absolute",
                            bottom: 6,
                            left: 6,
                            fontSize: 10,
                            padding: "2px 6px",
                            borderRadius: 4,
                            background: "rgba(0,0,0,0.7)",
                            color: "var(--accent-blue)",
                          }}
                        >
                          {r.identityLabel ||
                            r.personLabel ||
                            r.status ||
                            "录像"}
                        </div>
                        {/* Confidence */}
                        <div
                          style={{
                            position: "absolute",
                            top: 6,
                            right: 6,
                            fontSize: 10,
                            padding: "2px 6px",
                            borderRadius: 4,
                            background: "rgba(0,0,0,0.7)",
                            color: "var(--text-secondary)",
                          }}
                        >
                          {(r.confidence * 100).toFixed(0)}%
                        </div>
                      </div>
                      <div style={{ padding: 8 }}>
                        <div style={{ fontSize: 12, fontWeight: 500 }}>
                          {r.cameraName}
                        </div>
                        <div
                          style={{
                            fontSize: 11,
                            color: "var(--text-muted)",
                            marginTop: 2,
                          }}
                        >
                          {new Date(r.startTime || r.timestamp).toLocaleString("zh-CN", {
                            month: "2-digit",
                            day: "2-digit",
                            hour: "2-digit",
                            minute: "2-digit",
                          })}
                        </div>
                        <div
                          style={{
                            fontSize: 11,
                            color: "var(--text-muted)",
                            marginTop: 2,
                          }}
                        >
                          {r.identityType === "event"
                            ? `${severityLabels[r.severity || ""] || "风险"} · ${r.reviewed ? "已查看" : "未查看"}`
                            : clusterView === "raw"
                              ? `原始帧 · ${r.clusteredIdentityLabel ? `已归入 ${r.clusteredIdentityLabel}` : "未归入身份"}`
                              : `持续 ${formatDuration(r.durationSec)} · ${r.detectionCount || 0} 帧`}
                        </div>
                        <div
                          style={{
                            fontSize: 11,
                            color: "var(--text-muted)",
                            marginTop: 2,
                          }}
                        >
                          {r.fileName || "未命名录像"}
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              ) : (
                /* List view */
                <div
                  style={{ display: "flex", flexDirection: "column", gap: 6 }}
                >
                  {pageResults.map((r) => (
                    <div
                      key={r.id}
                      data-testid="search-result"
                      onClick={() => setSelectedResult(r)}
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 12,
                        padding: "10px 12px",
                        background: "var(--bg-secondary)",
                        borderRadius: 8,
                        border: "1px solid var(--border-color)",
                        cursor: "pointer",
                        transition: "all 0.15s",
                      }}
                      onMouseEnter={(e) => {
                        e.currentTarget.style.background = "var(--bg-hover)";
                      }}
                      onMouseLeave={(e) => {
                        e.currentTarget.style.background =
                          "var(--bg-secondary)";
                      }}
                    >
                      <div
                        style={{
                          width: 48,
                          height: 36,
                          borderRadius: 6,
                          background: "#0a0a0a",
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "center",
                          overflow: "hidden",
                        }}
                      >
                        {r.thumbnailUrl ? (
                          <img
                            src={toThumbnailUrl(r.thumbnailUrl)}
                            alt={r.identityLabel || r.personLabel || r.fileName || "检索结果"}
                            style={{
                              width: "100%",
                              height: "100%",
                              objectFit: "cover",
                            }}
                          />
                        ) : (
                          <User
                            size={16}
                            color="var(--text-muted)"
                            style={{ opacity: 0.3 }}
                          />
                        )}
                      </div>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div style={{ fontSize: 13, fontWeight: 500 }}>
                          {r.identityLabel ||
                            r.personLabel ||
                            r.fileName ||
                            "录像片段"}
                        </div>
                        <div
                          style={{ fontSize: 11, color: "var(--text-muted)" }}
                        >
                          {r.cameraName} ·{" "}
                          {new Date(r.startTime || r.timestamp).toLocaleString("zh-CN")} ·{" "}
                          {r.identityType === "event"
                            ? `${severityLabels[r.severity || ""] || "风险"} · ${r.reviewed ? "已查看" : "未查看"}`
                            : clusterView === "raw"
                              ? `原始帧 · ${r.clusteredIdentityLabel ? `已归入 ${r.clusteredIdentityLabel}` : "未归入身份"}`
                              : `持续 ${formatDuration(r.durationSec)}`}
                        </div>
                      </div>
                      <div style={{ fontSize: 11, color: "var(--text-muted)" }}>
                        {(r.confidence * 100).toFixed(0)}%
                      </div>
                    </div>
                  ))}
                </div>
              )}

              {/* Pagination */}
              {totalPages > 1 && (
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    gap: 8,
                    marginTop: 20,
                  }}
                >
                  <button
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    disabled={page <= 1}
                    style={pageBtn}
                  >
                    <ChevronLeft size={14} />
                  </button>
                  {Array.from({ length: totalPages }, (_, i) => i + 1).map(
                    (p) => (
                      <button
                        key={p}
                        onClick={() => setPage(p)}
                        style={{
                          ...pageBtn,
                          background:
                            p === page ? "var(--accent-blue)" : "transparent",
                          color: p === page ? "#fff" : "var(--text-secondary)",
                        }}
                      >
                        {p}
                      </button>
                    ),
                  )}
                  <button
                    onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                    disabled={page >= totalPages}
                    style={pageBtn}
                  >
                    <ChevronRight size={14} />
                  </button>
                </div>
              )}
            </>
          )}
        </div>

        {/* Video player panel */}
        {selectedResult && (
          <div style={{ width: 420, flexShrink: 0 }}>
            <VideoPlayer
              key={`${selectedResult.id}-${selectedResult.videoFileId}-${selectedResult.startOffsetSec ?? selectedResult.frameOffsetSec}-${selectedResult.endOffsetSec ?? ""}`}
              videoFileId={selectedResult.videoFileId}
              videoFile={selectedResult.fileName}
              cameraName={selectedResult.cameraName}
              timestamp={selectedResult.timestamp}
              frameOffsetSec={selectedResult.frameOffsetSec}
              startOffsetSec={selectedResult.startOffsetSec}
              endOffsetSec={selectedResult.endOffsetSec}
              overlayMode={
                selectedResult.identityType === "event"
                  ? "event"
                  : selectedResult.identityType === "body"
                    ? "body"
                    : "face"
              }
              overlaySourceId={
                selectedResult.identityType === "event"
                  ? selectedResult.raw
                    ? selectedResult.eventId ?? selectedResult.id
                    : selectedResult.id
                  : selectedResult.raw
                    ? 0
                    : selectedResult.appearanceId ?? selectedResult.id
              }
              onClose={() => setSelectedResult(null)}
            />
            {/* Event info */}
            <div
              style={{
                marginTop: 12,
                padding: 12,
                background: "var(--bg-secondary)",
                borderRadius: 8,
                border: "1px solid var(--border-color)",
              }}
            >
              <div style={{ fontSize: 13, fontWeight: 500, marginBottom: 8 }}>
                检测详情
              </div>
              <div
                style={{
                  fontSize: 12,
                  color: "var(--text-secondary)",
                  lineHeight: 1.8,
                }}
              >
                {selectedResult.identityType === "event" ? (
                  <>
                    <div>
                      事件类型:{" "}
                      <span style={{ color: "var(--text-primary)" }}>
                        {selectedResult.identityLabel || "危险事件"}
                      </span>
                    </div>
                    <div>
                      风险等级:{" "}
                      <span style={{ color: "var(--text-primary)" }}>
                        {severityLabels[selectedResult.severity || ""] || "未记录"}
                      </span>
                    </div>
                    <div>
                      状态:{" "}
                      <span style={{ color: "var(--text-primary)" }}>
                        {selectedResult.reviewed ? "已查看" : "未查看"}
                      </span>
                    </div>
                    <div>
                      涉及人物:{" "}
                      <span style={{ color: "var(--text-primary)" }}>
                        {selectedResult.personLabels?.length
                          ? selectedResult.personLabels.join(", ")
                          : "未关联人物"}
                      </span>
                    </div>
                  </>
                ) : (
                  <>
                    <div>
                      {selectedResult.identityType === "body"
                        ? "人形身份"
                        : "人脸身份"}
                      :{" "}
                      <span style={{ color: "var(--text-primary)" }}>
                        {selectedResult.identityLabel ||
                          selectedResult.personLabel ||
                          "未匹配身份"}
                      </span>
                    </div>
                    {selectedResult.linkedFaceLabel && (
                      <div>
                        关联人脸:{" "}
                        <span style={{ color: "var(--text-primary)" }}>
                          {selectedResult.linkedFaceLabel}
                        </span>
                      </div>
                    )}
                    <div>
                      检测帧数:{" "}
                      <span style={{ color: "var(--text-primary)" }}>
                        {selectedResult.detectionCount || 0}
                      </span>
                    </div>
                  </>
                )}
                <div>
                  摄像头:{" "}
                  <span style={{ color: "var(--text-primary)" }}>
                    {selectedResult.cameraName}
                  </span>
                </div>
                <div>
                  {selectedResult.identityType === "event" ? "开始时间" : "首次出现"}:{" "}
                  <span style={{ color: "var(--text-primary)" }}>
                    {new Date(selectedResult.startTime || selectedResult.timestamp).toLocaleString("zh-CN")}
                  </span>
                </div>
                {selectedResult.endTime && (
                  <div>
                    {selectedResult.identityType === "event" ? "命中时间段" : "持续时间"}:{" "}
                    <span style={{ color: "var(--text-primary)" }}>
                      {formatDuration(selectedResult.durationSec)}（至 {new Date(selectedResult.endTime).toLocaleString("zh-CN")}）
                    </span>
                  </div>
                )}
                <div>
                  录像:{" "}
                  <span style={{ color: "var(--text-primary)" }}>
                    {selectedResult.fileName || "未知文件"}
                  </span>
                </div>
                <div>
                  起始偏移:{" "}
                  <span style={{ color: "var(--text-primary)" }}>
                    {selectedResult.startOffsetSec ?? selectedResult.frameOffsetSec}秒
                  </span>
                </div>
                <div>
                  置信度:{" "}
                  <span style={{ color: "var(--text-primary)" }}>
                    {(selectedResult.confidence * 100).toFixed(1)}%
                  </span>
                </div>
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

const modeBtn: React.CSSProperties = {
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
  padding: 6,
  borderRadius: 6,
  border: "1px solid var(--border-color)",
  cursor: "pointer",
  color: "var(--text-secondary)",
};

const segBtn: React.CSSProperties = {
  padding: "6px 10px",
  borderRadius: 6,
  border: "none",
  background: "transparent",
  color: "var(--text-secondary)",
  cursor: "pointer",
  fontSize: 12,
};

const filterGroupStyle: React.CSSProperties = {
  display: "flex",
  alignItems: "center",
  gap: 6,
  padding: "6px 10px",
  borderRadius: 6,
  border: "1px solid var(--border-color)",
  background: "var(--bg-tertiary)",
};

const filterSelectStyle: React.CSSProperties = {
  background: "transparent",
  border: "none",
  color: "var(--text-primary)",
  fontSize: 12,
  outline: "none",
  cursor: "pointer",
  minWidth: 120,
};

const pageBtn: React.CSSProperties = {
  padding: "6px 10px",
  borderRadius: 6,
  border: "1px solid var(--border-color)",
  background: "transparent",
  color: "var(--text-secondary)",
  fontSize: 12,
  cursor: "pointer",
  minWidth: 32,
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
};
