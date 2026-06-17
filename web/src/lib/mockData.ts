import type {
  Camera,
  Person,
  DetectionResult,
  EventItem,
  EventType,
  DailySummary,
  SystemStatus,
  TimelineEntry,
} from "./types";

const now = new Date();
const today = now.toISOString().slice(0, 10);

export const mockCameras: Camera[] = [
  {
    id: 1,
    name: "客厅",
    enabled: true,
    status: "online",
    dangerZones: [
      {
        name: "阳台入口",
        polygon: [
          [420, 180],
          [620, 180],
          [620, 420],
          [420, 420],
        ],
      },
      {
        name: "楼梯口",
        polygon: [
          [80, 200],
          [200, 200],
          [200, 380],
          [80, 380],
        ],
      },
    ],
  },
  {
    id: 2,
    name: "儿童房",
    enabled: true,
    status: "analyzing",
    dangerZones: [
      {
        name: "窗台",
        polygon: [
          [300, 50],
          [500, 50],
          [500, 160],
          [300, 160],
        ],
      },
    ],
  },
  {
    id: 3,
    name: "厨房",
    enabled: true,
    status: "online",
    dangerZones: [
      {
        name: "燃气灶区域",
        polygon: [
          [250, 300],
          [420, 300],
          [420, 420],
          [250, 420],
        ],
      },
    ],
  },
  { id: 4, name: "车库", enabled: false, status: "offline", dangerZones: [] },
];

export const mockPersons: Person[] = [
  {
    id: 1,
    label: "小豆",
    category: "child",
    thumbnailUrl: "/thumbnails/child_a.png",
    faceCount: 342,
    firstSeen: "2026-06-01T08:12:00",
    lastSeen: "2026-06-08T20:30:00",
    isMerged: false,
  },
  {
    id: 2,
    label: "妈妈",
    category: "family",
    thumbnailUrl: "/thumbnails/mom.png",
    faceCount: 187,
    firstSeen: "2026-06-01T07:00:00",
    lastSeen: "2026-06-08T22:00:00",
    isMerged: false,
  },
  {
    id: 3,
    label: "爸爸",
    category: "family",
    thumbnailUrl: "/thumbnails/dad.png",
    faceCount: 156,
    firstSeen: "2026-06-01T18:00:00",
    lastSeen: "2026-06-08T23:00:00",
    isMerged: false,
  },
  {
    id: 4,
    label: "陌生人-001",
    category: "stranger",
    thumbnailUrl: "/thumbnails/stranger_1.png",
    faceCount: 3,
    firstSeen: "2026-06-05T14:30:00",
    lastSeen: "2026-06-05T14:32:00",
    isMerged: false,
  },
  {
    id: 5,
    label: "陌生人-002",
    category: "stranger",
    thumbnailUrl: "/thumbnails/stranger_2.png",
    faceCount: 1,
    firstSeen: "2026-06-07T10:15:00",
    lastSeen: "2026-06-07T10:15:00",
    isMerged: false,
  },
  {
    id: 6,
    label: "外婆",
    category: "family",
    thumbnailUrl: "/thumbnails/grandma.png",
    faceCount: 45,
    firstSeen: "2026-06-03T09:00:00",
    lastSeen: "2026-06-07T17:00:00",
    isMerged: true,
  },
  {
    id: 7,
    label: "unknown-003",
    category: "unknown",
    thumbnailUrl: "/thumbnails/unk_3.png",
    faceCount: 8,
    firstSeen: "2026-06-08T12:00:00",
    lastSeen: "2026-06-08T12:05:00",
    isMerged: false,
  },
  {
    id: 8,
    label: "unknown-004",
    category: "unknown",
    thumbnailUrl: "/thumbnails/unk_4.png",
    faceCount: 5,
    firstSeen: "2026-06-08T16:00:00",
    lastSeen: "2026-06-08T16:02:00",
    isMerged: false,
  },
];

