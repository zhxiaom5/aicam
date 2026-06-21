import { useCallback, useEffect, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { Check, Merge, Pencil, Search, Users, Video, X } from "lucide-react";
import AppearanceTrend from "../components/AppearanceTrend";
import {
  getSettings,
  getPersonChart,
  getPersons,
  getSearchFaces,
  getSystemStatus,
  mergePersons,
  toThumbnailUrl,
  updatePerson,
} from "../lib/api";
import { getIdentityCategoryLabel, normalizeIdentityCategories, type IdentityCategory } from "../lib/categories";
import type { DetectionResult } from "../lib/types";

function PersonChart({
  personId,
  onSelectDate,
}: {
  personId: number;
  onSelectDate?: (date: string) => void;
}) {
  const [data, setData] = useState<any[]>([]);
  useEffect(() => {
    getPersonChart(personId)
      .then(setData)
      .catch(() => setData([]));
  }, [personId]);
  return (
    <AppearanceTrend
      data={data}
      color="var(--accent-blue)"
      emptyText="近 7 天无出现记录"
      onSelectDate={onSelectDate}
    />
  );
}

export default function PersonsPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [persons, setPersons] = useState<any[]>([]);
  const [rawFaces, setRawFaces] = useState<DetectionResult[]>([]);
  const [status, setStatus] = useState<any>(null);
  const [categories, setCategories] = useState<IdentityCategory[]>([]);
  const [query, setQuery] = useState("");
  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [savingId, setSavingId] = useState<number | null>(null);
  const [previewPerson, setPreviewPerson] = useState<any | null>(null);
  const [mergeDialogOpen, setMergeDialogOpen] = useState(false);
  const [mergeTargetId, setMergeTargetId] = useState<number | null>(null);
  const [mergeError, setMergeError] = useState("");
  const [mergeRunning, setMergeRunning] = useState(false);
  const [clusterView, setClusterView] = useState<"clustered" | "raw">(() =>
    searchParams.get("view") === "raw" ? "raw" : "clustered",
  );

  const load = useCallback(async () => {
    const [peopleData, rawData, systemStatus, settings] = await Promise.all([
      clusterView === "clustered" ? getPersons().catch(() => []) : Promise.resolve([]),
      clusterView === "raw"
        ? getSearchFaces({ view: "raw", page_size: "200" })
            .then((data) => (Array.isArray(data?.results) ? data.results : []))
            .catch(() => [])
        : Promise.resolve([]),
      getSystemStatus().catch(() => null),
      getSettings().catch(() => ({})),
    ]);
    setPersons(Array.isArray(peopleData) ? peopleData : []);
    setRawFaces(Array.isArray(rawData) ? rawData : []);
    setStatus(systemStatus);
    setCategories(normalizeIdentityCategories((settings as any).identityCategories));
  }, [clusterView]);

  useEffect(() => {
    const handle = window.requestAnimationFrame(() => {
      void load();
    });
    return () => window.cancelAnimationFrame(handle);
  }, [load]);

  useEffect(() => {
    const next = new URLSearchParams(searchParams);
    if (clusterView === "raw") next.set("view", "raw");
    else next.delete("view");
    if (next.toString() !== searchParams.toString()) {
      setSearchParams(next, { replace: true });
    }
  }, [clusterView, searchParams, setSearchParams]);

  useEffect(() => {
    if (!previewPerson) return;
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setPreviewPerson(null);
      }
    }
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [previewPerson]);

  async function savePerson(
    person: any,
    next: { label?: string; category?: string },
  ) {
    setSavingId(person.id);
    try {
      await updatePerson(person.id, {
        label: next.label ?? person.label,
        category: next.category ?? person.category,
      });
      await load();
    } finally {
      setSavingId(null);
    }
  }

  const selectedPeople = persons.filter((person) => selectedIds.includes(person.id));

  function openMergeDialog() {
    if (selectedPeople.length < 2) return;
    const defaultTarget = [...selectedPeople].sort(
      (left, right) => Number(right.faceCount || 0) - Number(left.faceCount || 0),
    )[0];
    setMergeTargetId(defaultTarget?.id || selectedPeople[0].id);
    setMergeError("");
    setMergeDialogOpen(true);
  }

  async function handleMerge() {
    if (selectedIds.length < 2) return;
    const target = persons.find((person) => person.id === mergeTargetId) || selectedPeople[0];
    setMergeRunning(true);
    setMergeError("");
    try {
      await mergePersons({
        personIds: selectedIds,
        targetId: target?.id,
        targetLabel: target?.label || "",
      });
      setSelectedIds([]);
      setMergeDialogOpen(false);
      await load();
    } catch (error) {
      setMergeError(error instanceof Error ? error.message : "合并失败");
    } finally {
      setMergeRunning(false);
    }
  }

  function openSearch(personId: number) {
    navigate(`/search?mode=face&person_id=${personId}`);
  }

  function openSearchByDate(personId: number, date: string) {
    navigate(
      `/search?mode=face&person_id=${personId}&date_from=${date}&date_to=${date}`,
    );
  }

  const filtered = persons.filter((person) =>
    person.label.toLowerCase().includes(query.toLowerCase()),
  );
  const filteredRawFaces = rawFaces.filter((face) =>
    `${face.identityLabel || ""} ${face.cameraName || ""} ${face.fileName || ""}`
      .toLowerCase()
      .includes(query.toLowerCase()),
  );
  const hasAnalysisButNoFaces =
    filtered.length === 0 &&
    status &&
    Number(status.completedTasks || 0) > 0 &&
    Number(status.totalPersonDetections || 0) > 0 &&
    Number(status.totalFacesDetected || 0) === 0;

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
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>人脸管理</h2>
          <p
            style={{
              fontSize: 13,
              color: "var(--text-muted)",
              margin: "4px 0 0",
            }}
          >
            查看人脸聚类结果并保存真实标注
          </p>
        </div>
        <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
          <ViewSwitch value={clusterView} onChange={setClusterView} />
        {clusterView === "clustered" && selectedIds.length >= 2 && (
          <button onClick={openMergeDialog} style={actionBtn}>
            <Merge size={14} /> 批量合并 {selectedIds.length} 人
          </button>
        )}
        </div>
      </div>

      <ViewExplain view={clusterView} kind="face" />

      <div
        style={{
          ...panelStyle,
          marginBottom: 16,
          display: "flex",
          alignItems: "center",
          gap: 8,
        }}
      >
        <Search size={14} color="var(--text-muted)" />
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="搜索人脸身份名称"
          style={{
            ...inputStyle,
            border: "none",
            background: "transparent",
            width: "100%",
          }}
        />
      </div>

      <div
        data-testid="person-card-grid"
        style={{
          display: "grid",
          gridTemplateColumns:
            clusterView === "clustered"
              ? "repeat(2, minmax(0, 1fr))"
              : "repeat(auto-fit, minmax(260px, 1fr))",
          gap: 12,
        }}
      >
        {clusterView === "raw" ? (
          filteredRawFaces.length > 0 ? (
            filteredRawFaces.map((face) => (
              <RawFaceCard
                key={face.rawDetectionId || face.id}
                face={face}
                onPreview={() => setPreviewPerson({ label: face.identityLabel || "原始人脸", thumbnailUrl: toThumbnailUrl(face.thumbnailUrl) })}
                onOpen={() => navigate(`/search?mode=face&view=raw&camera_id=${face.cameraId || ""}&date_from=${String(face.timestamp || "").slice(0, 10)}&date_to=${String(face.timestamp || "").slice(0, 10)}`)}
              />
            ))
          ) : (
            <EmptyState text="暂无原始人脸检测样本" />
          )
        ) : filtered.length > 0 ? (
          filtered.map((person) => (
            <div key={person.id} style={panelStyle}>
              <div
                style={{
                  display: "flex",
                  alignItems: "flex-start",
                  justifyContent: "space-between",
                  marginBottom: 12,
                }}
              >
                <div style={{ display: "grid", gridTemplateColumns: "auto 1fr", alignItems: "center", gap: 14, minWidth: 0 }}>
                  {person.thumbnailUrl ? (
                    <button
                      type="button"
                      onClick={() => setPreviewPerson(person)}
                      aria-label={`预览 ${person.label}`}
                      style={identityThumbButtonStyle}
                    >
                      <img
                        src={person.thumbnailUrl}
                        alt={person.label}
                        style={identityThumbImageStyle}
                      />
                    </button>
                  ) : (
                    <div style={identityThumbPlaceholderStyle}>
                      <Users size={28} color="var(--accent-blue)" />
                    </div>
                  )}
                  <div style={{ minWidth: 0 }}>
                    <div
                      style={{
                        fontSize: 14,
                        fontWeight: 600,
                        lineHeight: 1.35,
                        overflowWrap: "anywhere",
                        wordBreak: "break-all",
                      }}
                    >
                      {person.label}
                    </div>
                    <div style={{ fontSize: 11, color: "var(--text-muted)" }}>
                      {person.faceCount || 0} 次出现
                    </div>
                  </div>
                </div>
                <label
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 4,
                    fontSize: 12,
                  }}
                >
                  <input
                    aria-label={`选择人脸-${person.id}`}
                    type="checkbox"
                    checked={selectedIds.includes(person.id)}
                    onChange={(e) =>
                      setSelectedIds((prev) =>
                        e.target.checked
                          ? [...prev, person.id]
                          : prev.filter((id) => id !== person.id),
                      )
                    }
                  />
                  选择
                </label>
              </div>

              <div
                style={{
                  display: "flex",
                  flexDirection: "column",
                  gap: 8,
                  marginBottom: 12,
                }}
              >
                <button
                  onClick={() => openSearch(person.id)}
                  style={actionBtn}
                >
                  <Video size={14} /> 查看录像
                </button>
                {person.thumbnailUrl && (
                  <button
                    type="button"
                    onClick={() => setPreviewPerson(person)}
                    style={actionBtn}
                  >
                    <Users size={14} /> 查看大图
                  </button>
                )}
                <div style={{ display: "flex", gap: 8 }}>
                  <input
                    defaultValue={person.label}
                    onBlur={(e) => {
                      const nextValue = e.target.value.trim();
                      if (nextValue && nextValue !== person.label) {
                        void savePerson(person, { label: nextValue });
                      }
                    }}
                    style={{ ...inputStyle, flex: 1 }}
                  />
                  <button style={smallBtn}>
                    {savingId === person.id ? (
                      <Check size={12} />
                    ) : (
                      <Pencil size={12} />
                    )}
                  </button>
                </div>
                <select
                  value={person.category}
                  onChange={(e) =>
                    void savePerson(person, { category: e.target.value })
                  }
                  style={inputStyle}
                >
                  {categories.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </select>
                <button
                  onClick={() => navigate("/settings#identity-categories")}
                  style={actionBtn}
                >
                  管理分类
                </button>
              </div>

              <PersonChart
                personId={person.id}
                onSelectDate={(date) => openSearchByDate(person.id, date)}
              />
            </div>
          ))
        ) : (
          <div style={{ ...panelStyle, color: "var(--text-muted)" }}>
            <div
              style={{
                fontSize: 13,
                color: "var(--text-primary)",
                marginBottom: 8,
              }}
            >
              {hasAnalysisButNoFaces ? "当前尚无人脸入库" : "暂无人物数据"}
            </div>
            {hasAnalysisButNoFaces ? (
              <div style={{ fontSize: 12, lineHeight: 1.8 }}>
                <div>已完成 {status.completedTasks || 0} 个分析任务。</div>
                <div>
                  当前已有 {status.totalPersonDetections || 0} 条人形检测、
                  {status.totalPoseDetections || 0} 条姿态检测，但人脸检测仍为
                  0。
                </div>
                <div>
                  这说明任务已经跑过，当前卡在“人脸检测/识别未产出人物”的链路上，不是页面未加载。
                </div>
              </div>
            ) : (
              <div style={{ fontSize: 12 }}>
                当前还没有可展示的人脸聚类结果。
              </div>
            )}
          </div>
        )}
      </div>
      {previewPerson && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="人脸预览"
          onClick={() => setPreviewPerson(null)}
          style={modalOverlayStyle}
        >
          <div
            onClick={(event) => event.stopPropagation()}
            style={modalContentStyle}
          >
            <div
              style={{
                display: "flex",
                alignItems: "center",
                justifyContent: "space-between",
                gap: 12,
                marginBottom: 12,
              }}
            >
              <div>
                <div style={{ fontSize: 16, fontWeight: 600 }}>人脸预览</div>
                <div style={{ fontSize: 12, color: "var(--text-muted)", marginTop: 4 }}>
                  {previewPerson.label} · {previewPerson.faceCount || 0} 次出现
                </div>
              </div>
              <button
                type="button"
                onClick={() => setPreviewPerson(null)}
                style={smallBtn}
              >
                <X size={14} />
                关闭
              </button>
            </div>
            <div style={previewImageFrameStyle}>
              <img
                src={previewPerson.thumbnailUrl}
                alt={`${previewPerson.label} 大图`}
                style={{
                  maxWidth: "100%",
                  maxHeight: "70vh",
                  objectFit: "contain",
                  borderRadius: 10,
                }}
              />
            </div>
          </div>
        </div>
      )}
      {mergeDialogOpen && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="合并人脸身份"
          onClick={() => !mergeRunning && setMergeDialogOpen(false)}
          style={modalOverlayStyle}
        >
          <div onClick={(event) => event.stopPropagation()} style={modalContentStyle}>
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, marginBottom: 12 }}>
              <div>
                <div style={{ fontSize: 16, fontWeight: 600 }}>合并人脸身份</div>
                <div style={{ fontSize: 12, color: "var(--text-muted)", marginTop: 4 }}>
                  选择一个身份作为主身份，其余身份的历史记录和后续识别都会归到它名下。
                </div>
              </div>
              <button type="button" onClick={() => setMergeDialogOpen(false)} disabled={mergeRunning} style={smallBtn}>
                <X size={14} /> 关闭
              </button>
            </div>
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: 10 }}>
              {selectedPeople.map((person) => (
                <label key={person.id} style={mergeOptionStyle}>
                  <input
                    type="radio"
                    name="merge-person-target"
                    aria-label={`保留${person.label}`}
                    checked={mergeTargetId === person.id}
                    onChange={() => setMergeTargetId(person.id)}
                  />
                  {person.thumbnailUrl ? (
                    <img src={person.thumbnailUrl} alt="" style={mergeThumbStyle} />
                  ) : (
                    <div style={{ ...mergeThumbStyle, display: "flex", alignItems: "center", justifyContent: "center", background: "rgba(75,131,255,0.12)" }}>
                      <Users size={16} color="var(--accent-blue)" />
                    </div>
                  )}
                  <span style={{ display: "flex", flexDirection: "column", minWidth: 0 }}>
                    <strong style={{ fontSize: 13 }}>{person.label}</strong>
                    <span style={{ fontSize: 11, color: "var(--text-muted)" }}>
                      {person.faceCount || 0} 次出现 · {getIdentityCategoryLabel(person.category, categories)}
                    </span>
                  </span>
                </label>
              ))}
            </div>
            <div style={mergeWarningStyle}>
              合并后其他身份会从列表隐藏，录像检索、每日摘要和趋势统计会统一归属到主身份。当前版本不支持直接撤销。
            </div>
            {mergeError && <div style={errorTextStyle}>{mergeError}</div>}
            <div style={{ display: "flex", justifyContent: "flex-end", gap: 8, marginTop: 14 }}>
              <button type="button" onClick={() => setMergeDialogOpen(false)} disabled={mergeRunning} style={actionBtn}>取消</button>
              <button type="button" onClick={() => void handleMerge()} disabled={mergeRunning || !mergeTargetId} style={primaryBtn}>
                <Merge size={14} /> {mergeRunning ? "合并中..." : "确认合并"}
              </button>
            </div>
          </div>
        </div>
      )}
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

