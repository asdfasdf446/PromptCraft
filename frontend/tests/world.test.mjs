import test from 'node:test';
import assert from 'node:assert/strict';
import { applyFrame } from '../src/network/world.ts';

const start = () => applyFrame(null, {
  type: 'snapshot', tick: 1, seq: 1, size: 64,
  tiles: [{grid_x: 10,grid_y: 6,kind:'grass'}],
  units: [{id:'you',hp:80},{id:'nearby',hp:50}],
  actions: [{action:'move'}], deaths: [{unit_id:'other'}]
});

test('delta drops departed units and transient events, retaining unchanged terrain', () => {
  const first = start();
  const next = applyFrame(first,{type:'delta',tick:2,seq:2,tiles:null,units:[{id:'you',hp:90}],removed:['nearby']});
  assert.deepEqual(next.units,[{id:'you',hp:90}]);
  assert.equal(first.units.length,2);
  assert.equal(next.tiles,first.tiles);
  assert.deepEqual(next.actions,[]);
  assert.deepEqual(next.deaths,[]);
});

test('fresh snapshot discards old observations and stale actor data', () => {
  const next = applyFrame(start(),{type:'snapshot',tick:3,seq:1,size:64,units:null,tiles:null});
  assert.deepEqual(next.units,[]);
  assert.deepEqual(next.tiles,[]);
  assert.equal(next.tick,3);
});

test('moving replaces visible terrain, even when empty', () => {
  const next = applyFrame(start(),{type:'delta',tick:4,seq:2,units:null,tiles:[]});
  assert.equal(next.units.length,2);
  assert.deepEqual(next.tiles,[]);
});
