import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { DiffLine } from '../../types/board';
import { codeLanguage, outputKind, outputText, prefersDiff } from './registry.ts';

const line = (type: DiffLine['type'], lineNumber: number, content = `line ${lineNumber}`): DiffLine => ({
  id: `${type}-${lineNumber}-${content}`,
  type,
  lineNumber,
  content,
});

describe('outputKind', () => {
  const cases: [string, string][] = [
    ['docs/plan.md', 'markdown'],
    ['README.MD', 'markdown'],
    ['data/report.json', 'json'],
    ['outputs/table.csv', 'csv'],
    ['outputs/table.tsv', 'csv'],
    ['design/proto/index.html', 'html'],
    ['art/shot.PNG', 'image'],
    ['art/logo.svg', 'image'],
    ['media/clip.mp4', 'video'],
    ['media/voice.mp3', 'audio'],
    ['briefs/filing.pdf', 'pdf'],
    ['internal/payments/retry.go', 'code'],
    ['src/App.tsx', 'code'],
    ['design/proto/styles.css', 'code'],
    ['design/proto/app.js', 'code'],
    ['notes/standup.txt', 'text'],
    ['scenes/scene-04.fountain', 'text'],
    ['Makefile', 'text'],
    ['.env', 'text'],
    ['release.v2/CHANGELOG', 'text'],
    ['C:\\work\\notes.md', 'markdown'],
  ];
  for (const [path, kind] of cases) {
    it(`${path} -> ${kind}`, () => assert.equal(outputKind(path), kind));
  }
});

describe('codeLanguage', () => {
  it('maps source extensions to highlight.js languages', () => {
    assert.equal(codeLanguage('src/App.tsx'), 'typescript');
    assert.equal(codeLanguage('data.json'), 'json');
    assert.equal(codeLanguage('proto/index.html'), 'xml');
    assert.equal(codeLanguage('config.yml'), 'yaml');
  });

  it('returns undefined for plain text', () => {
    assert.equal(codeLanguage('notes.txt'), undefined);
    assert.equal(codeLanguage('Makefile'), undefined);
  });
});

describe('outputText', () => {
  it('returns the full text of a new file', () => {
    const doc = outputText([line('add', 1, '# Title'), line('add', 2, ''), line('add', 3, 'Body')]);
    assert.deepEqual(doc, { text: '# Title\n\nBody', partial: false });
  });

  it('drops removed lines from a complete edit', () => {
    const doc = outputText([line('context', 1, 'a'), line('remove', 2, 'old'), line('add', 2, 'new')]);
    assert.deepEqual(doc, { text: 'a\nnew', partial: false });
  });

  it('flags hunks that do not start at line 1', () => {
    assert.equal(outputText([line('context', 42), line('add', 43)]).partial, true);
  });

  it('flags gaps between hunks', () => {
    assert.equal(outputText([line('add', 1), line('add', 2), line('context', 9)]).partial, true);
  });

  it('handles empty and missing lines', () => {
    assert.deepEqual(outputText([]), { text: '', partial: false });
    assert.deepEqual(outputText(undefined), { text: '', partial: false });
  });
});

describe('prefersDiff', () => {
  const edit = [line('context', 1), line('remove', 2), line('add', 2)];
  const created = [line('add', 1), line('add', 2)];

  it('keeps the diff for edits to existing code', () => {
    assert.equal(prefersDiff('code', edit), true);
  });

  it('previews new code files', () => {
    assert.equal(prefersDiff('code', created), false);
  });

  it('previews non-code outputs even when edited', () => {
    assert.equal(prefersDiff('markdown', edit), false);
    assert.equal(prefersDiff('json', edit), false);
    assert.equal(prefersDiff('text', edit), false);
  });

  it('previews when there are no lines', () => {
    assert.equal(prefersDiff('code', []), false);
  });
});
