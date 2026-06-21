// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import TasksPage from "./Tasks";

const apiMocks = vi.hoisted(() => ({
  getTasks: vi.fn(),
  rerunTask: vi.fn(),
  reaggregateTask: vi.fn(),
  batchRerunTasks: vi.fn(),
  batchReaggregateTasks: vi.fn(),
}));

vi.mock("../lib/api", () => ({
  getCameras: vi.fn().mockResolvedValue([{ id: 1, name: "客厅摄像头" }, { id: 2, name: "山东老家天井2" }]),
  getTasks: apiMocks.getTasks,
  getTaskSummaries: apiMocks.getTasks,
  rerunTask: apiMocks.rerunTask,
  reaggregateTask: apiMocks.reaggregateTask,
  batchRerunTasks: apiMocks.batchRerunTasks,
  batchReaggregateTasks: apiMocks.batchReaggregateTasks,
}));

function task(overrides: Record<string, any> = {}) {
  return {
    id: 1,
    videoFileId: 11,
    cameraId: 1,
    cameraName: "客厅摄像头",
    fileName: "demo.mp4",
    filePath: "/videos/demo.mp4",
    videoStartTime: "2026-06-16T04:55:12Z",
    status: "done",
    taskType: "analyze",
    createdAt: "2026-06-16 04:16:34",
    ...overrides,
  };
}

