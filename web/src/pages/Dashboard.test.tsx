// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes } from "react-router-dom";

import Dashboard from "./Dashboard";

const apiMocks = vi.hoisted(() => ({
  reviewEvent: vi.fn().mockResolvedValue({ status: "ok" }),
}));

vi.mock("../lib/api", () => ({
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
  reviewEvent: apiMocks.reviewEvent,
}));

describe("Dashboard", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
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
    fireEvent.click(screen.getByText("标为已查看"));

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
      expect(screen.getByText("查看全部事件")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("查看全部事件"));

    await waitFor(() => {
      expect(screen.getByText("事件记录")).toBeTruthy();
    });
  });
});
