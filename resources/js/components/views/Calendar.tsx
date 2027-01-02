import { ChevronLeft, ChevronRight, TriangleAlert } from 'lucide-react';
import { Popover, PopoverContent, PopoverTitle, PopoverTrigger } from '@ui-sdk/react/popover';
import { Link } from '@inertiajs/react';
import { useEffect, useRef, useState, useSyncExternalStore } from 'react';

import { Icon, IconColumn } from '@/components/Icon';
import { typeIcon } from '@/components/schema';
import { fade, focusRing, heading, popup } from '@/components/ui/styles';
import { WorkItemNav, WorkItemNavItem } from '@/components/ui/work-item-nav';
import { WorkItemPreview } from '@/components/WorkItemLink';

import type { Schema, WorkItem } from '@/types';

import { MoreRows } from './MoreRows';
import { attribute } from '@/components/attributes';
import { endDrag, justDragged, AddButton, Key, leads, type Create, type Paging, Values } from './shared';

// The weeks a calendar shows, from Monday `from` to Sunday `to`, around
// `month`, and the server's today.
export interface Calendar {
    month: string;
    from: string;
    to: string;
    today: string;
}

// Days are YYYY-MM-DD, counted in UTC so no time zone moves them.
const dayLength = 86_400_000;
const timeOf = (day: string) => Date.parse(`${day}T00:00:00Z`);
export const addDays = (day: string, n: number) => new Date(timeOf(day) + n * dayLength).toISOString().slice(0, 10);
const daysBetween = (a: string, b: string) => Math.round((timeOf(b) - timeOf(a)) / dayLength);

export const monthLabel = (month: string) =>
    new Date(`${month}-01T00:00:00Z`).toLocaleDateString(undefined, {
        month: 'long',
        year: 'numeric',
        timeZone: 'UTC',
    });

export const addMonths = (month: string, n: number) => {
    const d = new Date(`${month}-01T00:00:00Z`);
    d.setUTCMonth(d.getUTCMonth() + n);
    return d.toISOString().slice(0, 7);
};

const timestamps: Record<string, (t: WorkItem) => string> = {
    created_at: (t) => t.createdAt,
    updated_at: (t) => t.updatedAt,
    status_changed_at: (t) => t.statusChangedAt,
};

// Where a work item sits on a calendar: its first and last day, whether it
// has its start and its end, and whether its end is before its start.
export interface Days {
    from: string;
    to: string;
    start: boolean;
    end: boolean;
    backwards: boolean;
}

// A work item's days, or null when it has neither date. A timestamp falls on
// its day in UTC, as the server reads it. With one of the two dates it is that
// day alone, and an end before the start is the start alone.
export function spanOf(item: WorkItem, starts?: string, ends?: string): Days | null {
    const value = (name?: string) => {
        const v = name ? item.fields[name] : null;
        return typeof v === 'string' && v !== '' ? v : null;
    };
    const stamp = starts ? timestamps[starts] : undefined;
    const start = stamp ? new Date(stamp(item)).toISOString().slice(0, 10) : value(starts);
    const end = value(ends);
    const from = start ?? end;
    if (!from) return null;
    return {
        from,
        to: end && end > from ? end : from,
        start: !!start,
        end: !!end,
        backwards: !!start && !!end && end < start,
    };
}

// A work item's days in words: its span, or, on a calendar with a start and an
// end, which of the two its single day is.
const daysLabel = (d: Days, both: boolean, to = ' – ') =>
    d.backwards
        ? `${dayLabel(d.from)}, ends before it starts`
        : d.from !== d.to
          ? `${dayLabel(d.from)}${to}${dayLabel(d.to)}`
          : both && !d.end
            ? `Starts ${dayLabel(d.from)}, no end`
            : both && !d.start
              ? `Ends ${dayLabel(d.from)}, no start`
              : dayLabel(d.from);

// Whether a single day says more than its day in words: one of a calendar's
// two dates missing, or an end before the start.
const lone = (d: Days, both: boolean) => d.backwards || (both && d.from === d.to && !(d.start && d.end));

// How many rows of work items a week shows; a day holding more shows one fewer and "+N More".
const rows = 4;
const weekdays = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

type Span = [WorkItem, Days];

