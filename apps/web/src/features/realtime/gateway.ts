"use client";

import { GatewayConnectionState, GatewayEventHandler, GatewayStateHandler } from "./types";
import { GatewayEvent, GatewayOps } from "./events";

function getGatewayUrl(): string {
  let url = process.env.NEXT_PUBLIC_GATEWAY_URL || "ws://localhost:8081/ws";
  if (
    typeof window !== "undefined" &&
    window.location.hostname !== "localhost" &&
    window.location.hostname !== "127.0.0.1"
  ) {
    url = url
      .replace("localhost", window.location.hostname)
      .replace("127.0.0.1", window.location.hostname);
    if (window.location.protocol === "https:") {
      url = url.replace("ws://", "wss://");
    }
  }
  return url;
}
const RECONNECT_DELAY_MS = 3000;
const MAX_RECONNECT_ATTEMPTS = 10;
const INVALID_SESSION_CLOSE_CODE = 4001;

/**
 * Real WebSocket gateway implementation.
 */
export class WebSocketGateway {
  private ws: WebSocket | null = null;
  private _state: GatewayConnectionState = "disconnected";
  private token: string | null = null;

  private eventHandlers: Set<GatewayEventHandler> = new Set();
  private stateHandlers: Set<GatewayStateHandler> = new Set();
  private reconnectAttempts = 0;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;

  private heartbeatIntervalMs: number | null = null;
  private heartbeatTimer: ReturnType<typeof setInterval> | null = null;

  get state(): GatewayConnectionState {
    return this._state;
  }

  connect(token: string): void {
    if (this.token === token && (this.ws || this.reconnectTimer)) return;
    this.disconnect();
    this.token = token;
    this.reconnectAttempts = 0;
    this.openConnection();
  }

  disconnect(): void {
    this.stopHeartbeat();
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    this.reconnectAttempts = MAX_RECONNECT_ATTEMPTS; // prevent auto-reconnect
    const previous = this.ws;
    this.ws = null;
    this.token = null;
    this.heartbeatIntervalMs = null;
    this.setState("disconnected");
    previous?.close(1000, "user disconnect");
  }

  onEvent(handler: GatewayEventHandler): () => void {
    this.eventHandlers.add(handler);
    return () => this.eventHandlers.delete(handler);
  }

  onStateChange(handler: GatewayStateHandler): () => void {
    this.stateHandlers.add(handler);
    return () => this.stateHandlers.delete(handler);
  }

  sendTypingStart(channelId: string): void {
    this.sendRaw({
      op: "TYPING_START",
      d: { channel_id: channelId },
    });
  }

  requestGuildPresence(guildId: string): void {
    this.sendRaw({
      op: "REQUEST_GUILD_PRESENCE",
      d: { guild_id: guildId },
    });
  }

  // ── Internal ─────────────────────────────────────────────────────────────────

  private openConnection() {
    this.setState("connecting");
    const ws = new WebSocket(getGatewayUrl());
    this.ws = ws;

    ws.onopen = () => {
      if (this.ws !== ws) return;
      console.log("[Gateway] WebSocket connected!");
      this.reconnectAttempts = 0;
      // We don't send IDENTIFY immediately. We wait for HELLO from server.
    };

    ws.onmessage = (ev) => {
      if (this.ws !== ws) return;
      try {
        const msg = JSON.parse(ev.data) as GatewayEvent;
        this.handleMessage(ws, msg);
      } catch {
        console.error("[Gateway] Failed to parse message", ev.data);
      }
    };

    ws.onclose = (ev) => {
      if (this.ws !== ws) return;
      console.log("[Gateway] WebSocket closed", ev.code, ev.reason);
      this.ws = null;
      this.stopHeartbeat();
      if (ev.code === INVALID_SESSION_CLOSE_CODE) {
        this.disconnect();
        this.eventHandlers.forEach((handler) =>
          handler({
            op: GatewayOps.INVALID_SESSION,
            d: { confirmed: true },
          }),
        );
        return;
      }
      if (this._state !== "disconnected") {
        this.setState("reconnecting");
        this.scheduleReconnect();
      }
    };

    ws.onerror = (err) => {
      if (this.ws !== ws) return;
      console.error("[Gateway] WebSocket error", err);
      ws.close();
    };
  }

  private handleMessage(ws: WebSocket, msg: GatewayEvent) {
    console.log("[Gateway Event]", msg);
    switch (msg.op) {
      case GatewayOps.HELLO: {
        const data = msg.d as { heartbeat_interval: number };
        this.heartbeatIntervalMs = data.heartbeat_interval;
        this.startHeartbeat();

        // Always IDENTIFY
        this.sendRaw({
          op: "IDENTIFY",
          d: { token: this.token },
        });
        break;
      }

      case GatewayOps.DISPATCH: {
        // Fan-out to handlers
        this.eventHandlers.forEach((h) => {
          try {
            h(msg);
          } catch {
            /* ignore handler errors */
          }
        });

        // If it's a READY event (often sent as a dispatch), mark connected
        if (this.ws === ws && (msg.t as string) === "READY") {
          this.setState("connected");
        }
        break;
      }

      case GatewayOps.HEARTBEAT_ACK:
        // Could track latency here
        break;

      case GatewayOps.INVALID_SESSION: {
        // Older gateways use this opcode for both invalid credentials and
        // storage failures. The HTTP API must confirm the session is invalid.
        this.stopHeartbeat();
        this.eventHandlers.forEach((handler) => handler({ ...msg, d: { confirmed: false } }));
        ws.close();
        break;
      }

      case GatewayOps.RECONNECT:
        this.ws?.close(); // Let the onclose handler reconnect us
        break;

      default:
        console.warn("[Gateway] Unhandled op", msg.op);
    }
  }

  private startHeartbeat() {
    this.stopHeartbeat();
    if (!this.heartbeatIntervalMs) return;

    this.heartbeatTimer = setInterval(() => {
      this.sendRaw({ op: GatewayOps.HEARTBEAT, d: null });
    }, this.heartbeatIntervalMs);
  }

  private stopHeartbeat() {
    if (this.heartbeatTimer) {
      clearInterval(this.heartbeatTimer);
      this.heartbeatTimer = null;
    }
  }

  private scheduleReconnect() {
    if (this.reconnectAttempts >= MAX_RECONNECT_ATTEMPTS) {
      this.setState("disconnected");
      return;
    }
    const delay = RECONNECT_DELAY_MS * Math.min(this.reconnectAttempts + 1, 5);
    this.reconnectAttempts++;
    const token = this.token;
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      if (token && this.token === token && !this.ws) this.openConnection();
    }, delay);
  }

  private setState(state: GatewayConnectionState) {
    if (this._state === state) return;
    this._state = state;
    this.stateHandlers.forEach((h) => {
      try {
        h(state);
      } catch {
        /* ignore */
      }
    });
  }

  private sendRaw(msg: object) {
    if (this.ws?.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(msg));
    }
  }
}

/**
 * Singleton gateway instance.
 */
export const gateway = new WebSocketGateway();
