import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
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
  getSettings,
  linkBodyToFace,
  mergeBodies,
  unlinkBodyFromFace,
  updateBody,
  toThumbnailUrl,
} from "../lib/api";
import AppearanceTrend from "../components/AppearanceTrend";
import { normalizeIdentityCategories, type IdentityCategory } from "../lib/categories";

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
  const [bodies, setBodies] = useState<any[]>([]);
  const [persons, setPersons] = useState<any[]>([]);
  const [categories, setCategories] = useState<IdentityCategory[]>([]);
  const [query, setQuery] = useState("");
  const [selectedIds, setSelectedIds] = useState<number[]>([]);
  const [savingId, setSavingId] = useState<number | null>(null);
  const [previewBody, setPreviewBody] = useState<any | null>(null);

  useEffect(() => {
    void load();
  }, []);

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

  async function load() {
    const [bodyData, personData, settings] = await Promise.all([
      getBodies().catch(() => []),
      getPersons().catch(() => []),
      getSettings().catch(() => ({})),
    ]);
    setBodies(Array.isArray(bodyData) ? bodyData : []);
    setPersons(Array.isArray(personData) ? personData : []);
    setCategories(normalizeIdentityCategories((settings as any).identityCategories));
  }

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

  async function handleMerge() {
    if (selectedIds.length < 2) return;
    const target = bodies.find((item) => item.id === selectedIds[0]);
    await mergeBodies({
      bodyIds: selectedIds,
      targetLabel: target?.label || "",
    });
    setSelectedIds([]);
    await load();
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
        {selectedIds.length >= 2 && (
          <button onClick={() => void handleMerge()} style={actionBtn}>
            <Merge size={14} /> 合并 {selectedIds.length} 组
          </button>
        )}
      </div>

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
        {filtered.length > 0 ? (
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
                          width: 40,
                          height: 40,
                          borderRadius: 10,
                          objectFit: "cover",
                          border: "1px solid var(--border-color)",
                          background: "#0a0a0a",
                          display: "block",
                        }}
                      />
                    </button>
                  ) : (
                    <div
                      style={{
                        width: 40,
                        height: 40,
                        borderRadius: 10,
                        background: "rgba(52,211,153,0.12)",
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "center",
                      }}
                    >
                      <PersonStanding size={18} color="var(--accent-green)" />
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
    </div>
  );
}

const panelStyle: React.CSSProperties = {
  background: "var(--bg-secondary)",
  borderRadius: 10,
  border: "1px solid var(--border-color)",
  padding: 16,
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