// A work item's part in one week: the columns it covers, its row, whether it
// starts or ends in this week, how many days of it came before, and whether it
// is a bar (more than one day) or a single day.
interface Segment {
    item: WorkItem;
    days: Days;
    from: string;
    to: string;
    start: number;
    end: number;
    row: number;
    first: boolean;
    last: boolean;
    before: number;
    bar: boolean;
}

// Lays the week's work items out in rows, each in the first row free on all
// its days: bars first (those already running, then earliest, then longest),
// so single days pack under them.
function layOut(week: string, spans: Span[]): Segment[] {
    const out: Segment[] = [];
    for (const [item, days] of spans) {
        const { from, to } = days;
        const start = daysBetween(week, from);
        const end = daysBetween(week, to);
        if (end < 0 || start > 6) continue;
        out.push({
            item,
            days,
            from,
            to,
            start: Math.max(0, start),
            end: Math.min(6, end),
            row: 0,
            first: start >= 0,
            last: end <= 6,
            before: Math.max(0, -start),
            bar: from !== to,
        });
    }
    out.sort(
        (a, b) =>
            Number(b.bar) - Number(a.bar) ||
            Number(a.first) - Number(b.first) ||
            a.start - b.start ||
            b.to.localeCompare(a.to) ||
            a.item.id - b.item.id,
    );
    const taken: boolean[][] = [];
    for (const s of out) {
        let row = 0;
        while (taken[row]?.slice(s.start, s.end + 1).some(Boolean)) row++;
        taken[row] ??= [];
        for (let d = s.start; d <= s.end; d++) taken[row][d] = true;
        s.row = row;
    }
    return out;
}

// The segments a closed week leaves out, and how many each day hides. A day
// with more rows than fit gives its last row to "+N More"; a bar there is
// left out on all its days, so it never shows cut short.
function overflow(segments: Segment[]): { hidden: Set<Segment>; counts: number[] } {
    const days = Array.from({ length: 7 }, (_, d) => d);
    const covers = (s: Segment, d: number) => s.start <= d && s.end >= d;
    const full = days.map((d) => segments.some((s) => covers(s, d) && s.row >= rows));
    const hidden = new Set(
        segments.filter((s) => s.row >= rows || (s.row === rows - 1 && days.some((d) => covers(s, d) && full[d]))),
    );
    return { hidden, counts: days.map((d) => segments.filter((s) => hidden.has(s) && covers(s, d)).length) };
}

const moreButton = `relative mx-1 mb-0.5 flex h-row cursor-pointer items-center px-1 text-left text-mute hover:bg-soft hover:text-fg ${focusRing}`;

