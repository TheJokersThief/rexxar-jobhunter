// PROTOTYPE: three structurally different layouts. Read-only, stub data, no persistence.
import { useState } from "react";
import { type Rule, type Scored, type SortKey, describe, money, newRule } from "./data";
import { RuleRow } from "./RuleRow";

interface ViewProps {
  rules: Rule[];
  setRules: (r: Rule[]) => void;
  rows: Scored[];
  total: number;
  dropped: number;
  showClosed: boolean;
  setShowClosed: (v: boolean) => void;
  showIgnored: boolean;
  setShowIgnored: (v: boolean) => void;
  sort: SortKey;
  setSort: (s: SortKey) => void;
}

function Toggles(p: ViewProps) {
  return (
    <div className="toggles">
      <label>
        <input type="checkbox" checked={p.showClosed} onChange={(e) => p.setShowClosed(e.target.checked)} /> closed
      </label>
      <label>
        <input type="checkbox" checked={p.showIgnored} onChange={(e) => p.setShowIgnored(e.target.checked)} /> ignored
      </label>
      <label>
        sort{" "}
        <select value={p.sort} onChange={(e) => p.setSort(e.target.value as SortKey)}>
          <option value="score">score</option>
          <option value="age">newest</option>
          <option value="title">title</option>
        </select>
      </label>
    </div>
  );
}

const dot = { match: "#2a9d4b", nomatch: "#c8c8c8", unknown: "#e0a100" } as const;

function Editor(p: ViewProps) {
  const update = (r: Rule) => p.setRules(p.rules.map((x) => (x.id === r.id ? r : x)));
  return (
    <div>
      {p.rules.map((r) => (
        <RuleRow key={r.id} rule={r} onChange={update} onRemove={() => p.setRules(p.rules.filter((x) => x.id !== r.id))} />
      ))}
      <button type="button" onClick={() => p.setRules([...p.rules, newRule()])}>
        + rule
      </button>
    </div>
  );
}

