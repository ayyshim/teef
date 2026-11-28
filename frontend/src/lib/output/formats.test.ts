import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import { parseCsv, prototypeAssets, prototypeDoc } from './formats.ts';

const CSP = `<meta http-equiv="Content-Security-Policy" content="connect-src 'none'">`;

describe('parseCsv', () => {
  it('splits rows and fields', () => {
    assert.deepEqual(parseCsv('a,b\n1,2'), [
      ['a', 'b'],
      ['1', '2'],
    ]);
  });

  it('handles quoted delimiters, escaped quotes and newlines in quotes', () => {
    assert.deepEqual(parseCsv('name,note\n"Doe, J","said ""hi""\nthen left"'), [
      ['name', 'note'],
      ['Doe, J', 'said "hi"\nthen left'],
    ]);
  });

  it('handles CRLF, trailing newlines and blank lines', () => {
    assert.deepEqual(parseCsv('a,b\r\n\r\n1,2\r\n'), [
      ['a', 'b'],
      ['1', '2'],
    ]);
  });

  it('keeps empty fields', () => {
    assert.deepEqual(parseCsv('a,,c\n"",x,'), [
      ['a', '', 'c'],
      ['', 'x', ''],
    ]);
  });

  it('supports tab delimiters', () => {
    assert.deepEqual(parseCsv('a\tb,c\n1\t2', '\t'), [
      ['a', 'b,c'],
      ['1', '2'],
    ]);
  });

  it('returns no rows for empty text', () => {
    assert.deepEqual(parseCsv(''), []);
    assert.deepEqual(parseCsv('\n\n'), []);
  });
});

describe('prototypeAssets', () => {
  it('keys sibling CSS/JS by path relative to the HTML folder', () => {
    const assets = prototypeAssets('design/proto/index.html', [
      { filePath: 'design/proto/index.html', text: '<html></html>' },
      { filePath: 'design/proto/styles.css', text: 'body{}' },
      { filePath: 'design/proto/js/app.mjs', text: 'export {}' },
      { filePath: 'design/proto/notes.md', text: '# notes' },
      { filePath: 'design/other/app.js', text: 'nope' },
    ]);
    assert.deepEqual(assets, { 'styles.css': 'body{}', 'js/app.mjs': 'export {}' });
  });

  it('works for HTML at the workspace root', () => {
    assert.deepEqual(
      prototypeAssets('index.html', [{ filePath: 'app.js', text: 'go()' }]),
      { 'app.js': 'go()' }
    );
  });
});

describe('prototypeDoc', () => {
  it('injects the CSP after the doctype', () => {
    const doc = prototypeDoc('<!DOCTYPE html>\n<html><body>hi</body></html>');
    assert.ok(doc.startsWith(`<!DOCTYPE html>${CSP}\n<html>`));
  });

  it('prepends the CSP to fragments', () => {
    assert.equal(prototypeDoc('<p>hi</p>'), `${CSP}<p>hi</p>`);
  });

  it('links local CSS/JS as data URLs and keeps tag attributes', () => {
    const doc = prototypeDoc(
      '<link rel="stylesheet" href="./styles.css?v=2"><script defer src=\'js/app.js\'></script>',
      { 'styles.css': 'a{color:red}', 'js/app.js': "go('x')" }
    );
    assert.ok(
      doc.includes(
        `<link rel="stylesheet" href="data:text/css;charset=utf-8,${encodeURIComponent('a{color:red}')}">`
      )
    );
    assert.ok(doc.includes(`<script defer src='data:text/javascript;charset=utf-8,go(%27x%27)'></script>`));
  });

  it('leaves unknown, remote and prototype-named refs untouched', () => {
    const html =
      '<script src="https://cdn.example.com/lib.js"></script><script src="missing.js"></script>' +
      '<link rel="stylesheet" href="constructor"><a href="styles.css">styles</a>';
    assert.equal(prototypeDoc(html, { 'styles.css': 'a{}' }), CSP + html);
  });
});
