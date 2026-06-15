// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import SettingsPage from "./Settings";

const apiMocks = vi.hoisted(() => ({
  saveSettings: vi.fn().mockResolvedValue({}),
}));

vi.mock("../lib/api", () => ({
  getCameras: vi.fn().mockResolvedValue([]),
  getInferenceStatus: vi.fn().mockResolvedValue({ gpu: true, mode: "coreml" }),
  getScanCandidates: vi.fn().mockResolvedValue({ videoRoots: [] }),
  getSettings: vi.fn().mockResolvedValue({
    fps: 1,
    summaryTime: "08:00",
    detectionConfidence: 0.5,
    faceConfidence: 0.65,
    faceMinClusterSamples: 5,
    faceClusterDistanceThreshold: 0.42,
    bodyConfidence: 0.45,
    bodyMinClusterSamples: 4,
    bodyClusterDistanceThreshold: 0.28,
    identityCategories: [
      { value: "child", label: "孩子", builtin: true },
      { value: "family", label: "家人", builtin: true },
      { value: "stranger", label: "陌生人", builtin: true },
      { value: "unknown", label: "未分类", builtin: true },
      { value: "visitor", label: "访客", builtin: false },
    ],
    maxGpuWorkers: 1,
    retentionDays: 90,
    thumbnailRetention: 30,
    videoRoots: [],
  }),
  getWatchStatus: vi.fn().mockResolvedValue({}),
  rescanVideos: vi.fn(),
  saveSettings: apiMocks.saveSettings,
  startWatch: vi.fn(),
  stopWatch: vi.fn(),
  validateVideoRootPath: vi.fn(),
}));

describe("SettingsPage", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("renders face recognition controls and saves them", async () => {
    render(<SettingsPage />);

    await waitFor(() => {
      expect(screen.getByText("人脸识别设置")).toBeTruthy();
    });
    expect(screen.getByText("识别人脸的置信度阈值")).toBeTruthy();
    expect(screen.getByText("生成身份的最少样本数")).toBeTruthy();
    expect(screen.getByText("生成人脸身份的相似度差异阈值")).toBeTruthy();
    expect(screen.getByText("人形识别设置")).toBeTruthy();
    expect(screen.getByText("识别人形的置信度阈值")).toBeTruthy();
    expect(screen.getByText("生成人形身份的最少样本数")).toBeTruthy();
    expect(screen.getByText("生成人形身份的相似度差异阈值")).toBeTruthy();
    expect(screen.getByText("身份分类管理")).toBeTruthy();
    expect(screen.getByDisplayValue("访客")).toBeTruthy();

    fireEvent.click(screen.getByText("保存设置"));

    await waitFor(() => {
      expect(apiMocks.saveSettings).toHaveBeenCalledWith(
        expect.objectContaining({
          face_confidence: 0.65,
          face_min_cluster_samples: 5,
          face_cluster_distance_threshold: 0.42,
          body_confidence: 0.45,
          body_min_cluster_samples: 4,
          body_cluster_distance_threshold: 0.28,
          identity_categories: expect.arrayContaining([
            expect.objectContaining({ value: "visitor", label: "访客", builtin: false }),
          ]),
        }),
      );
    });
  });
});
