export interface IdentityCategory {
  value: string;
  label: string;
  builtin: boolean;
}

export interface Camera {
  id: number;
  name: string;
  enabled: boolean;
  status: "online" | "offline" | "analyzing";
  dangerZones: DangerZone[];
}

export interface DangerZone {
  name: string;
  polygon: [number, number][];
}

export interface Person {
  id: number;
  label: string;
  category: string;
  thumbnailUrl: string;
  faceCount: number;
  firstSeen: string;
  lastSeen: string;
  isMerged: boolean;
}

export interface BodyIdentity {
  id: number;
  label: string;
  category: string;
  thumbnailPath: string;
  appearanceCount: number;
  linkedFacePersonId?: number | null;
  linkedFaceLabel?: string;
  linkStatus: "unlinked" | "suggested" | "confirmed";
  isMerged: boolean;
  createdAt: string;
}

export interface DetectionResult {
  id: number;
  appearanceId?: number;
  rawDetectionId?: number;
  videoFileId?: number;
  cameraId?: number;
  cameraName: string;
  timestamp: string;
  startTime?: string;
  endTime?: string;
  videoFile?: string;
  fileName?: string;
  frameOffsetSec: number;
  startOffsetSec?: number;
  endOffsetSec?: number;
  durationSec?: number;
  detectionCount?: number;
  confidence: number;
  thumbnailUrl: string;
  bbox?: [number, number, number, number];
  personId?: number;
  personLabel?: string;
  identityLabel?: string;
  identityType?: "face" | "body" | "event";
  clusteredIdentityId?: number | null;
  clusteredIdentityLabel?: string;
  linkedFacePersonId?: number | null;
  linkedFaceLabel?: string;
  status?: string;
  raw?: boolean;
  eventId?: number;
  eventType?: EventType;
  severity?: "low" | "medium" | "high";
  reviewed?: boolean;
  personLabels?: string[];
}

export interface VideoFile {
  id: number;
  cameraName: string;
  filePath: string;
  startTime: string;
  endTime: string;
  durationSec: number;
}

export interface EventItem {
  id: number;
  cameraId?: number;
  cameraName: string;
  eventType: EventType;
  severity: "low" | "medium" | "high";
  startTime: string;
  endTime: string;
  personLabels: string[];
  confidence: number;
  snapshotUrl: string;
  reviewed: boolean;
  videoFileId?: number;
  fileName?: string;
  frameOffsetSec?: number;
  startOffsetSec?: number;
  endOffsetSec?: number;
  evidenceJson?: string;
  reviewStatus?: string;
  ruleVersion?: string;
}

export interface VideoOverlayBox {
  detectionId: number;
  type: "face" | "body" | "event-person" | string;
  label: string;
  confidence: number;
  bbox: [number, number, number, number];
}

export interface VideoOverlayFrame {
  frameOffsetSec: number;
  timestamp: string;
  boxes: VideoOverlayBox[];
}

export interface VideoOverlayTimeline {
  videoFileId: number;
  mode: "face" | "body" | "event" | string;
  sourceId: number;
  coordinateWidth?: number;
  coordinateHeight?: number;
  frames: VideoOverlayFrame[];
}

export type EventType =
  | "danger_zone"
  | "climbing"
  | "fall"
  | "still"
  | "child_alone"
  | "stranger_near_child";

export const EVENT_TYPE_LABELS: Record<EventType, string> = {
  danger_zone: "危险区域进入",
  climbing: "攀爬",
  fall: "跌倒/躺倒",
  still: "长时间静止",
  child_alone: "孩子独自出现",
  stranger_near_child: "陌生人靠近孩子",
};

export interface SummaryPerson {
  label: string;
  category: string;
  appearances: number;
  timeRanges: string[];
}

export interface SummaryContent {
  status: "ready" | "empty";
  statusMessage: string;
  persons: SummaryPerson[];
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
}

export interface DailySummary {
  id: number;
  date: string;
  cameraId?: number | null;
  generatedAt: string;
  content: SummaryContent;
}

export interface SystemStatus {
  cpuUtilization: number;
  gpuUtilization: number;
  gpuMemoryUsed: number;
  gpuMemoryTotal: number;
  gpuStatsAvailable: boolean;
  gpuStatsNote: string;
  queueLength: number;
  camerasTotal: number;
  camerasAnalyzing: number;
  totalVideosIndexed: number;
  completedTasks: number;
  totalPersonDetections: number;
  totalPoseDetections: number;
  totalFacesDetected: number;
  totalFaceAppearances: number;
  totalBodyDetections: number;
  totalBodyAppearances: number;
  totalBodyIdentities: number;
  linkedBodyIdentities: number;
  totalEvents: number;
  dbSize: string;
  storageUsed: string;
  storageTotal: string;
  lastError: string | null;
  uptime: string;
}

export interface AnalysisTask {
  id: number;
  videoFileId: number;
  cameraId: number;
  cameraName: string;
  filePath: string;
  fileName: string;
  taskType: string;
  status: "pending" | "processing" | "done" | "error";
  priority: number;
  retryCount: number;
  errorMessage: string;
  createdAt: string;
  startedAt: string;
  completedAt: string;
}

export interface InferenceModelStatus {
  ready: boolean;
  gpu: boolean;
  mode: string;
  device: string;
  provider: string;
  error: string;
}

export interface InferenceStatus {
  ready: boolean;
  gpu: boolean;
  mode: string;
  models: Record<string, InferenceModelStatus>;
  error: string;
  uptime: number;
}

export interface TimelineEntry {
  hour: number;
  activity: number;
  events: number;
}

export const EVENT_TYPE_ICONS: Record<EventType, string> = {
  danger_zone: "TriangleAlert",
  climbing: "ArrowUp",
  fall: "Heart",
  still: "Pause",
  child_alone: "User",
  stranger_near_child: "Users",
};

export const SEVERITY_COLORS: Record<string, string> = {
  low: "#34d399",
  medium: "#fbbf24",
  high: "#f87171",
};
