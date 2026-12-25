import { useState } from "react";
import { createRoot } from "react-dom/client";

function App() {
  const [n, setN] = useState(0);
  return <button onClick={() => setN(n + 1)}>{location.pathname} clicked {n} times</button>;
}

createRoot(document.getElementById("root")).render(<App />);
