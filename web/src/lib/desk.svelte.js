// Page-owned controls for the layout's desk bar: the report period select
// ({ months, daily, period, loaded, pending, onpick }) and, on the
// Instruments tab, the symbol picker ({ items, picked, onpick }). Pages
// publish these while mounted; cleanup matches the onpick handler to clear
// only the page's own slot, since $state proxies stored records.
export const desk = $state({ period: null, syms: null });