/** A: editor always visible on the left, dense table on the right. */
export function VariantA(p: ViewProps) {
  return (
    <div className="a-grid">
      <aside>
        <h2>Rule Set: Remote senior</h2>
        <Editor {...p} />
        <p className="preview">
          <b>{p.rows.length}</b> match, {p.dropped} dropped by rules
        </p>
      </aside>
      <section>
        <Toggles {...p} />
        <table>
          <thead>
            <tr>
              <th />
              <th>Title</th>
              <th>Company</th>
              <th>Mode</th>
              <th>Salary</th>
              <th>Age</th>
              <th>Score</th>
              <th>Rules</th>
            </tr>
          </thead>
          <tbody>
            {p.rows.slice(0, 40).map((s) => (
              <tr key={s.job.id} className={s.job.closed ? "faded" : ""}>
                <td>{s.job.isNew ? <span className="badge">NEW</span> : ""}</td>
                <td>{s.job.title}</td>
                <td>{s.job.company}</td>
                <td>
                  {s.job.workMode}
                  {s.job.workModeSource === "keyword" ? "*" : ""}
                </td>
                <td>{money(s.job)}</td>
                <td>{s.job.ageDays}d</td>
                <td>
                  <b>{s.score}</b>
                </td>
                <td>
                  {s.breakdown.map((b) => (
                    <span key={b.rule.id} className="sq" title={`${describe(b.rule)}: ${b.outcome}`} style={{ background: dot[b.outcome] }} />
                  ))}
                  {s.job.redFlags.length > 0 && <span title={s.job.redFlags[0]?.evidence}> ⚑</span>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  );
}

/** B: result cards with explicit match chips, the editor opens in a drawer. */
export function VariantB(p: ViewProps) {
  const [open, setOpen] = useState(false);
  return (
    <div className="b-wrap">
      <header className="b-top">
        <h2>Remote senior</h2>
        <span>{p.rows.length} jobs</span>
        <Toggles {...p} />
        <button type="button" onClick={() => setOpen(!open)}>
          {open ? "Close rules" : "Edit rules"}
        </button>
      </header>
      <div className="b-body">
        <div className="b-cards">
          {p.rows.slice(0, 25).map((s) => (
            <article key={s.job.id} className={`card ${s.job.closed ? "faded" : ""}`}>
              <div className="card-head">
                <h3>
                  {s.job.isNew && <span className="badge">NEW</span>} {s.job.title}
                </h3>
                <span className="score">{s.score}</span>
              </div>
              <p>
                {s.job.company} · {s.job.location} · {s.job.workMode} · {money(s.job)} · {s.job.ageDays}d
              </p>
              <div className="chips">
                {s.breakdown
                  .filter((b) => b.rule.kind === "weight")
                  .map((b) => (
                    <span key={b.rule.id} className={`chip ${b.outcome}`}>
                      {b.points ? `+${b.points}` : b.outcome === "unknown" ? "?" : "0"} {describe(b.rule).split(" +")[0]}
                    </span>
                  ))}
                {s.job.redFlags.map((f) => (
                  <span key={f.id} className={`chip flag ${f.severity}`} title={f.evidence}>
                    ⚑ {f.id}
                  </span>
                ))}
              </div>
            </article>
          ))}
        </div>
        {open && (
          <div className="b-drawer">
            <h3>Rules</h3>
            <Editor {...p} />
            <p className="preview">
              {p.rows.length} match · top: {p.rows[0]?.job.title ?? "none"}
            </p>
          </div>
        )}
      </div>
    </div>
  );
}

/** C: a query bar of rule pills, compact table, and a score waterfall for the selected Job. */
export function VariantC(p: ViewProps) {
  const [editing, setEditing] = useState<number | null>(null);
  const [selected, setSelected] = useState<number | null>(null);
  const update = (r: Rule) => p.setRules(p.rules.map((x) => (x.id === r.id ? r : x)));
  const sel = p.rows.find((s) => s.job.id === selected) ?? p.rows[0];
  return (
    <div className="c-wrap">
      <div className="c-bar">
        {p.rules.map((r) => (
          <button type="button" key={r.id} className={`pill ${r.kind}`} onClick={() => setEditing(editing === r.id ? null : r.id)}>
            {r.kind} · {describe(r)}
          </button>
        ))}
        <button type="button" className="pill add" onClick={() => p.setRules([...p.rules, newRule()])}>
          + rule
        </button>
        <span className="count">{p.rows.length} results</span>
      </div>
      {editing !== null && p.rules.find((r) => r.id === editing) && (
        <div className="c-edit">
          <RuleRow rule={p.rules.find((r) => r.id === editing) as Rule} onChange={update} onRemove={() => (p.setRules(p.rules.filter((x) => x.id !== editing)), setEditing(null))} />
        </div>
      )}
      <Toggles {...p} />
      <div className="c-split">
        <ul className="c-list">
          {p.rows.slice(0, 40).map((s) => (
            <li key={s.job.id} className={sel?.job.id === s.job.id ? "on" : ""} onClick={() => setSelected(s.job.id)} onKeyDown={() => setSelected(s.job.id)}>
              <span className="score">{s.score}</span>
              <span>
                {s.job.isNew && <span className="badge">NEW</span>} {s.job.title} <small>{s.job.company}</small>
              </span>
              <small>{s.job.ageDays}d</small>
            </li>
          ))}
        </ul>
        {sel && (
          <div className="c-detail">
            <h3>{sel.job.title}</h3>
            <p>
              {sel.job.company} ({sel.job.maturity}) · {sel.job.location} · {sel.job.workMode} via {sel.job.workModeSource} · {money(sel.job)}
            </p>
            <h4>Why {sel.score}?</h4>
            {sel.breakdown.map((b) => (
              <div key={b.rule.id} className="bar-row">
                <span>{describe(b.rule)}</span>
                <span className="bar">
                  <i style={{ width: `${Math.min(100, Math.abs(b.points) * 3)}%`, background: b.points ? "#2a9d4b" : "#ddd" }} />
                </span>
                <span>{b.rule.kind === "weight" ? (b.points ? `+${b.points}` : b.outcome) : `${b.rule.kind}: ${b.outcome}`}</span>
              </div>
            ))}
            {sel.job.redFlags.map((f) => (
              <p key={f.id} className={`chip flag ${f.severity}`}>
                ⚑ {f.id}: “{f.evidence}”
              </p>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
