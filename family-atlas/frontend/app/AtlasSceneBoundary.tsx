"use client";

import { Component, type ErrorInfo, type ReactNode } from "react";

type Props = { children: ReactNode };
type State = { error: Error | null };

export class AtlasSceneBoundary extends Component<Props, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("Family Atlas WebGL renderer failed", error, info.componentStack);
  }

  render() {
    if (this.state.error) {
      return (
        <div style={{ display: "grid", placeItems: "center", width: "100%", height: "100%", minHeight: "100vh", padding: 24, color: "#cbd5e1", textAlign: "center", fontFamily: "Arial,sans-serif" }}>
          <div style={{ maxWidth: 520, padding: 20, border: "1px solid #664b35", borderRadius: 12, background: "rgba(18,25,37,.88)" }}>
            <strong style={{ color: "#e0b054" }}>3D-рендерер временно недоступен</strong>
            <p style={{ margin: "10px 0 0", color: "#9ba4b5", fontSize: 13 }}>Проверьте поддержку WebGL и обновите страницу.</p>
            <small style={{ display: "block", marginTop: 12, color: "#64748b", wordBreak: "break-word" }}>{this.state.error.message}</small>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}