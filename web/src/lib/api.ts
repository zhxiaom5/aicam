const BASE = "/api";

export function toThumbnailUrl(path?: string | null): string {
  if (!path) return "";
  if (path.startsWith("/api/thumbnails")) return path;
  return `${BASE}/thumbnails?path=${encodeURIComponent(path)}`;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(BASE + path, {
    headers: { "Content-Type": "application/json", ...(init?.headers || {}) },
    ...init,
  });
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    throw new Error(
      (data as { error?: string }).error || `API error: ${resp.status}`,
    );
  }
  return toCamelCase(data);
}

function toCamelCase(obj: unknown): any {
  if (obj === null || obj === undefined) return obj;
  if (Array.isArray(obj)) return obj.map(toCamelCase);
  if (typeof obj !== "object") return obj;
  const result: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(obj)) {
    const camelKey = key.replace(/_([a-z])/g, (_, c) => c.toUpperCase());
    result[camelKey] = toCamelCase(value);
  }
  return result;
}

function parseDangerZones(config: string): any[] {
  try {
    const parsed = JSON.parse(config || "{}");
    return Array.isArray(parsed.danger_zones) ? parsed.danger_zones : [];
  } catch {
    return [];
  }
}

function parseSummaryContent(content: unknown) {
  let parsed = content;
  if (typeof content === "string") {
    try {
      parsed = JSON.parse(content);
    } catch {
      parsed = {};
    }
  }
  if (!parsed || typeof parsed !== "object") {
    parsed = {};
  }
  const value = parsed as Record<string, any>;
  const hourly = (snakeKey: string, camelKey: string) => {
    const raw = Array.isArray(value[snakeKey])
      ? value[snakeKey]
      : Array.isArray(value[camelKey])
        ? value[camelKey]
        : [];
    return Array.from({ length: 24 }, (_, hour) => Number(raw[hour] || 0));
  };
  return {
    status: value.status === "empty" ? "empty" : "ready",
    statusMessage:
      (typeof value.status_message === "string" && value.status_message) ||
      (typeof value.statusMessage === "string" && value.statusMessage)
        ? String(value.status_message || value.statusMessage)
        : "已生成真实摘要",
    persons: Array.isArray(value.persons)
      ? value.persons.map((person) => ({
          label: String(person.label || "未命名身份"),
          category: String(person.category || "unknown"),
          appearances: Number(person.appearances || 0),
          timeRanges: Array.isArray(person.time_ranges)
            ? person.time_ranges.map((item: unknown) => String(item))
            : Array.isArray(person.timeRanges)
              ? person.timeRanges.map((item: unknown) => String(item))
            : [],
        }))
      : [],
    bodies: Array.isArray(value.bodies)
      ? value.bodies.map((body) => ({
          label: String(body.label || "未命名人形"),
          category: String(body.category || "unknown"),
          appearances: Number(body.appearances || 0),
          timeRanges: Array.isArray(body.time_ranges)
            ? body.time_ranges.map((item: unknown) => String(item))
            : Array.isArray(body.timeRanges)
              ? body.timeRanges.map((item: unknown) => String(item))
              : [],
        }))
      : [],
    dangerEvents: Array.isArray(value.danger_events)
      ? value.danger_events.map((event) => ({
          eventType: String(event.event_type || event.eventType || ""),
          count: Number(event.count || 0),
          timeRanges: Array.isArray(event.time_ranges)
            ? event.time_ranges.map((item: unknown) => String(item))
            : Array.isArray(event.timeRanges)
              ? event.timeRanges.map((item: unknown) => String(item))
              : [],
        }))
      : [],
    faceAppearanceCount: Number(value.face_appearance_count || value.faceAppearanceCount || 0),
    bodyAppearanceCount: Number(value.body_appearance_count || value.bodyAppearanceCount || 0),
    eventCount: Number(value.event_count || value.eventCount || 0),
    eventTypeCounts:
      (value.event_type_counts && typeof value.event_type_counts === "object") ||
      (value.eventTypeCounts && typeof value.eventTypeCounts === "object")
        ? Object.fromEntries(
            Object.entries(value.event_type_counts || value.eventTypeCounts).map(([key, count]) => [
              key,
              Number(count || 0),
            ]),
          )
        : {},
    activityCount: Number(value.activity_count || value.activityCount || 0),
    activityPercent: Number(value.activity_percent || value.activityPercent || 0),
    hourlyFaceAppearances: hourly("hourly_face_appearances", "hourlyFaceAppearances"),
    hourlyBodyAppearances: hourly("hourly_body_appearances", "hourlyBodyAppearances"),
    hourlyEvents: hourly("hourly_events", "hourlyEvents"),
    hourlyActivity: hourly("hourly_activity", "hourlyActivity"),
  };
}

export async function getSystemStatus() {
  return request<any>("/system/status");
}

