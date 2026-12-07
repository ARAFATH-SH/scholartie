import Image, { type StaticImageData } from "next/image";
import Link from "next/link";

import appIconRounded from "./brand/assets/app-icon-rounded.svg";
import horizontalColour from "./brand/assets/scholartie-horizontal-colour.svg";
import iconColour from "./brand/assets/scholartie-icon-colour.svg";
import iconWhite from "./brand/assets/scholartie-icon-white.svg";
import stackedColour from "./brand/assets/scholartie-stacked-colour.svg";

// The ScholarTie logo comes only from the brand kit's files (design/brand/scholartie/USAGE.md):
// never retyped, redrawn or recoloured. Each version keeps its SVG's proportions; ratio is
// the viewBox's width over its height and icon the share of the height the icon takes,
// which sets the clear space (a quarter of the icon's height on every side).
const versions = {
  horizontal: { src: horizontalColour as StaticImageData, ratio: 492.2338 / 100, icon: 1 },
  stacked: { src: stackedColour as StaticImageData, ratio: 155 / 145.9126, icon: 100 / 145.9126 },
  icon: { src: iconColour as StaticImageData, ratio: 72.1154 / 100, icon: 1 },
  "icon-white": { src: iconWhite as StaticImageData, ratio: 72.1154 / 100, icon: 1 },
} as const;

export type LogoVersion = keyof typeof versions;

// logoSize gives a version's width and clear space at a height, in whole pixels.
export function logoSize(version: LogoVersion, height: number) {
  const v = versions[version];
  return { width: Math.round(height * v.ratio), height, clearSpace: Math.round((height * v.icon) / 4) };
}

// LogoImage is one version of the logo at a height, with its clear space as padding. Its
// alternative text is "ScholarTie"; decorative leaves it out where text beside it already
// says the name.
export function LogoImage({
  version,
  height,
  decorative = false,
}: {
  version: LogoVersion;
  height: number;
  decorative?: boolean;
}) {
  const { width, clearSpace } = logoSize(version, height);
  return (
    <span className="inline-flex flex-none" style={{ padding: clearSpace }}>
      <Image
        src={versions[version].src}
        alt={decorative ? "" : "ScholarTie"}
        data-logo={version}
        // Small, and in the top bar or near the top of the page: load it at once.
        loading="eager"
        width={width}
        height={height}
        unoptimized
        className="block max-w-none"
        style={{ width, height }}
        {...(decorative ? { "aria-hidden": true } : {})}
      />
    </span>
  );
}

const focusRing = "rounded-rs-xs focus-visible:shadow-focus focus-visible:outline-none";

// Logo links to href. "header" is the colour horizontal logo of the signed-out top bar;
// "app" is the signed-in top bar's: the horizontal logo above 768px and the icon alone from
// 481 to 768px (the bar itself is hidden at 480px and narrower); "stacked" is the colour
// stacked logo of the error pages. The image's alternative text names the link.
export function Logo({ href = "/", variant = "header" }: { href?: string; variant?: "header" | "app" | "stacked" }) {
  return (
    // Both images of "app" carry the alternative text; one is hidden by CSS, so the link
    // names itself once rather than relying on that.
    <Link
      href={href}
      aria-label={variant === "app" ? "ScholarTie" : undefined}
      className={`flex flex-none items-center ${focusRing}`}
    >
      {variant === "stacked" ? (
        <LogoImage version="stacked" height={146} />
      ) : variant === "app" ? (
        <>
          <span className="flex max-[768px]:hidden">
            <LogoImage version="horizontal" height={28} />
          </span>
          <span className="hidden max-[768px]:flex">
            <LogoImage version="icon" height={28} />
          </span>
        </>
      ) : (
        <LogoImage version="horizontal" height={28} />
      )}
    </Link>
  );
}

// AppIconTile is the kit's rounded app icon, which stands for ScholarTie where a person's
// photo would be (a system notification). It is decorative: the row's text says who it is from.
export function AppIconTile({ size = 48 }: { size?: number }) {
  return (
    <Image
      src={appIconRounded as StaticImageData}
      alt=""
      aria-hidden
      data-logo="app-icon"
      width={size}
      height={size}
      unoptimized
      className="block flex-none"
      style={{ width: size, height: size }}
    />
  );
}
