import { Anchor, Group } from "@mantine/core";
import { useState } from "react";
import { Link, Navigate, NavLink, Route, Routes } from "react-router";
import { AppliedPage } from "./AppliedPage";
import { AssessRoute } from "./AssessPage";
import { BackendStatus } from "./BackendStatus";
import { ClustersRoute } from "./ClustersPage";
import { CompaniesPage } from "./CompaniesPage";
import { InboxLink } from "./InboxLink";
import { InboxRoute } from "./InboxPage";
import { JobDetailPage } from "./JobDetailPage";
import { JobsPage } from "./JobsPage";
import { LookControl } from "./look";
import { Mark } from "./marks";
import { PipelinePage } from "./PipelinePage";
import type { Draft } from "./RuleSetDrawer";
import { RuleSetsPage } from "./RuleSetsPage";
import { ShortlistPage } from "./ShortlistPage";
import { TelemetryRoute } from "./TelemetryRoute";
import { useAssessmentEnabled } from "./useAssessmentEnabled";
import { useEmbeddings } from "./useEmbeddings";
import { useTelemetryEnabled } from "./useTelemetryEnabled";

export function App() {
  // Unsaved Rule Set edits live here, so another screen does not lose them.
  const drafts = useState<Record<string, Draft>>({});
  const embeddings = useEmbeddings();
  const assessment = useAssessmentEnabled();
  const telemetry = useTelemetryEnabled();
  return (
    <>
      {/* biome-ignore lint/a11y/useValidAnchor: it is a link to a part of this page */}
      <a
        className="skip"
        href="#main"
        onClick={(event) => {
          // Only the focus moves. A new hash would be a new page for the router.
          event.preventDefault();
          document.getElementById("main")?.focus();
        }}
      >
        Skip to content
      </a>
      <header className="header">
        <h1 className="brand">
          <Anchor component={Link} to="/" inherit c="inherit" underline="never">
            <Mark />
            Rexxar Jobhunter
          </Anchor>
        </h1>
        <nav aria-label="Main" className="nav">
          <InboxLink />
          <NavLink to="/shortlist">Shortlist</NavLink>
          <NavLink to="/applied">Applied</NavLink>
          <NavLink to="/jobs" end>
            All Jobs
          </NavLink>
          <NavLink to="/rule-sets">Rule Sets</NavLink>
          {embeddings && <NavLink to="/clusters">Clusters</NavLink>}
          {assessment && <NavLink to="/assess">Assess</NavLink>}
          <NavLink to="/companies">Companies</NavLink>
          {telemetry && <NavLink to="/telemetry">Telemetry</NavLink>}
        </nav>
        <Group gap="sm" wrap="nowrap" className="header-end">
          <BackendStatus />
          <LookControl />
        </Group>
      </header>
      <main className="main" id="main" tabIndex={-1}>
        <Routes>
          <Route path="/" element={<InboxRoute />} />
          <Route path="/jobs" element={<JobsPage drafts={drafts} />} />
          <Route path="/rule-sets" element={<RuleSetsPage drafts={drafts} />} />
          <Route path="/shortlist" element={<ShortlistPage />} />
          <Route path="/applied" element={<AppliedPage />} />
          <Route path="/jobs/:id" element={<JobDetailPage />} />
          <Route path="/clusters" element={<ClustersRoute />} />
          <Route path="/assess" element={<AssessRoute />} />
          <Route path="/companies" element={<CompaniesPage />} />
          <Route path="/telemetry" element={<TelemetryRoute />} />
          <Route path="/pipeline" element={<PipelinePage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      <footer className="footer">
        <NavLink to="/pipeline" className="system">
          System
        </NavLink>
      </footer>
    </>
  );
}
