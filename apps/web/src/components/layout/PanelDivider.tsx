import { useRef } from "react";
import { limits, sidebarDragWidth } from "./workspaceLayout";

type Props = {
  width: number;
  max: number;
  onResize: (width: number) => void;
} & (
  | { panel: keyof typeof limits; savedWidth: number; onCollapse: () => void }
  | { panel: "call panel"; savedWidth?: never; onCollapse?: never }
);

export default function PanelDivider({
  panel,
  width,
  max,
  onResize,
  savedWidth,
  onCollapse,
}: Props) {
  const drag = useRef<{ x: number; width: number; savedWidth: number } | null>(null);
  const direction = panel === "channels" ? 1 : -1;
  const callPanel = panel === "call panel";
  const min = callPanel ? 240 : limits[panel].min;
  const defaultWidth = callPanel ? 320 : 256;
  const resize = (next: number) => onResize(Math.round(Math.min(max, Math.max(min, next))));

  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={`Resize ${panel}`}
      aria-valuemin={min}
      aria-valuemax={max}
      aria-valuenow={width}
      aria-valuetext={`${width} pixels`}
      tabIndex={0}
      title={
        callPanel
          ? "Drag to resize or double-click to reset"
          : "Drag to resize, drag past the minimum to collapse, or double-click to reset"
      }
      className={`${callPanel ? "hidden xl:block" : ""} absolute inset-y-0 z-30 w-1.5 pointer-coarse:w-3 cursor-col-resize touch-none select-none transition-colors hover:bg-accent/40 focus-visible:bg-accent active:bg-accent ${direction === 1 ? "right-0" : "left-0"}`}
      onPointerDown={(event) => {
        if (!event.isPrimary || event.button !== 0) return;
        event.currentTarget.setPointerCapture(event.pointerId);
        drag.current = { x: event.clientX, width, savedWidth: savedWidth ?? width };
      }}
      onPointerMove={(event) => {
        if (drag.current && event.currentTarget.hasPointerCapture(event.pointerId)) {
          const deltaX = event.clientX - drag.current.x;
          if (callPanel) {
            resize(drag.current.width - deltaX);
            return;
          }
          const next = sidebarDragWidth(panel, drag.current.width, deltaX);
          if (next === 0) {
            // Preserve the preference from before the drag, even on a constrained screen.
            onResize(drag.current.savedWidth);
            drag.current = null;
            onCollapse();
          } else {
            resize(next);
          }
        }
      }}
      onLostPointerCapture={() => {
        drag.current = null;
      }}
      onDoubleClick={() => onResize(defaultWidth)}
      onKeyDown={(event) => {
        const step = direction * 16;
        switch (event.key) {
          case "ArrowLeft":
            resize(width - step);
            break;
          case "ArrowRight":
            resize(width + step);
            break;
          case "Home":
            resize(min);
            break;
          case "End":
            resize(max);
            break;
          case "Enter":
            onResize(defaultWidth);
            break;
          default:
            return;
        }
        event.preventDefault();
      }}
    />
  );
}