function ViewExplain({ view }: { view: "clustered" | "raw"; kind: "face" }) {
  return (
    <div style={explainStyle}>
      {view === "raw"
        ? "聚类前显示逐帧原始人脸检测样本，用于排查漏聚类、误聚类或阈值过严；这些样本不是最终人脸身份，因此不能编辑、分类或合并。"
        : "聚类后显示按人脸身份和连续出现片段聚合后的管理结果，适合标注、合并、查看录像和统计。"}
    </div>
  );
}

function RawFaceCard({
  face,
  onPreview,
  onOpen,
}: {
  face: DetectionResult;
  onPreview: () => void;
  onOpen: () => void;
}) {
  return (
    <div style={panelStyle}>
      <div style={{ display: "flex", gap: 12, alignItems: "flex-start" }}>
        <button
          type="button"
          onClick={onPreview}
          disabled={!face.thumbnailUrl}
          style={{ padding: 0, border: 0, background: "transparent", cursor: face.thumbnailUrl ? "zoom-in" : "default" }}
        >
          {face.thumbnailUrl ? (
            <img src={toThumbnailUrl(face.thumbnailUrl)} alt={face.identityLabel || "原始人脸"} style={rawThumbStyle} />
          ) : (
            <div style={{ ...rawThumbStyle, display: "flex", alignItems: "center", justifyContent: "center" }}>
              <Users size={24} color="var(--accent-blue)" />
            </div>
          )}
        </button>
        <div style={{ minWidth: 0, flex: 1 }}>
          <div style={{ fontSize: 14, fontWeight: 600 }}>{face.identityLabel || "原始人脸"}</div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 4 }}>
            {face.clusteredIdentityLabel ? `已归入 ${face.clusteredIdentityLabel}` : "未归入身份"}
          </div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 4 }}>
            {face.cameraName} · {new Date(face.timestamp).toLocaleString("zh-CN")}
          </div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 4 }}>
            置信度 {Math.round((face.confidence || 0) * 100)}% · 帧偏移 {Math.round(face.frameOffsetSec || 0)} 秒
          </div>
        </div>
      </div>
      <button onClick={onOpen} style={{ ...actionBtn, marginTop: 12, width: "100%", justifyContent: "center" }}>
        <Video size={14} /> 查看录像
      </button>
    </div>
  );
}

