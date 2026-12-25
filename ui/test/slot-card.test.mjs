import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { SlotCard } from '../build/js/slot-card.js';
import { scanVisibleText } from '../build/js/privacy.js';

const fixture = JSON.parse(await readFile(new URL('../../contracts/fixtures/valid/clarification-view/slot_text.json', import.meta.url), 'utf8'));
const render = (card) => renderToStaticMarkup(createElement(SlotCard, {card, onAnswer: () => {}}));
test('SLOT shows only the core question, with a text answer and no option controls', () => {
  const html = render(fixture);
  assert.ok(html.includes(fixture.question));
  assert.match(html, /<input/u);
  assert.doesNotMatch(html, /None of these|fin\.clarify|clr_01HZZZ2A/u);
  assert.deepEqual(scanVisibleText(html.replace(/<[^>]*>/gu, ' ')), []);
});
test('SLOT fails closed on absent, invalid or unsafe question text', () => {
  for (const card of [{...fixture, question: undefined}, {...fixture, question: '1234\u200e5'}, {...fixture, accepted_input: 'VOICE'}, {...fixture, question: '12345'}, {...fixture, confidence: 9000}, {...fixture, question_key: 'fin.clarify.when'}]) {
    const html = render(card);
    assert.doesNotMatch(html, /<input|fin\.clarify|1234/u);
    assert.deepEqual(scanVisibleText(html.replace(/<[^>]*>/gu, ' ')), []);
  }
});
