import { useState } from 'react';
import { ContractsSection } from './components/ContractsSection';
import { OverviewSection } from './components/OverviewSection';
import { SchemaSection } from './components/SchemaSection';
import { TopologySection } from './components/TopologySection';
import type { SectionId } from './foundation/spec';

const NAV_ITEMS: { id: SectionId; label: string }[] = [
  { id: 'overview', label: 'Overview' },
  { id: 'topology', label: 'Topology' },
  { id: 'schema', label: 'Schema' },
  { id: 'contracts', label: 'Contracts' },
];

export default function App() {
  const [activeSection, setActiveSection] = useState<SectionId>('overview');

  const openQuickStart = () => {
    setActiveSection('contracts');
    window.requestAnimationFrame(() => {
      document.getElementById('quick-start')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
  };

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900">
      <header className="border-b border-slate-200 bg-white">
        <div className="mx-auto flex max-w-[1160px] flex-wrap items-center justify-between gap-x-8 gap-y-3 px-5 py-4 lg:px-10">
          <a
            href="#top"
            onClick={(e) => {
              e.preventDefault();
              setActiveSection('overview');
            }}
            className="shrink-0 whitespace-nowrap font-display text-lg font-bold tracking-tight text-slate-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-900"
          >
            FALA
          </a>

          <nav
            aria-label="Foundation sections"
            className="order-3 flex w-full items-center gap-6 overflow-x-auto border-t border-slate-100 pt-2 md:order-2 md:w-auto md:border-t-0 md:pt-0"
          >
            {NAV_ITEMS.map((item) => {
              const active = activeSection === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  onClick={() => setActiveSection(item.id)}
                  aria-current={active ? 'page' : undefined}
                  className={`min-h-10 shrink-0 whitespace-nowrap border-b-2 px-0.5 text-sm font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-900 ${
                    active
                      ? 'border-blue-900 text-slate-900'
                      : 'border-transparent text-slate-600 hover:text-slate-900'
                  }`}
                >
                  {item.label}
                </button>
              );
            })}
          </nav>

          <div className="order-2 shrink-0 md:order-3">
            <button
              type="button"
              onClick={openQuickStart}
              className="min-h-10 shrink-0 whitespace-nowrap rounded-md bg-blue-900 px-4 py-2 text-sm font-medium text-white transition-colors hover:bg-blue-950 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-900"
            >
              Quick Start
            </button>
          </div>
        </div>
      </header>

      <main id="top" className="mx-auto max-w-[1160px] px-5 py-10 lg:px-10 lg:py-14">
        <div className="mb-10 max-w-3xl">
          <p className="text-sm text-slate-600">
            TASK-001 <span aria-hidden="true">·</span> Gate 1 DEV Baseline{' '}
            <span aria-hidden="true">·</span> v0.2.0
          </p>
          <h1 className="mt-2 text-balance text-3xl font-bold tracking-tight text-slate-900 sm:text-4xl">
            Phase 1 Monorepo Foundation
          </h1>
          <p className="mt-3 text-base leading-relaxed text-slate-600">
            Reference view of the generated FALA Wave 1 repository baseline — Go Core, Python AI
            Runtime, PostgreSQL 16 migrations, Nginx reverse proxy, and Docker Compose DEV limits.
            This preview wrapper is separate from the minimal static placeholder served by Nginx at{' '}
            <code className="text-sm text-slate-800">apps/dashboard/index.html</code>.
          </p>
        </div>

        {activeSection === 'overview' && <OverviewSection />}
        {activeSection === 'topology' && <TopologySection />}
        {activeSection === 'schema' && <SchemaSection />}
        {activeSection === 'contracts' && <ContractsSection />}
      </main>

      <footer className="mt-16 border-t border-slate-200 bg-white">
        <div className="mx-auto flex max-w-[1160px] flex-wrap items-center justify-between gap-4 px-5 py-5 text-xs text-slate-500 lg:px-10">
          <span>FALA · Gate 1 DEV Only (STAGING/PROD gated on REV-2026-001 Gate 2)</span>
          <span>No PIN auth, chat, providers, or memory UI in Phase 1</span>
        </div>
      </footer>
    </div>
  );
}
