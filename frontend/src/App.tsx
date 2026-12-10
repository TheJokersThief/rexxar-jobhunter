import { useState } from "react";
import { Link, Navigate, NavLink, Route, Routes } from "react-router";
import { BackendStatus } from "./BackendStatus";
import { ClustersRoute } from "./ClustersPage";
import { CompaniesPage } from "./CompaniesPage";
import { JobDetailPage } from "./JobDetailPage";
import { JobsPage } from "./JobsPage";
import { PipelinePage } from "./PipelinePage";
import type { Draft } from "./RuleSetDrawer";
import { useEmbeddings } from "./useEmbeddings";

export function App() {
  // Unsaved Rule Set edits live here, so another screen does not lose them.
  const drafts = useState<Record<string, Draft>>({});
  const embeddings = useEmbeddings();
  return (
    <div className="shell">
      <header>
        <h1>
          <Link to="/">Rexxar Jobhunter</Link>
        </h1>
        <nav aria-label="Main">
          <NavLink to="/" end>
            Jobs
          </NavLink>
          {embeddings && <NavLink to="/clusters">Clusters</NavLink>}
          <NavLink to="/companies">Companies</NavLink>
          <NavLink to="/pipeline">Pipeline</NavLink>
        </nav>
      </header>
      <main>
        <Routes>
          <Route path="/" element={<JobsPage drafts={drafts} />} />
          <Route path="/jobs/:id" element={<JobDetailPage />} />
          <Route path="/clusters" element={<ClustersRoute />} />
          <Route path="/companies" element={<CompaniesPage />} />
          <Route path="/pipeline" element={<PipelinePage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      <footer>
        <BackendStatus />
      </footer>
    </div>
  );
}
