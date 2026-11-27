import { useEffect, useState } from "react";

type Health = "loading" | "ok" | "error";

export function App() {
  const [health, setHealth] = useState<Health>("loading");

  useEffect(() => {
    fetch("/healthz")
      .then((r) => setHealth(r.ok ? "ok" : "error"))
      .catch(() => setHealth("error"));
  }, []);

  return (
    <main style={{ fontFamily: "system-ui", padding: 32 }}>
      <h1>Procura</h1>
      <p>Procurement Management Platform</p>
      <p>Status API: {health}</p>
    </main>
  );
}