function timeAgo(hoursAgo: number, minsOffset = 0): string {
  const d = new Date(now);
  d.setHours(d.getHours() - hoursAgo, d.getMinutes() - minsOffset, 0, 0);
  return d.toISOString().slice(0, 19);
}

export const mockDetections: DetectionResult[] = Array.from(
  { length: 48 },
  (_, i) => ({
    id: i + 1,
    cameraName: mockCameras[i % 4].name,
    timestamp: timeAgo(i * 2, Math.floor(Math.random() * 30)),
    frameOffsetSec: Math.floor(Math.random() * 3600),
    confidence: 0.75 + Math.random() * 0.24,
    thumbnailUrl: `/thumbnails/det_${(i % 12) + 1}.jpg`,
    personId: (i % 8) + 1,
    personLabel: mockPersons[i % 8].label,
  }),
);

export const mockEvents: EventItem[] = [
  {
    id: 1,
    cameraName: "儿童房",
    eventType: "climbing",
    severity: "high",
    startTime: "2026-06-08T09:15:00",
    endTime: "2026-06-08T09:18:00",
    personLabels: ["小豆"],
    confidence: 0.87,
    snapshotUrl: "/snapshots/evt_1.jpg",
    reviewed: false,
  },
  {
    id: 2,
    cameraName: "客厅",
    eventType: "danger_zone",
    severity: "high",
    startTime: "2026-06-08T10:30:00",
    endTime: "2026-06-08T10:30:30",
    personLabels: ["小豆"],
    confidence: 0.92,
    snapshotUrl: "/snapshots/evt_2.jpg",
    reviewed: false,
  },
  {
    id: 3,
    cameraName: "客厅",
    eventType: "stranger_near_child",
    severity: "medium",
    startTime: "2026-06-07T14:32:00",
    endTime: "2026-06-07T14:33:00",
    personLabels: ["小豆", "陌生人-001"],
    confidence: 0.78,
    snapshotUrl: "/snapshots/evt_3.jpg",
    reviewed: true,
  },
  {
    id: 4,
    cameraName: "儿童房",
    eventType: "fall",
    severity: "medium",
    startTime: "2026-06-08T15:00:00",
    endTime: "2026-06-08T15:00:15",
    personLabels: ["小豆"],
    confidence: 0.65,
    snapshotUrl: "/snapshots/evt_4.jpg",
    reviewed: false,
  },
  {
    id: 5,
    cameraName: "客厅",
    eventType: "child_alone",
    severity: "low",
    startTime: "2026-06-08T08:00:00",
    endTime: "2026-06-08T08:45:00",
    personLabels: ["小豆"],
    confidence: 0.95,
    snapshotUrl: "/snapshots/evt_5.jpg",
    reviewed: false,
  },
  {
    id: 6,
    cameraName: "厨房",
    eventType: "danger_zone",
    severity: "medium",
    startTime: "2026-06-07T18:00:00",
    endTime: "2026-06-07T18:00:10",
    personLabels: ["小豆"],
    confidence: 0.88,
    snapshotUrl: "/snapshots/evt_6.jpg",
    reviewed: true,
  },
  {
    id: 7,
    cameraName: "儿童房",
    eventType: "still",
    severity: "low",
    startTime: "2026-06-08T13:00:00",
    endTime: "2026-06-08T13:35:00",
    personLabels: ["小豆"],
    confidence: 0.82,
    snapshotUrl: "/snapshots/evt_7.jpg",
    reviewed: false,
  },
  {
    id: 8,
    cameraName: "客厅",
    eventType: "climbing",
    severity: "medium",
    startTime: "2026-06-06T16:00:00",
    endTime: "2026-06-06T16:02:00",
    personLabels: ["小豆"],
    confidence: 0.72,
    snapshotUrl: "/snapshots/evt_8.jpg",
    reviewed: true,
  },
];

const randomEventType = (): EventType =>
  [
    "danger_zone",
    "climbing",
    "fall",
    "still",
    "child_alone",
    "stranger_near_child",
  ][Math.floor(Math.random() * 6)] as EventType;

