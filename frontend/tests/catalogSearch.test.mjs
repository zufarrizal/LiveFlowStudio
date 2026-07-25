import assert from 'node:assert/strict';
import {searchCatalogItems} from '../src/lib/catalogSearch.ts';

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

process.stdout.write('Catalog search assertions passed.\n');
