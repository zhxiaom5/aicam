// @vitest-environment jsdom

import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { afterEach, describe, expect, it, vi } from "vitest";

import SearchPage from "./Search";

const apiMocks = vi.hoisted(() => ({
  getSearchFaces: vi.fn().mockResolvedValue({ results: [] }),
  getSearchBodies: vi.fn().mockResolvedValue({ results: [] }),
  getSearchEvents: vi.fn().mockResolvedValue([]),
  getVideoOverlay: vi.fn().mockResolvedValue({ frames: [] }),
}));

vi.mock("../lib/api", () => ({
  getBodies: vi.fn().mockResolvedValue([{ id: 1, label: "Body-1" }]),
  getSettings: vi.fn().mockResolvedValue({
    identityCategories: [
      { value: "child", label: "孩子", builtin: true },
      { value: "family", label: "家人", builtin: true },
      { value: "stranger", label: "陌生人", builtin: true },
      { value: "unknown", label: "未分类", builtin: true },
      { value: "visitor", label: "访客", builtin: false },
    ],
  }),
  getPersons: vi
    .fn()
    .mockResolvedValue([{ id: 1, label: "张三", category: "visitor" }]),
  getCameras: vi
    .fn()
    .mockResolvedValue([{ id: 1, name: "山东老家天井2", enabled: true }]),
  getSearchFaces: apiMocks.getSearchFaces,
  getSearchBodies: apiMocks.getSearchBodies,
  getSearchEvents: apiMocks.getSearchEvents,
  getVideoOverlay: apiMocks.getVideoOverlay,
  toThumbnailUrl: vi.fn((path: string) => path),
}));

