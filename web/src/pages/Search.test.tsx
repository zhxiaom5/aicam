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
      expect(apiMocks.getSearchFaces).toHaveBeenCalledWith({ person_id: "1" });
    });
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
