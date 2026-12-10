import { Anchor, Group } from "@mantine/core";
import { useState } from "react";
import { Link, Navigate, NavLink, Route, Routes } from "react-router";
import { AssessRoute } from "./AssessPage";
import { BackendStatus } from "./BackendStatus";
import { ClustersRoute } from "./ClustersPage";
import { ColorModeButton } from "./ColorModeButton";
import { CompaniesPage } from "./CompaniesPage";
import { JobDetailPage } from "./JobDetailPage";
import { JobsPage } from "./JobsPage";
import { PipelinePage } from "./PipelinePage";
import type { Draft } from "./RuleSetDrawer";
import { useAssessmentEnabled } from "./useAssessmentEnabled";
import { useEmbeddings } from "./useEmbeddings";

export function App() {
  // Unsaved Rule Set edits live here, so another screen does not lose them.
  const drafts = useState<Record<string, Draft>>({});
  const embeddings = useEmbeddings();
  const assessment = useAssessmentEnabled();
  return (
    <>
      <header className="header">
        <h1 className="brand">
          <Anchor component={Link} to="/" inherit c="inherit" underline="never">
            Rexxar Jobhunter
          </Anchor>
        </h1>
        <nav aria-label="Main" className="nav">
          <NavLink to="/" end>
            Jobs
          </NavLink>
          {embeddings && <NavLink to="/clusters">Clusters</NavLink>}
          {assessment && <NavLink to="/assess">Assess</NavLink>}
          <NavLink to="/companies">Companies</NavLink>
          <NavLink to="/pipeline">Pipeline</NavLink>
        </nav>
        <Group gap="sm" wrap="nowrap" className="header-end">
          <BackendStatus />
          <ColorModeButton />
        </Group>
      </header>
      <main className="main">
        <Routes>
          <Route path="/" element={<JobsPage drafts={drafts} />} />
          <Route path="/jobs/:id" element={<JobDetailPage />} />
          <Route path="/clusters" element={<ClustersRoute />} />
          <Route path="/assess" element={<AssessRoute />} />
          <Route path="/companies" element={<CompaniesPage />} />
          <Route path="/pipeline" element={<PipelinePage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
    </>
  );
}