describe("TasksPage", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("renders performance details when task has performance payload", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [
        task({
          performance: {
            frames: 30,
            person_detections: 10,
            face_detections: 2,
            pose_detections: 8,
            events: 1,
            wall_seconds: 12.34,
            video_seconds_per_second: 2.5,
            slowest_stage: "sidecar_detect_ms",
            frame_p95_ms: 51.2,
          },
        }),
      ],
      total: 1,
      limit: 10,
      offset: 0,
    });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("总耗时 12.3s")).toBeTruthy();
    });
    expect(screen.getByText("速度 2.50x")).toBeTruthy();
    expect(screen.getByText("最慢 sidecar_detect_ms")).toBeTruthy();
    expect(screen.getByText("帧 30 · 人形 10 · 人脸 2 · 姿态 8 · 事件 1")).toBeTruthy();
  });

  it("renders performance details after API camelCase conversion", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [
        task({
          performance: {
            frames: 360,
            personDetections: 105,
            faceDetections: 118,
            poseDetections: 144,
            events: 5,
            wallSeconds: 188.178,
            videoSecondsPerSecond: 1.913,
            slowestStage: "ffmpeg_read_ms",
            frameP95Ms: 1121.766,
          },
        }),
      ],
      total: 1,
      limit: 10,
      offset: 0,
    });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("总耗时 188.2s")).toBeTruthy();
    });
    expect(screen.getByText("速度 1.91x")).toBeTruthy();
    expect(screen.getByText("最慢 ffmpeg_read_ms")).toBeTruthy();
    expect(screen.getByText("P95 1121.8ms")).toBeTruthy();
    expect(screen.getByText("帧 360 · 人形 105 · 人脸 118 · 姿态 144 · 事件 5")).toBeTruthy();
  });

  it("renders empty performance state for old tasks", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [task({ performance: undefined })],
      total: 1,
      limit: 10,
      offset: 0,
    });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("暂无性能数据")).toBeTruthy();
    });
  });

  it("requests paginated tasks and moves to the next page", async () => {
    apiMocks.getTasks
      .mockResolvedValueOnce({
        items: [task({ id: 10, fileName: "page-1.mp4" })],
        total: 220,
        limit: 200,
        offset: 0,
      })
      .mockResolvedValueOnce({
        items: [task({ id: 2, fileName: "page-2.mp4" })],
        total: 220,
        limit: 200,
        offset: 200,
      });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("page-1.mp4")).toBeTruthy();
    });
    expect(apiMocks.getTasks).toHaveBeenCalledWith({ limit: "200", offset: "0" });

    fireEvent.click(screen.getByText("下一页"));

    await waitFor(() => {
      expect(screen.getByText("page-2.mp4")).toBeTruthy();
    });
    expect(apiMocks.getTasks).toHaveBeenLastCalledWith({ limit: "200", offset: "200" });
  });

  it("reruns a task from the row action and refreshes the page", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [task({ id: 9, fileName: "rerun.mp4" })],
      total: 1,
      limit: 10,
      offset: 0,
    });
    apiMocks.rerunTask.mockResolvedValue({ status: "ok", taskId: 99 });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("rerun.mp4")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("重新检测"));

    await waitFor(() => {
      expect(apiMocks.rerunTask).toHaveBeenCalledWith(9);
    });
    expect(apiMocks.getTasks).toHaveBeenCalledTimes(2);
  });

  it("reaggregates a task from the row action and refreshes the page", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [task({ id: 9, fileName: "reaggregate.mp4" })],
      total: 1,
      limit: 10,
      offset: 0,
    });
    apiMocks.reaggregateTask.mockResolvedValue({ status: "ok", videoFileId: 21 });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("reaggregate.mp4")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("重新聚合"));

    await waitFor(() => {
      expect(apiMocks.reaggregateTask).toHaveBeenCalledWith(9);
    });
    expect(apiMocks.getTasks).toHaveBeenCalledTimes(2);
  });

  it("filters tasks by date", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [task({ id: 9, fileName: "dated.mp4" })],
      total: 1,
      limit: 10,
      offset: 0,
    });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("dated.mp4")).toBeTruthy();
    });
    fireEvent.change(screen.getByDisplayValue(""), { target: { value: "2026-06-16" } });

    await waitFor(() => {
      expect(apiMocks.getTasks).toHaveBeenLastCalledWith({ limit: "200", offset: "0", date: "2026-06-16" });
    });
  });

  it("supports explicit select all and clear selection", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [
        task({ id: 9, fileName: "a.mp4", videoStartTime: "2026-06-16T04:55:12Z" }),
        task({ id: 10, fileName: "b.mp4", videoStartTime: "2026-06-15T20:16:58Z" }),
      ],
      total: 2,
      limit: 10,
      offset: 0,
    });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("a.mp4")).toBeTruthy();
    });

    fireEvent.click(screen.getByText("全部勾选"));
    await waitFor(() => {
      expect(screen.getByText("已勾选 2 个摄像头，归并为 1 个摄像头")).toBeTruthy();
    });

    fireEvent.click(screen.getByText("清空勾选"));
    await waitFor(() => {
      expect(screen.getByText("已勾选 0 个摄像头，归并为 0 个摄像头")).toBeTruthy();
    });
  });

  it("opens batch rerun dialog and submits selected cameras with dates", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [
        task({ id: 9, cameraId: 1, cameraName: "客厅摄像头", fileName: "a.mp4", videoStartTime: "2026-06-16T04:55:12Z" }),
        task({ id: 10, cameraId: 2, cameraName: "山东老家天井2", fileName: "b.mp4", videoStartTime: "2026-06-15T20:16:58Z" }),
      ],
      total: 2,
      limit: 10,
      offset: 0,
    });
    apiMocks.batchRerunTasks.mockResolvedValue({ status: "ok" });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("a.mp4")).toBeTruthy();
    });
    fireEvent.click(screen.getByLabelText("选择任务-9"));
    fireEvent.click(screen.getByLabelText("选择任务-10"));
    fireEvent.click(screen.getByText("批量重新检测 (2个摄像头)"));

    await waitFor(() => {
      expect(screen.getByText("批量重新检测")).toBeTruthy();
      expect(screen.getByText("2026-06-15")).toBeTruthy();
      expect(screen.getByText("2026-06-16")).toBeTruthy();
    });

    fireEvent.click(screen.getByText("2026-06-16"));
    fireEvent.click(screen.getByText("确认提交"));

    await waitFor(() => {
      expect(apiMocks.batchRerunTasks).toHaveBeenCalledWith({
        cameraIds: [1, 2],
        dates: ["2026-06-15", "2026-06-16"],
      });
    });
  });

  it("opens batch reaggregate dialog and submits selected cameras with dates", async () => {
    apiMocks.getTasks.mockResolvedValue({
      items: [
        task({ id: 9, cameraId: 1, fileName: "a.mp4", videoStartTime: "2026-06-16T04:55:12Z" }),
        task({ id: 10, cameraId: 1, fileName: "b.mp4", videoStartTime: "2026-06-15T20:16:58Z" }),
      ],
      total: 2,
      limit: 10,
      offset: 0,
    });
    apiMocks.batchReaggregateTasks.mockResolvedValue({ status: "ok" });

    render(<TasksPage />);

    await waitFor(() => {
      expect(screen.getByText("a.mp4")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("全部勾选"));
    fireEvent.click(screen.getByText("批量重新聚合 (1个摄像头)"));

    await waitFor(() => {
      expect(screen.getByText("批量重新聚合")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("确认提交"));

    await waitFor(() => {
      expect(apiMocks.batchReaggregateTasks).toHaveBeenCalledWith({
        cameraIds: [1],
        dates: ["2026-06-15"],
      });
    });
  });
});