export async function getInferenceStatus() {
  return request<any>("/system/inference-status");
}

export async function getCameras() {
  const data = await request<any[]>("/system/cameras");
  if (!Array.isArray(data)) return [];
  return data.map((cam) => ({
    ...cam,
    status: cam.enabled ? "online" : "offline",
    dangerZones: parseDangerZones(cam.config),
  }));
}

export async function getPersons(category?: string) {
  const q = category ? `?category=${category}` : "";
  const data = await request<any[]>(`/persons${q}`);
  if (!Array.isArray(data)) return [];
  return data.map((person) => ({
    ...person,
    firstSeen: person.createdAt || "",
    lastSeen: person.createdAt || "",
    thumbnailUrl: toThumbnailUrl(person.thumbnailPath || ""),
  }));
}

export async function getEvents(params: Record<string, string> = {}) {
  const query = new URLSearchParams(params).toString();
  const data = await request<any>(`/search/events${query ? `?${query}` : ""}`);
  const events = Array.isArray(data) ? data : Array.isArray(data?.results) ? data.results : [];
  return events.map((event: any) => ({
    ...event,
    personLabels: Array.isArray(event.personLabels) ? event.personLabels : [],
    snapshotUrl: event.snapshotUrl ? toThumbnailUrl(event.snapshotUrl) : "",
    reviewed: Boolean(event.reviewed),
    evidenceJson: String(event.evidenceJson || event.evidence_json || ""),
    reviewStatus: String(event.reviewStatus || event.review_status || ""),
    ruleVersion: String(event.ruleVersion || event.rule_version || ""),
  }));
}

export async function getSearchEvents(params: Record<string, string> = {}) {
  const query = new URLSearchParams(params).toString();
  const data = await request<any>(`/search/events${query ? `?${query}` : ""}`);
  const events = Array.isArray(data) ? data : Array.isArray(data?.results) ? data.results : [];
  return {
    total: Array.isArray(data) ? data.length : Number(data?.total || 0),
    page: Array.isArray(data) ? Number(params.page || 1) : Number(data?.page || params.page || 1),
    page_size: Array.isArray(data) ? Number(params.page_size || events.length || 50) : Number(data?.pageSize || data?.page_size || params.page_size || 50),
    results: events.map((event: any) => ({
      ...event,
      personLabels: Array.isArray(event.personLabels) ? event.personLabels : [],
      snapshotUrl: event.snapshotUrl ? toThumbnailUrl(event.snapshotUrl) : "",
      reviewed: Boolean(event.reviewed),
      evidenceJson: String(event.evidenceJson || event.evidence_json || ""),
      reviewStatus: String(event.reviewStatus || event.review_status || ""),
      ruleVersion: String(event.ruleVersion || event.rule_version || ""),
    })),
  };
}

export async function reviewEvent(eventId: number, reviewed = true) {
  return request<any>(`/events/${eventId}/review`, {
    method: "POST",
    body: JSON.stringify({ reviewed }),
  });
}

export async function getSearchFaces(params: Record<string, string>) {
  const query = new URLSearchParams(params).toString();
  return request<any>(`/search/faces${query ? `?${query}` : ""}`);
}

export async function getVideoOverlay(
  videoFileId: number,
  params: {
    mode: "face" | "body" | "event";
    appearanceId?: number;
    eventId?: number;
    startOffsetSec?: number;
    endOffsetSec?: number;
    scope?: "appearance" | "video";
  },
) {
  const query = new URLSearchParams({ mode: params.mode });
  if (params.appearanceId) query.set("appearance_id", String(params.appearanceId));
  if (params.eventId) query.set("event_id", String(params.eventId));
  if (params.startOffsetSec !== undefined) query.set("start_offset_sec", String(params.startOffsetSec));
  if (params.endOffsetSec !== undefined) query.set("end_offset_sec", String(params.endOffsetSec));
  if (params.scope) query.set("scope", params.scope);
  return request<any>(`/videos/${videoFileId}/overlay?${query.toString()}`);
}

export async function getBodies(category?: string) {
  const q = category ? `?category=${category}` : "";
  const data = await request<any[]>(`/bodies${q}`);
  if (!Array.isArray(data)) return [];
  return data;
}

