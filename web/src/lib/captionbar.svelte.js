// Page-owned control for the layout's caption bar: the report period select
// ({ months, daily, period, loaded, pending, onpick }). Pages publish it
// while mounted; cleanup matches the onpick handler to clear only the
// page's own slot, since $state proxies stored records.
export const captionbar = $state({ period: null });
