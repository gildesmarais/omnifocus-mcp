// @ts-check
// Keeps the goja fake (internal/omni/testdata/fake_omni.js) and omnifocus.d.ts
// from drifting apart: the fake's collections must satisfy OmniCollection, so
// a member the types promise (and scripts may therefore use) cannot be missing
// from the fake. The fake is deliberately a strict subset of Array otherwise.

/** @type {OmniCollection<number>} */
const collection = __collection([1, 2, 3]);

/** @type {number[]} */
const mapped = collection.map(n => n * 2);
