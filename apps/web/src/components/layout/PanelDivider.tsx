import { useRef } from "react";
import { limits } from "./workspaceLayout";

interface Props {
  panel: keyof typeof limits | "call panel";
  width: number;
  max: number;
  onResize: (width: number) => void;
}

export default function PanelDivider({ panel, width, max, onResize }: Props) {
  const drag = useRef<{ x: number; width: number } | null>(null);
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
      title="Drag to resize or double-click to reset"
      className={`${callPanel ? "hidden xl:block" : ""} absolute inset-y-0 z-30 w-1.5 pointer-coarse:w-3 cursor-col-resize touch-none select-none transition-colors hover:bg-accent/40 focus-visible:bg-accent active:bg-accent ${direction === 1 ? "right-0" : "left-0"}`}
      onPointerDown={(event) => {
        if (!event.isPrimary || event.button !== 0) return;
        event.currentTarget.setPointerCapture(event.pointerId);
        drag.current = { x: event.clientX, width };
      }}
      onPointerMove={(event) => {
        if (drag.current && event.currentTarget.hasPointerCapture(event.pointerId)) {
          resize(drag.current.width + direction * (event.clientX - drag.current.x));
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
