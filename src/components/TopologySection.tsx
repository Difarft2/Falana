import { ArrowRight } from 'lucide-react';
import {
  CONTAINER_BUDGETS,
  LXC_MEMORY_MB,
  computeResourceTotals,
  memorySharePercent,
} from '../foundation/spec';

export function TopologySection() {
  const totals = computeResourceTotals(CONTAINER_BUDGETS);

  return (
    <div className="space-y-14">
      <section aria-labelledby="network-heading">
        <div className="mb-6">
          <h2 id="network-heading" className="text-2xl font-semibold tracking-tight text-slate-900">
            Two-Network Isolation
          </h2>
          <p className="mt-1 max-w-2xl text-sm text-slate-600">
            Nginx binds strictly to host loopback and shares only the edge network with Go Core.
            PostgreSQL and Python AI Runtime live on a strictly internal Docker network with no
            published host ports and no Nginx route.
          </p>
        </div>

        <div className="grid items-stretch gap-4 lg:grid-cols-[1fr_auto_1fr_auto_1.2fr]">
          <div className="flex flex-col justify-center rounded-lg border border-slate-200 bg-white p-5">
            <p className="text-xs text-slate-500">Host loopback · fala_dev_edge</p>
            <p className="mt-1 font-mono text-sm font-medium text-slate-900">nginx</p>
            <p className="mt-1 font-mono text-xs text-slate-600">127.0.0.1:8080 -&gt; 80</p>
            <p className="mt-2.5 text-xs leading-relaxed text-slate-600">
              Serves static stub at /, proxies /api/v1/, strips client internal-token headers, and
              returns 404 for /internal/.
            </p>
          </div>

          <div className="flex items-center justify-center text-slate-400" aria-hidden="true">
            <ArrowRight className="h-5 w-5 rotate-90 lg:rotate-0" />
          </div>

          <div className="flex flex-col justify-center rounded-lg border border-blue-900/30 bg-white p-5">
            <p className="text-xs text-slate-600">fala_dev_edge + fala_dev_internal</p>
            <p className="mt-1 font-mono text-sm font-medium text-slate-900">fala-core</p>
            <p className="mt-1 font-mono text-xs text-slate-600">Go + Chi · :8081</p>
            <p className="mt-2.5 text-xs leading-relaxed text-slate-600">
              Sole PostgreSQL owner and control plane. Attaches X-Internal-Service-Token on
              internal calls to ai-runtime.
            </p>
          </div>

          <div className="flex items-center justify-center text-slate-400" aria-hidden="true">
            <ArrowRight className="h-5 w-5 rotate-90 lg:rotate-0" />
          </div>

          <div className="flex flex-col justify-between gap-3">
            <div className="rounded-lg border border-slate-200 bg-white p-5">
              <p className="text-xs text-slate-500">fala_dev_internal · internal: true</p>
              <p className="mt-1 font-mono text-sm font-medium text-slate-900">
                fala-ai-runtime
              </p>
              <p className="mt-1 font-mono text-xs text-slate-600">
                FastAPI · :8000 · No DB drivers
              </p>
            </div>
            <div className="rounded-lg border border-slate-200 bg-white p-5">
              <p className="text-xs text-slate-500">fala_dev_internal · internal: true</p>
              <p className="mt-1 font-mono text-sm font-medium text-slate-900">postgres</p>
              <p className="mt-1 font-mono text-xs text-slate-600">
                PostgreSQL 16 · :5432 · Named volume
              </p>
            </div>
          </div>
        </div>

        <p className="mt-4 max-w-3xl text-xs leading-relaxed text-slate-600">
          Phase 1 places <code className="text-slate-800">fala-ai-runtime</code> on an{' '}
          <code className="text-slate-800">internal: true</code> network because no external AI
          provider adapters exist yet. In Phase 3 (TASK-003), an egress-only network will be
          attached to <code className="text-slate-800">fala-ai-runtime</code> while keeping{' '}
          <code className="text-slate-800">postgres</code> strictly internal.
        </p>
      </section>

      <section aria-labelledby="budget-heading">
        <div className="mb-5">
          <h2 id="budget-heading" className="text-2xl font-semibold tracking-tight text-slate-900">
            Static Resource Ceiling (D-026)
          </h2>
          <p className="mt-1 text-sm text-slate-600">
            Allocated against the 2 vCPU / 2,048 MB Proxmox LXC target, leaving{' '}
            <span className="font-mono tabular-nums">{totals.headroomMemoryMB} MB</span> headroom
            for LXC OS, Docker daemon, and page cache.
          </p>
        </div>

        <div className="overflow-x-auto rounded-lg border border-slate-200 bg-white">
          <table className="w-full min-w-[680px] border-collapse text-left text-sm">
            <thead>
              <tr className="border-b border-slate-200 bg-slate-50/80 text-slate-600">
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Service
                </th>
                <th scope="col" className="px-4 py-2.5 text-right font-medium">
                  Memory
                </th>
                <th scope="col" className="w-40 px-4 py-2.5 font-medium">
                  Share of 2 GB
                </th>
                <th scope="col" className="px-4 py-2.5 text-right font-medium">
                  CPUs
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Host port
                </th>
                <th scope="col" className="px-4 py-2.5 font-medium">
                  Image / notes
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200">
              {CONTAINER_BUDGETS.map((item) => {
                const pct = memorySharePercent(item.memoryMB, LXC_MEMORY_MB);
                const barWidth =
                  item.memoryMB >= 512
                    ? 'w-1/4'
                    : item.memoryMB >= 128
                      ? 'w-[6.25%]'
                      : 'w-[3.125%]';
                return (
                  <tr key={item.service} className="align-top hover:bg-slate-50/70">
                    <td className="px-4 py-3 font-mono text-xs font-medium text-slate-900">
                      {item.service}
                    </td>
                    <td className="px-4 py-3 text-right font-mono text-xs tabular-nums text-slate-900">
                      {item.memoryMB} MB
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-2">
                        <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-slate-100">
                          <div className={`h-full bg-blue-900 ${barWidth}`} />
                        </div>
                        <span className="w-8 text-right font-mono text-xs tabular-nums text-slate-600">
                          {pct}%
                        </span>
                      </div>
                    </td>
                    <td className="px-4 py-3 text-right font-mono text-xs tabular-nums text-slate-900">
                      {item.cpus.toFixed(2)}
                    </td>
                    <td className="px-4 py-3 font-mono text-xs text-slate-700">{item.hostPort}</td>
                    <td className="px-4 py-3 text-xs text-slate-600">
                      <span className="block font-mono text-slate-800">{item.image}</span>
                      <span className="mt-0.5 block">{item.notes}</span>
                    </td>
                  </tr>
                );
              })}
            </tbody>
            <tfoot>
              <tr className="border-t border-slate-300 bg-slate-50 font-medium text-slate-900">
                <td className="px-4 py-3 text-sm">Total ceiling</td>
                <td className="px-4 py-3 text-right font-mono text-xs tabular-nums">
                  {totals.totalMemoryMB.toLocaleString()} MB
                </td>
                <td className="px-4 py-3 font-mono text-xs tabular-nums text-slate-600">
                  {memorySharePercent(totals.totalMemoryMB, LXC_MEMORY_MB)}% used
                </td>
                <td className="px-4 py-3 text-right font-mono text-xs tabular-nums">
                  {totals.totalCpus.toFixed(2)}
                </td>
                <td className="px-4 py-3 text-xs text-slate-600" colSpan={2}>
                  {totals.headroomMemoryMB} MB headroom remaining on 2,048 MB host
                </td>
              </tr>
            </tfoot>
          </table>
        </div>
      </section>
    </div>
  );
}