export const mockTimeline: TimelineEntry[] = Array.from(
  { length: 24 },
  (_, i) => ({
    hour: i,
    activity: Math.floor(Math.random() * 80) + (i >= 8 && i <= 22 ? 20 : 0),
    events: Math.floor(Math.random() * (i >= 8 && i <= 22 ? 5 : 1)),
  }),
);

export const mockSystemStatus: SystemStatus = {
  cpuUtilization: 31.4,
  gpuUtilization: 23,
  gpuMemoryUsed: 1.8,
  gpuMemoryTotal: 6,
  gpuStatsAvailable: true,
  gpuStatsNote: "",
  queueLength: 12,
  camerasTotal: 4,
  camerasAnalyzing: 1,
  totalVideosIndexed: 347,
  completedTasks: 335,
  totalPersonDetections: 2804,
  totalPoseDetections: 2631,
  totalFacesDetected: 1263,
  totalFaceAppearances: 128,
  totalBodyDetections: 2198,
  totalBodyAppearances: 146,
  totalBodyIdentities: 94,
  linkedBodyIdentities: 18,
  totalEvents: 48,
  dbSize: "156 MB",
  storageUsed: "4.2 GB",
  storageTotal: "10 GB",
  lastError: null,
  uptime: "2天 14小时 32分钟",
};

export function getRecentEvents(days = 7): EventItem[] {
  return mockEvents.map((e, i) => ({
    ...e,
    startTime: timeAgo(i * 8 + 2, 0),
  }));
}

export function getDailySummaries(): DailySummary[] {
  const days = ["2026-06-08", "2026-06-07", "2026-06-06", "2026-06-05"];
  return days.map((date, di) => ({
    id: di + 1,
    date,
    cameraId: mockCameras[0]?.id ?? 1,
    generatedAt: `${date}T08:00:00Z`,
    content: {
      status: "ready",
      statusMessage: "示例摘要",
      persons: mockPersons.slice(0, 3 + di).map((p) => ({
        label: p.label,
        category: p.category,
        appearances: 1 + di,
        timeRanges: [`${8 + di * 2}:00:00~${18 + di}:00:00`],
      })),
      faceAppearanceCount: 3 + di,
      bodyAppearanceCount: 5 + di,
      eventCount: Math.floor(Math.random() * 5) + 1,
      eventTypeCounts: { fall: 1 + di },
      activityCount: 30 + Math.floor(Math.random() * 50),
      activityPercent: 30 + Math.floor(Math.random() * 50),
      hourlyFaceAppearances: Array.from({ length: 24 }, (_, hour) => hour >= 8 && hour <= 20 ? Math.floor(Math.random() * 3) : 0),
      hourlyBodyAppearances: Array.from({ length: 24 }, (_, hour) => hour >= 8 && hour <= 20 ? Math.floor(Math.random() * 4) : 0),
      hourlyEvents: Array.from({ length: 24 }, (_, hour) => hour === 10 + di ? 1 + di : 0),
      hourlyActivity: Array.from({ length: 24 }, (_, hour) => hour >= 8 && hour <= 22 ? Math.floor(Math.random() * 8) : 0),
    },
  }));
}

export function generatePersonChartData(personId: number) {
  return Array.from({ length: 7 }, (_, i) => {
    const d = new Date(now);
    d.setDate(d.getDate() - (6 - i));
    return {
      date: d.toISOString().slice(0, 10),
      appearances: Math.floor(Math.random() * 40) + 5,
    };
  });
}

export function getFilteredDetections(
  personId?: number,
  cameraId?: number,
  dateFrom?: string,
  dateTo?: string,
): DetectionResult[] {
  let results = [...mockDetections];
  if (personId) results = results.filter((d) => d.personId === personId);
  if (cameraId)
    results = results.filter(
      (d) => d.cameraName === mockCameras.find((c) => c.id === cameraId)?.name,
    );
  if (dateFrom) results = results.filter((d) => d.timestamp >= dateFrom);
  if (dateTo)
    results = results.filter((d) => d.timestamp <= dateTo + "T23:59:59");
  return results;
}
