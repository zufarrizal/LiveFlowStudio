import assert from 'node:assert/strict';
import {searchCatalogItems} from '../src/lib/catalogSearch.ts';
import {matchesSaweriaEventRule, suggestedSaweriaTestAmount} from '../src/domain/saweriaRule.ts';

const items = [
  {id: '100', name: 'Community Gift', coins: 1, imageUrl: ''},
  {id: '101', name: 'Heart Me', coins: 1, imageUrl: ''},
  {id: '102', name: 'Heart Me', coins: 1, imageUrl: ''},
  {id: '103', name: 'My First Rose', coins: 1, imageUrl: ''},
  {id: '5655', name: 'Rose', coins: 1, imageUrl: ''},
  {id: '106', name: 'Rosa', coins: 10, imageUrl: ''},
];
const namesFor = (query) => searchCatalogItems(items, query).map(({name}) => name);

assert.deepEqual(namesFor('ros'), ['My First Rose', 'Rose', 'Rosa']);
assert.deepEqual(namesFor('heart'), ['Heart Me', 'Heart Me']);
assert.deepEqual(namesFor('community'), ['Community Gift']);
assert.deepEqual(namesFor('id 5655'), ['Rose']);
assert.deepEqual(namesFor('diamond 10'), ['Rosa']);
assert.deepEqual(namesFor('unrelated'), []);

const saweriaRules = [
  {id: 'alert', active: true, trigger: 'saweria', condition: 'alert|exact:1000'},
  {id: 'media', active: true, trigger: 'saweria', condition: 'mediashare|range:5000:15000'},
];
assert.equal(suggestedSaweriaTestAmount(saweriaRules), 1000);
assert.equal(suggestedSaweriaTestAmount([{id: 'zero', active: true, trigger: 'saweria', condition: 'alert|exact:0'}]), 0);
assert.equal(matchesSaweriaEventRule(saweriaRules[0], 'alert', 1000), true);
assert.equal(matchesSaweriaEventRule(saweriaRules[0], 'alert', 10000), false);
assert.equal(matchesSaweriaEventRule(saweriaRules[0], 'mediashare', 1000), false);
assert.equal(matchesSaweriaEventRule(saweriaRules[1], 'mediashare', 10000), true);

process.stdout.write('Catalog search and Saweria simulator assertions passed.\n');
