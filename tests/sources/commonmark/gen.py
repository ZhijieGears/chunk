# Random CommonMark 0.31.2 documents for the commonmark.js 0.31.2 differential (commonmark-js-blocks.json): 1 to 8 lines of the
# spec's examples, some behind container prefixes.
# python3 -I gen.py spec.json <seed> <count> <out.json>
import json, random, sys
random.seed(int(sys.argv[2]))
ex = json.load(open(sys.argv[1]))
lines = [l for e in ex for l in e['markdown'].split('\n')]
prefixes = ['', '', '', '> ', '- ', '1. ', '  ', '    ', '>', '* ', '2) ', '   - ', '> > ', '-', '10. ', '\t', ' \t']
out = []
for _ in range(int(sys.argv[3])):
    n = random.randint(1, 8)
    doc = []
    for _ in range(n):
        l = random.choice(lines)
        if random.random() < 0.4:
            l = random.choice(prefixes) + l
        doc.append(l)
    out.append('\n'.join(doc) + random.choice(['', '\n']))
json.dump(out, open(sys.argv[4], 'w'))
