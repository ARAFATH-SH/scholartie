import { render, screen } from "@testing-library/react";

import { AppIconTile, Logo, LogoImage, logoSize, type LogoVersion } from "./logo";

function img(container: HTMLElement, version: string) {
  const el = container.querySelector<HTMLImageElement>(`img[data-logo="${version}"]`);
  if (!el) throw new Error(`no ${version} logo`);
  return el;
}

describe("logoSize", () => {
  // design/brand/scholartie/USAGE.md: the versions keep their SVG's proportions, and the clear
  // space is a quarter of the icon's height.
  it.each<[LogoVersion, number, { width: number; clearSpace: number }]>([
    ["horizontal", 28, { width: 138, clearSpace: 7 }],
    ["horizontal", 25, { width: 123, clearSpace: 6 }],
    ["stacked", 146, { width: 155, clearSpace: 25 }],
    ["icon", 28, { width: 20, clearSpace: 7 }],
    ["icon", 24, { width: 17, clearSpace: 6 }],
    ["icon-white", 28, { width: 20, clearSpace: 7 }],
  ])("%s at %ipx high", (version, height, want) => {
    expect(logoSize(version, height)).toEqual({ height, ...want });
  });
});

describe("LogoImage", () => {
  it("is the kit's image with ScholarTie as its alternative text, its size and its clear space", () => {
    const { container } = render(<LogoImage version="horizontal" height={28} />);
    const logo = screen.getByRole("img", { name: "ScholarTie" });
    expect(logo.getAttribute("data-logo")).toBe("horizontal");
    expect(logo.getAttribute("width")).toBe("138");
    expect(logo.getAttribute("height")).toBe("28");
    expect((container.firstElementChild as HTMLElement).style.padding).toBe("7px");
  });

  it("has no alternative text when it is decorative", () => {
    const { container } = render(<LogoImage version="icon" height={24} decorative />);
    expect(screen.queryByRole("img", { name: "ScholarTie" })).toBeNull();
    expect(img(container, "icon").getAttribute("alt")).toBe("");
  });
});

describe("Logo", () => {
  it("is the colour horizontal logo linking to the start page by default", () => {
    const { container } = render(<Logo />);
    expect(screen.getByRole("link", { name: "ScholarTie" }).getAttribute("href")).toBe("/");
    expect(img(container, "horizontal").getAttribute("alt")).toBe("ScholarTie");
  });

  // The signed-in top bar: the horizontal logo above 768px and the icon alone from 481px,
  // each at or above its minimum (120px wide, 24px high).
  it("switches to the icon alone on narrow screens in the signed-in top bar", () => {
    const { container } = render(<Logo href="/home" variant="app" />);
    expect(screen.getAllByRole("link")).toHaveLength(1);
    expect(screen.getByRole("link").getAttribute("href")).toBe("/home");
    const wide = img(container, "horizontal");
    const narrow = img(container, "icon");
    expect(Number(wide.getAttribute("width"))).toBeGreaterThanOrEqual(120);
    expect(Number(narrow.getAttribute("height"))).toBeGreaterThanOrEqual(24);
    // Each sits in a wrapper whose only display classes are these, so nothing overrides them.
    expect(wide.parentElement?.parentElement?.className).toBe("flex max-[768px]:hidden");
    expect(narrow.parentElement?.parentElement?.className).toBe("hidden max-[768px]:flex");
    expect(wide.getAttribute("alt")).toBe("ScholarTie");
    expect(narrow.getAttribute("alt")).toBe("ScholarTie");
  });

  it("is the stacked logo, at least 80px wide, on the error pages", () => {
    const { container } = render(<Logo variant="stacked" />);
    const stacked = img(container, "stacked");
    expect(Number(stacked.getAttribute("width"))).toBeGreaterThanOrEqual(80);
    expect(stacked.getAttribute("alt")).toBe("ScholarTie");
  });
});

describe("AppIconTile", () => {
  it("is the rounded app icon, hidden from screen readers", () => {
    const { container } = render(<AppIconTile />);
    const tile = img(container, "app-icon");
    expect(tile.getAttribute("alt")).toBe("");
    expect(tile.getAttribute("width")).toBe("48");
  });
});
