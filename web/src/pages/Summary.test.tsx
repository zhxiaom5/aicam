// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";

import SummaryPage from "./Summary";

function SearchRouteProbe() {
  const location = useLocation();
  return <div>{location.pathname + location.search}</div>;
}

const apiMocks = vi.hoisted(() => ({
  getSummaries: vi.fn(),
  getCameras: vi.fn(),
  getSettings: vi.fn(),
}));

vi.mock("../lib/api", () => ({
  getSummaries: apiMocks.getSummaries,
  getCameras: apiMocks.getCameras,
  getSettings: apiMocks.getSettings,
}));

describe("SummaryPage", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  function mockSettings() {
    apiMocks.getSettings.mockResolvedValue({
      identityCategories: [
        { value: "child", label: "孩子", builtin: true },
        { value: "family", label: "家人", builtin: true },
        { value: "stranger", label: "陌生人", builtin: true },
        { value: "unknown", label: "未分类", builtin: true },
      ],
    });
  }

  it("renders structured summary stats instead of raw JSON", async () => {
    mockSettings();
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
            {
              label: "未识别人脸",
              category: "unknown",
              appearances: 2,
              timeRanges: ["19:40:01~19:40:16"],
            },
          ],
          bodies: [
            {
              label: "body-11",
              category: "unknown",
              appearances: 12,
              timeRanges: ["19:33:41~19:35:01"],
            },
            {
              label: "未识别人形",
              category: "unknown",
              appearances: 3,
              timeRanges: ["19:36:22~19:38:10"],
            },
          ],
          dangerEvents: [
            {
              eventType: "fall",
              count: 1,
              timeRanges: ["19:34:57~19:35:02"],
            },
          ],
          faceAppearanceCount: 2,
          bodyAppearanceCount: 5,
          eventCount: 1,
          eventTypeCounts: { fall: 1 },
          activityCount: 344,
          activityPercent: 0.39,
          hourlyFaceAppearances: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 2 : 0),
          hourlyBodyAppearances: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 5 : 0),
          hourlyEvents: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 1 : 0),
          hourlyActivity: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 344 : 0),
        },
      },
    ]);

    render(
      <MemoryRouter>
        <SummaryPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("全部摄像头")).toBeTruthy();
    });

    expect(screen.getByText("人脸出现")).toBeTruthy();
    expect(screen.getByText("人形出现")).toBeTruthy();
    expect(screen.getByText("危险事件")).toBeTruthy();
    expect(screen.getByText("活动片段数")).toBeTruthy();
    expect(screen.getAllByText("跌倒/躺倒").length).toBeGreaterThan(0);
    expect(screen.getByText("正正")).toBeTruthy();
    expect(screen.getByText("未识别人脸")).toBeTruthy();
    expect(screen.getByText("人形身份摘要")).toBeTruthy();
    expect(screen.getByText("body-11")).toBeTruthy();
    expect(screen.getByText("未识别人形")).toBeTruthy();
    expect(screen.getByText("危险事件摘要")).toBeTruthy();
    expect(screen.getByText("19:34:57~19:35:02")).toBeTruthy();
    expect(screen.getAllByTestId("summary-hour-bar-face")).toHaveLength(24);
    expect(screen.getAllByTestId("summary-hour-bar-body")).toHaveLength(24);
    expect(screen.getAllByTestId("summary-hour-bar-events")).toHaveLength(24);
    expect(screen.getAllByTestId("summary-hour-bar-activity")).toHaveLength(24);
  });

  it("renders event distribution as bars with counts and ratios", async () => {
    mockSettings();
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
          persons: [],
          bodies: [],
          dangerEvents: [],
          faceAppearanceCount: 2,
          bodyAppearanceCount: 5,
          eventCount: 5,
          eventTypeCounts: { fall: 4, climbing: 1 },
          activityCount: 12,
          activityPercent: 0.39,
        },
      },
    ]);

    render(
      <MemoryRouter>
        <SummaryPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("全部摄像头")).toBeTruthy();
    });

    expect(screen.getByText("按事件类型统计当日命中次数")).toBeTruthy();
    expect(screen.getByText("4 · 80%")).toBeTruthy();
    expect(screen.getByText("1 · 20%")).toBeTruthy();
    expect(screen.getByTestId("summary-event-bar-fall")).toBeTruthy();
    expect(screen.getByTestId("summary-event-bar-climbing")).toBeTruthy();
  });

  it("explains when no summaries have been generated for the selected day", async () => {
    mockSettings();
    apiMocks.getCameras.mockResolvedValue([]);
    apiMocks.getSummaries.mockResolvedValue([]);

    render(
      <MemoryRouter>
        <SummaryPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(
        screen.getByText("当前日期暂无摘要记录，可能尚未生成或当天没有可分析录像"),
      ).toBeTruthy();
    });
  });

  it("navigates to search with summary filters when face/body stats are clicked", async () => {
    const today = new Date().toISOString().slice(0, 10);
    mockSettings();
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
          persons: [],
          bodies: [],
          dangerEvents: [],
          faceAppearanceCount: 2,
          bodyAppearanceCount: 5,
          eventCount: 1,
          eventTypeCounts: { fall: 1 },
          activityCount: 344,
          activityPercent: 0.39,
          hourlyFaceAppearances: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 2 : 0),
          hourlyBodyAppearances: Array(24).fill(0),
          hourlyEvents: Array(24).fill(0),
          hourlyActivity: Array(24).fill(0),
        },
      },
    ]);

    render(
      <MemoryRouter initialEntries={["/summary"]}>
        <Routes>
          <Route path="/summary" element={<SummaryPage />} />
          <Route path="/search" element={<SearchRouteProbe />} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("全部摄像头")).toBeTruthy();
    });

    fireEvent.change(screen.getByLabelText("摘要摄像头"), { target: { value: "33" } });

    fireEvent.click(screen.getAllByTestId("summary-hour-bar-face")[19]);

    await waitFor(() => {
      expect(
        screen.getByText(
          `/search?mode=face&camera_id=33&date_from=${today}&date_to=${today}&hour=19`,
        ),
      ).toBeTruthy();
    });
  });

  it("navigates to events with summary filters when event stat is clicked", async () => {
    const today = new Date().toISOString().slice(0, 10);
    mockSettings();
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
          persons: [],
          bodies: [],
          dangerEvents: [],
          faceAppearanceCount: 2,
          bodyAppearanceCount: 5,
          eventCount: 1,
          eventTypeCounts: { fall: 1 },
          activityCount: 344,
          activityPercent: 0.39,
          hourlyFaceAppearances: Array(24).fill(0),
          hourlyBodyAppearances: Array(24).fill(0),
          hourlyEvents: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 1 : 0),
          hourlyActivity: Array(24).fill(0),
        },
      },
    ]);

    render(
      <MemoryRouter initialEntries={["/summary"]}>
        <Routes>
          <Route path="/summary" element={<SummaryPage />} />
          <Route path="/events" element={<SearchRouteProbe />} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("全部摄像头")).toBeTruthy();
    });

    fireEvent.change(screen.getByLabelText("摘要摄像头"), { target: { value: "33" } });

    fireEvent.click(screen.getAllByTestId("summary-hour-bar-events")[19]);

    await waitFor(() => {
      expect(
        screen.getByText(
          `/events?camera_id=33&date_from=${today}&date_to=${today}&hour=19`,
        ),
      ).toBeTruthy();
    });
  });

  it("aggregates multiple camera summaries into one default daily summary and can filter by camera", async () => {
    mockSettings();
    apiMocks.getCameras.mockResolvedValue([
      { id: 31, name: "山东老家天井2", enabled: true },
      { id: 33, name: "正常-客厅摄像头2", enabled: true },
    ]);
    apiMocks.getSummaries.mockResolvedValue([
      {
        id: 1,
        date: "2026-06-17",
        cameraId: 31,
        generatedAt: "2026-06-17T08:00:00Z",
        content: {
          status: "ready",
          statusMessage: "已生成真实摘要",
          persons: [{ label: "未识别人脸", category: "unknown", appearances: 2, timeRanges: ["14:57:51~14:57:51"] }],
          bodies: [],
          dangerEvents: [{ eventType: "fall", count: 1, timeRanges: ["14:58:01~14:58:03"] }],
          faceAppearanceCount: 2,
          bodyAppearanceCount: 3,
          eventCount: 1,
          eventTypeCounts: { fall: 1 },
          activityCount: 3,
          activityPercent: 0.1,
          hourlyFaceAppearances: Array.from({ length: 24 }, (_, hour) => hour === 14 ? 2 : 0),
          hourlyBodyAppearances: Array.from({ length: 24 }, (_, hour) => hour === 14 ? 3 : 0),
          hourlyEvents: Array.from({ length: 24 }, (_, hour) => hour === 14 ? 1 : 0),
          hourlyActivity: Array.from({ length: 24 }, (_, hour) => hour === 14 ? 3 : 0),
        },
      },
      {
        id: 2,
        date: "2026-06-17",
        cameraId: 33,
        generatedAt: "2026-06-17T08:00:00Z",
        content: {
          status: "ready",
          statusMessage: "已生成真实摘要",
          persons: [{ label: "阿姨", category: "family", appearances: 1, timeRanges: ["19:33:41~19:34:54"] }],
          bodies: [],
          dangerEvents: [{ eventType: "climbing", count: 2, timeRanges: ["19:35:01~19:35:03"] }],
          faceAppearanceCount: 1,
          bodyAppearanceCount: 4,
          eventCount: 2,
          eventTypeCounts: { climbing: 2 },
          activityCount: 5,
          activityPercent: 0.2,
          hourlyFaceAppearances: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 1 : 0),
          hourlyBodyAppearances: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 4 : 0),
          hourlyEvents: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 2 : 0),
          hourlyActivity: Array.from({ length: 24 }, (_, hour) => hour === 19 ? 5 : 0),
        },
      },
    ]);

    render(
      <MemoryRouter>
        <SummaryPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("全部摄像头")).toBeTruthy();
    });

    expect(screen.getByTestId("summary-title").textContent).toBe("全部摄像头");
    expect(screen.getAllByText("3").length).toBeGreaterThan(0);
    expect(screen.getByText("7")).toBeTruthy();
    expect(screen.getByText("阿姨")).toBeTruthy();
    expect(screen.getByText("未识别人脸")).toBeTruthy();

    fireEvent.change(screen.getByLabelText("摘要摄像头"), { target: { value: "31" } });

    expect(screen.getByTestId("summary-title").textContent).toBe("山东老家天井2");
    expect(screen.queryByText("阿姨")).toBeNull();
    expect(screen.getByText("未识别人脸")).toBeTruthy();
  });
});
