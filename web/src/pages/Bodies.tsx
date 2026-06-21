import { useCallback, useEffect, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import {
  Check,
  Link2,
  Merge,
  Pencil,
  Search,
  PersonStanding,
  Unlink2,
  Video,
  X,
} from "lucide-react";
import {
  getBodies,
  getBodyChart,
  getPersons,
  getSearchBodies,
  getSettings,
  linkBodyToFace,
  mergeBodies,
  unlinkBodyFromFace,
  updateBody,
  toThumbnailUrl,
} from "../lib/api";
import AppearanceTrend from "../components/AppearanceTrend";
import { getIdentityCategoryLabel, normalizeIdentityCategories, type IdentityCategory } from "../lib/categories";
import type { DetectionResult } from "../lib/types";

function BodyChart({
  bodyId,
  onSelectDate,
}: {
  bodyId: number;
  onSelectDate?: (date: string) => void;
}) {
  const [data, setData] = useState<any[]>([]);
  useEffect(() => {
    getBodyChart(bodyId)
      .then(setData)
      .catch(() => setData([]));
  }, [bodyId]);
  return (
    <AppearanceTrend
      data={data}
      color="var(--accent-green)"
      emptyText="近 7 天无出现记录"
      onSelectDate={onSelectDate}
    />
  );
}

export default function BodiesPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const [bodies, setBodies] = useState<any[]>([]);
  const [rawBodies, setRawBodies] = useState<DetectionResult[]>([]);
  const [persons, setPersons] = useState<any[]>([]);
  const [categories, setCategories] = useState<IdentityCategory[]>([]);
  const [query, setQuery] = useState("");
  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [savingId, setSavingId] = useState<number | null>(null);
  const [previewBody, setPreviewBody] = useState<any | null>(null);
  const [mergeDialogOpen, setMergeDialogOpen] = useState(false);
  const [mergeTargetId, setMergeTargetId] = useState<number | null>(null);
  const [mergeError, setMergeError] = useState("");
  const [mergeRunning, setMergeRunning] = useState(false);
  const [clusterView, setClusterView] = useState<"clustered" | "raw">(() =>
    searchParams.get("view") === "raw" ? "raw" : "clustered",
  );

  const load = useCallback(async () => {
    const [bodyData, rawData, personData, settings] = await Promise.all([
      clusterView === "clustered" ? getBodies().catch(() => []) : Promise.resolve([]),
      clusterView === "raw"
        ? getSearchBodies({ view: "raw", page_size: "200" })
            .then((data) => (Array.isArray(data?.results) ? data.results : []))
            .catch(() => [])
        : Promise.resolve([]),
      getPersons().catch(() => []),
      getSettings().catch(() => ({})),
    ]);
    setBodies(Array.isArray(bodyData) ? bodyData : []);
    setRawBodies(Array.isArray(rawData) ? rawData : []);
    setPersons(Array.isArray(personData) ? personData : []);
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
    if (!previewBody) return;
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setPreviewBody(null);
      }
    }
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [previewBody]);

  async function saveBody(
    body: any,
    next: { label?: string; category?: string },
  ) {
    setSavingId(body.id);
    try {
      await updateBody(body.id, {
        label: next.label ?? body.label,
        category: next.category ?? body.category,
      });
      await load();
    } finally {
      setSavingId(null);
    }
  }

  const selectedBodies = bodies.filter((body) => selectedIds.includes(body.id));

  function openMergeDialog() {
    if (selectedBodies.length < 2) return;
    const defaultTarget = [...selectedBodies].sort(
      (left, right) => Number(right.appearanceCount || 0) - Number(left.appearanceCount || 0),
    )[0];
    setMergeTargetId(defaultTarget?.id || selectedBodies[0].id);
    setMergeError("");
    setMergeDialogOpen(true);
  }

  async function handleMerge() {
    if (selectedIds.length < 2) return;
    const target = bodies.find((item) => item.id === mergeTargetId) || selectedBodies[0];
    setMergeRunning(true);
    setMergeError("");
    try {
      await mergeBodies({
        bodyIds: selectedIds,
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

  function openSearch(bodyId: number) {
    navigate(`/search?mode=body&body_id=${bodyId}`);
  }

  function openSearchByDate(bodyId: number, date: string) {
    navigate(
      `/search?mode=body&body_id=${bodyId}&date_from=${date}&date_to=${date}`,
    );
  }

  const filtered = bodies.filter((item) =>
    item.label.toLowerCase().includes(query.toLowerCase()),
  );
  const filteredRawBodies = rawBodies.filter((body) =>
    `${body.identityLabel || ""} ${body.cameraName || ""} ${body.fileName || ""}`
      .toLowerCase()
      .includes(query.toLowerCase()),
  );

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
          <h2 style={{ fontSize: 20, fontWeight: 600, margin: 0 }}>人形管理</h2>
          <p
            style={{
              fontSize: 13,
              color: "var(--text-muted)",
              margin: "4px 0 0",
            }}
          >
            查看人形候选身份、人工打标并关联到人脸身份
          </p>
        </div>
        <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
          <ViewSwitch value={clusterView} onChange={setClusterView} />
        {clusterView === "clustered" && selectedIds.length >= 2 && (
          <button onClick={openMergeDialog} style={actionBtn}>
            <Merge size={14} /> 批量合并 {selectedIds.length} 组
          </button>
        )}
        </div>
      </div>

      <ViewExplain view={clusterView} />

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
          placeholder="搜索人形标签"
          style={{
            ...inputStyle,
            border: "none",
            background: "transparent",
            width: "100%",
          }}
        />
      </div>

      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))",
          gap: 12,
        }}
      >
        {clusterView === "raw" ? (
          filteredRawBodies.length > 0 ? (
            filteredRawBodies.map((body) => (
              <RawBodyCard
                key={body.rawDetectionId || body.id}
                body={body}
                onPreview={() => setPreviewBody({ label: body.identityLabel || "原始人形", thumbnailUrl: toThumbnailUrl(body.thumbnailUrl) })}
                onOpen={() => navigate(`/search?mode=body&view=raw&camera_id=${body.cameraId || ""}&date_from=${String(body.timestamp || "").slice(0, 10)}&date_to=${String(body.timestamp || "").slice(0, 10)}`)}
              />
            ))
          ) : (
            <EmptyState text="暂无原始人形检测样本" />
          )
        ) : filtered.length > 0 ? (
          filtered.map((body) => {
            const thumbnailUrl = body.thumbnailPath ? toThumbnailUrl(body.thumbnailPath) : "";
            return (
            <div key={body.id} style={panelStyle}>
              <div
                style={{
                  display: "flex",
                  alignItems: "flex-start",
                  justifyContent: "space-between",
                  marginBottom: 12,
                }}
              >
                <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
                  {thumbnailUrl ? (
                    <button
                      type="button"
                      onClick={() => setPreviewBody({ ...body, thumbnailUrl })}
                      aria-label={`预览 ${body.label}`}
                      style={{
                        padding: 0,
                        border: 0,
                        background: "transparent",
                        cursor: "zoom-in",
                        borderRadius: 10,
                      }}
                    >
                      <img
                        src={thumbnailUrl}
                        alt={body.label}
                        style={{
                          width: 96,
                          height: 96,
                          borderRadius: 14,
                          objectFit: "contain",
                          border: "1px solid var(--border-color)",
                          background: "#0a0a0a",
                          display: "block",
                        }}
                      />
                    </button>
                  ) : (
                    <div
                      style={{
                        width: 96,
                        height: 96,
                        borderRadius: 14,
                        background: "rgba(52,211,153,0.12)",
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "center",
                      }}
                    >
                      <PersonStanding size={28} color="var(--accent-green)" />
                    </div>
                  )}
                  <div>
                    <div style={{ fontSize: 14, fontWeight: 600 }}>
                      {body.label}
                    </div>
                    <div style={{ fontSize: 11, color: "var(--text-muted)" }}>
                      {body.appearanceCount || 0} 次出现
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
                    aria-label={`选择人形-${body.id}`}
                    type="checkbox"
                    checked={selectedIds.includes(body.id)}
                    onChange={(e) =>
                      setSelectedIds((prev) =>
                        e.target.checked
                          ? [...prev, body.id]
                          : prev.filter((id) => id !== body.id),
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
                <button onClick={() => openSearch(body.id)} style={actionBtn}>
                  <Video size={14} /> 查看录像
                </button>
                {thumbnailUrl && (
                  <button
                    type="button"
                    onClick={() => setPreviewBody({ ...body, thumbnailUrl })}
                    style={actionBtn}
                  >
                    <PersonStanding size={14} /> 查看大图
                  </button>
                )}
                <div style={{ display: "flex", gap: 8 }}>
                  <input
                    defaultValue={body.label}
                    onBlur={(e) => {
                      const nextValue = e.target.value.trim();
                      if (nextValue && nextValue !== body.label) {
                        void saveBody(body, { label: nextValue });
                      }
                    }}
                    style={{ ...inputStyle, flex: 1 }}
                  />
                  <button style={smallBtn}>
                    {savingId === body.id ? (
                      <Check size={12} />
                    ) : (
                      <Pencil size={12} />
                    )}
                  </button>
                </div>
                <select
                  value={body.category}
                  onChange={(e) =>
                    void saveBody(body, { category: e.target.value })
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
                <div style={{ display: "flex", gap: 8 }}>
                  <select
                    value={body.linkedFacePersonId || ""}
                    onChange={async (e) => {
                      const nextId = e.target.value
                        ? Number(e.target.value)
                        : 0;
                      if (nextId) await linkBodyToFace(body.id, nextId);
                      else await unlinkBodyFromFace(body.id);
                      await load();
                    }}
                    style={{ ...inputStyle, flex: 1 }}
                  >
                    <option value="">未关联人脸身份</option>
                    {persons.map((person: any) => (
                      <option key={person.id} value={person.id}>
                        {person.label}
                      </option>
                    ))}
                  </select>
                  <button
                    onClick={async () => {
                      if (body.linkedFacePersonId) {
                        await unlinkBodyFromFace(body.id);
                        await load();
                      }
                    }}
                    style={smallBtn}
                    title={body.linkedFacePersonId ? "解绑人脸身份" : "未关联"}
                  >
                    {body.linkedFacePersonId ? (
                      <Unlink2 size={12} />
                    ) : (
                      <Link2 size={12} />
                    )}
                  </button>
                </div>
                <div style={{ fontSize: 12, color: "var(--text-muted)" }}>
                  {body.linkedFaceLabel
                    ? `已关联到 ${body.linkedFaceLabel}`
                    : "未关联到人脸身份"}
                </div>
              </div>

              <BodyChart
                bodyId={body.id}
                onSelectDate={(date) => openSearchByDate(body.id, date)}
              />
            </div>
          )})
        ) : (
          <div style={{ ...panelStyle, color: "var(--text-muted)" }}>
            <div
              style={{
                fontSize: 13,
                color: "var(--text-primary)",
                marginBottom: 8,
              }}
            >
              暂无人形候选身份
            </div>
            <div style={{ fontSize: 12 }}>
              当前还没有可展示的人形聚类结果，或本轮分析尚未产出人形 embedding。
            </div>
          </div>
        )}
      </div>
      {previewBody && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="人形预览"
          onClick={() => setPreviewBody(null)}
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
                <div style={{ fontSize: 16, fontWeight: 600 }}>人形预览</div>
                <div style={{ fontSize: 12, color: "var(--text-muted)", marginTop: 4 }}>
                  {previewBody.label} · {previewBody.appearanceCount || 0} 次出现
                </div>
              </div>
              <button
                type="button"
                onClick={() => setPreviewBody(null)}
                style={smallBtn}
              >
                <X size={14} />
                关闭
              </button>
            </div>
            <div style={previewImageFrameStyle}>
              <img
                src={previewBody.thumbnailUrl}
                alt={`${previewBody.label} 大图`}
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
          aria-label="合并人形身份"
          onClick={() => !mergeRunning && setMergeDialogOpen(false)}
          style={modalOverlayStyle}
        >
          <div onClick={(event) => event.stopPropagation()} style={modalContentStyle}>
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, marginBottom: 12 }}>
              <div>
                <div style={{ fontSize: 16, fontWeight: 600 }}>合并人形身份</div>
                <div style={{ fontSize: 12, color: "var(--text-muted)", marginTop: 4 }}>
                  选择一个人形身份作为主身份，其余候选的历史记录和后续识别都会归到它名下。
                </div>
              </div>
              <button type="button" onClick={() => setMergeDialogOpen(false)} disabled={mergeRunning} style={smallBtn}>
                <X size={14} /> 关闭
              </button>
            </div>
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: 10 }}>
              {selectedBodies.map((body) => {
                const thumbnailUrl = body.thumbnailPath ? toThumbnailUrl(body.thumbnailPath) : "";
                return (
                  <label key={body.id} style={mergeOptionStyle}>
                    <input
                      type="radio"
                      name="merge-body-target"
                      aria-label={`保留${body.label}`}
                      checked={mergeTargetId === body.id}
                      onChange={() => setMergeTargetId(body.id)}
                    />
                    {thumbnailUrl ? (
                      <img src={thumbnailUrl} alt="" style={mergeThumbStyle} />
                    ) : (
                      <div style={{ ...mergeThumbStyle, display: "flex", alignItems: "center", justifyContent: "center", background: "rgba(52,211,153,0.12)" }}>
                        <PersonStanding size={16} color="var(--accent-green)" />
                      </div>
                    )}
                    <span style={{ display: "flex", flexDirection: "column", minWidth: 0 }}>
                      <strong style={{ fontSize: 13 }}>{body.label}</strong>
                      <span style={{ fontSize: 11, color: "var(--text-muted)" }}>
                        {body.appearanceCount || 0} 次出现 · {getIdentityCategoryLabel(body.category, categories)}
                      </span>
                    </span>
                  </label>
                );
              })}
            </div>
            <div style={mergeWarningStyle}>
              合并后其他人形身份会从列表隐藏，录像检索、每日摘要和趋势统计会统一归属到主身份。当前版本不支持直接撤销。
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

