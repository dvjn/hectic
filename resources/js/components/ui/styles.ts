// Keyboard focus, on everything focusable: a 2px ring inside the edge, so dense
// rows never clip or overlap it. Fills are pointer feedback only.
export const focusRing =
    'outline-none focus-visible:outline-2 focus-visible:outline-solid focus-visible:-outline-offset-2 focus-visible:outline-accent';

export const box = `w-full min-w-0 border border-line bg-bg px-2 text-fg placeholder:text-mute data-disabled:opacity-50 ${focusRing}`;

export const control = `h-control ${box}`;

export const popup = 'z-50 border border-line bg-bg p-1 text-fg outline-none shadow-popup';

export const item = `flex h-row cursor-pointer items-center gap-2 px-2 select-none data-disabled:cursor-default data-disabled:opacity-50 data-highlighted:bg-soft ${focusRing}`;

export const fade =
    'transition-opacity duration-100 data-starting-style:opacity-0 data-ending-style:opacity-0 motion-reduce:transition-none';
