// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router-dom";

import Dashboard from "./Dashboard";

const apiMocks = vi.hoisted(() => ({
  getCameras: vi.fn().mockResolvedValue([{ id: 1, name: "正常-客厅摄像头2", enabled: true }]),
  getEvents: vi.fn().mockResolvedValue([
    {
      id: 7,
      cameraName: "正常-客厅摄像头2",
      eventType: "fall",
      severity: "medium",
      startTime: "2026-06-15T03:34:00Z",
      endTime: "2026-06-15T03:34:02Z",
      personLabels: [],
      confidence: 0.65,
      snapshotUrl: "",
      reviewed: false,
    },
  ]),
  getSearchFaces: vi.fn().mockResolvedValue({
    results: [
      {
        id: 21,
        appearanceId: 21,
        videoFileId: 11,
        cameraName: "正常-客厅摄像头2",
        timestamp: "2026-06-15T03:35:00Z",
        startTime: "2026-06-15T03:35:00Z",
        endTime: "2026-06-15T03:35:12Z",
        fileName: "face.mp4",
        frameOffsetSec: 120,
        startOffsetSec: 120,
        endOffsetSec: 132,
        durationSec: 12,
        detectionCount: 8,
        confidence: 0.91,
        thumbnailUrl: "/api/thumbnails?path=face.jpg",
        identityLabel: "阿姨",
        identityType: "face",
      },
    ],
  }),
  getSearchBodies: vi.fn().mockResolvedValue({
    results: [
      {
        id: 31,
        appearanceId: 31,
        videoFileId: 12,
        cameraName: "山东老家天井2",
        timestamp: "2026-06-15T03:33:00Z",
        startTime: "2026-06-15T03:33:00Z",
        endTime: "2026-06-15T03:33:20Z",
        fileName: "body.mp4",
        frameOffsetSec: 80,
        startOffsetSec: 80,
        endOffsetSec: 100,
        durationSec: 20,
        detectionCount: 10,
        confidence: 0.86,
        thumbnailUrl: "/api/thumbnails?path=body.jpg",
        identityLabel: "Body-31",
        identityType: "body",
      },
    ],
  }),
  getInferenceStatus: vi.fn().mockResolvedValue({ gpu: true, mode: "coreml" }),
  getSystemStatus: vi.fn().mockResolvedValue({
    cpuUtilization: 18.4,
    gpuUtilization: 0,
    gpuMemoryUsed: 0,
    gpuMemoryTotal: 0,
    gpuStatsAvailable: false,
    gpuStatsNote: "当前 Apple Silicon / CoreML 路径未暴露实时 GPU 与显存指标",
    camerasTotal: 1,
    camerasAnalyzing: 0,
    totalVideosIndexed: 15,
    totalFaceAppearances: 2,
    totalFacesDetected: 113,
    totalEvents: 1,
    queueLength: 0,
    storageUsed: "0 GB",
    storageTotal: "10 GB",
  }),
  getTimeline: vi.fn().mockResolvedValue([]),
  reviewEvent: vi.fn().mockResolvedValue({ status: "ok" }),
  toThumbnailUrl: vi.fn((path?: string) => path || ""),
}));