describe("SearchPage", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("switches between face and body search modes", async () => {
    render(
      <MemoryRouter>
        <SearchPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("人脸搜索")).toBeTruthy();
    });
    expect(apiMocks.getSearchFaces).toHaveBeenCalled();

    fireEvent.click(screen.getByText("人形搜索"));
    await waitFor(() => {
      expect(apiMocks.getSearchBodies).toHaveBeenCalled();
    });
  });

  it("switches to danger event search mode and uses the real event api", async () => {
    apiMocks.getSearchEvents.mockResolvedValue({
      total: 1,
      page: 1,
      page_size: 50,
      results: [
      {
        id: 7,
        videoFileId: 18,
        cameraName: "正常-客厅摄像头2",
        eventType: "fall",
        severity: "medium",
        startTime: "2026-06-15T03:34:00Z",
        endTime: "2026-06-15T03:34:06Z",
        personLabels: ["阿姨"],
        confidence: 0.65,
        snapshotUrl: "/api/thumbnails?path=event-1.jpg",
        reviewed: false,
        fileName: "demo.mp4",
        frameOffsetSec: 21,
        startOffsetSec: 21,
        endOffsetSec: 27,
      },
      ],
    });

    render(
      <MemoryRouter>
        <SearchPage />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByText("危险事件搜索"));

    await waitFor(() => {
      expect(apiMocks.getSearchEvents).toHaveBeenCalled();
    });
    expect(screen.getByText("全部事件类型")).toBeTruthy();
    expect(screen.getByText("全部风险等级")).toBeTruthy();
    expect(screen.getByText("全部查看状态")).toBeTruthy();
    expect(screen.queryByText("全部人脸身份")).toBeNull();
    await waitFor(() => {
      expect(screen.getAllByText("跌倒/躺倒").length).toBeGreaterThan(0);
    });
    expect(screen.getByText("中危 · 未查看")).toBeTruthy();
  });

  it("opens danger event search results in the event overlay player", async () => {
    apiMocks.getSearchEvents.mockResolvedValue({
      total: 1,
      page: 1,
      page_size: 50,
      results: [
      {
        id: 7,
        videoFileId: 18,
        cameraName: "正常-客厅摄像头2",
        eventType: "fall",
        severity: "medium",
        startTime: "2026-06-15T03:34:00Z",
        endTime: "2026-06-15T03:34:06Z",
        personLabels: ["阿姨"],
        confidence: 0.65,
        snapshotUrl: "/api/thumbnails?path=event-1.jpg",
        reviewed: false,
        fileName: "demo.mp4",
        frameOffsetSec: 21,
        startOffsetSec: 21,
        endOffsetSec: 27,
      },
      ],
    });

    render(
      <MemoryRouter initialEntries={["/search?mode=event&event_id=7"]}>
        <Routes>
          <Route path="/search" element={<SearchPage />} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("命中区间 00:00:21 - 00:00:27")).toBeTruthy();
    });
    await waitFor(() => {
      expect(apiMocks.getVideoOverlay).toHaveBeenCalledWith(
        18,
        expect.objectContaining({ mode: "event", eventId: 7 }),
      );
    });
    expect(screen.getByText("事件类型:")).toBeTruthy();
    expect(screen.getByText("涉及人物:")).toBeTruthy();
  });

  it("renders thumbnail image when search results include thumbnailUrl", async () => {
    apiMocks.getSearchFaces.mockResolvedValue({
      results: [
        {
          id: 1,
          videoFileId: 18,
          cameraName: "山东老家天井2",
          timestamp: "2026-03-21T04:44:16Z",
          startTime: "2026-03-21T04:44:16Z",
          endTime: "2026-03-21T04:44:21Z",
          frameOffsetSec: 14,
          startOffsetSec: 12,
          endOffsetSec: 17,
          fileName: "demo.mp4",
          durationSec: 5,
          detectionCount: 2,
          confidence: 0.81,
          thumbnailUrl: "/api/thumbnails?path=face-1.jpg",
          identityLabel: "张三",
        },
      ],
    });

    render(
      <MemoryRouter>
        <SearchPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByAltText("张三")).toBeTruthy();
    });
    expect(screen.getByText("持续 5秒 · 2 帧")).toBeTruthy();
  });

  it("renders unknown body appearances returned by the real search api", async () => {
    apiMocks.getSearchFaces.mockResolvedValue({ results: [] });
    apiMocks.getSearchBodies.mockResolvedValue({
      results: [
        {
          id: -1,
          videoFileId: 18,
          cameraName: "山东老家天井2",
          timestamp: "2026-06-16T04:55:46Z",
          startTime: "2026-06-16T04:55:46Z",
          endTime: "2026-06-16T04:57:00Z",
          frameOffsetSec: 34,
          startOffsetSec: 34,
          endOffsetSec: 108,
          fileName: "demo.mp4",
          durationSec: 74,
          detectionCount: 3,
          confidence: 0.65,
          thumbnailUrl: "/api/thumbnails?path=body-1.jpg",
          identityLabel: "未识别人形",
          identityType: "body",
        },
      ],
    });

    render(
      <MemoryRouter>
        <SearchPage />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByText("人形搜索"));

    await waitFor(() => {
      expect(screen.getByText("未识别人形")).toBeTruthy();
    });
    expect(screen.getByText("持续 1分14秒 · 3 帧")).toBeTruthy();
  });

  it("uses appearance time range when opening the player", async () => {
    apiMocks.getSearchFaces.mockResolvedValue({
      results: [
        {
          id: 1,
          videoFileId: 18,
          cameraName: "山东老家天井2",
          timestamp: "2026-03-21T04:44:16Z",
          startTime: "2026-03-21T04:44:16Z",
          endTime: "2026-03-21T04:44:21Z",
          frameOffsetSec: 14,
          startOffsetSec: 12,
          endOffsetSec: 17,
          fileName: "demo.mp4",
          durationSec: 5,
          detectionCount: 2,
          confidence: 0.81,
          thumbnailUrl: "/api/thumbnails?path=face-1.jpg",
          identityLabel: "张三",
          identityType: "face",
        },
      ],
    });

    render(
      <MemoryRouter>
        <SearchPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("search-result")).toBeTruthy();
    });
    fireEvent.click(screen.getByTestId("search-result"));

    expect(screen.getByText("命中区间 00:00:12 - 00:00:17")).toBeTruthy();
    expect(screen.getByText("12秒")).toBeTruthy();
  });

  it("hydrates filters from url query params", async () => {
    render(
      <MemoryRouter initialEntries={["/search?mode=face&person_id=1"]}>
        <Routes>
          <Route path="/search" element={<SearchPage />} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(apiMocks.getSearchFaces).toHaveBeenCalledWith(
        expect.objectContaining({ person_id: "1" }),
      );
    });
  });

  it("does not apply an implicit midnight hour filter when hour is absent", async () => {
    render(
      <MemoryRouter
        initialEntries={[
          "/search?mode=face&camera_id=5&date_from=2026-06-23&date_to=2026-06-23",
        ]}
      >
        <Routes>
          <Route path="/search" element={<SearchPage />} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(apiMocks.getSearchFaces).toHaveBeenCalledWith(
        expect.objectContaining({
          camera_id: "5",
          date_from: "2026-06-23",
          date_to: "2026-06-23",
        }),
      );
    });
    expect(apiMocks.getSearchFaces).not.toHaveBeenCalledWith(
      expect.objectContaining({
        date_from: "2026-06-23T00:00:00",
        date_to: "2026-06-23T00:59:59",
      }),
    );
  });

  it("renders person category labels from settings", async () => {
    render(
      <MemoryRouter>
        <SearchPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("张三 (访客)")).toBeTruthy();
    });
  });
});
