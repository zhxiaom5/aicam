// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import SettingsPage from "./Settings";

const apiMocks = vi.hoisted(() => ({
  deleteCamera: vi.fn().mockResolvedValue({ status: "ok" }),
  getCameras: vi.fn().mockResolvedValue([]),
  saveSettings: vi.fn().mockResolvedValue({}),
}));

vi.mock("../lib/api", () => ({
  deleteCamera: apiMocks.deleteCamera,
  getCameras: apiMocks.getCameras,
  getGPUDevices: vi.fn().mockResolvedValue({
    recommendedBackend: "nvidia_cuda",
    recommendedDeviceId: "1",
    devices: [
      { id: "0", name: "NVIDIA GeForce RTX 2060", backend: "nvidia_cuda", memoryTotalMb: 6144 },
      { id: "1", name: "NVIDIA GeForce RTX 3060", backend: "nvidia_cuda", memoryTotalMb: 12288 },
    ],
  }),
  getInferenceStatus: vi.fn().mockResolvedValue({ gpu: true, mode: "coreml" }),
  getScanCandidates: vi.fn().mockResolvedValue({ videoRoots: [] }),
  getSettings: vi.fn().mockResolvedValue({
    fps: 1,
    frameExtractionMode: "fps",
    frameIntervalSec: 1,
    seekBatchSize: 4,
    summaryTime: "08:00",
    detectionConfidence: 0.5,
    faceConfidence: 0.65,
    faceMinClusterSamples: 5,
    faceClusterDistanceThreshold: 0.42,
    bodyConfidence: 0.45,
    bodyMinClusterSamples: 4,
    bodyClusterDistanceThreshold: 0.28,
    dangerZoneConfidence: 0.85,
    fallAspectRatioThreshold: 1.5,
    fallConfidence: 0.65,
    childAloneConfidence: 0.8,
    strangerNearChildDistanceRatio: 0.15,
    strangerNearChildConfidence: 0.7,
    inferenceBackendMode: "auto",
    inferenceGpuDeviceId: "",
    inferenceGpuDeviceName: "",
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
    expect(screen.getByText("危险事件识别设置")).toBeTruthy();
    expect(screen.getByText("危险区域进入置信度阈值")).toBeTruthy();
    expect(screen.getByText("跌倒/躺倒纵横比阈值")).toBeTruthy();
    expect(screen.getByText("陌生人靠近儿童距离比例阈值")).toBeTruthy();
    expect(screen.getByText("危险事件最少命中帧数")).toBeTruthy();
    expect(screen.getByText("跌倒/躺倒最短持续秒数")).toBeTruthy();
    expect(screen.getByText("身份分类管理")).toBeTruthy();
    expect(screen.getByText("推理后端")).toBeTruthy();
    expect(screen.getByDisplayValue("自动检测")).toBeTruthy();
    expect(screen.getByText(/推荐后端/)).toBeTruthy();
    expect(screen.getByDisplayValue("访客")).toBeTruthy();
    expect(screen.getByDisplayValue("按间隔解码抽帧")).toBeTruthy();
    expect(screen.getByText("按时间点 seek 抽帧")).toBeTruthy();
    expect(screen.getByText("seek 批大小")).toBeTruthy();
    expect(screen.getAllByDisplayValue("1").length).toBeGreaterThan(0);

    fireEvent.click(screen.getByText("保存设置"));

    await waitFor(() => {
      expect(apiMocks.saveSettings).toHaveBeenCalledWith(
        expect.objectContaining({
          frame_extraction_mode: "fps",
          frame_interval_sec: 1,
          seek_batch_size: 4,
          face_confidence: 0.65,
          face_min_cluster_samples: 5,
          face_cluster_distance_threshold: 0.42,
          body_confidence: 0.45,
          body_min_cluster_samples: 4,
          body_cluster_distance_threshold: 0.28,
          danger_zone_confidence: 0.85,
          fall_aspect_ratio_threshold: 1.5,
          fall_confidence: 0.65,
          child_alone_confidence: 0.8,
          stranger_near_child_distance_ratio: 0.15,
          stranger_near_child_confidence: 0.7,
          danger_min_event_frames: 2,
          danger_fall_min_duration_sec: 3,
          danger_zone_min_duration_sec: 1,
          danger_still_min_duration_sec: 60,
          inference_backend_mode: "auto",
          inference_gpu_device_id: "",
          identity_categories: expect.arrayContaining([
            expect.objectContaining({ value: "visitor", label: "访客", builtin: false }),
          ]),
        }),
      );
    });
  });

  it("deletes a camera only after confirming the AiCam-only cleanup warning", async () => {
    apiMocks.getCameras.mockResolvedValueOnce([
      { id: 9, rootId: 1, name: "客厅摄像头", enabled: true },
    ]);
    render(<SettingsPage />);

    await waitFor(() => {
      expect(screen.getByText("客厅摄像头")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("删除"));

    expect(screen.getByText("确认删除摄像头")).toBeTruthy();
    expect(screen.getByText(/不会删除录像目录中的真实视频文件/)).toBeTruthy();

    fireEvent.click(screen.getByText("确认删除"));

    await waitFor(() => {
      expect(apiMocks.deleteCamera).toHaveBeenCalledWith(9);
    });
    await waitFor(() => {
      expect(apiMocks.getCameras).toHaveBeenCalledTimes(2);
    });
  });

  it("shows the real delete error when camera removal fails", async () => {
    apiMocks.getCameras.mockResolvedValueOnce([
      { id: 10, rootId: 1, name: "正在分析摄像头", enabled: true },
    ]);
    apiMocks.deleteCamera.mockRejectedValueOnce(new Error("该摄像头正在分析中，稍后再删"));
    render(<SettingsPage />);

    await waitFor(() => {
      expect(screen.getByText("正在分析摄像头")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("删除"));
    fireEvent.click(screen.getByText("确认删除"));

    await waitFor(() => {
      expect(screen.getByText("该摄像头正在分析中，稍后再删")).toBeTruthy();
    });
  });
});
