import assert from 'node:assert/strict';
import {isValidTikTokUsername, normalizeTikTokUsername} from '../src/domain/tiktokUsername.ts';

assert.equal(normalizeTikTokUsername('  @@Creator.Name_1 '), 'creator.name_1');
assert.equal(isValidTikTokUsername('creator_name'), true);
assert.equal(isValidTikTokUsername('a'), false);
assert.equal(isValidTikTokUsername('not valid!'), false);
assert.equal(isValidTikTokUsername('a'.repeat(25)), false);

console.log('TikTok username tests passed.');