function EmptyState({ text }: { text: string }) {
  return <div style={{ ...panelStyle, color: "var(--text-muted)", fontSize: 12 }}>{text}</div>;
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

const rawThumbStyle: React.CSSProperties = {
  width: 120,
  height: 120,
  borderRadius: 14,
  objectFit: "contain",
  border: "1px solid var(--border-color)",
  background: "#0a0a0a",
  display: "block",
};

const identityThumbButtonStyle: React.CSSProperties = {
  padding: 0,
  border: "1px solid var(--border-color)",
  background: "#0a0a0a",
  cursor: "zoom-in",
  borderRadius: 14,
  display: "inline-flex",
  alignItems: "center",
  justifyContent: "center",
  overflow: "hidden",
  maxWidth: "min(220px, 42vw)",
};

const identityThumbImageStyle: React.CSSProperties = {
  width: "auto",
  height: 180,
  maxWidth: "100%",
  objectFit: "contain",
  display: "block",
};

const identityThumbPlaceholderStyle: React.CSSProperties = {
  width: 180,
  height: 180,
  borderRadius: 14,
  background: "rgba(75,131,255,0.12)",
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
};

const inputStyle: React.CSSProperties = {
  padding: "8px 10px",
  borderRadius: 6,
  border: "1px solid var(--border-color)",
  background: "var(--bg-tertiary)",
  color: "var(--text-primary)",
  fontSize: 12,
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

const smallBtn: React.CSSProperties = {
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
  minWidth: 34,
  borderRadius: 6,
  border: "1px solid var(--border-color)",
  background: "transparent",
  color: "var(--text-secondary)",
  gap: 6,
  padding: "7px 9px",
  cursor: "pointer",
};

const modalOverlayStyle: React.CSSProperties = {
  position: "fixed",
  inset: 0,
  zIndex: 50,
  background: "rgba(0,0,0,0.72)",
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
  padding: 24,
};

const modalContentStyle: React.CSSProperties = {
  width: "min(760px, 96vw)",
  borderRadius: 12,
  border: "1px solid var(--border-color)",
  background: "var(--bg-secondary)",
  padding: 16,
  boxShadow: "0 24px 80px rgba(0,0,0,0.45)",
};

const previewImageFrameStyle: React.CSSProperties = {
  minHeight: 280,
  borderRadius: 10,
  border: "1px solid var(--border-color)",
  background: "#05070b",
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
  overflow: "hidden",
};

const mergeOptionStyle: React.CSSProperties = {
  display: "flex",
  alignItems: "center",
  gap: 10,
  padding: 10,
  borderRadius: 8,
  border: "1px solid var(--border-color)",
  background: "rgba(255,255,255,0.02)",
  cursor: "pointer",
};

const mergeThumbStyle: React.CSSProperties = {
  width: 72,
  height: 72,
  borderRadius: 10,
  objectFit: "contain",
  background: "#0a0a0a",
  border: "1px solid var(--border-color)",
};

const mergeWarningStyle: React.CSSProperties = {
  marginTop: 12,
  padding: 10,
  borderRadius: 8,
  background: "rgba(245,158,11,0.1)",
  border: "1px solid rgba(245,158,11,0.25)",
  color: "#fbbf24",
  fontSize: 12,
  lineHeight: 1.6,
};

const errorTextStyle: React.CSSProperties = {
  marginTop: 10,
  color: "#f87171",
  fontSize: 12,
};

const primaryBtn: React.CSSProperties = {
  ...actionBtn,
  background: "var(--accent-blue)",
  borderColor: "var(--accent-blue)",
  color: "#fff",
};
