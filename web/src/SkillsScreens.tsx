import { useEffect, useRef, useState } from 'preact/hooks';
import { showError, type Client, type Route } from './App';
import type { SkillSummary } from './gen/duq/client/v1/client_pb';
import { webApp } from './telegram';

interface RefEntry {
  id: number;
  path: string;
  content: string;
}

function referencesToList(refs: Record<string, string> | undefined, nextId: () => number): RefEntry[] {
  return Object.entries(refs ?? {})
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([path, content]) => ({ id: nextId(), path, content }));
}

function stripFrontmatter(raw: string): string {
  const normalized = raw.replace(/\r\n/g, '\n');
  if (!normalized.startsWith('---\n')) return normalized;
  const end = normalized.indexOf('\n---\n', 4);
  if (end < 0) return normalized;
  return normalized.slice(end + 5).replace(/^\n+/, '');
}

function canonicalRefKey(rawPath: string): string {
  return rawPath.includes('/') ? rawPath : `references/${rawPath}`;
}

export function SkillsScreen({ client, onOpenRoute }: { client: Client; onOpenRoute: (route: Route) => void }) {
  const [skills, setSkills] = useState<SkillSummary[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    setLoading(true);
    client
      .listSkills({})
      .then((res) => {
        if (active) setSkills(res.skills);
      })
      .catch(showError)
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [client]);

  return (
    <div>
      <div class="page-head">
        <h1 class="page-title">Skills</h1>
        <button type="button" class="btn-accent" onClick={() => onOpenRoute({ kind: 'add-skill' })}>
          + New
        </button>
      </div>

      <div class="section">
        {loading ? (
          <div class="skeleton-row">
            <div class="skeleton-line" />
            <div class="skeleton-line short" />
          </div>
        ) : skills.length === 0 ? (
          <div class="empty">No skills saved.</div>
        ) : (
          skills.map((s) => (
            <button
              type="button"
              class="row row-button"
              key={s.name}
              onClick={() => onOpenRoute({ kind: 'skill', name: s.name })}
            >
              <div class="row-main">
                <span class="title mono">{s.name}</span>
                {s.description && <span class="subtitle clamp-1">{s.description}</span>}
              </div>
              <div class="row-end">
                {s.references.length > 0 && (
                  <span class="badge mono">
                    {s.references.length === 1 ? '1 ref' : `${s.references.length} refs`}
                  </span>
                )}
                <span class="chevron" aria-hidden="true">›</span>
              </div>
            </button>
          ))
        )}
      </div>
    </div>
  );
}

