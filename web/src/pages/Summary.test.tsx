// @vitest-environment jsdom

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import SummaryPage from "./Summary";

const apiMocks = vi.hoisted(() => ({
  getSummaries: vi.fn(),
  getCameras: vi.fn(),
}));

vi.mock("../lib/api", () => ({
  getSummaries: apiMocks.getSummaries,
  getCameras: apiMocks.getCameras,
}));

describe("SummaryPage", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("renders structured summary stats instead of raw JSON", async () => {
    apiMocks.getCameras.mockResolvedValue([
      { id: 33, name: "正常-客厅摄像头2", enabled: true },
    ]);
    apiMocks.getSummaries.mockResolvedValue([
      {
        id: 1,
        date: "2026-06-14",
        cameraId: 33,
        generatedAt: "2026-06-15T08:00:00Z",
        content: {
          status: "ready",
          statusMessage: "已生成真实摘要",
          persons: [
            {
              label: "正正",
              category: "unknown",
              appearances: 31,
              timeRanges: ["19:33:41~19:34:54"],
            },
          ],
          faceAppearanceCount: 2,
          bodyAppearanceCount: 5,
          eventCount: 1,
          eventTypeCounts: { fall: 1 },
          activityCount: 344,
          activityPercent: 0.39,
        },
      },
    ]);

    render(<SummaryPage />);

    await waitFor(() => {
      expect(screen.getByText("正常-客厅摄像头2")).toBeTruthy();
    });

    expect(screen.getByText("人脸出现")).toBeTruthy();
    expect(screen.getByText("人形出现")).toBeTruthy();
    expect(screen.getByText("危险事件")).toBeTruthy();
    expect(screen.getByText("活动帧数")).toBeTruthy();
    expect(screen.getByText("跌倒/躺倒")).toBeTruthy();
    expect(screen.getByText("正正")).toBeTruthy();
  });

  it("explains when no summaries have been generated for the selected day", async () => {
    apiMocks.getCameras.mockResolvedValue([]);
    apiMocks.getSummaries.mockResolvedValue([]);

    render(<SummaryPage />);

    await waitFor(() => {
      expect(
        screen.getByText("当前日期暂无摘要记录，可能尚未生成或当天没有可分析录像"),
      ).toBeTruthy();
    });
  });
});
