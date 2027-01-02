import { Route, Routes } from "react-router";
import { PartsBook } from "./dev/PartsBook";
import { ROUTE_PATTERNS } from "./routes";
import { OneAction } from "./screens/console/OneAction";

/** One line per built screen. Everything else shows NotBuilt until its piece is done. */
export function App() {
  return (
    <div className="page"><Routes>
      <Route path={ROUTE_PATTERNS["console-action"]} element={<OneAction />} />
      <Route path="/parts" element={<PartsBook />} />
      <Route path="*" element={<NotBuilt />} />
    </Routes></div>
  );
}

function NotBuilt() {
  return <p style={{ padding: 48 }}>This screen isn’t built yet. Look it up in design/routes.json.</p>;
}
