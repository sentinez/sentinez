// hls.js ships no types for its light build, which has the API of the full one.
declare module 'hls.js/light' {
  export { default } from 'hls.js';
}