export function SkillEditorScreen({
  client,
  mode,
  name,
  onSaved,
  onDeleted,
}: {
  client: Client;
  mode: 'create' | 'edit';
  name?: string;
  onSaved: (name: string) => void;
  onDeleted?: () => void;
}) {
  const nextRefId = useRef(0);
  const [slug, setSlug] = useState(name ?? '');
  const [desc, setDesc] = useState('');
  const [content, setContent] = useState('');
  const [refs, setRefs] = useState<RefEntry[]>([]);
  const [loading, setLoading] = useState(mode === 'edit');
  const [loadError, setLoadError] = useState('');
  const [reloadSeq, setReloadSeq] = useState(0);
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [notice, setNotice] = useState('');

  useEffect(() => {
    if (mode !== 'edit' || !name) {
      setLoading(false);
      setLoadError('');
      return;
    }
    let active = true;
    setLoading(true);
    setLoadError('');
    setNotice('');
    client
      .getSkill({ name })
      .then((res) => {
        if (!active) return;
        if (!res.skill) {
          throw new Error('Skill not found.');
        }
        setSlug(res.skill.name);
        setDesc(res.skill.description);
        setContent(stripFrontmatter(res.skill.content));
        setRefs(referencesToList(res.skill.references, () => nextRefId.current++));
      })
      .catch((err) => {
        showError(err);
        if (active) {
          setLoadError(err instanceof Error ? err.message : String(err));
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [client, mode, name, reloadSeq]);

  const addRef = () => {
    setNotice('');
    setRefs((prev) => [...prev, { id: nextRefId.current++, path: '', content: '' }]);
  };

  const updateRef = (id: number, patch: Partial<RefEntry>) => {
    setNotice('');
    setRefs((prev) => prev.map((entry) => (entry.id === id ? { ...entry, ...patch } : entry)));
  };

  const removeRef = (id: number) => {
    setNotice('');
    setRefs((prev) => prev.filter((entry) => entry.id !== id));
  };

  const save = () => {
    const refsMap: Record<string, string> = {};
    const seen = new Set<string>();
    for (const r of refs) {
      const p = r.path.trim();
      if (!p && !r.content.trim()) continue;
      if (!p) {
        showError(new Error('Reference path is required.'));
        return;
      }
      const key = canonicalRefKey(p);
      if (seen.has(key)) {
        showError(new Error(`Duplicate reference path: ${p}`));
        return;
      }
      seen.add(key);
      refsMap[p] = r.content;
    }
    setSaving(true);
    setNotice('');
    client
      .saveSkill({
        name: slug.trim(),
        description: desc.trim(),
        content,
        references: refsMap,
      })
      .then((res) => {
        const saved = res.skill;
        if (saved) {
          setSlug(saved.name);
          setDesc(saved.description);
          setContent(stripFrontmatter(saved.content));
          setRefs(referencesToList(saved.references, () => nextRefId.current++));
        }
        const savedName = saved?.name || slug.trim();
        if (mode === 'edit') {
          setNotice('Saved');
        }
        onSaved(savedName);
      })
      .catch(showError)
      .finally(() => setSaving(false));
  };

  const remove = () => {
    if (saving || deleting) return;
    const targetName = name || slug.trim();
    const run = () => {
      setDeleting(true);
      client
        .deleteSkill({ name: targetName })
        .then(() => onDeleted?.())
        .catch(showError)
        .finally(() => setDeleting(false));
    };
    const tg = webApp();
    if (!tg) {
      run();
      return;
    }
    tg.showConfirm(`Delete skill ${targetName}?`, (ok) => {
      if (ok) run();
    });
  };

  const busy = saving || deleting;

  return (
    <div>
      <div class="page-head">
        <h1 class={mode === 'edit' ? 'page-title mono' : 'page-title'}>
          {mode === 'create' ? 'New skill' : slug || name}
        </h1>
      </div>

      {loading ? (
        <div class="section">
          <div class="skeleton-row">
            <div class="skeleton-line" />
            <div class="skeleton-line short" />
          </div>
        </div>
      ) : loadError ? (
        <div class="section">
          <div class="row">
            <div class="row-main" style={{ gap: '8px' }}>
              <span class="subtitle danger">{loadError}</span>
            </div>
            <button type="button" class="pill-btn" onClick={() => setReloadSeq((n) => n + 1)}>
              Retry
            </button>
          </div>
        </div>
      ) : (
        <>
          <div class="section">
            <div class="row">
              <div class="row-main" style={{ width: '100%' }}>
                <div class="subtitle">Name</div>
                <input
                  aria-label="Skill name"
                  class="input mono"
                  type="text"
                  placeholder="weekly-digest"
                  value={slug}
                  readOnly={mode === 'edit'}
                  onInput={(e) => {
                    setSlug((e.target as HTMLInputElement).value);
                    setNotice('');
                  }}
                />
                <div class="subtitle">Description</div>
                <input
                  aria-label="Skill description"
                  class="input"
                  type="text"
                  placeholder="When and how Duq should use this skill"
                  value={desc}
                  onInput={(e) => {
                    setDesc((e.target as HTMLInputElement).value);
                    setNotice('');
                  }}
                />
                <div class="subtitle">SKILL.md</div>
                <textarea
                  aria-label="SKILL.md content"
                  class="input mono"
                  rows={8}
                  style={{ resize: 'vertical' }}
                  placeholder="Step-by-step instructions"
                  value={content}
                  onInput={(e) => {
                    setContent((e.target as HTMLTextAreaElement).value);
                    setNotice('');
                  }}
                />
              </div>
            </div>
          </div>

          <div class="section-head">
            <div class="section-title">References</div>
            <button type="button" class="pill-btn" disabled={busy} onClick={addRef}>
              + Add reference
            </button>
          </div>
          <div class="section">
            {refs.length === 0 ? (
              <div class="empty">No reference files.</div>
            ) : (
              refs.map((r) => (
                <div class="row" key={r.id}>
                  <div class="row-main" style={{ width: '100%', gap: '6px' }}>
                    <input
                      aria-label="Reference path"
                      class="input mono"
                      type="text"
                      placeholder="references/format.md"
                      value={r.path}
                      onInput={(e) => updateRef(r.id, { path: (e.target as HTMLInputElement).value })}
                    />
                    <textarea
                      aria-label="Reference content"
                      class="input mono"
                      rows={4}
                      style={{ resize: 'vertical' }}
                      placeholder="Reference markdown"
                      value={r.content}
                      onInput={(e) => updateRef(r.id, { content: (e.target as HTMLTextAreaElement).value })}
                    />
                    <div>
                      <button type="button" class="btn-ghost" disabled={busy} onClick={() => removeRef(r.id)}>
                        Remove reference
                      </button>
                    </div>
                  </div>
                </div>
              ))
            )}
          </div>

          <div class="section">
            <div class="row">
              <button type="button" class="btn-accent" disabled={busy} onClick={save}>
                {saving ? 'Saving…' : 'Save skill'}
              </button>
            </div>
            {mode === 'edit' && (
              <button type="button" class="row row-button danger" disabled={busy} onClick={remove}>
                <span class="title danger">{deleting ? 'Deleting…' : 'Delete skill'}</span>
              </button>
            )}
          </div>

          {notice && (
            <div class="section">
              <div class="notice">{notice}</div>
            </div>
          )}
        </>
      )}
    </div>
  );
}
