// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";

import EventsPage from "./Events";

const apiMocks = vi.hoisted(() => ({
  reviewEvent: vi.fn().mockResolvedValue({ status: "ok" }),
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
      personLabels: [],
      confidence: 0.65,
      snapshotUrl: "",
      reviewed: false,
    },
  ]),
  reviewEvent: apiMocks.reviewEvent,
}));

describe("EventsPage", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("loads real event details and persists reviewed status", async () => {
    render(
      <MemoryRouter initialEntries={["/events?event_id=7"]}>
        <EventsPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(screen.getByText("事件详情")).toBeTruthy();
    });
    expect(screen.getByText("正常-客厅摄像头2")).toBeTruthy();
    fireEvent.click(screen.getByText("标为已查看"));
    await waitFor(() => {
      expect(apiMocks.reviewEvent).toHaveBeenCalledWith(7, true);
    });
  });
});