export function CalendarView({
    schema,
    items,
    calendar,
    starts,
    ends,
    show,
    base,
    paging,
    storage,
    movable,
    onMove,
    create,
    onCreate,
}: {
    schema: Schema;
    items: WorkItem[];
    calendar: Calendar;
    starts?: string;
    ends?: string;
    show: string[] | null;
    base: string;
    paging?: Paging;
    storage: string;
    movable: boolean;
    onMove: (item: WorkItem, day: string) => void;
    create: Create | null;
    onCreate: (day: string) => void;
}) {
    const narrow = useNarrow();
    // The work item being dragged, how many days it covers, and which of them is held.
    const [dragging, setDragging] = useState<{ item: WorkItem; held: number; length: number } | null>(null);
    // The days a drop here would cover.
    const [over, setOver] = useState<[string, string] | null>(null);
    // The work item under the pointer or with focus: all its weeks light up together.
    const [hot, setHot] = useState<number | null>(null);
    // The day whose "+N More" popover is open.
    const [shownDay, setShownDay] = useState<string | null>(null);

    const spans: Span[] = [];
    const undated: WorkItem[] = [];
    for (const t of items) {
        const span = spanOf(t, starts, ends);
        if (span) spans.push([t, span]);
        else undated.push(t);
    }
    const lead = leads(schema, items);
    const weeks: string[] = [];
    for (let w = calendar.from; w <= calendar.to; w = addDays(w, 7)) weeks.push(w);
    const shown = (t: WorkItem, names: string[]) => names.map((n) => attribute(schema, t, n)).filter(Boolean);
    const extras = (show ?? []).filter((n) => n !== 'title');
    // A work item's second line: what's shown of it, after its days when they need words.
    const details = (t: WorkItem, days = '') =>
        days || shown(t, extras).length > 0 ? (
            <>
                {days}
                {days && shown(t, extras).length > 0 && ' · '}
                <Values schema={schema} item={t} names={extras} />
            </>
        ) : null;
    // What a screen reader hears for a work item on the grid, where its days are a shape.
    const both = !!starts && !!ends;
    const named = (t: WorkItem, d: Days, continued: boolean) =>
        [t.title, daysLabel(d, both, ' to '), ...shown(t, extras), ...(continued ? ['continued'] : [])].join(', ');

    const drag = (t: WorkItem, length = 1, held: (e: React.DragEvent<HTMLElement>) => number = () => 0) => ({
        draggable: movable,
        onClick: (e: React.MouseEvent) => justDragged() && e.preventDefault(),
        onDragStart: (e: React.DragEvent<HTMLElement>) => setDragging({ item: t, held: held(e), length }),
        onDragEnd: () => {
            setDragging(null);
            setOver(null);
            endDrag();
        },
    });
    // The day a drop would start the dragged work item on: the day under the
    // pointer, less the days of it held to the left.
    const startAt = (e: React.DragEvent<HTMLElement>, week: string) => {
        const box = e.currentTarget.getBoundingClientRect();
        const column = Math.min(6, Math.max(0, Math.floor(((e.clientX - box.left) / box.width) * 7)));
        return addDays(week, column - (dragging?.held ?? 0));
    };

    const noDate = paging && paging.total > 0 && (
        <NoDate
            paging={paging}
            storage={storage}
            schema={schema}
            lead={lead}
            items={undated}
            base={base}
            details={details}
            drag={narrow ? undefined : drag}
            dragged={dragging?.item.id}
        />
    );

    if (narrow) {
        return (
            <WorkItemNav aria-label="Work Items">
                <Agenda
                    schema={schema}
                    lead={lead}
                    calendar={calendar}
                    spans={spans}
                    both={both}
                    base={base}
                    details={details}
                    create={create}
                    onCreate={onCreate}
                />
                {noDate}
            </WorkItemNav>
        );
    }

    return (
        <WorkItemNav aria-label="Work Items" className="min-w-xl">
            <div className={`sticky top-0 z-20 grid h-control grid-cols-7 border-b border-line bg-bg ${heading}`}>
                {weekdays.map((d) => (
                    <div key={d} className="flex items-center px-2">
                        {d}
                    </div>
                ))}
            </div>
            {weeks.map((week, w) => {
                const segments = layOut(week, spans);
                const { hidden, counts } = overflow(segments);
                return (
                    <div
                        key={week}
                        className="relative grid min-h-37 grid-cols-7 border-b border-line"
                        style={{ gridTemplateRows: `auto repeat(${rows}, auto) 1fr` }}
                        onDragOver={(e) => {
                            if (!dragging || !movable) return;
                            e.preventDefault();
                            const from = startAt(e, week);
                            if (over?.[0] !== from) setOver([from, addDays(from, dragging.length - 1)]);
                        }}
                        onDragLeave={(e) => {
                            if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(null);
                        }}
                        onDrop={(e) => {
                            e.preventDefault();
                            setOver(null);
                            if (dragging && movable) onMove(dragging.item, startAt(e, week));
                        }}
                    >
                        {weekdays.map((_, d) => {
                            const day = addDays(week, d);
                            return (
                                <div
                                    key={day}
                                    style={{ gridColumn: d + 1, gridRow: '1 / -1' }}
                                    className={`${d < 6 ? 'border-r border-line' : ''} ${over && day >= over[0] && day <= over[1] ? 'bg-accent-soft' : ''}`}
                                />
                            );
                        })}
                        {weekdays.map((_, d) => {
                            const day = addDays(week, d);
                            const today = day === calendar.today;
                            const label = dayLabel(day);
                            return (
                                <div
                                    key={day}
                                    style={{ gridColumn: d + 1, gridRow: 1 }}
                                    className={`group flex h-row min-w-0 items-center justify-between pl-2 ${today ? 'border-t-2 border-accent' : ''}`}
                                >
                                    <span
                                        aria-current={today ? 'date' : undefined}
                                        className={
                                            today
                                                ? 'font-semibold text-accent-text'
                                                : day.slice(0, 7) === calendar.month
                                                  ? ''
                                                  : 'text-mute'
                                        }
                                    >
                                        {day.endsWith('-01') || (w === 0 && d === 0) ? label : Number(day.slice(8))}
                                    </span>
                                    {create && (
                                        <AddButton
                                            label={`${create.label} on ${label}`}
                                            onClick={() => onCreate(day)}
                                        />
                                    )}
                                </div>
                            );
                        })}
                        {segments
                            .filter((s) => !hidden.has(s))
                            .map((s) => {
                                const t = s.item;
                                const more = shown(t, extras).join(' · ');
                                const lit = hot === t.id;
                                const width = s.end - s.start + 1;
                                // Every work item is filled. On a calendar with both dates, a vertical line
                                // marks each date the item has: a start alone shows only its left.
                                const edges = both
                                    ? `${s.first && s.days.start ? 'border-l-2' : ''} ${s.last && s.days.end && !s.days.backwards ? 'border-r-2' : ''} border-mute`
                                    : '';
                                // A date the item lacks fades its fill out on that side.
                                const tone = lit ? 'from-line-strong' : 'from-line';
                                const fill =
                                    both && (!s.days.end || s.days.backwards)
                                        ? `bg-linear-to-r ${tone} from-40% to-transparent`
                                        : both && !s.days.start
                                          ? `bg-linear-to-l ${tone} from-40% to-transparent`
                                          : lit
                                            ? 'bg-line-strong'
                                            : 'bg-line';
                                const shape = `px-1.5 ${fill} ${s.first ? 'ml-1' : ''} ${s.last ? 'mr-1' : ''} ${edges}`;
                                return (
                                    <WorkItemNavItem
                                        key={t.id}
                                        value={`${t.id}:${week}`}
                                        data-place={t.id}
                                        render={
                                            <WorkItemPreview
                                                item={t}
                                                render={<Link href={`${base}/items/${t.key}`} />}
                                            />
                                        }
                                        {...drag(t, daysBetween(s.from, s.to) + 1, (e) => {
                                            const box = e.currentTarget.getBoundingClientRect();
                                            const at = Math.floor(((e.clientX - box.left) / box.width) * width);
                                            return s.before + Math.min(width - 1, Math.max(0, at));
                                        })}
                                        aria-label={named(t, s.days, !s.first)}
                                        onMouseEnter={() => setHot(t.id)}
                                        onMouseLeave={() => setHot(null)}
                                        onFocus={() => setHot(t.id)}
                                        onBlur={() => setHot(null)}
                                        style={{ gridColumn: `${s.start + 1} / ${s.end + 2}`, gridRow: s.row + 2 }}
                                        className={`relative mb-0.5 flex h-row min-w-0 cursor-pointer items-center gap-1.5 ${shape} ${focusRing} ${dragging?.item.id === t.id ? 'opacity-40' : ''}`}
                                    >
                                        {!s.first && (
                                            <ChevronLeft size={14} aria-hidden="true" className="flex-none text-mute" />
                                        )}
                                        <Icon icon={typeIcon(schema, t.type)} className="text-mute max-lg:hidden" />
                                        <span className="truncate">{t.title}</span>
                                        {more && <span className="min-w-0 truncate text-meta">{more}</span>}
                                        {!s.last && (
                                            <ChevronRight
                                                size={14}
                                                aria-hidden="true"
                                                className="ml-auto flex-none text-mute"
                                            />
                                        )}
                                        {s.days.backwards && <Backwards />}
                                    </WorkItemNavItem>
                                );
                            })}
                        {counts.map((n, d) => {
                            const day = addDays(week, d);
                            if (n === 0) return null;
                            return (
                                <Popover
                                    key={day}
                                    open={shownDay === day}
                                    onOpenChange={(open) => setShownDay(open ? day : null)}
                                >
                                    <PopoverTrigger
                                        aria-label={`${n} more on ${dayLabel(day)}`}
                                        style={{ gridColumn: d + 1, gridRow: rows + 1 }}
                                        className={moreButton}
                                    >
                                        +{n} More
                                    </PopoverTrigger>
                                    <PopoverContent
                                        side="bottom"
                                        align="start"
                                        // Hidden, not closed, while one of its work items is dragged: removing it would end the drag.
                                        className={`${popup} ${fade} w-72 ${dragging ? 'pointer-events-none opacity-0' : ''}`}
                                    >
                                        <PopoverTitle className="flex h-row items-center px-2 font-semibold">
                                            {dayLabel(day, true)}
                                        </PopoverTitle>
                                        <div className="max-h-80 overflow-y-auto">
                                            {segments
                                                .filter((s) => s.start <= d && s.end >= d)
                                                .sort((a, b) => a.row - b.row)
                                                .map((s) => {
                                                    const t = s.item;
                                                    const when =
                                                        s.bar || lone(s.days, both) ? daysLabel(s.days, both) : '';
                                                    const dragged = drag(t, daysBetween(s.from, s.to) + 1, () =>
                                                        daysBetween(s.from, day),
                                                    );
                                                    return (
                                                        <WorkItemPreview
                                                            key={t.id}
                                                            item={t}
                                                            render={<Link href={`${base}/items/${t.key}`} />}
                                                            {...dragged}
                                                            onDragEnd={() => {
                                                                dragged.onDragEnd();
                                                                setShownDay(null);
                                                            }}
                                                            aria-label={named(t, s.days, false)}
                                                            className={`flex min-h-row items-center gap-2 px-2 py-0.5 hover:bg-soft ${focusRing}`}
                                                        >
                                                            {lead && <IconColumn icon={typeIcon(schema, t.type)} />}
                                                            <span className="flex min-w-0 flex-1 flex-col">
                                                                <span className="truncate">{t.title}</span>
                                                                <span className="truncate text-meta text-mute empty:hidden">
                                                                    {details(t, when)}
                                                                </span>
                                                            </span>
                                                            {s.days.backwards && <Backwards />}
                                                        </WorkItemPreview>
                                                    );
                                                })}
                                        </div>
                                    </PopoverContent>
                                </Popover>
                            );
                        })}
                    </div>
                );
            })}
            {noDate}
        </WorkItemNav>
    );
}

