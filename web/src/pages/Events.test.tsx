// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";

import EventsPage from "./Events";

const apiMocks = vi.hoisted(() => ({
  reviewEvent: vi.fn().mockResolvedValue({ status: "ok" }),
  getVideoOverlay: vi.fn().mockResolvedValue({
    videoFileId: 18,
    mode: "event",
    sourceId: 7,
    frames: [
      {
        frameOffsetSec: 21,
        timestamp: "2026-06-15T03:34:00Z",
        boxes: [
          {
            detectionId: 101,
            type: "event-person",
            label: "跌倒/躺倒",
            confidence: 0.65,
            bbox: [200, 100, 320, 300],
          },
        ],
      },
    ],
  }),
}));

vi.mock("../lib/api", () => ({
  getEvents: vi.fn().mockResolvedValue([
    {
      id: 7,
      cameraName: "正常-客厅摄像头2",
      eventType: "fall",
      severity: "medium",
      startTime: "2026-06-15T03:34:00Z",
      endTime: "2026-06-15T03:34:02Z",
      personLabels: ["阿姨"],
      confidence: 0.65,
      snapshotUrl: "/api/thumbnails?path=event-1.jpg",
      reviewed: false,
      cameraId: 11,
      videoFileId: 18,
      fileName: "正常-客厅摄像头2-20260614-193334-1781436814.mp4",
      frameOffsetSec: 21,
      startOffsetSec: 21,
      endOffsetSec: 27,
    },
  ]),
  reviewEvent: apiMocks.reviewEvent,
  getVideoOverlay: apiMocks.getVideoOverlay,
}));

describe("EventsPage", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("loads real event details and persists reviewed status", async () => {
    render(
      <MemoryRouter initialEntries={["/events?event_id=7"]}>
        <Routes>
          <Route path="/events" element={<EventsPage />} />
          <Route path="/search" element={<div>录像检索页</div>} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("事件详情")).toBeTruthy();
    });
    expect(screen.getAllByText("正常-客厅摄像头2").length).toBeGreaterThan(0);
    expect(screen.getByText("阿姨")).toBeTruthy();
    const video = screen.getByTestId("video-player") as HTMLVideoElement;
    expect(video.getAttribute("src")).toBe("/api/videos/18/stream");
    expect(screen.getByText("命中区间 00:00:21 - 00:00:27")).toBeTruthy();
    fireEvent.click(screen.getByText("标为已查看"));
    await waitFor(() => {
      expect(apiMocks.reviewEvent).toHaveBeenCalledWith(7, true);
    });
  });

  it("navigates to search with real event context", async () => {
    function SearchLocation() {
      const location = useLocation();
      return <div>{location.pathname + location.search}</div>;
    }

    render(
      <MemoryRouter initialEntries={["/events?event_id=7"]}>
        <Routes>
          <Route path="/events" element={<EventsPage />} />
          <Route path="/search" element={<SearchLocation />} />
        </Routes>
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("打开录像检索")).toBeTruthy();
    });

    fireEvent.click(screen.getByText("打开录像检索"));

    await waitFor(() => {
      expect(screen.getByText(/mode=event/)).toBeTruthy();
    });
    expect(screen.getByText(/event_id=7/)).toBeTruthy();
  });
});
