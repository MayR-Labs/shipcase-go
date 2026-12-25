"use client";
import { useEffect, useState } from "react";

export function Clicker() {
  const [n, set] = useState(0);
  useEffect(() => void fetch("/api/seen", { method: "POST" }), []);
  return (
    <button type="button" onClick={() => set(n + 1)}>
      Clicked {n}
    </button>
  );
}
