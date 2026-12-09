// The block structure commonmark.js gives for each input (commonmark-js-blocks.json's "blocks").
// npm install commonmark@0.31.2; node tree.js <path to node_modules/commonmark> <inputs.json>
const c = require(process.argv[2]);
const inputs = require(process.argv[3]);
const kinds = {block_quote:'quote', list:'list', item:'item', heading:'heading', thematic_break:'break', code_block:'code', html_block:'html', paragraph:'paragraph'};
const out = [];
for (const s of inputs) {
  const lines = s.split(/\r\n|\n|\r/);
  const starts = []; let pos = 0;
  // byte offset of each line start
  const re = /\r\n|\n|\r/g; let m; starts.push(0);
  while ((m = re.exec(s)) !== null) starts.push(Buffer.byteLength(s.slice(0, m.index + m[0].length)));
  const doc = new c.Parser().parse(s);
  let txt = '';
  const walk = (n, depth) => {
    for (let k = n.firstChild; k; k = k.next) {
      if (!kinds[k.type]) continue;
      if (k.type === 'paragraph' && !k.firstChild) continue; // commonmark.js leaves an empty paragraph where a setext underline follows definitions only
      const [l, col] = k.sourcepos[0];
      const line = lines[l-1] || '';
      let b = starts[l-1] + Buffer.byteLength(line.slice(0, col-1));
      const buf = Buffer.from(s);
      while (b < buf.length && ' \t\r\n'.includes(String.fromCharCode(buf[b]))) b++;
      let t = '  '.repeat(depth) + kinds[k.type];
      if (k.type !== 'paragraph' && k.type !== 'heading') t += ' ' + b;
      if (k.type === 'heading') t += ' h' + k.level;
      txt += t + '\n';
      walk(k, depth + 1);
    }
  };
  walk(doc, 0);
  out.push(txt);
}
process.stdout.write(JSON.stringify(out));
