// @vitest-environment jsdom

import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import BodiesPage from "./Bodies";

vi.mock("../lib/api", () => ({
  getBodies: vi.fn().mockResolvedValue([]),
  getBodyChart: vi.fn().mockResolvedValue([]),
  getPersons: vi.fn().mockResolvedValue([]),
  linkBodyToFace: vi.fn(),
  mergeBodies: vi.fn(),
  toThumbnailUrl: vi.fn((path: string) => `/api/thumbnails?path=${path}`),
  unlinkBodyFromFace: vi.fn(),
  updateBody: vi.fn(),
}));

describe("BodiesPage", () => {
  afterEach(() => {
    cleanup();
  });

  it("shows real empty state without mock identity cards", async () => {
    render(<BodiesPage />);

    await waitFor(() => {
      expect(screen.getByText("暂无人形候选身份")).toBeTruthy();
    });
    expect(screen.getByText("人形管理")).toBeTruthy();
    expect(screen.getByText(/尚未产出人形 embedding/)).toBeTruthy();
  });

  it("renders real body thumbnail when thumbnailPath exists", async () => {
    const { getBodies } = await import("../lib/api");
    vi.mocked(getBodies).mockResolvedValueOnce([
      {
        id: 1,
        label: "Body-1",
        category: "unknown",
        thumbnailPath: "body-1.jpg",
        appearanceCount: 3,
        linkedFacePersonId: null,
        linkedFaceLabel: "",
      },
    ] as any);

    render(<BodiesPage />);

    await waitFor(() => {
      expect(screen.getByAltText("Body-1")).toBeTruthy();
    });
  });
});
