import { useState } from 'react';
import migrationDownSql from '../../apps/core/migrations/000001_wave1_baseline.down.sql?raw';
import migrationUpSql from '../../apps/core/migrations/000001_wave1_baseline.up.sql?raw';
import { SCHEMA_TABLES } from '../foundation/spec';

export function SchemaSection() {
  const [selectedTable, setSelectedTable] = useState(SCHEMA_TABLES[0].name);
  const [mode, setMode] = useState<'columns' | 'sql'>('columns');
  const [sqlDirection, setSqlDirection] = useState<'up' | 'down'>('up');

  const current = SCHEMA_TABLES.find((t) => t.name === selectedTable) ?? SCHEMA_TABLES[0];

  return (
    <section aria-labelledby="schema-heading" className="space-y-6">
      <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h2 id="schema-heading" className="text-2xl font-semibold tracking-tight text-slate-900">
            PostgreSQL 16 Baseline (8 Tables)
          </h2>
          <p className="mt-1 max-w-2xl text-sm text-slate-600">
            Owned exclusively by Go Core via <code className="text-slate-800">golang-migrate</code>{' '}
            and <code className="text-slate-800">SQLC</code>. Uses built-in{' '}
            <code className="text-slate-800">gen_random_uuid()</code> and the{' '}
            <code className="text-slate-800">simple</code> text search dictionary for bilingual
            Indonesian and English compatibility.
          </p>
        </div>

        <div
          className="flex shrink-0 gap-1 self-start rounded-lg bg-slate-200/70 p-1 sm:self-auto"
          role="group"
          aria-label="Schema view mode"
        >
          <button
            type="button"
            onClick={() => setMode('columns')}
            aria-pressed={mode === 'columns'}
            className={`min-h-9 whitespace-nowrap rounded-md px-3 py-1.5 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-900 ${
              mode === 'columns'
                ? 'bg-white text-slate-900 shadow-xs'
                : 'text-slate-600 hover:text-slate-900'
            }`}
          >
            Table Columns
          </button>
          <button
            type="button"
            onClick={() => setMode('sql')}
            aria-pressed={mode === 'sql'}
            className={`min-h-9 whitespace-nowrap rounded-md px-3 py-1.5 text-xs font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-900 ${
              mode === 'sql'
                ? 'bg-white text-slate-900 shadow-xs'
                : 'text-slate-600 hover:text-slate-900'
            }`}
          >
            Migration SQL
          </button>
        </div>
      </div>

      {mode === 'columns' ? (
        <div className="grid gap-6 lg:grid-cols-[260px_1fr]">
          <nav
            aria-label="Database tables"
            className="overflow-hidden rounded-lg border border-slate-200 bg-white"
          >
            <ul className="divide-y divide-slate-200">
              {SCHEMA_TABLES.map((table) => {
                const active = table.name === current.name;
                return (
                  <li key={table.name}>
                    <button
                      type="button"
                      onClick={() => setSelectedTable(table.name)}
                      aria-current={active ? 'true' : undefined}
                      className={`flex min-h-11 w-full items-center justify-between gap-2 px-4 py-2.5 text-left text-sm transition-colors focus-visible:outline-2 focus-visible:outline-inset focus-visible:outline-blue-900 ${
                        active
                          ? 'bg-slate-100 font-medium text-blue-950'
                          : 'text-slate-700 hover:bg-slate-50'
                      }`}
                    >
                      <span className="truncate font-mono text-xs">{table.name}</span>
                      <span className="shrink-0 font-mono text-xs tabular-nums text-slate-500">
                        {table.columns.length}
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </nav>

          <div className="min-w-0 space-y-5 rounded-lg border border-slate-200 bg-white p-6">
            <div>
              <h3 className="font-mono text-lg font-semibold text-slate-900">{current.name}</h3>
              <p className="mt-1 text-sm text-slate-600">{current.purpose}</p>
            </div>

            <div className="overflow-x-auto border-y border-slate-200">
              <table className="w-full min-w-[540px] border-collapse text-left text-sm">
                <thead>
                  <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                    <th scope="col" className="px-3 py-2 font-medium">
                      Column
                    </th>
                    <th scope="col" className="px-3 py-2 font-medium">
                      Type
                    </th>
                    <th scope="col" className="px-3 py-2 font-medium">
                      Constraints
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-200">
                  {current.columns.map((col) => (
                    <tr key={col.name}>
                      <td className="px-3 py-2 font-mono text-xs text-slate-900">{col.name}</td>
                      <td className="px-3 py-2 font-mono text-xs text-slate-700">{col.type}</td>
                      <td className="px-3 py-2 font-mono text-xs text-slate-600">
                        {col.constraints}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <div>
              <h4 className="text-sm font-medium text-slate-900">Indexes &amp; Uniqueness</h4>
              <ul className="mt-2 space-y-1 font-mono text-xs text-slate-600">
                {current.indexes.map((idx) => (
                  <li key={idx}>{idx}</li>
                ))}
              </ul>
            </div>
          </div>
        </div>
      ) : (
        <div className="overflow-hidden rounded-lg border border-slate-200 bg-white">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-slate-50/80 px-4 py-2.5">
            <span className="font-mono text-xs text-slate-700">
              apps/core/migrations/000001_wave1_baseline.{sqlDirection}.sql
            </span>
            <div className="flex gap-1" role="group" aria-label="Migration SQL direction">
              <button
                type="button"
                onClick={() => setSqlDirection('up')}
                aria-pressed={sqlDirection === 'up'}
                className={`min-h-8 rounded px-2.5 py-1 font-mono text-xs transition-colors ${
                  sqlDirection === 'up'
                    ? 'bg-blue-900 text-white'
                    : 'text-slate-600 hover:bg-slate-200/70 hover:text-slate-900'
                }`}
              >
                up.sql
              </button>
              <button
                type="button"
                onClick={() => setSqlDirection('down')}
                aria-pressed={sqlDirection === 'down'}
                className={`min-h-8 rounded px-2.5 py-1 font-mono text-xs transition-colors ${
                  sqlDirection === 'down'
                    ? 'bg-blue-900 text-white'
                    : 'text-slate-600 hover:bg-slate-200/70 hover:text-slate-900'
                }`}
              >
                down.sql
              </button>
            </div>
          </div>
          <pre className="max-h-[540px] overflow-auto p-5 text-xs leading-relaxed text-slate-800">
            {sqlDirection === 'up' ? migrationUpSql : migrationDownSql}
          </pre>
        </div>
      )}
    </section>
  );
}
