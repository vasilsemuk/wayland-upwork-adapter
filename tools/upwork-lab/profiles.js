// Reviewed upstream Linux x86_64 builds only. This is an allowlist, not a
// semantic-version range. Offline contract tests do not certify Work Diary.
'use strict';
module.exports = Object.freeze([
  Object.freeze({
    version: '5.8.0.35', electron: '18.3.15', generator: 'J',
    validation: 'user-observed screenshot; Work Diary unverified',
    asar: 'df094dec619946e0f45fb8f837750089639720306283ea212dc8f9aabec9ce05',
    executable: '17415beabfb9a8c2d771698638099acfe0d55f009e5b58ad2b75df358aae3254',
    native: '526d724269c5823b1da2eb74a569c28be072d18e4f5a8e5d85c822fa91d153af',
    patchedASAR: '2b467aa2af01934b43de40c6564036b2733eccf04e8e4d6f8320b282123c377a',
  }),
  Object.freeze({
    version: '5.8.0.41', electron: '36.3.2', generator: 'U',
    validation: 'offline contract only; full application and Work Diary unverified',
    asar: '4518b6e1039957446d15ee547461b3647ba546fcf765175844d224a98143eb3c',
    executable: '0767a6139724e7656574d996cddf08239d5f15e0fc352db4b0fbd30db2b573f5',
    native: '96d11462aacacdd513f2ef31f06bbc47a3c5fe6fa43679e4f74dbaa63b55eb0b',
    patchedASAR: 'b286c6b564b0525c10bc17f4e5bd3bb6eed22b0e0a7092b1e7bb676b139c1821',
  }),
]);
