const ring = 'outline-none focus-visible:outline-2 focus-visible:outline-solid focus-visible:outline-ring';

// Keyboard focus on rows, links and inputs: a 2px ring inside the edge, so
// dense rows and scrolling lists never clip or overlap it. Fills are pointer
// feedback only.
export const focusRing = `${ring} focus-visible:-outline-offset-2`;

// Keyboard focus on a button: the ring sits outside, past a 2px gap, since on
// a button's border or fill it reads as part of the button.
export const buttonRing = `${ring} focus-visible:outline-offset-2`;

export const box = `w-full min-w-0 border border-line-strong bg-bg px-2 text-fg placeholder:text-mute data-disabled:opacity-50 disabled:bg-soft disabled:text-mute disabled:cursor-not-allowed [&[readonly]]:bg-soft [&[readonly]]:text-mute [&[readonly]]:cursor-default ${focusRing}`;

export const control = `h-control ${box}`;

// A popup keeps the page's 16px gutter from the screen's edges, so it fits a phone.
export const popup = 'z-50 max-w-[calc(100vw-2rem)] canvas border border-line p-1 text-fg outline-none shadow-popup';

export const item = `flex h-row cursor-pointer items-center gap-2 px-2 select-none data-disabled:cursor-default data-disabled:opacity-50 data-highlighted:bg-soft ${focusRing}`;

// Clears what a filter's popup has chosen.
export const clearClass = `-mr-1 flex h-6 flex-none cursor-pointer items-center px-1 text-meta text-mute hover:bg-soft hover:text-fg ${focusRing}`;

// Names a column, or a part of a page: quieter than what's under it.
export const heading = 'text-meta font-normal tracking-wider text-mute uppercase';

export const fade =
    'transition-opacity duration-100 data-starting-style:opacity-0 data-ending-style:opacity-0 motion-reduce:transition-none';
