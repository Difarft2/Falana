import { useState } from 'react';
import {
  CONTAINER_BUDGETS,
  DEFERRED_ITEMS,
  DELIVERABLE_FILES,
  FILE_AREA_LABELS,
  IN_SCOPE_ITEMS,
  PINNED_DEPENDENCIES,
  SCHEMA_TABLES,
  type FileArea,
  computeResourceTotals,
  filterFilesByArea,
} from '../foundation/spec';

const AREAS: FileArea[] = ['all', 'core', 'ai-runtime', 'infrastructure', 'dashboard-ci'];

export function OverviewSection() {
  const [area, setArea] = useState<FileArea>('all');
  const totals = computeResourceTotals(CONTAINER_BUDGETS);
  const visibleFiles = filterFilesByArea(DELIVERABLE_FILES, area);

  return (
    <div className="space-y-14">
      <section aria-label="Foundation summary metrics">
        <div className="grid grid-cols-2 border-y border-slate-200 bg-white lg:grid-cols-4">
          <div className="border-b border-r border-slate-200 px-6 py-5 lg:border-b-0">
            <p className="text-sm text-slate-600">Compose services</p>
            <p className="mt-1 font-mono text-2xl font-medium tabular-nums text-slate-900">
              {CONTAINER_BUDGETS.length}
            </p>
          </div>
          <div className="border-b border-slate-200 px-6 py-5 lg:border-b-0 lg:border-r">
            <p className="text-sm text-slate-600">Memory ceiling</p>
            <p className="mt-1 font-mono text-2xl font-medium tabular-nums text-slate-900">
              {totals.totalMemoryMB.toLocaleString()} MB
            </p>
          </div>
          <div className="border-r border-slate-200 px-6 py-5">
            <p className="text-sm text-slate-600">CPU cap</p>
            <p className="mt-1 font-mono text-2xl font-medium tabular-nums text-slate-900">
              {totals.totalCpus.toFixed(2)}
            </p>
          </div>
          <div className="px-6 py-5">
            <p className="text-sm text-slate-600">PostgreSQL tables</p>
            <p className="mt-1 font-mono text-2xl font-medium tabular-nums text-slate-900">
              {SCHEMA_TABLES.length}
            </p>
          </div>
        </div>
      </section>

      <section aria-labelledby="scope-heading">
        <div className="mb-5">
          <h2 id="scope-heading" className="text-2xl font-semibold tracking-tight text-slate-900">
            Scope Boundary
          </h2>
          <p className="mt-1 max-w-2xl text-sm text-slate-600">
            Strict separation between what ships in TASK-001 and features deliberately left out
            until later approved handoffs.
          </p>
        </div>

        <div className="grid gap-10 lg:grid-cols-2">
          <div>
            <h3 className="border-b border-slate-200 pb-2.5 text-base font-semibold text-slate-900">
              In Scope (Phase 1)
            </h3>
            <ul className="divide-y divide-slate-200">
              {IN_SCOPE_ITEMS.map((item) => (
                <li key={item.label} className="py-3.5">
                  <div className="flex items-baseline justify-between gap-4">
                    <span className="text-sm font-medium text-slate-900">{item.label}</span>
                    <span className="shrink-0 font-mono text-xs text-slate-500">{item.phase}</span>
                  </div>
                  <p className="mt-1 text-sm text-slate-600">{item.detail}</p>
                </li>
              ))}
            </ul>
          </div>

          <div>
            <h3 className="border-b border-slate-200 pb-2.5 text-base font-semibold text-slate-900">
              Deferred (Not Implemented)
            </h3>
            <ul className="divide-y divide-slate-200">
              {DEFERRED_ITEMS.map((item) => (
                <li key={item.label} className="py-3.5">
                  <div className="flex items-baseline justify-between gap-4">
                    <span className="text-sm font-medium text-slate-900">{item.label}</span>
                    <span className="shrink-0 font-mono text-xs text-slate-500">{item.phase}</span>
                  </div>
                  <p className="mt-1 text-sm text-slate-600">{item.detail}</p>
                </li>
              ))}
            </ul>
          </div>
        </div>
      </section>

      <section aria-labelledby="files-heading">
        <div className="mb-5 flex flex-col gap-4 md:flex-row md:items-end md:justify-between">
          <div>
            <h2 id="files-heading" className="text-2xl font-semibold tracking-tight text-slate-900">
              Deliverable Tree
            </h2>
            <p className="mt-1 text-sm text-slate-600">
              Showing <span className="font-mono tabular-nums">{visibleFiles.length}</span> of{' '}
              <span className="font-mono tabular-nums">{DELIVERABLE_FILES.length}</span> tracked
              monorepo entries.
            </p>
          </div>

          <div
            className="flex flex-wrap gap-1 rounded-lg bg-slate-200/70 p-1"
            role="group"
            aria-label="Filter files by area"
          >
            {AREAS.map((key) => {
              const active = area === key;
              return (
                <button
                  key={key}
                  type="button"
                  onClick={() => setArea(key)}
                  aria-pressed={active}
                  className={`min-h-9 shrink-0 whitespace-nowrap rounded-md px-3 py-1.5 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-900 ${
                    active
                      ? 'bg-white text-slate-900 shadow-xs'
                      : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  {FILE_AREA_LABELS[key]}
                </button>
              );
            })}
          </div>
        </div>

        <div className="overflow-x-auto rounded-lg border border-slate-200 bg-white">
          <table className="w-full min-w-[600px] border-collapse text-left text-sm">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Path
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Purpose
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200">
              {visibleFiles.map((file) => (
                <tr key={file.path} className="hover:bg-slate-50/70">
                  <td className="px-4 py-2.5 font-mono text-xs text-slate-900">{file.path}</td>
                  <td className="px-4 py-2.5 text-slate-600">{file.role}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      <section aria-labelledby="versions-heading">
        <div className="mb-5">
          <h2 id="versions-heading" className="text-2xl font-semibold tracking-tight text-slate-900">
            Pinned Versions
          </h2>
          <p className="mt-1 text-sm text-slate-600">
            Verified stable versions pinned across Go, Python, Docker images, and CI.
          </p>
        </div>

        <div className="overflow-x-auto rounded-lg border border-slate-200 bg-white">
          <table className="w-full min-w-[600px] border-collapse text-left text-sm">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Component
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Package / Image
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Version
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Defined in
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200">
              {PINNED_DEPENDENCIES.map((dep) => (
                <tr key={`${dep.component}-${dep.name}`} className="hover:bg-slate-50/70">
                  <td className="px-4 py-2.5 text-slate-600">{dep.component}</td>
                  <td className="px-4 py-2.5 font-mono text-xs text-slate-900">{dep.name}</td>
                  <td className="px-4 py-2.5 font-mono text-xs tabular-nums text-slate-900">
                    {dep.version}
                  </td>
                  <td className="px-4 py-2.5 text-slate-600">{dep.source}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