vi.mock("../lib/api", () => ({
  getCameras: apiMocks.getCameras,
  getEvents: apiMocks.getEvents,
  getSearchFaces: apiMocks.getSearchFaces,
  getSearchBodies: apiMocks.getSearchBodies,
  getInferenceStatus: apiMocks.getInferenceStatus,
  getSystemStatus: apiMocks.getSystemStatus,
  getTimeline: apiMocks.getTimeline,
  reviewEvent: apiMocks.reviewEvent,
  toThumbnailUrl: apiMocks.toThumbnailUrl,
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

describe("Dashboard", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("renders the shell immediately and fills sections asynchronously", async () => {
    const statusDeferred = deferred<any>();
    const eventsDeferred = deferred<any[]>();
    const timelineDeferred = deferred<any[]>();
    const camerasDeferred = deferred<any[]>();
    const inferenceDeferred = deferred<any>();
    const facesDeferred = deferred<any>();
    const bodiesDeferred = deferred<any>();

    apiMocks.getSystemStatus.mockReturnValueOnce(statusDeferred.promise);
    apiMocks.getEvents.mockReturnValueOnce(eventsDeferred.promise);
    apiMocks.getTimeline.mockReturnValueOnce(timelineDeferred.promise);
    apiMocks.getCameras.mockReturnValueOnce(camerasDeferred.promise);
    apiMocks.getInferenceStatus.mockReturnValueOnce(inferenceDeferred.promise);
    apiMocks.getSearchFaces.mockReturnValueOnce(facesDeferred.promise);
    apiMocks.getSearchBodies.mockReturnValueOnce(bodiesDeferred.promise);

    render(
      <MemoryRouter>
        <Dashboard />
      </MemoryRouter>,
    );

    expect(screen.getByText("系统仪表盘")).toBeTruthy();
    expect(screen.getAllByText("加载中").length).toBeGreaterThan(0);
    expect(screen.getByText("推理后端状态加载中...")).toBeTruthy();
    expect(screen.getByText("时间线加载中...")).toBeTruthy();
    expect(screen.getByText("摄像头状态加载中...")).toBeTruthy();
    expect(screen.getByText("最近活动加载中...")).toBeTruthy();

    statusDeferred.resolve({
      cpuUtilization: 18.4,
      gpuUtilization: 0,
      gpuMemoryUsed: 0,
      gpuMemoryTotal: 0,
      gpuStatsAvailable: false,
      gpuStatsNote: "当前 Apple Silicon / CoreML 路径未暴露实时 GPU 与显存指标",
      camerasTotal: 1,
      camerasAnalyzing: 0,
      totalVideosIndexed: 15,
      totalFaceAppearances: 2,
      totalFacesDetected: 113,
      totalEvents: 1,
      queueLength: 0,
      storageUsed: "0 GB",
      storageTotal: "10 GB",
    });
    inferenceDeferred.resolve({ gpu: true, mode: "coreml" });
    timelineDeferred.resolve([]);
    camerasDeferred.resolve([{ id: 1, name: "正常-客厅摄像头2", enabled: true }]);
    eventsDeferred.resolve([]);
    facesDeferred.resolve({ results: [] });
    bodiesDeferred.resolve({ results: [] });

    await waitFor(() => {
      expect(screen.getByText("18.4%")).toBeTruthy();
    });
  });

  it("renders CPU and truthful GPU availability text", async () => {
    render(
      <MemoryRouter>
        <Dashboard />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("CPU 使用率")).toBeTruthy();
    });
    expect(screen.getByText("18.4%")).toBeTruthy();
    expect(screen.getByText("GPU 使用率")).toBeTruthy();
    expect(screen.getByText("不可用")).toBeTruthy();
  });

  it("marks recent events as reviewed through the API", async () => {
    render(
      <MemoryRouter initialEntries={["/"]}>
        <Routes>
          <Route path="/" element={<Dashboard />} />
          <Route path="/events" element={<div>事件记录</div>} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("跌倒/躺倒")).toBeTruthy();
    });
    fireEvent.click(screen.getByLabelText("标为已查看 跌倒/躺倒"));

    await waitFor(() => {
      expect(apiMocks.reviewEvent).toHaveBeenCalledWith(7, true);
    });
  });

  it("opens the real events page from dashboard actions", async () => {
    render(
      <MemoryRouter initialEntries={["/"]}>
        <Routes>
          <Route path="/" element={<Dashboard />} />
          <Route path="/events" element={<div>事件记录</div>} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("查看全部危险事件")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("查看全部危险事件"));

    await waitFor(() => {
      expect(screen.getByText("事件记录")).toBeTruthy();
    });
  });

  it("renders recent face, body, and event activity together", async () => {
    render(
      <MemoryRouter>
        <Dashboard />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("最近活动")).toBeTruthy();
    });

    expect(screen.getByText("阿姨")).toBeTruthy();
    expect(screen.getByText("Body-31")).toBeTruthy();
    expect(screen.getByText("跌倒/躺倒")).toBeTruthy();
    expect(screen.getByText("人脸")).toBeTruthy();
    expect(screen.getByText("人形")).toBeTruthy();
    expect(screen.getByText("3 个活动未查看")).toBeTruthy();
    expect(screen.queryByText("危险事件未查看")).toBeNull();
  });

  it("marks face and body recent activities as reviewed in the dashboard list", async () => {
    render(
      <MemoryRouter>
        <Dashboard />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("3 个活动未查看")).toBeTruthy();
    });

    const reviewButtons = screen.getAllByText("标为已查看");
    expect(reviewButtons.length).toBeGreaterThanOrEqual(3);

    fireEvent.click(reviewButtons[0]);

    await waitFor(() => {
      expect(screen.getByText("2 个活动未查看")).toBeTruthy();
    });
    expect(screen.getByText("已查看")).toBeTruthy();
  });
});