const narrowQuery = '(width < 48rem)';

// Whether the screen is below `md`, where the calendar is an agenda. The server
// renders the month grid.
function useNarrow() {
    return useSyncExternalStore(
        (changed) => {
            const query = window.matchMedia(narrowQuery);
            query.addEventListener('change', changed);
            return () => query.removeEventListener('change', changed);
        },
        () => window.matchMedia(narrowQuery).matches,
        () => false,
    );
}

const dayLabel = (day: string, weekday = false) =>
    new Date(`${day}T00:00:00Z`).toLocaleDateString(undefined, {
        weekday: weekday ? 'short' : undefined,
        month: 'short',
        day: 'numeric',
        timeZone: 'UTC',
    });

// The month's agenda that was last brought to today, so coming back to it keeps its place.
let broughtToToday = '';

// The month as a list of its days that have work items, and today. A work item
// that spans days is listed on its first day in the month, with its dates, and
// again under today while it runs.
function Agenda({
    schema,
    lead,
    calendar,
    spans,
    both,
    base,
    details,
    create,
    onCreate,
}: {
    schema: Schema;
    lead: boolean;
    calendar: Calendar;
    spans: Span[];
    both: boolean;
    base: string;
    details: (t: WorkItem, days?: string) => React.ReactNode;
    create: Create | null;
    onCreate: (day: string) => void;
}) {
    const first = `${calendar.month}-01`;
    const last = addDays(`${addMonths(calendar.month, 1)}-01`, -1);
    const todayRef = useRef<HTMLElement>(null);
    const place = `${base}:${calendar.month}`;
    useEffect(() => {
        if (broughtToToday === place) return;
        broughtToToday = place;
        todayRef.current?.scrollIntoView({ block: 'start' });
    }, [place]);
    const byDay = new Map<string, Span[]>();
    if (calendar.today.startsWith(calendar.month)) byDay.set(calendar.today, []);
    const running: Span[] = [];
    for (const span of spans) {
        const { from, to } = span[1];
        if (to < first || from > last) continue;
        const day = from < first ? first : from;
        byDay.set(day, [...(byDay.get(day) ?? []), span]);
        if (day < calendar.today && to >= calendar.today && byDay.has(calendar.today)) running.push(span);
    }
    const days = [...byDay.keys()].sort();
    if (days.length === 0) return <p className="border-b border-line px-4 py-3 text-mute">Nothing this month.</p>;
    return days.map((day) => {
        const label = dayLabel(day, true);
        const today = day === calendar.today;
        const byStart = ([a, x]: Span, [b, y]: Span) => x.from.localeCompare(y.from) || a.id - b.id;
        const entries = [...byDay.get(day)!.sort(byStart), ...(today ? running.sort(byStart) : [])];
        return (
            <section key={day} ref={today ? todayRef : undefined} aria-label={label}>
                <h2 className="sticky top-0 z-10 flex h-control items-center justify-between border-b border-line bg-soft pr-1 pl-4">
                    <span
                        aria-current={today ? 'date' : undefined}
                        className={`font-semibold ${today ? 'text-accent-text' : ''}`}
                    >
                        {label}
                    </span>
                    {create && (
                        <AddButton label={`${create.label} on ${dayLabel(day)}`} onClick={() => onCreate(day)} />
                    )}
                </h2>
                {entries.map(([t, d]) => {
                    const more = details(t, d.from === d.to && !lone(d, both) ? '' : daysLabel(d, both));
                    return (
                        <WorkItemNavItem
                            key={t.id}
                            value={`${t.id}:${day}`}
                            data-place={t.id}
                            render={<WorkItemPreview item={t} render={<Link href={`${base}/items/${t.key}`} />} />}
                            className={`flex min-h-control cursor-pointer items-center gap-4 border-b border-line px-4 py-1 hover:bg-soft ${focusRing}`}
                        >
                            <Key schema={schema} item={t} lead={lead} />
                            <span className="flex min-w-0 flex-col">
                                <span>{t.title}</span>
                                {more && <span className="text-meta text-mute">{more}</span>}
                            </span>
                            {d.backwards && <Backwards />}
                        </WorkItemNavItem>
                    );
                })}
            </section>
        );
    });
}