function ViewExplain({ view }: { view: "clustered" | "raw" }) {
  return (
    <div style={explainStyle}>
      {view === "raw"
        ? "聚类前显示逐帧原始人形检测样本，用于排查漏聚类、误聚类或阈值过严；这些样本不是最终人形身份，因此不能编辑、分类、绑定人脸或合并。"
        : "聚类后显示按人形 ReID 和连续出现片段聚合后的候选身份，适合人工打标、合并、绑定人脸和统计。"}
    </div>
  );
}

function RawBodyCard({
  body,
  onPreview,
  onOpen,
}: {
  body: DetectionResult;
  onPreview: () => void;
  onOpen: () => void;
}) {
  return (
    <div style={panelStyle}>
      <div style={{ display: "flex", gap: 12, alignItems: "flex-start" }}>
        <button
          type="button"
          onClick={onPreview}
          disabled={!body.thumbnailUrl}
          style={{ padding: 0, border: 0, background: "transparent", cursor: body.thumbnailUrl ? "zoom-in" : "default" }}
        >
          {body.thumbnailUrl ? (
            <img src={toThumbnailUrl(body.thumbnailUrl)} alt={body.identityLabel || "原始人形"} style={rawThumbStyle} />
          ) : (
            <div style={{ ...rawThumbStyle, display: "flex", alignItems: "center", justifyContent: "center" }}>
              <PersonStanding size={24} color="var(--accent-green)" />
            </div>
          )}
        </button>
        <div style={{ minWidth: 0, flex: 1 }}>
          <div style={{ fontSize: 14, fontWeight: 600 }}>{body.identityLabel || "原始人形"}</div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 4 }}>
            {body.clusteredIdentityLabel ? `已归入 ${body.clusteredIdentityLabel}` : "未归入身份"}
          </div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 4 }}>
            {body.cameraName} · {new Date(body.timestamp).toLocaleString("zh-CN")}
          </div>
          <div style={{ fontSize: 11, color: "var(--text-muted)", marginTop: 4 }}>
            置信度 {Math.round((body.confidence || 0) * 100)}% · 帧偏移 {Math.round(body.frameOffsetSec || 0)} 秒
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
  minHeight: 360,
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
