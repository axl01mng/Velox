// Dates follow the region of Windows when it uses English.
export const lang='en',locale=/^en\b/.test(globalThis.navigator?.language||'')?navigator.language:'en-GB',csv={separator:',',decimal:'.'};
export const hour=h=>h===24?'midnight':h+':00';