// Whether the viewer has opened the No Date list, kept in this browser; it
// starts closed, so the month comes first.
function useOpen(key: string) {
    const [open, setOpen] = useState(() => {
        try {
            return localStorage.getItem(key) === 'open';
        } catch {
            return false;
        }
    });
    const toggle = () =>
        setOpen((was) => {
            try {
                if (was) localStorage.removeItem(key);
                else localStorage.setItem(key, 'open');
            } catch {
                // Private windows may refuse storage; the list still opens until reload.
            }
            return !was;
        });
    return [open, toggle] as const;
}

// The work items with neither date, under the month, closed until opened.
function NoDate({
    paging,
    storage,
    schema,
    lead,
    items,
    base,
    details,
    drag,
    dragged,
}: {
    paging: Paging;
    storage: string;
    schema: Schema;
    lead: boolean;
    items: WorkItem[];
    base: string;
    details: (t: WorkItem, days?: string) => React.ReactNode;
    drag?: (t: WorkItem) => React.HTMLAttributes<HTMLElement> & { draggable: boolean };
    dragged?: number;
}) {
    const [open, toggle] = useOpen(storage);
    return (
        <section aria-label="No Date">
            <h2 className="border-b border-line bg-soft">
                <button
                    type="button"
                    aria-expanded={open}
                    onClick={toggle}
                    className={`flex h-control w-full cursor-pointer items-center gap-3 px-4 text-left ${focusRing}`}
                >
                    <span className="font-semibold">No Date</span>
                    <span className="text-mute">{paging.total}</span>
                    <ChevronRight
                        size={14}
                        aria-hidden="true"
                        className={`ml-auto flex-none text-mute transition-transform ${open ? 'rotate-90' : ''}`}
                    />
                </button>
            </h2>
            {open &&
                items.map((t) => {
                    const more = details(t);
                    return (
                        <WorkItemNavItem
                            key={t.id}
                            value={String(t.id)}
                            data-place={t.id}
                            render={<WorkItemPreview item={t} render={<Link href={`${base}/items/${t.key}`} />} />}
                            {...drag?.(t)}
                            className={`flex h-control cursor-pointer items-center gap-4 border-b border-line px-4 hover:bg-soft ${focusRing} ${dragged === t.id ? 'opacity-40' : ''}`}
                        >
                            <Key schema={schema} item={t} lead={lead} />
                            <span className="truncate">{t.title}</span>
                            {more && <span className="min-w-0 truncate text-mute">{more}</span>}
                        </WorkItemNavItem>
                    );
                })}
            {open && <MoreRows paging={paging} only={['items', 'paging']} />}
        </section>
    );
}

// An end before its start is a mistake in the dates, so it is marked.
function Backwards() {
    return (
        <span title="Ends before it starts" className="ml-auto flex-none text-danger">
            <TriangleAlert size={14} aria-hidden="true" />
        </span>
    );
}
