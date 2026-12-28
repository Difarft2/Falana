import { Check, Copy } from 'lucide-react';
import { useState } from 'react';
import {
  AI_HEALTH_EXAMPLES,
  CORE_HEALTH_EXAMPLES,
  QUICK_COMMANDS,
} from '../foundation/spec';

async function copyText(value: string): Promise<boolean> {
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value);
      return true;
    } catch {
      // Fall through to execCommand fallback below.
    }
  }
  try {
    const textarea = document.createElement('textarea');
    textarea.value = value;
    textarea.setAttribute('readonly', '');
    textarea.className = 'sr-only';
    document.body.appendChild(textarea);
    textarea.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(textarea);
    return ok;
  } catch {
    return false;
  }
}

export function ContractsSection() {
  const [coreCase, setCoreCase] = useState<'ok' | 'degraded'>('ok');
  const [aiCase, setAiCase] = useState<'ok' | 'missing' | 'invalid'>('ok');
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const handleCopy = async (id: string, command: string) => {
    const ok = await copyText(command);
    if (ok) {
      setCopiedId(id);
      window.setTimeout(() => {
        setCopiedId((prev) => (prev === id ? null : prev));
      }, 1800);
    }
  };

  return (
    <div className="space-y-14">
      <section aria-labelledby="contracts-heading" className="space-y-6">
        <div>
          <h2 id="contracts-heading" className="text-2xl font-semibold tracking-tight text-slate-900">
            Phase 1 Endpoint Contracts
          </h2>
          <p className="mt-1 max-w-2xl text-sm text-slate-600">
            Only the two health endpoints are active in Phase 1. All other routes return HTTP 404
            (or HTTP 401/403 under <code className="text-slate-800">/internal/*</code> before route
            resolution).
          </p>
        </div>

        <div className="grid items-start gap-6 lg:grid-cols-2">
          <article className="flex flex-col rounded-lg border border-slate-200 bg-white p-6">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p className="text-xs text-slate-500">External via Nginx · Unauthenticated</p>
                <h3 className="mt-1 font-mono text-base font-semibold text-slate-900">
                  GET /api/v1/health
                </h3>
              </div>
              <div
                className="flex gap-1 rounded-md bg-slate-100 p-1"
                role="group"
                aria-label="Core health sample response"
              >
                <button
                  type="button"
                  onClick={() => setCoreCase('ok')}
                  aria-pressed={coreCase === 'ok'}
                  className={`min-h-8 whitespace-nowrap rounded px-2.5 py-1 text-xs font-medium transition-colors ${
                    coreCase === 'ok'
                      ? 'bg-white text-slate-900 shadow-xs'
                      : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  200 OK
                </button>
                <button
                  type="button"
                  onClick={() => setCoreCase('degraded')}
                  aria-pressed={coreCase === 'degraded'}
                  className={`min-h-8 whitespace-nowrap rounded px-2.5 py-1 text-xs font-medium transition-colors ${
                    coreCase === 'degraded'
                      ? 'bg-white text-slate-900 shadow-xs'
                      : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  503 Degraded
                </button>
              </div>
            </div>
            <p className="mt-3 text-sm text-slate-600">
              Probes PostgreSQL and Python AI Runtime concurrently with a bounded timeout. Returns
              sanitized error labels without leaking DSNs or tokens.
            </p>
            <p className="mt-4 font-mono text-xs text-slate-500">
              {CORE_HEALTH_EXAMPLES[coreCase].status}
            </p>
            <pre className="mt-1.5 overflow-x-auto rounded-md border border-slate-200 bg-slate-50 p-4 text-xs leading-relaxed text-slate-800">
              {CORE_HEALTH_EXAMPLES[coreCase].body}
            </pre>
          </article>

          <article className="flex flex-col rounded-lg border border-slate-200 bg-white p-6">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <p className="text-xs text-slate-500">
                  Internal network only · Requires X-Internal-Service-Token
                </p>
                <h3 className="mt-1 font-mono text-base font-semibold text-slate-900">
                  GET /internal/v1/health
                </h3>
              </div>
              <div
                className="flex gap-1 rounded-md bg-slate-100 p-1"
                role="group"
                aria-label="AI Runtime health sample response"
              >
                <button
                  type="button"
                  onClick={() => setAiCase('ok')}
                  aria-pressed={aiCase === 'ok'}
                  className={`min-h-8 whitespace-nowrap rounded px-2.5 py-1 text-xs font-medium transition-colors ${
                    aiCase === 'ok'
                      ? 'bg-white text-slate-900 shadow-xs'
                      : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  200 OK
                </button>
                <button
                  type="button"
                  onClick={() => setAiCase('missing')}
                  aria-pressed={aiCase === 'missing'}
                  className={`min-h-8 whitespace-nowrap rounded px-2.5 py-1 text-xs font-medium transition-colors ${
                    aiCase === 'missing'
                      ? 'bg-white text-slate-900 shadow-xs'
                      : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  401 Missing
                </button>
                <button
                  type="button"
                  onClick={() => setAiCase('invalid')}
                  aria-pressed={aiCase === 'invalid'}
                  className={`min-h-8 whitespace-nowrap rounded px-2.5 py-1 text-xs font-medium transition-colors ${
                    aiCase === 'invalid'
                      ? 'bg-white text-slate-900 shadow-xs'
                      : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  403 Invalid
                </button>
              </div>
            </div>
            <p className="mt-3 text-sm text-slate-600">
              Verified with constant-time <code className="text-slate-800">hmac.compare_digest</code>
              . Public FastAPI docs (<code className="text-slate-800">/docs</code>,{' '}
              <code className="text-slate-800">/redoc</code>,{' '}
              <code className="text-slate-800">/openapi.json</code>) are disabled.
            </p>
            <p className="mt-4 font-mono text-xs text-slate-500">
              {AI_HEALTH_EXAMPLES[aiCase].status}
            </p>
            <pre className="mt-1.5 overflow-x-auto rounded-md border border-slate-200 bg-slate-50 p-4 text-xs leading-relaxed text-slate-800">
              {AI_HEALTH_EXAMPLES[aiCase].body}
            </pre>
          </article>
        </div>
      </section>

      <section id="quick-start" aria-labelledby="quickstart-heading" className="space-y-5">
        <div>
          <h2 id="quickstart-heading" className="text-2xl font-semibold tracking-tight text-slate-900">
            Run Locally (Docker Compose DEV)
          </h2>
          <p className="mt-1 max-w-2xl text-sm text-slate-600">
            Docker and PostgreSQL are not available inside this preview sandbox; run these commands
            on your local workstation to verify the full 4-container stack and migrations.
          </p>
        </div>

        <div className="divide-y divide-slate-200 rounded-lg border border-slate-200 bg-white">
          {QUICK_COMMANDS.map((item, idx) => {
            const isCopied = copiedId === item.id;
            return (
              <div key={item.id} className="p-5">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <h3 className="text-sm font-semibold text-slate-900">
                      0{idx + 1}. {item.title}
                    </h3>
                    <p className="mt-0.5 text-xs text-slate-600">{item.note}</p>
                  </div>
                  <button
                    type="button"
                    onClick={() => handleCopy(item.id, item.command)}
                    aria-label={isCopied ? `Copied ${item.title}` : `Copy ${item.title}`}
                    className="inline-flex min-h-9 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-medium text-slate-700 transition-colors hover:bg-slate-100 hover:text-slate-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-900"
                  >
                    {isCopied ? (
                      <>
                        <Check className="h-3.5 w-3.5" aria-hidden="true" />
                        Copied
                      </>
                    ) : (
                      <>
                        <Copy className="h-3.5 w-3.5" aria-hidden="true" />
                        Copy
                      </>
                    )}
                  </button>
                </div>
                <pre className="mt-3 overflow-x-auto rounded-md bg-slate-900 px-4 py-3 text-xs text-slate-100">
                  {item.command}
                </pre>
              </div>
            );
          })}
        </div>
      </section>
    </div>
  );
}