export async function updateBody(
  bodyId: number,
  payload: { label: string; category: string },
) {
  return request<any>(`/bodies/${bodyId}`, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export async function mergeBodies(payload: {
  bodyIds: number[];
  targetId?: number;
  targetLabel: string;
}) {
  return request<any>("/bodies/merge", {
    method: "POST",
    body: JSON.stringify({
      body_ids: payload.bodyIds,
      target_id: payload.targetId,
      target_label: payload.targetLabel,
    }),
  });
}

export async function getBodyChart(bodyId: number) {
  const data = await request<any[]>(`/bodies/${bodyId}/chart`);
  return Array.isArray(data) ? data : [];
}

export async function getBodyDetections(bodyId: number) {
  const data = await request<any[]>(`/bodies/${bodyId}/detections`);
  return Array.isArray(data) ? data : [];
}

export async function linkBodyToFace(bodyId: number, personId: number) {
  return request<any>(`/bodies/${bodyId}/link-face`, {
    method: "POST",
    body: JSON.stringify({ person_id: personId }),
  });
}

export async function unlinkBodyFromFace(bodyId: number) {
  return request<any>(`/bodies/${bodyId}/unlink-face`, {
    method: "POST",
    body: "{}",
  });
}

export async function getSearchBodies(params: Record<string, string>) {
  const query = new URLSearchParams(params).toString();
  return request<any>(`/search/bodies${query ? `?${query}` : ""}`);
}

export async function getSummaries(date: string) {
  const data = await request<any[]>(`/summaries?date=${date}`);
  if (!Array.isArray(data)) return [];
  return data.map((summary) => ({
    ...summary,
    content: parseSummaryContent(summary.content),
  }));
}

export async function getTimeline() {
  const data = await request<any[]>("/system/timeline");
  return Array.isArray(data) ? data : [];
}

export async function getPersonChart(personId: number) {
  const data = await request<any[]>(`/persons/${personId}/chart`);
  return Array.isArray(data) ? data : [];
}

export async function updatePerson(
  personId: number,
  payload: { label: string; category: string },
) {
  return request<any>(`/persons/${personId}`, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export async function mergePersons(payload: {
  personIds: number[];
  targetId?: number;
  targetLabel: string;
}) {
  return request<any>("/persons/merge", {
    method: "POST",
    body: JSON.stringify({
      person_ids: payload.personIds,
      target_id: payload.targetId,
      target_label: payload.targetLabel,
    }),
  });
}

export async function getSettings() {
  return request<any>("/settings");
}

export async function getGPUDevices() {
  return request<any>("/system/gpu-devices");
}

export async function deleteCamera(cameraId: number) {
  return request<any>(`/system/cameras/${cameraId}`, {
    method: "DELETE",
  });
}

export async function getTasks(params: Record<string, string> = {}) {
  const query = new URLSearchParams(params).toString();
  const data = await request<any>(`/tasks${query ? `?${query}` : ""}`);
  if (Array.isArray(data)) {
    return {
      items: data,
      total: data.length,
      limit: Number(params.limit || data.length || 0),
      offset: Number(params.offset || 0),
    };
  }
  return {
    items: Array.isArray(data.items) ? data.items : [],
    total: Number(data.total || 0),
    limit: Number(data.limit || params.limit || 50),
    offset: Number(data.offset || params.offset || 0),
  };
}

export async function getTaskSummaries(params: Record<string, string> = {}) {
  const query = new URLSearchParams(params).toString();
  const data = await request<any>(`/tasks/summary${query ? `?${query}` : ""}`);
  return {
    items: Array.isArray(data.items) ? data.items : [],
    total: Number(data.total || 0),
    limit: Number(data.limit || params.limit || 50),
    offset: Number(data.offset || params.offset || 0),
  };
}

export async function rerunTask(taskId: number) {
  return request<any>(`/tasks/${taskId}/rerun`, {
    method: "POST",
    body: "{}",
  });
}

export async function reaggregateTask(taskId: number) {
  return request<any>(`/tasks/${taskId}/reaggregate`, {
    method: "POST",
    body: "{}",
  });
}

export async function batchRerunTasks(payload: { cameraIds: number[]; dates: string[] }) {
  return request<any>("/tasks/batch/rerun", {
    method: "POST",
    body: JSON.stringify({ camera_ids: payload.cameraIds, dates: payload.dates }),
  });
}

export async function batchReaggregateTasks(payload: { cameraIds: number[]; dates: string[] }) {
  return request<any>("/tasks/batch/reaggregate", {
    method: "POST",
    body: JSON.stringify({ camera_ids: payload.cameraIds, dates: payload.dates }),
  });
}

export async function saveSettings(settings: Record<string, unknown>) {
  return request<any>("/settings", {
    method: "PUT",
    body: JSON.stringify(settings),
  });
}

export async function validateVideoRootPath(path: string) {
  return request<{ valid: boolean; error?: string }>("/system/validate-path", {
    method: "POST",
    body: JSON.stringify({ path }),
  });
}

export async function getScanCandidates() {
  return request<any>("/system/scan-candidates");
}

export async function rescanVideos(payload: Record<string, unknown>) {
  return request<any>("/system/rescan", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export async function startWatch() {
  return request<any>("/system/watch/start", { method: "POST", body: "{}" });
}

export async function stopWatch() {
  return request<any>("/system/watch/stop", { method: "POST", body: "{}" });
}

export async function getWatchStatus() {
  return request<any>("/system/watch/status");
}
