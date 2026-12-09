import { Link, Navigate, Route, Routes } from "react-router";
import { BackendStatus } from "./BackendStatus";
import { JobsPage } from "./JobsPage";

export function App() {
  return (
    <div className="shell">
      <header>
        <h1>
          <Link to="/">Rexxar Jobhunter</Link>
        </h1>
      </header>
      <main>
        <Routes>
          <Route path="/" element={<JobsPage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      <footer>
        <BackendStatus />
      </footer>
    </div>
  );
}
